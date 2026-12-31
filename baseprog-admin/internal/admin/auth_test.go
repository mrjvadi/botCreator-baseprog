package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testAdminKey    = "0123456789abcdef0123456789abcdef"
	testReadonlyKey = "fedcba9876543210fedcba9876543210"
)

func testAuth() *Auth {
	return NewAuth(KeyStore{
		testAdminKey:    {ID: "operator-1", Role: "admin"},
		testReadonlyKey: {ID: "watcher-1", Role: "readonly"},
	})
}

func login(t *testing.T, a *Auth, key string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"key":"`+key+`"}`))
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	a.LoginHandler(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("login did not set the session cookie")
	return nil
}

// LAW-BASEPROG-ADMIN-19: login issues an HttpOnly Secure SameSite=Strict
// cookie; the session carries operator identity and role for audit.
func TestLoginIssuesSecureSessionCookie(t *testing.T) {
	a := testAuth()
	rec, body := login(t, a, testAdminKey)
	if rec.Code != 200 {
		t.Fatalf("login = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	c := sessionCookie(t, rec)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Fatalf("cookie not HttpOnly/Secure/SameSite=Strict/Path=/: %+v", c)
	}
	if body["operator"] != "operator-1" || body["role"] != "admin" || body["csrf_token"] == "" {
		t.Fatalf("login body missing operator/role/csrf: %v", body)
	}
	if strings.Contains(rec.Body.String(), testAdminKey) {
		t.Fatal("login response echoes the operator key")
	}
}

// Negative: the raw operator key in a header or ?key= query never
// authenticates a panel API route, including SSE.
func TestRawKeyHeaderAndQueryRejected(t *testing.T) {
	a := testAuth()
	h := a.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(operatorFromContext(r.Context())))
	}))
	for _, tc := range []struct {
		name string
		req  *http.Request
	}{
		{"header key", func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/api/keys", nil)
			r.Header.Set("X-API-Key", testAdminKey)
			return r
		}()},
		{"query key", httptest.NewRequest(http.MethodGet, "/api/keys?key="+testAdminKey, nil)},
		{"query key on SSE", httptest.NewRequest(http.MethodGet, "/api/events?key="+testAdminKey, nil)},
		{"no credential", httptest.NewRequest(http.MethodGet, "/api/status", nil)},
		{"forged cookie", func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
			r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "forged"})
			return r
		}()},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, tc.req)
		if rec.Code != 401 {
			t.Fatalf("%s = %d, want 401", tc.name, rec.Code)
		}
	}
}

// Negative CSRF + role: a mutation needs the per-session CSRF token and
// a same-origin Origin; a readonly operator cannot mutate even with a
// valid CSRF token, but can read. Identity reaches the handler (audit).
func TestSessionCSRFAndReadonlyRole(t *testing.T) {
	a := testAuth()
	h := a.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(operatorFromContext(r.Context()) + ":" + operatorRoleFromContext(r.Context())))
	}))

	rec, body := login(t, a, testAdminKey)
	cookie := sessionCookie(t, rec)
	csrf, _ := body["csrf_token"].(string)

	mutate := func(cookie *http.Cookie, token, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/keys", strings.NewReader("{}"))
		req.Host = "panel.example.test"
		req.AddCookie(cookie)
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := mutate(cookie, "", ""); rec.Code != 403 {
		t.Fatalf("mutation without CSRF = %d, want 403", rec.Code)
	}
	if rec := mutate(cookie, "wrong-token", ""); rec.Code != 403 {
		t.Fatalf("mutation with wrong CSRF = %d, want 403", rec.Code)
	}
	if rec := mutate(cookie, csrf, "https://evil.example.test"); rec.Code != 403 {
		t.Fatalf("cross-origin mutation = %d, want 403", rec.Code)
	}
	if rec := mutate(cookie, csrf, "https://panel.example.test"); rec.Code != 200 || rec.Body.String() != "operator-1:admin" {
		t.Fatalf("valid mutation = %d %q", rec.Code, rec.Body.String())
	}

	rec, body = login(t, a, testReadonlyKey)
	roCookie := sessionCookie(t, rec)
	roCSRF, _ := body["csrf_token"].(string)
	if rec := mutate(roCookie, roCSRF, ""); rec.Code != 403 {
		t.Fatalf("readonly mutation = %d, want 403", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.AddCookie(roCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "watcher-1:readonly" {
		t.Fatalf("readonly read = %d %q", rec.Code, rec.Body.String())
	}
}

// Negative login lockout: after loginMaxFailures failures even the
// correct key is refused with 429 until the lock expires.
func TestLoginLockout(t *testing.T) {
	a := testAuth()
	now := time.Now()
	a.now = func() time.Time { return now }
	for i := 0; i < loginMaxFailures; i++ {
		rec, _ := login(t, a, "wrong-key-wrong-key-wrong-key-00")
		if rec.Code != 401 {
			t.Fatalf("failed login %d = %d, want 401", i, rec.Code)
		}
	}
	rec, _ := login(t, a, testAdminKey)
	if rec.Code != 429 {
		t.Fatalf("correct key during lockout = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("lockout response missing Retry-After")
	}
	now = now.Add(loginLockDuration + time.Minute)
	rec, _ = login(t, a, testAdminKey)
	if rec.Code != 200 {
		t.Fatalf("login after lock expiry = %d, want 200", rec.Code)
	}
}

// Session expiry (idle and absolute) and server-side logout.
func TestSessionExpiryAndLogout(t *testing.T) {
	a := testAuth()
	now := time.Now()
	a.now = func() time.Time { return now }
	h := a.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	get := func(cookie *http.Cookie) int {
		req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	rec, body := login(t, a, testAdminKey)
	cookie := sessionCookie(t, rec)
	if get(cookie) != 200 {
		t.Fatal("fresh session rejected")
	}
	now = now.Add(sessionIdleTTL + time.Minute)
	if get(cookie) != 401 {
		t.Fatal("idle-expired session accepted")
	}

	now = time.Now()
	rec, body = login(t, a, testAdminKey)
	cookie = sessionCookie(t, rec)
	csrf, _ := body["csrf_token"].(string)
	// Stay active inside the idle window up to just before the absolute
	// TTL (16 x 29m = 7h44m), then cross it with one more idle-safe step.
	for i := 0; i < 16; i++ {
		now = now.Add(sessionIdleTTL - time.Minute)
		if get(cookie) != 200 {
			t.Fatalf("active session rejected at step %d", i)
		}
	}
	now = now.Add(sessionIdleTTL - time.Minute)
	if get(cookie) != 401 {
		t.Fatal("absolute-expired session accepted")
	}

	now = time.Now()
	rec, body = login(t, a, testAdminKey)
	cookie = sessionCookie(t, rec)
	csrf, _ = body["csrf_token"].(string)
	req := httptest.NewRequest(http.MethodPost, "/api/logout", strings.NewReader("{}"))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec = httptest.NewRecorder()
	a.RequireSession(http.HandlerFunc(a.LogoutHandler)).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("logout = %d", rec.Code)
	}
	if get(cookie) != 401 {
		t.Fatal("session still valid after server-side logout")
	}
}

// LAW-BASEPROG-AUTH-08 negative: sample-shaped/short/placeholder/missing
// operator configuration aborts loading; roles parse from the credential.
func TestLoadKeyStoreRejectsWeakAndParsesRole(t *testing.T) {
	for _, raw := range []string{
		"",
		"short:operator-1",
		"example-operator-key-0123456789abcdef:operator-1",
		testAdminKey,                       // no operator identity
		testAdminKey + ":operator-1:super", // unknown role
	} {
		t.Setenv("ADMIN_API_KEYS", raw)
		if _, err := LoadKeyStore(); err == nil {
			t.Fatalf("ADMIN_API_KEYS %q must be rejected", raw)
		}
	}
	t.Setenv("ADMIN_API_KEYS", testAdminKey+":operator-1,"+testReadonlyKey+":watcher-1:readonly")
	store, err := LoadKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	if store[testAdminKey].Role != "admin" || store[testReadonlyKey].Role != "readonly" {
		t.Fatalf("roles not parsed: %+v", store)
	}
	for _, weak := range []string{"", "short", "placeholder-token-0123456789abcdef"} {
		if err := ValidateSharedToken("BASEPROG_ADMIN_TOKEN", weak); err == nil {
			t.Fatalf("shared token %q must be rejected", weak)
		}
	}
	if err := ValidateSharedToken("BASEPROG_ADMIN_TOKEN", testAdminKey); err != nil {
		t.Fatalf("strong shared token rejected: %v", err)
	}
}
