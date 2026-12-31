package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Round 5 item 3 (panel side): a readonly operator with GET on
// /api/nil/admin action=try never executes; a write action is
// POST-only with CSRF; readonly is refused even on POST; admin
// POST with CSRF passes the panel gate (and then fails only at the
// absent bus, never at the role/method gate).
func TestRound5PanelReadonlyTry(t *testing.T) {
	auth := testAuth()
	client := &Client{}
	mux := NewMux(client, NewHub(nil), NewHistory(), auth)

	call := func(key, method, csrf string) *httptest.ResponseRecorder {
		rec, body := login(t, auth, key)
		cookie := sessionCookie(t, rec)
		token, _ := body["csrf_token"].(string)
		req := httptest.NewRequest(method,
			"/api/nil/admin?project=creatorbot&instance=main&action=try",
			strings.NewReader(`{"text":"hi"}`))
		req.Host = "panel.example.test"
		req.AddCookie(cookie)
		if csrf == "valid" {
			req.Header.Set("X-CSRF-Token", token)
		} else if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		return out
	}

	if rec := call(testReadonlyKey, http.MethodGet, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("readonly GET try = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := call(testReadonlyKey, http.MethodPost, "valid"); rec.Code != http.StatusForbidden {
		t.Fatalf("readonly POST try with CSRF = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if rec := call(testAdminKey, http.MethodGet, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("admin GET try = %d, want 405 POST only (%s)", rec.Code, rec.Body.String())
	}
	if rec := call(testAdminKey, http.MethodPost, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("admin POST try without CSRF = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	// Admin POST with valid CSRF passes method/role/CSRF gates; the
	// only failure left is the absent bus connection (502), which
	// proves the write path itself is open to admin.
	if rec := call(testAdminKey, http.MethodPost, "valid"); rec.Code == http.StatusForbidden ||
		rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("admin POST try with CSRF blocked at panel gate = %d (%s)", rec.Code, rec.Body.String())
	}
	// Client-level gate too: readonly try refused before signing.
	if _, err := client.NilAdmin("watcher-1", "readonly", "creatorbot", "main", "try",
		[]byte(`{"text":"hi"}`)); err == nil {
		t.Fatal("client NilAdmin readonly try must be refused")
	}
}
