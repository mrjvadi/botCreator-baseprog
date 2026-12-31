package chart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// fakeCDN stands in for the real store: it records what was saved and what
// was deleted, which is exactly the pair of facts the "replace an image and
// retire its predecessor" requirement is about.
type fakeCDN struct {
	mu       sync.Mutex
	saved    []string // ids, in save order
	deleted  []string // ids, in delete order
	owners   map[string]string
	failDel  int
	n        int
	failNext bool
}

func (f *fakeCDN) save(data []byte, filename, contentType, owner string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext {
		f.failNext = false
		return "", "", errors.New("cdn down")
	}
	f.n++
	id := fmt.Sprintf("file%d", f.n)
	f.saved = append(f.saved, id)
	if f.owners == nil {
		f.owners = map[string]string{}
	}
	f.owners[id] = owner
	return id, "https://cdn.test/f/" + id + "/" + filename, nil
}

func (f *fakeCDN) delete(id, owner string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failDel > 0 {
		f.failDel--
		return errors.New("cdn delete down")
	}
	if known, ok := f.owners[id]; ok && known != owner {
		return errors.New("not owner")
	}
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeCDN) counts() (saved, deleted int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.saved), len(f.deleted)
}

func (f *fakeCDN) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

// newTestService builds a Service with the rasterizer stubbed out, so no
// test in this package needs resvg installed. renders counts how many
// times the stub actually ran — the number every cache/skip assertion
// below is really about.
func newTestService(t *testing.T, cdn *fakeCDN, pub Publisher, tweak ...func(*platformconfig.ChartConfig)) (*Service, *atomic.Int64) {
	t.Helper()
	cfg := platformconfig.ChartConfig{
		ServiceConfig:   platformconfig.ServiceConfig{Enabled: true, Timeout: 2 * time.Second},
		CacheTTL:        15 * time.Second,
		RefreshInterval: 15 * time.Second,
		HotSetSize:      20,
		Workers:         2,
		RenderTimeout:   2 * time.Second,
		Width:           400,
		Height:          225,
	}
	for _, f := range tweak {
		f(&cfg)
	}
	s := New(Config{
		ChartConfig: cfg,
		Publish:     pub,
		SaveFile:    cdn.save,
		DeleteFile:  cdn.delete,
	})
	t.Cleanup(s.Close)

	var renders atomic.Int64
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		renders.Add(1)
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}
	return s, &renders
}

func seed(s *Service, symbol string, price float64) {
	s.feed.store(Quote{
		Symbol:    symbol,
		Label:     "US Dollar",
		Price:     price,
		Currency:  "IRT",
		UpdatedAt: time.Now(),
		History: []Candle{
			{Time: time.Now().Add(-2 * time.Hour), Close: price * 0.99},
			{Time: time.Now().Add(-1 * time.Hour), Close: price},
		},
	})
}

// TestImage_SecondRequestIsServedFromCache is the 15-second cache: two
// requests inside the TTL must produce one render, not two.
func TestImage_SecondRequestIsServedFromCache(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	first, cached, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if cached {
		t.Error("the first request cannot be a cache hit")
	}
	second, cached, err := s.image(context.Background(), variant{symbol: "USD"}) // also covers case folding
	if err != nil {
		t.Fatal(err)
	}
	if !cached {
		t.Error("the second request inside the TTL should have been cached")
	}
	if first.URL != second.URL {
		t.Errorf("cached request returned a different URL: %s vs %s", first.URL, second.URL)
	}
	if got := renders.Load(); got != 1 {
		t.Errorf("rendered %d times, want 1", got)
	}
}

// TestRender_UnchangedPriceSkipsRasterizing is the explicit requirement
// that a refresh whose price hasn't moved must not produce a new image:
// the old one is still correct, so re-rendering and re-uploading it would
// be pure waste — and would churn the CDN for nothing.
func TestRender_UnchangedPriceSkipsRasterizing(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	// Force the entry stale so the next request re-runs the pipeline,
	// without waiting out a real TTL.
	expire(s, "usd")

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if got := renders.Load(); got != 1 {
		t.Errorf("rendered %d times, want 1 — the price never moved", got)
	}
	if saved, _ := cdn.counts(); saved != 1 {
		t.Errorf("uploaded %d files, want 1", saved)
	}
}

