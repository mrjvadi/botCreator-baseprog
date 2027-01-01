package admin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWave2AllowHeadersAndStringPreviewMask(t *testing.T) {
	auth := NewAuth(nil)
	for _, tc := range []struct {
		handler http.HandlerFunc
		method  string
		allow   string
	}{
		{auth.LoginHandler, http.MethodGet, "POST"},
		{auth.SessionHandler, http.MethodPost, "GET"},
		{auth.LogoutHandler, http.MethodGet, "POST"},
	} {
		rec := httptest.NewRecorder()
		tc.handler(rec, httptest.NewRequest(tc.method, "/", nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != tc.allow {
			t.Fatalf("405 allow: code=%d allow=%q want %s", rec.Code, rec.Header().Get("Allow"), tc.allow)
		}
	}
	if got := maskPreview([]byte(`"Bearer fake-token-value"`)); strings.Contains(got, "fake-token") {
		t.Fatalf("string preview leaked: %s", got)
	}
	if got := maskPreview([]byte(`["Bearer fake-token-value"]`)); strings.Contains(got, "fake-token") {
		t.Fatalf("string-array preview leaked: %s", got)
	}
	if got := maskPreview([]byte(`{"note":"Bearer fake-token-value"}`)); strings.Contains(got, "fake-token") {
		t.Fatalf("object string preview leaked: %s", got)
	}
}

func TestWave2HistoryPersisted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "history.json")
	t.Setenv("ADMIN_HISTORY_FILE", file)
	h := NewHistory()
	if !h.Persisted() {
		t.Fatal("history should report persisted")
	}
	h.record("news", Sample{Time: time.Now().UTC(), Up: true, LatencyMS: 12})
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("history file not written: %v", err)
	}
	h2 := NewHistory()
	if len(h2.Snapshot()["news"]) != 1 {
		t.Fatalf("history not reloaded: %+v", h2.Snapshot())
	}
}

func TestWave2AgentPairAllowlist(t *testing.T) {
	client := &Client{}
	if !client.ValidAgentPair("op", "admin", "news", "global-news-fetcher") {
		t.Fatal("preset pair rejected")
	}
	if client.ValidAgentPair("op", "admin", "news", "evil-agent") {
		t.Fatal("unknown pair accepted without registry")
	}
	if _, err := client.Trigger("op", "admin", "news", "evil-agent"); err == nil {
		t.Fatal("trigger unknown agent must fail")
	}
}
