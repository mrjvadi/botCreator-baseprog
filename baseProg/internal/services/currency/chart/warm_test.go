package chart

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	platformconfig "baseprog/internal/platform/config"
)

// fakeTelegram records what sendPhoto was called with.
type fakeTelegram struct {
	mu     sync.Mutex
	calls  []map[string]string
	fail   string // non-empty: reply with ok:false and this description
	status int
	srv    *httptest.Server
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{status: http.StatusOK}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form := parseForm(string(body))
		f.mu.Lock()
		f.calls = append(f.calls, map[string]string{
			"path":    r.URL.Path,
			"chat_id": form["chat_id"],
			"photo":   form["photo"],
			"caption": form["caption"],
		})
		fail := f.fail
		status := f.status
		f.mu.Unlock()

		w.WriteHeader(status)
		if fail != "" {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": fail})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"message_id": 1}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// parseForm keeps the last value per key — enough for these assertions.
func parseForm(raw string) map[string]string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(values))
	for k := range values {
		out[k] = values.Get(k)
	}
	return out
}

func (f *fakeTelegram) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeTelegram) last() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return nil
	}
	return f.calls[len(f.calls)-1]
}

// TestWarmer_PostsTheImageURLToTheArchiveChat is the whole mechanism: the
// image goes to Telegram BY URL, so Telegram's own servers pull it from
// our CDN — which is exactly the request a link preview would later make,
// and the reason the preview then renders instead of showing nothing.
func TestWarmer_PostsTheImageURLToTheArchiveChat(t *testing.T) {
	tg := newFakeTelegram(t)
	w := newWarmer(tg.srv.URL, "token123", "-100999", time.Second)
	if w == nil {
		t.Fatal("expected a configured warmer")
	}
	if err := w.warm(context.Background(), "https://cdn.test/f/a/usd.png", "USD — 98,000 IRT"); err != nil {
		t.Fatal(err)
	}
	got := tg.last()
	if !strings.HasSuffix(got["path"], "/sendPhoto") {
		t.Errorf("called %q, want sendPhoto", got["path"])
	}
	if got["photo"] != "https://cdn.test/f/a/usd.png" {
		t.Errorf("photo = %q — it must be the URL, not the bytes, or Telegram never fetches our CDN", got["photo"])
	}
	if got["chat_id"] != "-100999" {
		t.Errorf("chat_id = %q", got["chat_id"])
	}
	if !strings.Contains(got["caption"], "98,000") {
		t.Errorf("caption = %q, want the price in it", got["caption"])
	}
	if !strings.Contains(w.apiBaseURL, tg.srv.URL) {
		t.Errorf("api base = %q, want the configured server", w.apiBaseURL)
	}
}

// TestWarmer_UnconfiguredIsOff — warming is an optimisation, and a
// deployment without a token or chat simply doesn't do it.
func TestWarmer_UnconfiguredIsOff(t *testing.T) {
	for _, tc := range []struct{ token, chat string }{
		{"", "-100999"},
		{"token", ""},
		{"", ""},
	} {
		if w := newWarmer("https://api.telegram.org", tc.token, tc.chat, time.Second); w != nil {
			t.Errorf("token=%q chat=%q produced a warmer, want nil", tc.token, tc.chat)
		}
	}
	if w := newWarmer("", "token", "-1", time.Second); w == nil || w.apiBaseURL != "https://api.telegram.org" {
		t.Error("an empty API base should fall back to Telegram's own")
	}
}

// TestWarmer_FailuresNeverReachTheCaller: a chart that could not be warmed
// is still a perfectly good chart.
func TestWarmer_FailuresNeverReachTheCaller(t *testing.T) {
	tg := newFakeTelegram(t)
	tg.fail = "Bad Request: chat not found"
	t.Setenv("CHART_TEST_WARM_TOKEN", "token123")

	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil, func(c *platformconfig.ChartConfig) {
		c.WarmAPIBaseURL = tg.srv.URL
		c.WarmChatID = "-100999"
		c.WarmBotTokenEnv = "CHART_TEST_WARM_TOKEN"
	})
	seed(s, "usd", 100)

	img, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatalf("a failed warm must not fail the chart: %v", err)
	}
	if !img.Valid() {
		t.Error("expected a usable image")
	}
	if renders.Load() != 1 {
		t.Errorf("rendered %d times, want 1", renders.Load())
	}
	if tg.count() != 1 {
		t.Errorf("warmed %d times, want 1 attempt", tg.count())
	}
}

// TestService_WarmsEveryNewImageExactlyOnce: once per image that is
// actually new — a cache hit has nothing to warm, and a refresh that
// found the price unchanged produced no new URL to warm either.
func TestService_WarmsEveryNewImageExactlyOnce(t *testing.T) {
	tg := newFakeTelegram(t)
	t.Setenv("CHART_TEST_WARM_TOKEN", "token123")

	s, _ := newTestService(t, &fakeCDN{}, nil, func(c *platformconfig.ChartConfig) {
		c.WarmAPIBaseURL = tg.srv.URL
		c.WarmChatID = "-100999"
		c.WarmBotTokenEnv = "CHART_TEST_WARM_TOKEN"
	})
	seed(s, "usd", 100)

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if tg.count() != 1 {
		t.Fatalf("warmed %d times after the first render, want 1", tg.count())
	}

	// A cache hit: nothing new, nothing to warm.
	if _, cached, _ := s.image(context.Background(), variant{symbol: "usd"}); !cached {
		t.Fatal("expected a cache hit")
	}
	if tg.count() != 1 {
		t.Errorf("warmed %d times, want no warm on a cache hit", tg.count())
	}

	// A refresh where the price did not move: same image, same URL.
	expire(s, "usd")
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if tg.count() != 1 {
		t.Errorf("warmed %d times, want none for an unchanged price", tg.count())
	}

	// A real price move: new image, new URL, warm it.
	expire(s, "usd")
	seed(s, "usd", 120)
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if tg.count() != 2 {
		t.Errorf("warmed %d times after a price move, want 2", tg.count())
	}
	if got := tg.last()["photo"]; !strings.Contains(got, "usd-") {
		t.Errorf("warmed %q, want the new chart's URL", got)
	}
}

// TestWarmer_TokenIsNeverInAnError: the token lives in the request URL,
// which Go copies into transport errors verbatim — those errors are
// logged, so the message has to be built by hand instead.
func TestWarmer_TokenIsNeverInAnError(t *testing.T) {
	w := newWarmer("http://127.0.0.1:1", "SUPER-SECRET-TOKEN", "-100999", 200*time.Millisecond)
	err := w.warm(context.Background(), "https://cdn.test/x.png", "caption")
	if err == nil {
		t.Fatal("expected a transport error")
	}
	if strings.Contains(err.Error(), "SUPER-SECRET-TOKEN") {
		t.Errorf("the bot token leaked into a logged error: %v", err)
	}
}

func TestMain(m *testing.M) {
	// Keep a stray token in the developer's own environment from leaking
	// into tests that assert warming is off.
	os.Unsetenv("CHART_WARM_BOT_TOKEN")
	os.Exit(m.Run())
}
