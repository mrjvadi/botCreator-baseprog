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
