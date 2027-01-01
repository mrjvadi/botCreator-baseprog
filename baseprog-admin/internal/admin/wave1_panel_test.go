package admin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Wave 1 panel/deploy/docs negative tests (F2-P1-10/11/12/13/22/23,
// LAW-BASEPROG-ADMIN-21).

func TestValidateKeyRequestClosedSets(t *testing.T) {
	ok := KeyRequest{Owner: "owner-1", Plan: "free", Scopes: []string{"currency", "news/latest"}}
	if err := validateKeyRequest("create", ok); err != nil {
		t.Fatalf("valid create rejected: %v", err)
	}
	for name, req := range map[string]KeyRequest{
		"unknown plan":  {Owner: "o", Plan: "enterprise", Scopes: []string{"currency"}},
		"bad scope":     {Owner: "o", Plan: "free", Scopes: []string{"Currency!"}},
		"dup scope":     {Owner: "o", Plan: "free", Scopes: []string{"news", "news"}},
		"manual key":    {Owner: "o", Plan: "free", Scopes: []string{"news"}, Key: "bp_manual"},
		"owner spaces":  {Owner: "a b", Plan: "free", Scopes: []string{"news"}},
		"extra key_id":  {Owner: "o", Plan: "free", Scopes: []string{"news"}, KeyID: strings.Repeat("a", 64)},
		"rotate rawkey": {KeyID: "not-a-hash"},
	} {
		action := "create"
		if name == "rotate rawkey" {
			action = "rotate"
		}
		if err := validateKeyRequest(action, req); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if err := validateKeyRequest("rotate", KeyRequest{KeyID: strings.Repeat("a", 64)}); err != nil {
		t.Fatalf("valid rotate rejected: %v", err)
	}
}

func TestValidateSymbolRecordServerSide(t *testing.T) {
	ok := SymbolRecord{
		Symbol: "bitcoin", Reason: "fix", Confirm: true,
		Sources: []SymbolSource{{Source: "wallex", Key: "BTC", ChangeTo: "USD"}},
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"بیت‌کوین"}}},
	}
	if err := validateSymbolRecord(ok); err != nil {
		t.Fatalf("valid symbol rejected: %v", err)
	}
	bad := ok
	bad.Sources = nil
	if err := validateSymbolRecord(bad); err == nil {
		t.Fatal("symbol without source accepted (page-only rule bypass)")
	}
	bad = ok
	bad.Aliases = nil
	if err := validateSymbolRecord(bad); err == nil {
		t.Fatal("symbol without alias accepted")
	}
	bad = ok
	bad.Confirm = false
	if err := validateSymbolRecord(bad); err == nil {
		t.Fatal("symbol without confirm accepted")
	}
	bad = ok
	bad.Aggregate = "whatever"
	if err := validateSymbolRecord(bad); err == nil {
		t.Fatal("unknown aggregate accepted")
	}
}

func TestAgentAllowlistAndServiceAllowlist(t *testing.T) {
	// Live registry only (ADMIN-15 round-2 amendment): without a
	// live registry every pair and service is refused, preset or not.
	client := &Client{}
	if client.ValidAgentPair("op", "admin", "currency", "tgju-fetcher") {
		t.Fatal("preset agent pair accepted without live registry")
	}
	if client.ValidAgentPair("op", "admin", "currency", "rm-rf") ||
		client.ValidAgentPair("op", "admin", "evil", "tgju-fetcher") {
		t.Fatal("unregistered agent pair accepted")
	}
	if client.ValidService("op", "admin", "evil") || client.ValidService("op", "admin", "currency") {
		t.Fatal("service accepted without live registry")
	}
}