// TestRender_MovedPriceReplacesAndDeletesTheOldFile covers the other half:
// a real price change produces a new image, and the file it replaced is
// removed from the CDN rather than left behind forever.
func TestRender_MovedPriceReplacesAndDeletesTheOldFile(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	first, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	expire(s, "usd")
	seed(s, "usd", 110) // the price moved

	second, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if got := renders.Load(); got != 2 {
		t.Errorf("rendered %d times, want 2", got)
	}
	if first.URL == second.URL {
		t.Error("a replacement must not reuse its predecessor's URL")
	}
	if second.Price != 110 {
		t.Errorf("new image drawn from price %v, want 110", second.Price)
	}
	// The replaced file is not deleted on the spot — a caller holding that
	// URL may not have fetched it yet (see retire). It goes once its grace
	// period is up.
	if got := cdn.deletedIDs(); len(got) != 0 {
		t.Errorf("deleted %v immediately; the old link must stay fetchable for a while", got)
	}
	s.sweepRetired(time.Now().Add(replacedRetention + time.Second))
	if got := cdn.deletedIDs(); len(got) != 1 || got[0] != first.FileID {
		t.Errorf("deleted %v, want exactly the replaced file %s", got, first.FileID)
	}
}

// TestRender_RetainOnReplaceKeepsTheOldFile pins the opt-out.
func TestRender_RetainOnReplaceKeepsTheOldFile(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	s.cfg.RetainOnReplace = true
	seed(s, "usd", 100)

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	expire(s, "usd")
	seed(s, "usd", 110)
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if _, deleted := cdn.counts(); deleted != 0 {
		t.Errorf("deleted %d files with retain_on_replace set, want 0", deleted)
	}
}

// TestRender_PublishesAnEventOnlyWhenTheImageActuallyChanged is what makes
// the event worth subscribing to: receiving one always means there is a
// new picture and a new price, never "we checked and nothing happened".
func TestRender_PublishesAnEventOnlyWhenTheImageActuallyChanged(t *testing.T) {
	var mu sync.Mutex
	var events []imageUpdatedV1
	publish := func(subject string, data []byte) {
		if subject != subjectImageUpdatedV1 {
			t.Errorf("published to %q, want %q", subject, subjectImageUpdatedV1)
		}
		var ev imageUpdatedV1
		if err := json.Unmarshal(data, &ev); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, publish)
	seed(s, "usd", 100)

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	expire(s, "usd")
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil { // price unchanged
		t.Fatal(err)
	}
	expire(s, "usd")
	seed(s, "usd", 120)
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 2 {
		t.Fatalf("published %d events, want 2 (the unchanged refresh must be silent)", len(events))
	}
	if events[1].Price != 120 {
		t.Errorf("second event carried price %v, want 120 — consumers read the new price from here", events[1].Price)
	}
	if events[1].ReplacedFileID != events[0].FileID {
		t.Errorf("second event replaced %q, want %q", events[1].ReplacedFileID, events[0].FileID)
	}
	if events[1].URL == "" || events[1].Symbol != "usd" {
		t.Errorf("event is missing the basics: %+v", events[1])
	}
}

// TestImage_ConcurrentRequestsRenderOnce is the singleflight: twenty
// callers arriving at a cold symbol together must produce one image, not
// twenty identical ones.
func TestImage_ConcurrentRequestsRenderOnce(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	// Hold the rasterizer until every caller has arrived, so they really
	// do overlap rather than finishing one after another.
	release := make(chan struct{})
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		renders.Add(1)
		<-release
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}

	var wg sync.WaitGroup
	urls := make([]string, 20)
	for i := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			img, _, err := s.image(context.Background(), variant{symbol: "usd"})
			if err != nil {
				t.Error(err)
				return
			}
			urls[i] = img.URL
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := renders.Load(); got != 1 {
		t.Errorf("rendered %d times for 20 concurrent callers, want 1", got)
	}
	for i, u := range urls {
		if u == "" || u != urls[0] {
			t.Fatalf("caller %d got %q, want every caller to share %q", i, u, urls[0])
		}
	}
}

