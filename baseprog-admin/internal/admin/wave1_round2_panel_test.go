package admin

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// Round 2 wave 1 panel/deploy/docs inspector probes, permanent
// (checkpoint 88 defects 2, 3, 4 and the same-file observations).

func TestRound2BusErrorNeverSubstring(t *testing.T) {
	for _, marker := range []string{
		"scope", "reason", "confirm", "recoverable:", "not found",
		"version conflict", "already exists", "unknown service",
		"plan must", "readonly operator", "manual customer key is forbidden",
	} {
		rec := httptest.NewRecorder()
		writeBusError(rec, errString(marker+" token=fake-secret-value-123"))
		body := rec.Body.String()
		if strings.Contains(body, "fake-secret-value-123") || strings.Contains(body, marker) {
			t.Fatalf("downstream error with marker %q leaked: %s", marker, body)
		}
		if !strings.Contains(body, "correlation_id") {
			t.Fatalf("generic error without correlation id: %s", body)
		}
	}
	// The panel's own fixed sentinel, matched by identity, is shown.
	rec := httptest.NewRecorder()
	writeBusError(rec, ErrManualKeyForbidden)
	if !strings.Contains(rec.Body.String(), "server-generated") {
		t.Fatalf("panel sentinel hidden: %s", rec.Body.String())
	}
}

func TestRound2PreviewMaskComplete(t *testing.T) {
	payload := `{"authorization":"fake-a","seed":"fake-s","credential":"fake-c",` +
		`"cookie":"fake-k","session_id":"fake-ss","private_key":"fake-p",` +
		`"nested":{"api-key":"fake-ak","x_token":"fake-t","password":"fake-pw"},` +
		`"symbol":"usd","price":1}`
	p := preview([]byte(payload))
	for _, fake := range []string{"fake-a", "fake-s", "fake-c", "fake-k", "fake-ss", "fake-p", "fake-ak", "fake-t", "fake-pw"} {
		if strings.Contains(p, fake) {
			t.Fatalf("preview leaked %s: %s", fake, p)
		}
	}
	if !strings.Contains(p, "usd") {
		t.Fatalf("preview lost public field: %s", p)
	}
	raw := preview([]byte("authorization: Bearer fake-raw-value"))
	if strings.Contains(raw, "fake-raw-value") || strings.Contains(raw, "Bearer") {
		t.Fatalf("non-JSON payload shown raw: %s", raw)
	}
}

func signAs(t *testing.T, kp nkeys.KeyPair, identity, subject string, data []byte) *nats.Msg {
	t.Helper()
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	ts, exp := now.Unix(), now.Add(time.Minute).Unix()
	nonceHex := hex.EncodeToString(nonce)
	sig, err := kp.Sign(canonical(identity, subject, ts, exp, nonceHex, "", "", subject, "", data))
	if err != nil {
		t.Fatal(err)
	}
	return &nats.Msg{Subject: subject, Data: data, Header: nats.Header{
		headerIdentity:  {identity},
		headerTimestamp: {strconv.FormatInt(ts, 10)},
		headerExpires:   {strconv.FormatInt(exp, 10)},
		headerNonce:     {nonceHex},
		headerOperator:  {""},
		headerRole:      {""},
		headerScope:     {subject},
		headerInstance:  {""},
		headerSignature: {base64.StdEncoding.EncodeToString(sig)},
	}}
}

func TestRound2ChartEventDeliveredForgedDropped(t *testing.T) {
	for _, subject := range eventSubjects {
		if eventPublishers[subject] == "" {
			t.Fatalf("feed subject %s has no registered publisher", subject)
		}
	}
	if eventPublishers["chart.image.updated.v1"] != "chart" {
		t.Fatal("chart publisher is not chart")
	}
	chartKP, _ := nkeys.CreateUser()
	chartPub, _ := chartKP.PublicKey()
	newsKP, _ := nkeys.CreateUser()
	newsPub, _ := newsKP.PublicKey()
	bus := &BusIdentity{registry: map[string]string{"chart": chartPub, "news": newsPub},
		seen: map[string]time.Time{}}
	hub := NewHub(bus)
	sub := hub.add()
	data := []byte(`{"symbol":"usd"}`)
	if !hub.handleEvent("chart.image.updated.v1", signAs(t, chartKP, "chart", "chart.image.updated.v1", data)) {
		t.Fatal("correctly signed chart event dropped")
	}
	select {
	case ev := <-sub.ch:
		if ev.Subject != "chart.image.updated.v1" {
			t.Fatalf("wrong event delivered: %+v", ev)
		}
	default:
		t.Fatal("chart event not broadcast")
	}
	if hub.handleEvent("chart.image.updated.v1", signAs(t, newsKP, "news", "chart.image.updated.v1", data)) {
		t.Fatal("wrong-publisher chart event accepted")
	}
	if hub.handleEvent("chart.image.updated.v1", &nats.Msg{Subject: "chart.image.updated.v1", Data: data}) {
		t.Fatal("unsigned chart event accepted")
	}
	if len(sub.ch) != 0 {
		t.Fatal("forged chart event broadcast")
	}
}

