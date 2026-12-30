package chart

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	platformconfig "baseprog/internal/platform/config"
)

// TestHotSet_RanksByRequestCount is the "popularity decides what stays
// warm" rule: the refresher's work list is the most-requested symbols, and
// nothing else.
func TestHotSet_RanksByRequestCount(t *testing.T) {
	r := newRegistry()
	hit := func(symbol string, n int) {
		r.mu.Lock()
		defer r.mu.Unlock()
		e := r.entryLocked(variant{symbol: symbol})
		e.hits += uint64(n)
	}
	hit("usd", 50)
	hit("btc", 90)
	hit("eur", 3)
	hit("gold", 90) // ties with btc

	if got, want := hotSymbols(r.hotSet(3)), []string{"btc", "gold", "usd"}; !equal(got, want) {
		t.Errorf("hotSet(3) = %v, want %v (ties break on name so the set is stable)", got, want)
	}
	if got := r.hotSet(0); got != nil {
		t.Errorf("hotSet(0) = %v, want nil — a zero hot set means no warm-up at all", got)
	}
}

// TestDecay_MakesPopularityMeanRecentDemand: without decay, a symbol that
// was hammered once and then forgotten would hold a hot-set slot forever.
func TestDecay_MakesPopularityMeanRecentDemand(t *testing.T) {
	r := newRegistry()
	r.mu.Lock()
	r.entryLocked(variant{symbol: "old"}).hits = 1000
	r.entryLocked(variant{symbol: "new"}).hits = 0
	r.mu.Unlock()

	// "old" goes quiet; "new" is requested steadily.
	for range 20 {
		r.mu.Lock()
		r.entryLocked(variant{symbol: "new"}).hits += 40
		r.mu.Unlock()
		r.decay()
	}

	stats := r.stats()
	if stats[0].Symbol != "new" {
		t.Errorf("ranking put %q first; steady current demand should outrank a stale burst (%v)", stats[0].Symbol, stats)
	}
}

// TestEvictIdle_ReleasesColdEntriesAndTheirFiles bounds both memory and
// the CDN: a chart nobody has asked for in a long time is dropped and its
// file handed back for deletion.
func TestEvictIdle_ReleasesColdEntriesAndTheirFiles(t *testing.T) {
	r := newRegistry()
	now := time.Now()

	r.mu.Lock()
	cold := r.entryLocked(variant{symbol: "cold"})
	cold.lastHit = now.Add(-time.Hour)
	cold.img = Image{URL: "https://cdn.test/f/old/x.png", FileID: "old"}

	warm := r.entryLocked(variant{symbol: "warm"})
	warm.lastHit = now
	warm.img = Image{URL: "https://cdn.test/f/keep/x.png", FileID: "keep"}

	busy := r.entryLocked(variant{symbol: "busy"})
	busy.lastHit = now.Add(-time.Hour)
	busy.inflight = make(chan struct{}) // a caller is waiting on this one
	r.mu.Unlock()

	dead := r.evictIdle(10*time.Minute, now)
	if len(dead) != 1 || dead[0].FileID != "old" {
		t.Fatalf("evicted %v, want exactly the cold entry's file", dead)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.entries["cold"]; ok {
		t.Error("cold entry should be gone")
	}
	if _, ok := r.entries["warm"]; !ok {
		t.Error("warm entry should have been kept")
	}
	if _, ok := r.entries["busy"]; !ok {
		t.Error("an entry with a render in flight must never be evicted from under its waiter")
	}
}

// TestRefreshAgent_RerendersTheHotSetWithNewPrices is the whole background
// loop end to end: only hot-set symbols are refreshed, each one that moved
// gets a new image, and the pass waits for the batch rather than returning
// while work is still queued.
func TestRefreshAgent_RerendersTheHotSetWithNewPrices(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil, func(c *platformconfig.ChartConfig) { c.HotSetSize = 2 })

	var mu sync.Mutex
	var rendered []string
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		mu.Lock()
		rendered = append(rendered, symbolInSVG(svgPath))
		mu.Unlock()
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}

	// Three symbols, asked for in clearly different volumes.
	for _, sym := range []string{"bg0", "bg1", "bg2"} {
		seed(s, sym, 10)
	}
	for range 5 {
		s.image(context.Background(), variant{symbol: "bg0"})
	}
	for range 3 {
		s.image(context.Background(), variant{symbol: "bg1"})
	}
	s.image(context.Background(), variant{symbol: "bg2"})

	mu.Lock()
	rendered = nil
	mu.Unlock()

	// Everything's price moves, so a refresh of anything in the hot set
	// must produce a new image.
	for _, sym := range []string{"bg0", "bg1", "bg2"} {
		expire(s, sym)
		seed(s, sym, 20)
	}

	agent := &refreshAgent{svc: s}
	if agent.Interval() != s.cfg.RefreshInterval {
		t.Errorf("agent interval %v, want %v", agent.Interval(), s.cfg.RefreshInterval)
	}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Run returning means the batch is done — no sleeping required here,
	// which is the property that makes "or when the list completes" work.
	mu.Lock()
	got := append([]string(nil), rendered...)
	mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("refreshed %v, want exactly the 2 most-requested symbols", got)
	}
	for _, sym := range got {
		if sym == "bg2" {
			t.Errorf("bg2 is outside the hot set and should not have been refreshed (got %v)", got)
		}
	}
	for _, sym := range []string{"bg0", "bg1"} {
		s.reg.mu.Lock()
		price := s.reg.entryLocked(variant{symbol: sym}).img.Price
		s.reg.mu.Unlock()
		if price != 20 {
			t.Errorf("%s still cached at price %v, want the refreshed 20", sym, price)
		}
	}
}

