package chart

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestRenderPNG_RealRasterizer is the one test that runs resvg for real,
// so the SVG this package emits is known to be something the rasterizer
// actually accepts — every other render test stubs the binary out and
// would happily pass on an SVG resvg rejects.
//
// Skipped when resvg isn't installed: it is a runtime dependency of the
// deployed image (see the Dockerfile), not of the build.
//
// CHART_TEST_PNG_DIR, when set, is where the rendered card is written, for
// eyeballing a design change.
func TestRenderPNG_RealRasterizer(t *testing.T) {
	if _, err := exec.LookPath("resvg"); err != nil {
		t.Skip("resvg not installed")
	}

	s, _ := newTestService(t, &fakeCDN{}, nil)
	s.cfg.Width, s.cfg.Height = 800, 450
	s.rasterize = runResvg("resvg")

	now := time.Now().UTC()
	history := make([]Candle, 0, 24)
	price := 97000.0
	for i := range 24 {
		price += float64((i%5)-2) * 180
		history = append(history, Candle{Time: now.Add(time.Duration(i-24) * time.Hour), Close: price})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := s.renderPNG(ctx, Quote{
		Symbol: "usd", Label: "دلار آمریکا", Price: price + 400, PreviousPrice: history[0].Close,
		Currency: "IRT", UpdatedAt: now, History: history,
	})
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("resvg produced something that is not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 800 || b.Dy() != 450 {
		t.Errorf("rendered %dx%d, want 800x450", b.Dx(), b.Dy())
	}

	if dir := os.Getenv("CHART_TEST_PNG_DIR"); dir != "" {
		path := dir + "/chart-usd.png"
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%d bytes)", path, len(out))
	}
}