func TestRound2WhitespaceReasonAndUnregisteredScope(t *testing.T) {
	if validReason("   ") || validReason("") || !validReason(" fix ") {
		t.Fatal("validReason wrong")
	}
	rec := SymbolRecord{
		Symbol: "bitcoin", Reason: "   ", Confirm: true,
		Sources: []SymbolSource{{Source: "wallex", Key: "BTC"}},
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"x"}}},
	}
	if err := validateSymbolRecord(rec); err == nil {
		t.Fatal("whitespace-only symbol reason accepted")
	}
	for _, scopes := range [][]string{{"evil/admin"}, {"evil"}, {"admin"}, {"internal"}, {"chart"}} {
		req := KeyRequest{Owner: "o", Plan: "free", Scopes: scopes}
		if err := validateKeyRequest("create", req); err == nil {
			t.Fatalf("unregistered scope %v accepted", scopes)
		}
	}
	for _, scopes := range [][]string{{"currency"}, {"news/latest"}, {"cdn"}} {
		req := KeyRequest{Owner: "o", Plan: "free", Scopes: scopes}
		if err := validateKeyRequest("create", req); err != nil {
			t.Fatalf("registered scope %v rejected: %v", scopes, err)
		}
	}
	// Config service list comes from the live registry only
	// (ADMIN-15 round-2 amendment); without it nothing is valid.
	if (&Client{}).ValidService("op", "admin", "cdn") {
		t.Fatal("service accepted without live registry")
	}
	raw, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "nil عکس") {
		t.Fatal("page does not state the nil coverage gap")
	}
}

// sessionMux builds a mux with one admin and one readonly session
// already logged in through the real login handler.
func sessionMux(t *testing.T) (http.Handler, map[string]*http.Cookie, map[string]string) {
	t.Helper()
	adminKey := strings.Repeat("a", 40)
	roKey := strings.Repeat("b", 40)
	keys := KeyStore{
		adminKey: {ID: "op-admin", Role: "admin"},
		roKey:    {ID: "op-ro", Role: "readonly"},
	}
	mux := NewMux(&Client{}, NewHub(nil), NewHistory(), NewAuth(keys))
	cookies := map[string]*http.Cookie{}
	csrfs := map[string]string{}
	for name, key := range map[string]string{"admin": adminKey, "readonly": roKey} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login",
			strings.NewReader(`{"key":"`+key+`"}`))
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s = %d", name, rec.Code)
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == sessionCookieName {
				cookies[name] = c
			}
		}
		body := rec.Body.String()
		i := strings.Index(body, `"csrf_token":"`)
		if i < 0 {
			t.Fatalf("no csrf in login reply: %s", body)
		}
		rest := body[i+len(`"csrf_token":"`):]
		csrfs[name] = rest[:strings.Index(rest, `"`)]
	}
	return mux, cookies, csrfs
}

func TestRound2Uniform401403405AndWhitespaceAPI(t *testing.T) {
	mux, cookies, csrfs := sessionMux(t)
	call := func(method, path, who, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if who != "" {
			req.AddCookie(cookies[who])
			req.Header.Set("X-CSRF-Token", csrfs[who])
		}
		mux.ServeHTTP(rec, req)
		return rec
	}
	// Unauthenticated is 401 even with a wrong method.
	if rec := call(http.MethodDelete, "/api/status", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated wrong method = %d, want 401", rec.Code)
	}
	// Readonly mutation is 403.
	if rec := call(http.MethodPost, "/api/pause", "readonly",
		`{"service":"currency","agent":"tgju-fetcher","reason":"x","confirm":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("readonly mutation = %d, want 403", rec.Code)
	}
	// Authenticated admin wrong method is 405 with Allow.
	rec := call(http.MethodDelete, "/api/status", "admin", "")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") == "" {
		t.Fatalf("admin wrong method = %d allow=%q, want 405 with Allow", rec.Code, rec.Header().Get("Allow"))
	}
	// Whitespace-only reasons rejected by direct API calls.
	keyID := strings.Repeat("a", 64)
	for name, tc := range map[string]struct{ method, path, body string }{
		"revoke":       {http.MethodDelete, "/api/keys?key_id=" + keyID, `{"reason":"   ","confirm":true}`},
		"close-legacy": {http.MethodPost, "/api/keys/close-legacy", `{"reason":"  ","confirm":true}`},
		"pause":        {http.MethodPost, "/api/pause", `{"service":"currency","agent":"tgju-fetcher","reason":" ","confirm":true}`},
		"symbol-del":   {http.MethodDelete, "/api/currency/symbol?symbol=bitcoin", `{"reason":"\t","confirm":true}`},
	} {
		if rec := call(tc.method, tc.path, "admin", tc.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s whitespace reason = %d, want 400", name, rec.Code)
		}
	}
	// Nil admin: malformed JSON never executes with empty payload.
	for name, body := range map[string]string{
		"broken":     `{"text":`,
		"non-object": `["text"]`,
		"unknown":    `{"text":"hi","evil":1,"reason":"r","confirm":true}`,
		"no-reason":  `{"text":"hi","confirm":true}`,
		"ws-reason":  `{"text":"hi","reason":"  ","confirm":true}`,
		"no-confirm": `{"text":"hi","reason":"r"}`,
		"trailing":   `{"text":"hi","reason":"r","confirm":true} {}`,
	} {
		path := "/api/nil/admin?project=p1&instance=i1&action=try"
		if rec := call(http.MethodPost, path, "admin", body); rec.Code != http.StatusBadRequest {
			t.Fatalf("nil admin %s = %d, want 400 (body %s)", name, rec.Code, rec.Body.String())
		}
	}
}
