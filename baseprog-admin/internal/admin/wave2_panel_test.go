package admin

import (
	"encoding/json"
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
	if h.Persisted() {
		t.Fatal("Persisted must be false before any successful write")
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
	// Checkpoint 96 probe: a preset pair without a live registry
	// is refused; the live registry is the only allowlist source.
	if client.ValidAgentPair("op", "admin", "news", "global-news-fetcher") {
		t.Fatal("preset pair accepted without live registry")
	}
	if client.ValidAgentPair("op", "admin", "news", "evil-agent") {
		t.Fatal("unknown pair accepted without registry")
	}
	if client.ValidService("op", "admin", "news") {
		t.Fatal("service accepted without live registry")
	}
	if _, err := client.Trigger("op", "admin", "news", "evil-agent"); err == nil {
		t.Fatal("trigger unknown agent must fail")
	}
}

// Checkpoint 96 probes: credential assignments inside a note are
// masked; history file keys are capped and a failed write is not
// reported persisted.
func TestRound2MaskNoteAndHistoryCap(t *testing.T) {
	for _, payload := range []string{
		`{"note":"api_key=fake-secret-1"}`,
		`{"note":"password: fake-secret-2"}`,
	} {
		if got := maskPreview([]byte(payload)); strings.Contains(got, "fake-secret") {
			t.Fatalf("note credential leaked: %s", got)
		}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "history.json")
	saved := map[string][]Sample{}
	for i := 0; i < 500; i++ {
		saved["svc-"+itoaPanel(i)] = []Sample{{Time: time.Now().UTC(), Up: true}}
	}
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_HISTORY_FILE", file)
	h := NewHistory()
	if got := len(h.Snapshot()); got > maxHistoryServices {
		t.Fatalf("history loaded %d service keys, cap %d", got, maxHistoryServices)
	}
	// Failed write: file in a missing directory.
	t.Setenv("ADMIN_HISTORY_FILE", filepath.Join(dir, "missing", "history.json"))
	h2 := NewHistory()
	h2.record("news", Sample{Time: time.Now().UTC(), Up: true})
	if h2.Persisted() {
		t.Fatal("failed history write reported persisted")
	}
}

func itoaPanel(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

func TestRound2RegistryErrorAndEmptyExplicit(t *testing.T) {
	if _, err := parseRegistry([]byte(`{"error":"unauthorized admin caller"}`)); err == nil {
		t.Fatal("registry error reply accepted as success")
	}
	if _, err := parseRegistry([]byte(`{"services":[],"agents":[]}`)); err == nil {
		t.Fatal("empty registry accepted as success")
	}
	reg, err := parseRegistry([]byte(`{"services":[{"name":"news","endpoints":["latest"]}],"agents":[{"service":"news","agent":"global-news-fetcher","paused":true}],"providers":[]}`))
	if err != nil || len(reg.Services) != 1 || !reg.Agents[0].Paused {
		t.Fatalf("valid registry rejected: %+v %v", reg, err)
	}
}
