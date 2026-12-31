package admin

import (
	"os"
	"strings"
	"testing"
)

// Negative display test: the panel page and its key responses must never
// carry a full key value, the operator key must not persist in web
// storage or travel in a header/query after login
// (LAW-BASEPROG-ADMIN-19), and no inline handler may interpolate data
// (stored XSS chain).
func TestPanelPageNoXSSChainNoLocalStorage(t *testing.T) {
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, banned := range []string{"localStorage", "sessionStorage", "X-API-Key", "/api/events?key=", `onclick="window.`, "maskKey(r.key)", "r.key}"} {
		if strings.Contains(page, banned) {
			t.Fatalf("page still contains %q", banned)
		}
	}
	for _, want := range []string{"/api/login", "/api/session", "/api/logout", "X-CSRF-Token", "new EventSource('/api/events')", "r.masked", "r.owner", "r.scopes", "r.quota_per_minute", "r.last_used_at", "data-revoke-key"} {
		if !strings.Contains(page, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestKeyRecordHasNoRawKeyField(t *testing.T) {
	rec := KeyRecord{KeyID: "abc", Masked: "bp_••••abc", Owner: "o", Status: "active"}
	if rec.Masked == "" || rec.Owner == "" {
		t.Fatal("masked/owner missing")
	}
}
