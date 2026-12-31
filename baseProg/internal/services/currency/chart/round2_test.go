package chart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baseprog/internal/platform/traffic"
)

// realCurrencyReply builds the exact svc.v1.currency.symbol shape:
// zone-less updated_at wall clock, freshness only in
// effective_updated_at/age_seconds/stale.
func realCurrencyReply(ageSeconds *int64, stale bool, effective time.Time) []byte {
	now := time.Now().UTC()
	m := map[string]any{
		"symbol": "usd", "label": "Dollar", "price": 2.0, "currency": "USD",
		"sample_size": 1, "updated_at": now.Format("2006-01-02 15:04:05"),
		"age_seconds": ageSeconds, "stale": stale, "quality": "", "degraded": false,
		"effective_updated_at": "",
	}
	if !effective.IsZero() {
		m["effective_updated_at"] = effective.UTC().Format(time.RFC3339)
	}
	b, _ := json.Marshal(m)
	return b
}

func round2Service(t *testing.T, reply []byte) (*Service, *fakeCDN) {
	t.Helper()
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	s.feed.request = func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject == subjectCurrencyHistory {
			return []byte(`{"history":[{"close":1},{"close":2}]}`), nil
		}
		return reply, nil
	}
	return s, cdn
}

// C-P1-05 round 2: a fresh 5-second price in the real currency
// shape is fresh, with price_at and price_age_seconds, and the
// custom variant is then served from cache instead of re-rendering
// every request.
func TestRound2FetchRealShapeFresh(t *testing.T) {
	age := int64(5)
	s, _ := round2Service(t, realCurrencyReply(&age, false, time.Now().Add(-5*time.Second)))
	ctx := traffic.WithOwner(context.Background(), "proj-a", "k1")
	raw, err := s.get(ctx, []byte(`{"symbol":"usd","currency":"USD","lang":"en","title":"My Dollar"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp getResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Stale {
		t.Fatalf("fresh 5s price labelled stale: %s", raw)
	}
	if resp.PriceAt.IsZero() || time.Since(resp.PriceAt) < 3*time.Second || time.Since(resp.PriceAt) > 10*time.Second {
		t.Fatalf("price_at wrong: %v (%s)", resp.PriceAt, raw)
	}
	if resp.PriceAgeSeconds == nil || *resp.PriceAgeSeconds < 3 || *resp.PriceAgeSeconds > 10 {
		t.Fatalf("price_age_seconds wrong: %v (%s)", resp.PriceAgeSeconds, raw)
	}
	raw2, err := s.get(ctx, []byte(`{"symbol":"usd","currency":"USD","lang":"en","title":"My Dollar"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp2 getResponse
	json.Unmarshal(raw2, &resp2)
	if !resp2.Cached || resp2.FileID != resp.FileID {
		t.Fatalf("second custom request re-rendered: %s", raw2)
	}
}

// Stale, future, unknown and negative-age prices are all stale;
// none is restamped fresh and none invents an age.
func TestRound2FetchStaleFutureUnknown(t *testing.T) {
	staleAge := int64(3600)
	negAge := int64(-5)
	cases := []struct {
		name  string
		reply []byte
	}{
		{"stale", realCurrencyReply(&staleAge, true, time.Now().Add(-time.Hour))},
		{"future", realCurrencyReply(nil, false, time.Now().Add(time.Hour))},
		{"unknown", realCurrencyReply(nil, true, time.Time{})},
		{"negative age", realCurrencyReply(&negAge, false, time.Time{})},
		{"flag stale but young", realCurrencyReply(&[]int64{5}[0], true, time.Now().Add(-5*time.Second))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := round2Service(t, tc.reply)
			ctx := traffic.WithOwner(context.Background(), "proj-a", "k1")
			raw, err := s.get(ctx, []byte(`{"symbol":"usd","currency":"USD","lang":"en","title":"T"}`))
			if err != nil {
				t.Fatal(err)
			}
			var resp getResponse
			json.Unmarshal(raw, &resp)
			if !resp.Stale {
				t.Fatalf("%s price not stale: %s", tc.name, raw)
			}
			if tc.name == "future" && resp.PriceAgeSeconds != nil {
				t.Fatalf("future price invented age %d", *resp.PriceAgeSeconds)
			}
			if tc.name == "stale" && (resp.PriceAgeSeconds == nil || *resp.PriceAgeSeconds < 3500) {
				t.Fatalf("stale price age wrong: %s", raw)
			}
		})
	}
}

// The event path reads the same real freshness: occurred_at is
// publish time and must not freshen a stale price.
func TestRound2EventStaleNotFreshened(t *testing.T) {
	bus := newFakeBus()
	f := newPriceFeed(nil, time.Second)
	if _, err := f.subscribe(bus.subscribe); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	ev, _ := json.Marshal(map[string]any{
		"symbol": "usd", "label": "Dollar", "price": 100.0, "previous_price": 99.0,
		"currency": "IRT", "occurred_at": now,
		"updated_at":           now.Format("2006-01-02 15:04:05"),
		"effective_updated_at": now.Add(-time.Hour).Format(time.RFC3339),
		"age_seconds":          3600, "stale": true,
		"history": []Candle{{Close: 99}, {Close: 100}},
	})
	bus.handler(ev)
	q, ok := f.cached("usd")
	if !ok || !q.Stale || time.Since(q.UpdatedAt) < 50*time.Minute {
		t.Fatalf("event quote freshened: %+v", q)
	}
}

// P2-13: recordErr after invalidate does not resurrect the entry.
func TestRound2RecordErrAfterInvalidate(t *testing.T) {
	cdn := &fakeCDN{}
	s, _ := newTestService(t, cdn, nil)
	v := variant{symbol: "usd"}
	s.reg.mu.Lock()
	e, _ := s.reg.entryLockedCapped(v)
	s.reg.mu.Unlock()
	s.reg.forget("usd")
	s.recordErr(job{v: v, done: make(chan struct{}), entry: e}, errors.New("render boom"))
	s.reg.mu.Lock()
	_, present := s.reg.entries["usd"]
	s.reg.mu.Unlock()
	if present {
		t.Fatal("recordErr resurrected invalidated entry")
	}
	if len(s.reg.stats()) != 0 || len(s.reg.hotSet(10)) != 0 {
		t.Fatal("stats/hot set report resurrected entry")
	}
	if e.lastErr == nil {
		t.Fatal("waiting caller entry must still carry the error")
	}
}

// C-P1-09 in chart: the warmer never returns the token, including
// the request-construction error and a description echoing it.
func TestRound2WarmTokenMasked(t *testing.T) {
	w := newWarmer("https://api.telegram.org", "fake\x01token-secret", "1", time.Second)
	if w == nil {
		t.Fatal("warmer nil")
	}
	err := w.warm(context.Background(), "https://cdn.test/x.png", "cap")
	if err == nil || strings.Contains(err.Error(), "token-secret") || strings.Contains(err.Error(), "fake") {
		t.Fatalf("construction error leaked token: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Write([]byte(`{"ok":false,"description":"bad token fake-token-secret"}`))
	}))
	defer srv.Close()
	w2 := newWarmer(srv.URL, "fake-token-secret", "1", time.Second)
	err = w2.warm(context.Background(), "https://cdn.test/x.png", "cap")
	if err == nil || strings.Contains(err.Error(), "fake-token-secret") {
		t.Fatalf("description leaked token: %v", err)
	}
}

// failingTrafficStore makes every Record fail.
type failingTrafficStore struct{}

func (failingTrafficStore) Create(context.Context, traffic.Report) (traffic.Report, bool, error) {
	return traffic.Report{}, false, errors.New("traffic store down")
}
func (failingTrafficStore) Get(context.Context, string) (traffic.Report, bool, error) {
	return traffic.Report{}, false, nil
}
func (failingTrafficStore) Update(context.Context, traffic.Report) error { return nil }
func (failingTrafficStore) Pending(context.Context, int) ([]traffic.Report, error) {
	return nil, nil
}
func (failingTrafficStore) ListByOwner(context.Context, string, int) ([]traffic.Report, error) {
	return nil, nil
}

// Warm/icon legs are recorded on failure outcomes too, with both
// warm legs; a Record failure is explicit in the log and does not
// change the chart outcome (best-effort, stated behaviour).
func TestRound2WarmIconTrafficLegs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Write([]byte(`{"ok":false,"description":"nope"}`))
	}))
	defer srv.Close()
	mem := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(mem)
	w := newWarmer(srv.URL, "fake-token", "1", time.Second)
	w.traffic = rec
	if err := w.warm(context.Background(), "https://cdn.test/x.png", "cap"); err == nil {
		t.Fatal("warm failure expected")
	}
	reports, err := mem.ListByOwner(context.Background(), traffic.PlatformOwner, 10)
	if err != nil || len(reports) != 1 {
		t.Fatalf("warm reports = %v %v", reports, err)
	}
	legs := map[traffic.Leg]int64{}
	for _, l := range reports[0].Legs {
		legs[l.Leg] = l.Bytes
	}
	if legs[traffic.LegExternalUpload] == 0 || legs[traffic.LegExternalDownload] == 0 {
		t.Fatalf("warm legs missing on failure: %+v", reports[0].Legs)
	}
	// Record failure: warm outcome unchanged (still the telegram error).
	w.traffic = traffic.NewRecorder(failingTrafficStore{})
	w.tokens = 20
	if err := w.warm(context.Background(), "https://cdn.test/x.png", "cap"); err == nil ||
		!strings.Contains(err.Error(), "nope") {
		t.Fatalf("record failure changed warm outcome: %v", err)
	}

	// Icon: unusable content still records the download leg.
	iconSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/html")
		rw.Write([]byte("<html>not an icon</html>"))
	}))
	defer iconSrv.Close()
	store := newTestIconStore(writeIconTable(t, "icons:\n  usd: "+iconSrv.URL+"/usd\n"), time.Second)
	mem2 := traffic.NewMemoryStore()
	rec2 := traffic.NewRecorder(mem2)
	store.traffic = rec2
	if uri := store.dataURI(context.Background(), "usd"); uri != "" {
		t.Fatalf("html icon accepted: %q", uri)
	}
	reports, err = mem2.ListByOwner(context.Background(), traffic.PlatformOwner, 10)
	if err != nil || len(reports) != 1 || len(reports[0].Legs) != 1 ||
		reports[0].Legs[0].Leg != traffic.LegExternalDownload || reports[0].Legs[0].Bytes == 0 {
		t.Fatalf("icon failure leg missing: %v %v", reports, err)
	}
	// Icon record failure: icon still returned.
	pngSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "image/png")
		rw.Write(onePixelPNG)
	}))
	defer pngSrv.Close()
	store2 := newTestIconStore(writeIconTable(t, "icons:\n  usd: "+pngSrv.URL+"/usd\n"), time.Second)
	store2.traffic = traffic.NewRecorder(failingTrafficStore{})
	if uri := store2.dataURI(context.Background(), "usd"); !strings.HasPrefix(uri, "data:image/png") {
		t.Fatalf("record failure broke icon: %q", fmt.Sprint(uri))
	}
}
