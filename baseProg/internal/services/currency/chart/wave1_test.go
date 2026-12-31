package chart

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"baseprog/internal/platform/traffic"
)

// C-P1-03: variant bounds and explicit render-capacity rejection
// instead of inline renders beyond the worker cap.
func TestWave1VariantCaps(t *testing.T) {
	for _, v := range []variant{
		{symbol: strings.Repeat("a", 65)},
		{symbol: "usd", currency: "TOOLONGCUR"},
		{symbol: "usd", lang: "de"},
		{symbol: "usd", title: strings.Repeat("x", 81)},
		{symbol: "us d"},
	} {
		if err := validateVariant(v); err == nil {
			t.Errorf("variant %+v must be rejected", v)
		}
	}
	if err := validateVariant(variant{symbol: "usd", currency: "USD", lang: "en", title: "Dollar"}); err != nil {
		t.Errorf("valid variant rejected: %v", err)
	}
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	s.Close() // stop workers so the queue can actually fill
	time.Sleep(100 * time.Millisecond)
	// Fill the priority queue; dispatch must reject, not render inline.
	for i := 0; i < priorityQueueDepth; i++ {
		s.priority <- job{v: variant{symbol: "usd"}, done: make(chan struct{})}
	}
	done := make(chan struct{})
	s.dispatch(context.Background(), job{v: variant{symbol: "eur"}, done: done})
	select {
	case <-done:
	default:
		t.Fatal("full queue must reject explicitly and finish the job")
	}
}

// C-P1-05/06: stale price is labelled and never restamped; custom
// variant publishes no default event and its file owner is the
// requester; default event carries variant + price_at + stale.
func TestWave1StaleAndEventAndOwner(t *testing.T) {
	cdn := &fakeCDN{}
	var events []imageUpdatedV1
	pub := func(subject string, data []byte) {
		var ev imageUpdatedV1
		json.Unmarshal(data, &ev)
		events = append(events, ev)
	}
	s, renders := newTestService(t, cdn, pub)
	seed(s, "usd", 100)
	s.feed.request = func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject == subjectCurrencyHistory {
			return []byte(`{"history":[{"close":99},{"close":100}]}`), nil
		}
		// Real currency shape: zone-less updated_at wall clock,
		// freshness in effective_updated_at/age_seconds/stale.
		now := time.Now().UTC()
		return []byte(`{"symbol":"usd","label":"Dollar","price":2,"currency":"USD","updated_at":"` +
			now.Format("2006-01-02 15:04:05") + `","effective_updated_at":"` +
			now.Add(-5*time.Second).Format(time.RFC3339) + `","age_seconds":5,"stale":false}`), nil
	}
	img, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if img.Stale || img.PriceAt.IsZero() {
		t.Fatalf("fresh image stale=%v priceAt=%v", img.Stale, img.PriceAt)
	}
	if len(events) != 1 || !events[0].Variant.Default || events[0].PriceAt.IsZero() {
		t.Fatalf("default event wrong: %+v", events)
	}
	// Custom variant: no event, file owned by requester.
	ctx := traffic.WithOwner(context.Background(), "proj-a", "k1")
	raw, err := s.get(ctx, []byte(`{"symbol":"usd","currency":"USD","lang":"en","title":"My Dollar"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("custom variant published %d events, want still 1", len(events))
	}
	var resp getResponse
	json.Unmarshal(raw, &resp)
	if resp.Variant.Default || resp.Stale {
		t.Fatalf("custom response variant/stale wrong: %+v", resp)
	}
	cdn.mu.Lock()
	owner := cdn.owners[resp.FileID]
	cdn.mu.Unlock()
	if owner != "proj-a" {
		t.Fatalf("custom file owner = %q, want proj-a", owner)
	}
	// Stale quote: no restamp, stale labelled.
	s.feed.store(Quote{Symbol: "usd", Label: "Dollar", Price: 100, Currency: "IRT",
		UpdatedAt: time.Now().Add(-time.Hour),
		History:   []Candle{{Close: 99}, {Close: 100}}})
	before := renders.Load()
	// Force cache expiry by ageing the rendered stamp.
	s.reg.mu.Lock()
	s.reg.entries["usd"].img.RenderedAt = time.Now().Add(-time.Hour)
	s.reg.mu.Unlock()
	img2, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if !img2.Stale {
		t.Fatal("stale price must be labelled stale")
	}
	if renders.Load() == before && time.Since(img2.RenderedAt) < time.Minute {
		t.Fatal("stale price was restamped as fresh without a render")
	}
}

// C-P1-04: icon content-type allowlist and crafted header rejection.
func TestWave1IconAllowlist(t *testing.T) {
	if got := iconContentType(`image/png";evil`, []byte("not an image")); got != "" {
		t.Fatalf("crafted content type accepted: %q", got)
	}
	if got := iconContentType("text/html", onePixelPNG); got != "image/png" {
		t.Fatalf("sniffed png = %q", got)
	}
	if got := iconContentType("", []byte("<svg onload=alert(1)>")); got != "image/svg+xml" {
		t.Fatalf("svg sniff = %q", got)
	}
}

// Delete retry: a failed delete is requeued, not orphaned forever.
func TestWave1DeleteRetry(t *testing.T) {
	cdn := &fakeCDN{failDel: 1}
	s, _ := newTestService(t, cdn, nil)
	seed(s, "usd", 100)
	img, _, err := s.image(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	s.retire(img)
	s.sweepRetired(time.Now().Add(10 * time.Minute))
	s.pendingMu.Lock()
	pending := len(s.pending)
	s.pendingMu.Unlock()
	if pending != 1 {
		t.Fatalf("failed delete must requeue, pending=%d", pending)
	}
	s.sweepRetired(time.Now().Add(20 * time.Minute))
	if _, deleted := cdn.counts(); deleted != 1 {
		t.Fatalf("retried delete deleted=%d, want 1", deleted)
	}
}

// Poisoned price feed entries never enter the cache.
func TestWave1PriceFeedValidation(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	s.feed.store(Quote{Symbol: "bad", Price: -5, UpdatedAt: time.Now()})
	if _, ok := s.feed.cached("bad"); ok {
		t.Fatal("negative price entered cache")
	}
	s.feed.store(Quote{Symbol: "bad2", Price: 10, Label: strings.Repeat("x", 201)})
	if _, ok := s.feed.cached("bad2"); ok {
		t.Fatal("oversized label entered cache")
	}
}