// TestImage_OnDemandJumpsTheBackgroundQueue is the priority requirement.
// With the single worker busy and five warm-ups already queued behind it,
// one on-demand request must still be the very next thing rendered.
func TestImage_OnDemandJumpsTheBackgroundQueue(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil, func(c *platformconfig.ChartConfig) { c.Workers = 1 })

	var mu sync.Mutex
	var order []string
	gate := make(chan struct{})
	blockerRan := make(chan struct{})

	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		sym := symbolInSVG(svgPath)
		mu.Lock()
		order = append(order, sym)
		mu.Unlock()
		if sym == "blocker" {
			close(blockerRan)
			<-gate // hold the one worker until the queues are loaded
		}
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}

	seed(s, "blocker", 1)
	if _, ok := s.enqueueBackground(variant{symbol: "blocker"}); !ok {
		t.Fatal("could not occupy the worker")
	}
	<-blockerRan

	for i := range 5 {
		sym := fmt.Sprintf("bg%d", i)
		seed(s, sym, 10)
		if _, ok := s.enqueueBackground(variant{symbol: sym}); !ok {
			t.Fatalf("could not queue %s", sym)
		}
	}

	seed(s, "urgent", 42)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := s.image(context.Background(), variant{symbol: "urgent"}); err != nil {
			t.Error(err)
		}
	}()
	time.Sleep(50 * time.Millisecond) // let the request reach the priority queue
	close(gate)                       // free the worker

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the on-demand request never completed")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(order) < 2 {
		t.Fatalf("render order %v is too short to show priority", order)
	}
	if order[0] != "blocker" || order[1] != "urgent" {
		t.Errorf("render order was %v, want the on-demand symbol immediately after the blocker, ahead of every bgN", order)
	}
}

// symbolInSVG recovers which symbol a render is for from the SVG the
// renderer just wrote — the stubbed rasterizer only sees file paths, and
// the ticker text is in the file.
func symbolInSVG(svgPath string) string {
	b, err := os.ReadFile(svgPath)
	if err != nil {
		return "?"
	}
	for _, sym := range []string{"urgent", "blocker", "bg0", "bg1", "bg2", "bg3", "bg4"} {
		if strings.Contains(string(b), strings.ToUpper(sym)) {
			return sym
		}
	}
	return "?"
}

// TestImage_UploadFailureFallsBackToTheStaleImage: a chart that is a few
// seconds old is a far better answer than an error, so a failed refresh
// must not take a working image away from callers.
func TestImage_UploadFailureFallsBackToTheStaleImage(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	first, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	expire(s, "usd")
	seed(s, "usd", 110)
	cdn.failNext = true

	img, cached, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatalf("a failed refresh should still answer from cache, got %v", err)
	}
	if !cached || img.URL != first.URL {
		t.Errorf("got %+v (cached=%v), want the previous image %s", img, cached, first.URL)
	}
}

// TestImage_UnknownSymbolIsNotFound: with no price and no way to ask for
// one, the caller gets a proper not-found rather than a blank chart.
func TestImage_UnknownSymbolIsNotFound(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	if _, _, err := s.image(context.Background(), variant{symbol: "nope"}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("got %v, want core.ErrNotFound", err)
	}
	if _, _, err := s.image(context.Background(), variant{symbol: "  "}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("got %v, want core.ErrBadRequest for an empty symbol", err)
	}
}