// TestRefreshAgent_UnchangedPricesCostNothing is what makes a 15-second
// refresh over a whole hot set affordable: a pass where nothing moved
// rasterizes nothing and uploads nothing.
func TestRefreshAgent_UnchangedPricesCostNothing(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil, func(c *platformconfig.ChartConfig) { c.HotSetSize = 5 })

	for i := range 3 {
		sym := fmt.Sprintf("s%d", i)
		seed(s, sym, 100)
		if _, _, err := s.image(context.Background(), variant{symbol: sym}); err != nil {
			t.Fatal(err)
		}
		expire(s, sym)
	}
	before := renders.Load()
	savedBefore, _ := cdn.counts()

	agent := &refreshAgent{svc: s}
	for range 3 {
		if err := agent.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	if got := renders.Load(); got != before {
		t.Errorf("rasterized %d more times across 3 idle passes, want 0", got-before)
	}
	if saved, _ := cdn.counts(); saved != savedBefore {
		t.Errorf("uploaded %d more files across 3 idle passes, want 0", saved-savedBefore)
	}
}

// TestAgents_DisabledWhenHotSetIsZero — a deployment that wants pure
// on-demand rendering gets no background agent at all, rather than one
// that ticks forever over an empty list.
func TestAgents_DisabledWhenHotSetIsZero(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil, func(c *platformconfig.ChartConfig) { c.HotSetSize = 0 })
	if got := s.Agents(); len(got) != 0 {
		t.Errorf("got %d agents with hot_set_size 0, want none", len(got))
	}

	on, _ := newTestService(t, &fakeCDN{}, nil)
	if got := on.Agents(); len(got) != 1 || got[0].Name() != "chart-refresher" {
		t.Errorf("got %v, want a single chart-refresher agent", got)
	}
}

func TestStats_ReportsTheCacheMostRequestedFirst(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	seed(s, "usd", 100)
	seed(s, "btc", 200)
	for range 3 {
		s.image(context.Background(), variant{symbol: "usd"})
	}
	s.image(context.Background(), variant{symbol: "btc"})

	raw, err := s.stats(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if !strings.Contains(out, `"hot_set_size":20`) || !strings.Contains(out, `"cache_ttl":"15s"`) {
		t.Errorf("stats is missing its configuration summary: %s", out)
	}
	if i, j := strings.Index(out, `"symbol":"usd"`), strings.Index(out, `"symbol":"btc"`); i < 0 || j < 0 || i > j {
		t.Errorf("entries are not ranked most-requested first: %s", out)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// hotSymbols names the variants a hot set came back with, for the
// comparisons below — the set is ranked and filtered by variant now, but
// what these tests are checking is still which symbols made the cut.
func hotSymbols(vs []variant) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.symbol
	}
	return out
}

// TestHotSetSkipsNonDefaultVariants: only the canonical card is kept warm
// in the background. A symbol asked for in four languages and three
// currencies would otherwise be re-rendered and re-uploaded twelve times
// on every price tick, for versions nobody is waiting on.
func TestHotSetSkipsNonDefaultVariants(t *testing.T) {
	r := newRegistry()
	r.mu.Lock()
	r.entryLocked(variant{symbol: "gold18"}).hits = 10
	r.entryLocked(variant{symbol: "gold18", currency: "USD", lang: "en"}).hits = 9999
	r.mu.Unlock()

	got := hotSymbols(r.hotSet(5))
	if len(got) != 1 || got[0] != "gold18" {
		t.Fatalf("hotSet = %v, want only the default gold18 card", got)
	}
}

// TestForgetDropsEveryVariant: invalidating a symbol has to mean all of
// it, not just the card that happens to key on the bare name.
func TestForgetDropsEveryVariant(t *testing.T) {
	r := newRegistry()
	r.mu.Lock()
	for _, v := range []variant{
		{symbol: "gold18"},
		{symbol: "gold18", currency: "USD", lang: "en"},
		{symbol: "gold18", currency: "TETHER", lang: "fa"},
		{symbol: "usd"},
	} {
		e := r.entryLocked(v)
		e.img = Image{URL: "https://example/" + v.key() + ".png", FileID: v.key(), Width: 1, Height: 1}
	}
	r.mu.Unlock()

	dead := r.forget("gold18")
	if len(dead) != 3 {
		t.Errorf("forget returned %d images, want all 3 gold18 variants", len(dead))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.entries) != 1 {
		t.Errorf("%d entries left, want only the untouched usd one", len(r.entries))
	}
}
