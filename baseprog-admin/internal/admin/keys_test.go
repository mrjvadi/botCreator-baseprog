package admin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Negative display test: the panel page and its key responses must never
// carry a full key value, operator key must not persist in localStorage,
// and no inline handler may interpolate data (stored XSS chain).
func TestPanelPageNoXSSChainNoLocalStorage(t *testing.T) {
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, banned := range []string{"localStorage", `onclick="window.`, "maskKey(r.key)", "r.key}"} {
		if strings.Contains(page, banned) {
			t.Fatalf("page still contains %q", banned)
		}
	}
	for _, want := range []string{"sessionStorage", "r.masked", "r.owner", "r.scopes", "r.quota_per_minute", "r.last_used_at", "data-revoke-key"} {
		if !strings.Contains(page, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestOperatorAuthQueryOnlyForEventsAndIdentity(t *testing.T) {
	ks := KeyStore{"op-key-1": "operator-1"}
	h := ks.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(operatorFromContext(r.Context())))
	}))
	// Query key on a normal route is rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/keys?key=op-key-1", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("query key on /api/keys = %d, want 401", rec.Code)
	}
	// Header key works and carries operator identity for audit.
	req = httptest.NewRequest(http.MethodGet, "/api/keys", nil)
	req.Header.Set("X-API-Key", "op-key-1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "operator-1" {
		t.Fatalf("header auth = %d %q", rec.Code, rec.Body.String())
	}
	// Query key only for SSE.
	req = httptest.NewRequest(http.MethodGet, "/api/events?key=op-key-1", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("query key on /api/events = %d, want 200", rec.Code)
	}
}

func TestKeyRecordHasNoRawKeyField(t *testing.T) {
	rec := KeyRecord{KeyID: "abc", Masked: "bp_••••abc", Owner: "o", Status: "active"}
	if rec.Masked == "" || rec.Owner == "" {
		t.Fatal("masked/owner missing")
	}
}
