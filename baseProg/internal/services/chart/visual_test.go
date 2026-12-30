package chart

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestVisualSamples is a design tool, not an assertion: it renders one
// card per interesting case — Persian and Latin labels, rising and
// falling, a huge number and a sub-cent one — with the real rasterizer, so
// a layout change can be looked at rather than guessed at. Skipped unless
// CHART_DUMP_DIR says where to put them.
//
//	CHART_DUMP_DIR=/tmp/cards go test ./internal/services/chart -run Visual
func TestVisualSamples(t *testing.T) {
	dir := os.Getenv("CHART_DUMP_DIR")
	if dir == "" {
		t.Skip("set CHART_DUMP_DIR to render the sample cards")
	}
	if _, err := exec.LookPath("resvg"); err != nil {
		t.Skip("resvg not installed")
	}
	s, _ := newTestService(t, &fakeCDN{}, nil)
	s.cfg.Width, s.cfg.Height = 800, 450
	s.cfg.Brand = "@MarketRateBot"
	s.rasterize = runResvg("resvg")
	// The real icon table and the real CDN, so the samples show what a
	// deployed card actually looks like rather than a stand-in.
	s.icons = newIconStore("../../../config/chart-icons.yaml", 15*time.Second)

	now := time.Now().UTC()
	mk := func(seedv float64, step func(int) float64) []Candle {
		h := make([]Candle, 0, 32)
		p := seedv
		for i := range 32 {
			p += step(i)
			h = append(h, Candle{Time: now.Add(time.Duration(i-32) * time.Hour), Close: p})
		}
		return h
	}
	cases := []struct {
		name string
		q    Quote
	}{
		{"fa-gold-down", Quote{Symbol: "gold18", Label: "طلای ۱۸ عیار", Currency: "IRT", UpdatedAt: now,
			History: mk(23700000, func(i int) float64 { return float64((i*13)%9-5) * 22000 })}},
		{"fa-usd-up", Quote{Symbol: "usd", Label: "دلار آمریکا", Currency: "IRT", UpdatedAt: now,
			History: mk(225000, func(i int) float64 { return float64((i*7)%7-2) * 340 })}},
		{"en-bitcoin", Quote{Symbol: "bitcoin", Label: "Bitcoin", Currency: "USD", UpdatedAt: now,
			History: mk(96000, func(i int) float64 { return float64((i*11)%13-6) * 320 })}},
		{"en-tiny", Quote{Symbol: "shib", Label: "Shiba Inu", Currency: "USD", UpdatedAt: now,
			History: mk(0.0000124, func(i int) float64 { return float64((i*5)%7-3) * 0.00000008 })}},
	}
	for _, tc := range cases {
		q := tc.q
		q.Price = q.History[len(q.History)-1].Close
		q.PreviousPrice = q.History[0].Close
		png, err := s.renderPNG(context.Background(), q)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if err := os.WriteFile(dir+"/"+tc.name+".png", png, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s.png (%d bytes)", tc.name, len(png))
	}
}
