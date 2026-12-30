package config

import (
	"testing"
	"time"
)

// TestChartDefaults pins the numbers the chart service was specified
// around — a 15-second cache, a 15-second refresh of a 20-symbol hot set —
// so a later edit to defaults.go can't quietly change the shape of the
// service without this failing.
func TestChartDefaults(t *testing.T) {
	c := Defaults().Services.Chart
	if !c.Enabled {
		t.Error("chart should be enabled by default")
	}
	// One minute, not fifteen seconds — see defaults.go: a URL that
	// changes on every tick is one Telegram has never fetched, and an
	// unfetched preview shows no chart at all.
	if c.CacheTTL != time.Minute {
		t.Errorf("cache TTL = %v, want 1m", c.CacheTTL)
	}
	if c.RefreshInterval != time.Minute {
		t.Errorf("refresh interval = %v, want 1m", c.RefreshInterval)
	}
	if c.HotSetSize != 20 {
		t.Errorf("hot set size = %d, want 20", c.HotSetSize)
	}
	if c.Workers < 1 {
		t.Errorf("workers = %d, want at least 1", c.Workers)
	}
	if c.Width < 1 || c.Height < 1 {
		t.Errorf("image is %dx%d, want real dimensions", c.Width, c.Height)
	}
	if c.ResvgPath == "" {
		t.Error("resvg path must have a default; a bare name is looked up on PATH")
	}
	// Off by default: a refreshed chart makes its predecessor garbage, and
	// keeping those would grow the CDN without bound.
	if c.RetainOnReplace {
		t.Error("retain_on_replace should default to false")
	}
}

func TestChartEnvOverrides(t *testing.T) {
	t.Setenv("CHART_CACHE_TTL", "45s")
	t.Setenv("CHART_REFRESH_INTERVAL", "1m")
	t.Setenv("CHART_HOT_SET_SIZE", "50")
	t.Setenv("CHART_WORKERS", "4")
	t.Setenv("CHART_RENDER_TIMEOUT", "5s")
	t.Setenv("CHART_RESVG_PATH", "/usr/local/bin/resvg")
	t.Setenv("CHART_WIDTH", "1200")
	t.Setenv("CHART_HEIGHT", "630")
	t.Setenv("CHART_RETAIN_ON_REPLACE", "true")

	cfg := Defaults()
	applyEnvOverrides(&cfg)

	c := cfg.Services.Chart
	if c.CacheTTL != 45*time.Second || c.RefreshInterval != time.Minute || c.RenderTimeout != 5*time.Second {
		t.Errorf("durations not applied: %+v", c)
	}
	if c.HotSetSize != 50 || c.Workers != 4 || c.Width != 1200 || c.Height != 630 {
		t.Errorf("integers not applied: %+v", c)
	}
	if c.ResvgPath != "/usr/local/bin/resvg" {
		t.Errorf("resvg path = %q", c.ResvgPath)
	}
	if !c.RetainOnReplace {
		t.Error("retain_on_replace was not applied — this is the one bool in the set, see env.Bool")
	}
}
