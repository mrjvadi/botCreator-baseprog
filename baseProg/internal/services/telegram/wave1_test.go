package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// C-P1-09: token never appears in transport or API errors.
func TestWave1TokenNeverInError(t *testing.T) {
	// Unreachable server: Go's url.Error would carry the token.
	c := &botClient{baseURL: "http://127.0.0.1:1/botfake-token-value", token: "fake-token-value", chatID: "1",
		http: &http.Client{Timeout: 200 * time.Millisecond}}
	err := c.SendMessage(context.Background(), "hi")
	if err == nil || strings.Contains(err.Error(), "fake-token-value") {
		t.Fatalf("transport error leaked token: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"description":"bad token fake-token-value"}`))
	}))
	defer srv.Close()
	c2 := &botClient{baseURL: srv.URL + "/botfake-token-value", token: "fake-token-value", chatID: "1", http: srv.Client()}
	err = c2.SendMessage(context.Background(), "hi")
	if err == nil || strings.Contains(err.Error(), "fake-token-value") {
		t.Fatalf("api error leaked token: %v", err)
	}
	if validAPIBaseURL("http://api.telegram.org") || !validAPIBaseURL("https://api.telegram.org") ||
		!validAPIBaseURL("http://telegram-bot-api:8081") || validAPIBaseURL("http://evil.example.com") {
		t.Fatal("api base url validation wrong")
	}
}

// HTML escape, invalid event rejection, dedup, normalize.
func TestWave1MessageSafetyAndDedup(t *testing.T) {
	msg := formatMessage(symbolPriceChangedEvent{Label: "<b>x</b>&", Price: 100, Currency: "IRT", Direction: "up"})
	if strings.Contains(msg, "<b>x</b>") || !strings.Contains(msg, "&lt;b&gt;") {
		t.Fatalf("label not escaped: %s", msg)
	}
	for _, evt := range []symbolPriceChangedEvent{
		{Price: 0, Direction: "up"},
		{Price: -1, Direction: "up"},
		{Price: 1, Direction: "sideways"},
		{Price: 1, Direction: "up", DailyMin: 5},
		{Price: 1, Direction: "up", DailyMin: 10, DailyMax: 5},
	} {
		if validEvent(evt) {
			t.Errorf("invalid event accepted: %+v", evt)
		}
	}
	var mu sync.Mutex
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent++
		mu.Unlock()
		w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()
	a := &notifyAgent{
		bot:     &botClient{baseURL: srv.URL + "/botfake", chatID: "1", http: srv.Client()},
		symbols: map[string]bool{"usd": true},
	}
	evt, _ := json.Marshal(symbolPriceChangedEvent{EventID: "e1", Symbol: " USD ", Label: "Dollar", Price: 100, Currency: "IRT", Direction: "up"})
	a.handleEvent(context.Background(), evt)
	a.handleEvent(context.Background(), evt)
	mu.Lock()
	defer mu.Unlock()
	if sent != 1 {
		t.Fatalf("duplicate event sent %d messages, want 1", sent)
	}
}

// C-P1-08: exclusive + timed lease, second request rejected,
// expiry auto-release, sanitization gate, sealed credential,
// append-only audit, real account blocked.
func TestWave1AccountLease(t *testing.T) {
	s := newAccountSection(nil)
	if err := s.RegisterRealAccount("real-1", []byte("cred")); !errors.Is(err, ErrRealAccountBlocked) {
		t.Fatalf("real account err = %v, want blocked", err)
	}
	if err := s.RegisterTestAccount("acc-1", []byte("fake-session-material")); err != nil {
		t.Fatal(err)
	}
	rec := s.accounts["acc-1"]
	if strings.Contains(string(rec.sealed), "fake-session-material") {
		t.Fatal("credential stored in plaintext")
	}
	if plain, err := s.openSealed(rec.sealed); err != nil || string(plain) != "fake-session-material" {
		t.Fatalf("sealed roundtrip: %v %q", err, plain)
	}
	res, err := s.Reserve("acc-1", "proj-a", time.Hour)
	if err != nil || res.State != "reserved" || res.End.IsZero() {
		t.Fatalf("reserve: %+v %v", res, err)
	}
	if _, err := s.Reserve("acc-1", "proj-b", time.Hour); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("second reserve err = %v, want held", err)
	}
	if _, err := s.Deliver("acc-1", "proj-b"); err == nil {
		t.Fatal("deliver to non-holder must fail")
	}
	if _, err := s.Deliver("acc-1", "proj-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Renew("acc-1", "proj-a", 2*time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := s.Release("acc-1", "proj-b", false); !errors.Is(err, ErrLeaseNotHeld) {
		t.Fatalf("release by non-holder err = %v", err)
	}
	if err := s.Release("acc-1", "proj-a", false); err != nil {
		t.Fatal(err)
	}
	// Handover without sanitization proof is refused.
	if _, err := s.Reserve("acc-1", "proj-b", 0); !errors.Is(err, ErrSanitizationProof) {
		t.Fatalf("handover without sanitization err = %v", err)
	}
	if err := s.MarkSanitized("acc-1", "proj-b", "operator-1", "test-method", "proof-ref-1"); err != nil {
		t.Fatal(err)
	}
	res, err = s.Reserve("acc-1", "proj-b", 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	// Timed lease auto-expires.
	s.now = func() time.Time { return time.Now().Add(time.Hour) }
	st, err := s.Status("acc-1")
	if err != nil || st.State != "free" || st.Holder != "" {
		t.Fatalf("expired lease status: %+v %v", st, err)
	}
	audit := s.Audit()
	if len(audit) < 6 {
		t.Fatalf("audit entries = %d, want >= 6", len(audit))
	}
	for _, e := range audit {
		if strings.Contains(e.Action+e.Holder, "fake-session") {
			t.Fatal("credential in audit")
		}
	}
}
