package telegramapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Round 2 (checkpoint 104 blocker 1): the Bot API host gate is
// exact. Only https://api.telegram.org or a registered internal
// http host passes; every arbitrary host, credential, path,
// query, fragment or other port is refused.
func TestValidBaseURLRound2HostGate(t *testing.T) {
	good := []string{
		"https://api.telegram.org",
		"https://api.telegram.org:443",
		"https://api.telegram.org/",
		"http://telegram-bot-api:8081",
		"http://botapi",
		"http://127.0.0.1:8081",
		"http://[::1]:8081",
		"http://localhost:8081",
	}
	for _, raw := range good {
		if !ValidBaseURL(raw) {
			t.Errorf("ValidBaseURL(%q) = false, want true", raw)
		}
	}
	bad := []string{
		"https://evil.example",
		"http://evil.example:8080",
		"http://169.254.169.254",
		"https://169.254.169.254",
		"https://user:pass@api.telegram.org",
		"http://user:pass@botapi:8081",
		"https://api.telegram.org.evil.example",
		"https://api.telegram.org.",
		"https://api.telegram.org:8443",
		"http://api.telegram.org",
		"https://botapi:8081",
		"https://api.telegram.org/bot123:abc",
		"https://api.telegram.org?x=1",
		"https://api.telegram.org#frag",
		"http://2130706433:8081",
		"http://0x7f000001:8081",
		"http://bot_api:8081",
		"http://-botapi:8081",
		"http://botapi-:8081",
		"http://10.0.0.5:8081",
		"http://192.168.1.5:8081",
		"ftp://api.telegram.org",
		"",
	}
	for _, raw := range bad {
		if ValidBaseURL(raw) {
			t.Errorf("ValidBaseURL(%q) = true, want false", raw)
		}
	}
}

// A token is never sent to a refused host: SendToChat fails
// before any network use, and succeeds to a loopback internal
// host (the registered self-hosted shape).
func TestSendToChatRefusesArbitraryHost(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	token := "123456789:AAEabcdefghijklmnopqrstuvwxyz0123456789"
	for _, base := range []string{
		"https://evil.example", "http://evil.example:8080",
		"http://169.254.169.254", "https://user:pass@api.telegram.org",
	} {
		c := &Client{BaseURL: base, Token: token}
		err := c.SendToChat(context.Background(), "111", "hi", "")
		if err == nil || !strings.Contains(err.Error(), "host gate") {
			t.Fatalf("SendToChat(%q) err = %v, want host gate refusal", base, err)
		}
		if strings.Contains(err.Error(), token) {
			t.Fatalf("token leaked in error for %q", base)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("refused sends reached a server %d times", hits.Load())
	}
	c := &Client{BaseURL: srv.URL, Token: token}
	if err := c.SendToChat(context.Background(), "111", "hi", ""); err != nil {
		t.Fatalf("loopback internal send failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("loopback hits = %d, want 1", hits.Load())
	}
}