func TestGenericBusErrorHidesInternalDetail(t *testing.T) {
	rec := httptest.NewRecorder()
	writeBusError(rec, errString("nats: dial tcp 10.0.0.9:4222 token=supersecretvalue"))
	body := rec.Body.String()
	if strings.Contains(body, "supersecretvalue") || strings.Contains(body, "10.0.0.9") {
		t.Fatalf("internal detail leaked: %s", body)
	}
	if !strings.Contains(body, "correlation_id") {
		t.Fatalf("no correlation id: %s", body)
	}
	rec = httptest.NewRecorder()
	writeBusError(rec, ErrManualKeyForbidden)
	if !strings.Contains(rec.Body.String(), "server-generated") {
		t.Fatalf("safe validation error hidden: %s", rec.Body.String())
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestMethodGuardsAndHealthAndCSP(t *testing.T) {
	keys := KeyStore{"k": {ID: "op", Role: "admin"}}
	mux := NewMux(&Client{}, NewHub(nil), NewHistory(), NewAuth(keys))
	for path, method := range map[string]string{
		"/api/status": http.MethodPost, "/api/config": http.MethodDelete,
		"/api/status/history": http.MethodPut, "/healthz": http.MethodPost,
		"/unknown": http.MethodGet,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		want := http.StatusMethodNotAllowed
		if path == "/unknown" {
			want = http.StatusNotFound
		}
		// Session routes reject unauthenticated first; method guard
		// is proven on the public routes and by handler order for
		// the rest in the journey test with a session.
		if path == "/healthz" || path == "/unknown" {
			if rec.Code != want {
				t.Fatalf("%s %s = %d want %d", method, path, rec.Code, want)
			}
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("healthz with no bus = %d, want 503 (never always ok)", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "fonts.googleapis") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("CSP still external or unsafe-inline script: %s", csp)
	}
	if !strings.Contains(csp, "sha256-") {
		t.Fatalf("CSP has no inline hash: %s", csp)
	}
}

func TestPreviewMaskRuneAndDropped(t *testing.T) {
	long := `{"token":"supersecretvalue","text":"` + strings.Repeat("سلام", 100) + `"}`
	p := preview([]byte(long))
	if strings.Contains(p, "supersecretvalue") {
		t.Fatalf("preview leaked token: %s", p)
	}
	if !utf8.ValidString(p) {
		t.Fatalf("preview split a rune: %q", p)
	}
	hub := NewHub(nil)
	sub := hub.add()
	if sub == nil {
		t.Fatal("first subscriber rejected")
	}
	for i := 0; i < 40; i++ {
		hub.broadcast(liveEvent{Subject: "events.news.updated"})
	}
	// Drain: a later event must carry the dropped count.
	for len(sub.ch) > 0 {
		<-sub.ch
	}
	hub.broadcast(liveEvent{Subject: "events.news.updated"})
	ev := <-sub.ch
	if ev.Dropped == 0 {
		t.Fatal("slow client loss was silent")
	}
	for i := 0; i < maxSSEClients; i++ {
		hub.add()
	}
	if hub.add() != nil {
		t.Fatal("SSE client cap not enforced")
	}
}

func TestSanitizeProviderDetail(t *testing.T) {
	out := sanitizeProviderDetail([]byte(`{"providers":[{"id":"tgju","status":"healthy","api_key":"supersecretvalue","raw":{"x":1}}]}`))
	if strings.Contains(string(out), "supersecretvalue") || strings.Contains(string(out), "raw") {
		t.Fatalf("raw provider reply forwarded: %s", out)
	}
	if !strings.Contains(string(out), "tgju") {
		t.Fatalf("provider id lost: %s", out)
	}
}

func TestDuplicateOperatorRejected(t *testing.T) {
	strong := strings.Repeat("a", 40)
	strong2 := strings.Repeat("b", 40)
	t.Setenv("ADMIN_API_KEYS", strong+":op1,"+strong2+":op1")
	if _, err := LoadKeyStore(); err == nil {
		t.Fatal("duplicate operator id accepted")
	}
	t.Setenv("ADMIN_API_KEYS", strong+":op1,"+strong+":op2")
	if _, err := LoadKeyStore(); err == nil {
		t.Fatal("duplicate operator key accepted")
	}
}

func TestPageHasNoExternalOrNativeConfirm(t *testing.T) {
	raw, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, banned := range []string{"fonts.googleapis", "fonts.gstatic", "confirm(", "prompt(", "sessionStorage", "localStorage"} {
		if strings.Contains(page, banned) {
			t.Fatalf("page still contains %s", banned)
		}
	}
	for _, want := range []string{"askConfirm", "tabindex=\"0\"", "aria-live"} {
		if !strings.Contains(page, want) {
			t.Fatalf("page missing %s", want)
		}
	}
	_ = time.Now
}