// TestInvalidate_DropsTheCacheAndTheFile.
func TestInvalidate_DropsTheCacheAndTheFile(t *testing.T) {
	cdn := &fakeCDN{}
	s, renders := newTestService(t, cdn, nil)
	seed(s, "usd", 100)

	img, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.invalidate(context.Background(), []byte(`{"symbol":"usd"}`)); err != nil {
		t.Fatal(err)
	}
	s.sweepRetired(time.Now().Add(replacedRetention + time.Second))
	if got := cdn.deletedIDs(); len(got) != 1 || got[0] != img.FileID {
		t.Errorf("deleted %v, want %s", got, img.FileID)
	}
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	if got := renders.Load(); got != 2 {
		t.Errorf("rendered %d times, want 2 — invalidate should force a fresh render", got)
	}
	// Idempotent: a symbol that isn't cached is not an error.
	out, err := s.invalidate(context.Background(), []byte(`{"symbol":"never-seen"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"invalidated":false`) {
		t.Errorf("got %s, want invalidated:false", out)
	}
}

// TestGet_ResponseCarriesThePriceItWasDrawnFrom — the reason a consumer
// doesn't need a second call to print a number next to the picture.
func TestGet_ResponseCarriesThePriceItWasDrawnFrom(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	seed(s, "usd", 1234.5)

	raw, err := s.get(context.Background(), []byte(`{"symbol":"usd"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp getResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Symbol != "usd" || resp.Price != 1234.5 || resp.Currency != "IRT" {
		t.Errorf("got %+v, want usd/1234.5/IRT", resp)
	}
	if resp.URL == "" || resp.FileID == "" || resp.Width != 400 || resp.Height != 225 {
		t.Errorf("incomplete response: %+v", resp)
	}
	if _, err := s.get(context.Background(), []byte(`not json`)); !errors.Is(err, core.ErrBadRequest) {
		t.Error("malformed json should be a bad request")
	}
}

// expire ages an entry's image past any TTL so the next request re-runs
// the pipeline, without a test having to sleep through a real one.
func expire(s *Service, symbol string) {
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	s.reg.entryLocked(variant{symbol: symbol}).img.RenderedAt = time.Now().Add(-time.Hour)
}

// TestImage_InvalidateDuringRenderStillAnswersTheCaller: invalidate drops
// the cache slot the in-flight render was going to fill, so a caller that
// held on to the old slot would be told "no chart" about a render that
// actually succeeded.
func TestImage_InvalidateDuringRenderStillAnswersTheCaller(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	seed(s, "usd", 100)

	started := make(chan struct{})
	release := make(chan struct{})
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		close(started)
		<-release
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}

	type result struct {
		img Image
		err error
	}
	got := make(chan result, 1)
	go func() {
		img, _, err := s.image(context.Background(), variant{symbol: "usd"})
		got <- result{img, err}
	}()

	<-started
	if _, err := s.invalidate(context.Background(), []byte(`{"symbol":"usd"}`)); err != nil {
		t.Fatal(err)
	}
	close(release)

	select {
	case r := <-got:
		if r.err != nil {
			t.Fatalf("got %v, want the image the render produced", r.err)
		}
		if !r.img.Valid() {
			t.Error("caller got an empty image for a render that succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the caller never returned")
	}
}

// TestRetire_ReplacedFileStaysFetchableDuringTheGracePeriod is a
// regression test for a failure seen in production, not a hypothetical:
// bitcoin, ethereum and tether charts 404'd within seconds of their URLs
// being handed out, because their prices move on nearly every refresh and
// each refresh deleted the file behind the URL just issued.
//
// Consumers do not fetch when they are given a link. Telegram fetches when
// the person picks the result, which can be a minute later.
func TestRetire_ReplacedFileStaysFetchableDuringTheGracePeriod(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	seed(s, "btc", 100)

	handedOut, _, err := s.image(context.Background(), variant{symbol: "btc"})
	if err != nil {
		t.Fatal(err)
	}

	// Twenty refreshes, every one of them a real price move — the shape of
	// a volatile symbol over five minutes.
	for i := range 20 {
		expire(s, "btc")
		seed(s, "btc", 100+float64(i+1))
		if _, _, err := s.image(context.Background(), variant{symbol: "btc"}); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(cdn.deletedIDs(), handedOut.FileID) {
			t.Fatalf("the URL handed out at the start was deleted after %d refreshes, while a consumer could still be about to fetch it", i+1)
		}
	}

	// And it does eventually go — this is a grace period, not a leak.
	s.sweepRetired(time.Now().Add(replacedRetention + time.Second))
	if !slices.Contains(cdn.deletedIDs(), handedOut.FileID) {
		t.Error("the superseded file was never deleted; the grace period must expire")
	}
}

// TestSweepRetired_CapForcesTheOldestOut: if deletions somehow can't keep
// up, the queue must not grow without bound. A link dying slightly early
// is a missing picture; an unbounded queue is an unbounded CDN.
func TestSweepRetired_CapForcesTheOldestOut(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)

	now := time.Now()
	s.pendingMu.Lock()
	for i := range maxPendingDeletes + 50 {
		s.pending = append(s.pending, pendingDelete{
			img: Image{URL: "u", FileID: fmt.Sprintf("f%d", i)},
			due: now.Add(time.Hour), // none are due yet
		})
	}
	s.pendingMu.Unlock()

	s.sweepRetired(now)

	deleted := cdn.deletedIDs()
	if len(deleted) != 50 {
		t.Fatalf("deleted %d, want the 50 over the cap", len(deleted))
	}
	if deleted[0] != "f0" {
		t.Errorf("deleted %v first, want the oldest (f0)", deleted[0])
	}
	s.pendingMu.Lock()
	remaining := len(s.pending)
	s.pendingMu.Unlock()
	if remaining != maxPendingDeletes {
		t.Errorf("%d still pending, want the cap of %d", remaining, maxPendingDeletes)
	}
}

// TestSweepRetired_RetainOnReplaceQueuesNothing.
func TestSweepRetired_RetainOnReplaceQueuesNothing(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	s.cfg.RetainOnReplace = true
	seed(s, "usd", 100)

	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	expire(s, "usd")
	seed(s, "usd", 110)
	if _, _, err := s.image(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatal(err)
	}
	s.sweepRetired(time.Now().Add(24 * time.Hour))
	if _, deleted := cdn.counts(); deleted != 0 {
		t.Errorf("deleted %d files with retain_on_replace set, want 0", deleted)
	}
}
