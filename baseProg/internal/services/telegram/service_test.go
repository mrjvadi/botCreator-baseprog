package telegram

import (
	"os"
	"testing"
	"time"

	platformconfig "baseprog/internal/platform/config"
)

// testConfig builds a Config the way the platform loader would: Enabled
// derived from whether BotTokenEnv resolves (via a real env var this
// test sets) and ChatID is non-empty — see
// internal/platform/config/loader.go's identical derivation.
func testConfig(t *testing.T, token, chatID string) Config {
	t.Helper()
	const tokenEnvVar = "TELEGRAM_BOT_TOKEN_TEST"
	old, had := os.LookupEnv(tokenEnvVar)
	if token == "" {
		os.Unsetenv(tokenEnvVar)
	} else {
		os.Setenv(tokenEnvVar, token)
	}
	t.Cleanup(func() {
		if had {
			os.Setenv(tokenEnvVar, old)
		} else {
			os.Unsetenv(tokenEnvVar)
		}
	})

	cfg := platformconfig.TelegramConfig{
		BotTokenEnv:    tokenEnvVar,
		ChatID:         chatID,
		APIBaseURL:     "https://api.telegram.org",
		Symbols:        []string{"usd", "gold18"},
		ReconnectDelay: 5 * time.Second,
	}
	cfg.Timeout = 10 * time.Second
	cfg.Enabled = os.Getenv(tokenEnvVar) != "" && chatID != ""
	return Config{TelegramConfig: cfg}
}

func TestNewDisabledWithoutTokenOrChatID(t *testing.T) {
	cfg := testConfig(t, "", "")
	fs := &fakeSubscribe{}
	cfg.Subscribe = fs.subscribe
	svc := New(cfg)
	if svc.Agents() != nil {
		t.Fatal("expected no agents when token/chat id are unset")
	}
}

func TestNewDisabledWithoutSubscribe(t *testing.T) {
	cfg := testConfig(t, "x", "-100")
	svc := New(cfg)
	if svc.Agents() != nil {
		t.Fatal("expected no agents when Subscribe (NATS) is unavailable")
	}
}

func TestNewEnabledWithTokenChatIDAndSubscribe(t *testing.T) {
	cfg := testConfig(t, "x", "-100")
	fs := &fakeSubscribe{}
	cfg.Subscribe = fs.subscribe
	svc := New(cfg)
	agents := svc.Agents()
	if len(agents) != 1 {
		t.Fatalf("Agents() = %d, want 1", len(agents))
	}
	if svc.Endpoints() != nil {
		t.Fatal("this service exposes no HTTP/NATS endpoints of its own")
	}
	if svc.Name() != "telegram" {
		t.Fatalf("Name() = %q", svc.Name())
	}
}

func TestNewWatchesConfiguredSymbolsCaseInsensitively(t *testing.T) {
	cfg := testConfig(t, "x", "-100")
	cfg.Symbols = []string{"USD", " gold18 "}
	fs := &fakeSubscribe{}
	cfg.Subscribe = fs.subscribe
	svc := New(cfg)
	a := svc.agent
	if !a.symbols["usd"] || !a.symbols["gold18"] {
		t.Fatalf("symbols = %v, want usd and gold18 (lowercased, trimmed)", a.symbols)
	}
	if len(a.symbols) != 2 {
		t.Fatalf("expected exactly 2 watched symbols, got %d", len(a.symbols))
	}
}

func TestNewDisabledWithoutSymbols(t *testing.T) {
	cfg := testConfig(t, "x", "-100")
	cfg.Symbols = nil
	fs := &fakeSubscribe{}
	cfg.Subscribe = fs.subscribe
	svc := New(cfg)
	if svc.Agents() != nil {
		t.Fatal("expected no agents when no symbols are configured")
	}
}
