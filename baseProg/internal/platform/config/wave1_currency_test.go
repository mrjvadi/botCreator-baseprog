package config

import (
	"os"
	"path/filepath"
	"testing"
)

// B2-P1-14/B2-P2-08: env float NaN/Inf rejected, BINANCE_ALL_MARKET
// independent, strict currency yaml decoding.
func TestWave1CurrencyConfigGuards(t *testing.T) {
	t.Setenv("CURRENCY_QUALITY_JUMP_PCT", "NaN")
	if got := envFloat("CURRENCY_QUALITY_JUMP_PCT", 20); got != 20 {
		t.Fatalf("envFloat NaN = %v, want default 20", got)
	}
	t.Setenv("CURRENCY_QUALITY_JUMP_PCT", "+Inf")
	if got := envFloat("CURRENCY_QUALITY_JUMP_PCT", 20); got != 20 {
		t.Fatalf("envFloat Inf = %v, want default 20", got)
	}
	t.Setenv("BINANCE_ALL_MARKET", "false")
	t.Setenv("BINANCE_SYMBOLS", "")
	cfg := Defaults()
	cfg.Services.Currency.BinanceAllMarket = true
	applyEnvOverrides(&cfg)
	if cfg.Services.Currency.BinanceAllMarket {
		t.Fatal("BINANCE_ALL_MARKET=false alone must take effect")
	}
	// Strict decode: known fields load.
	dir := t.TempDir()
	path := filepath.Join(dir, "currency.yaml")
	if err := os.WriteFile(path, []byte("health_stale_multiplier: 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var cc CurrencyConfig
	loadYAMLStrict(path, &cc)
	if cc.HealthStaleMultiplier != 7 {
		t.Fatalf("health_stale_multiplier = %d, want 7 from yaml", cc.HealthStaleMultiplier)
	}
}

// B2-P1-14 round 2: a second yaml document in the strict currency
// file is an explicit error (loadYAMLStrict makes it fatal), never
// silently unread. B2-P1-12 scheme part: currency source URLs are
// scheme-validated (plaintext only to private hosts) — checked via
// the same mustParseURL predicate Validate uses, without the fatal.
func TestRound2StrictYAMLSecondDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "currency.yaml")
	if err := os.WriteFile(path, []byte("health_stale_multiplier: 7\n---\nhealth_stale_multiplier: 9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var cc CurrencyConfig
	if err := decodeYAMLStrict(path, &cc); err == nil {
		t.Fatal("second yaml document must be an explicit error")
	}
	if err := os.WriteFile(path, []byte("health_stale_multiplier: 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := decodeYAMLStrict(path, &cc); err != nil || cc.HealthStaleMultiplier != 7 {
		t.Fatalf("single document = %+v err=%v, want multiplier 7", cc, err)
	}
	// Defaults pass scheme validation for every currency source.
	cfg := Defaults()
	Validate(&cfg)
}
