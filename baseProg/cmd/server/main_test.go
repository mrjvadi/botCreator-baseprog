package main

import (
	"strings"
	"testing"
)

// LAW-TOKEN-01: admin.config.get snapshot redacts secret values but
// keeps *_Env references visible.
func TestFriendlyConfigJSONRedactsSecrets(t *testing.T) {
	cfg := struct {
		CoinMarketCapAPIKey string
		TMDBTokenEnv        string
		BotToken            string
		Plain               string
	}{CoinMarketCapAPIKey: "fake-secret-value", TMDBTokenEnv: "TMDB_TOKEN", BotToken: "fake-bot-token", Plain: "visible"}
	out, err := friendlyConfigJSON(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "fake-secret-value") || strings.Contains(s, "fake-bot-token") {
		t.Fatalf("secret leaked in config snapshot: %s", s)
	}
	if !strings.Contains(s, "[redacted]") || !strings.Contains(s, "TMDB_TOKEN") || !strings.Contains(s, "visible") {
		t.Fatalf("snapshot wrong: %s", s)
	}
}
