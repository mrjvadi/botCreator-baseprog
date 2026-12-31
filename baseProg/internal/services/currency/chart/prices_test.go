package chart

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"baseprog/internal/core"
)

// fakeBus records every request and answers from a scripted table, so the
// fallback path can be tested without a currency service or a NATS server.
type fakeBus struct {
	mu       sync.Mutex
	handler  func(data []byte)
	requests []string
	replies  map[string][]byte
	errs     map[string]error
}

func newFakeBus() *fakeBus {
	return &fakeBus{replies: map[string][]byte{}, errs: map[string]error{}}
}

func (b *fakeBus) subscribe(subject string, handler func(data []byte)) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if subject != subjectCurrencyPriceChangedV1 {
		return nil, errors.New("unexpected subject " + subject)
	}
	b.handler = handler
	return func() {}, nil
}

func (b *fakeBus) request(ctx context.Context, subject string, data []byte) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.requests = append(b.requests, subject)
	if err := b.errs[subject]; err != nil {
		return nil, err
	}
	reply, ok := b.replies[subject]
	if !ok {
		return nil, errors.New("no reply scripted for " + subject)
	}
	return reply, nil
}

func (b *fakeBus) requestCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.requests)
}

// TestFeed_LearnsPricesFromTheEventStream: in steady state this service
// asks nobody for anything — the currency event already carries the price
// and a week of candles, which is exactly what a chart needs.
func TestFeed_LearnsPricesFromTheEventStream(t *testing.T) {
	bus := newFakeBus()
	f := newPriceFeed(bus.request, time.Second)
	if _, err := f.subscribe(bus.subscribe); err != nil {
		t.Fatal(err)
	}

	occurred := time.Now().UTC().Truncate(time.Second)
	ev, _ := json.Marshal(map[string]any{
		"symbol":         "USD", // the stream's casing must not create a second entry
		"label":          "دلار آمریکا",
		"price":          98000.0,
		"previous_price": 97000.0,
		"currency":       "IRT",
		"occurred_at":    occurred,
		"history": []Candle{
			{Time: occurred.Add(-2 * time.Hour), Close: 97000},
			{Time: occurred.Add(-time.Hour), Close: 97500},
		},
	})
	bus.handler(ev)

	q, err := f.quote(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatal(err)
	}
	if q.Symbol != "usd" || q.Price != 98000 || q.PreviousPrice != 97000 || q.Currency != "IRT" {
		t.Errorf("got %+v, want the streamed values under a lowercased symbol", q)
	}
	if len(q.History) != 2 {
		t.Errorf("got %d candles, want the 2 the event carried", len(q.History))
	}
	if n := bus.requestCount(); n != 0 {
		t.Errorf("made %d requests, want 0 — the event stream already had everything", n)
	}
}

// TestFeed_MalformedEventsAreIgnored: a bad message on a shared subject
// must not be able to poison the cache or panic the subscriber.
func TestFeed_MalformedEventsAreIgnored(t *testing.T) {
	bus := newFakeBus()
	f := newPriceFeed(nil, time.Second)
	if _, err := f.subscribe(bus.subscribe); err != nil {
		t.Fatal(err)
	}
	bus.handler([]byte(`not json`))
	bus.handler([]byte(`{"price": 1}`)) // no symbol
	if got := f.symbols(); len(got) != 0 {
		t.Errorf("cached %v from malformed events, want nothing", got)
	}
}

// TestFeed_HistorylessEventKeepsTheHistoryItAlreadyHad: the currency
// service omits the array when its own history store is down, and dropping
// a good chart's data over that would blank the picture for no reason.
func TestFeed_HistorylessEventKeepsTheHistoryItAlreadyHad(t *testing.T) {
	bus := newFakeBus()
	f := newPriceFeed(nil, time.Second)
	if _, err := f.subscribe(bus.subscribe); err != nil {
		t.Fatal(err)
	}
	withHistory, _ := json.Marshal(map[string]any{
		"symbol": "usd", "price": 100.0,
		"history": []Candle{{Close: 98}, {Close: 99}},
	})
	bus.handler(withHistory)
	without, _ := json.Marshal(map[string]any{"symbol": "usd", "price": 105.0})
	bus.handler(without)

	q, _ := f.cached("usd")
	if q.Price != 105 {
		t.Errorf("price = %v, want the newer 105", q.Price)
	}
	if len(q.History) != 2 {
		t.Errorf("got %d candles, want the 2 kept from the earlier event", len(q.History))
	}
}

// TestFeed_FallsBackToQueryingCurrency covers a symbol the stream hasn't
// mentioned yet — a rarely-traded one can go a long while between price
// changes, and a chart request must not have to wait for one.
func TestFeed_FallsBackToQueryingCurrency(t *testing.T) {
	bus := newFakeBus()
	bus.replies[subjectCurrencySymbol] = []byte(`{"symbol":"eur","label":"یورو","price":105000,"currency":"IRT","updated_at":"2026-09-18T10:00:00Z"}`)
	bus.replies[subjectCurrencyHistory] = []byte(`{"symbol":"eur","count":2,"history":[{"close":104000},{"close":104500}]}`)

	f := newPriceFeed(bus.request, time.Second)
	q, err := f.quote(context.Background(), variant{symbol: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	if q.Symbol != "eur" || q.Price != 105000 || q.Currency != "IRT" {
		t.Errorf("got %+v, want the queried values", q)
	}
	if len(q.History) != 2 {
		t.Errorf("got %d candles, want 2", len(q.History))
	}
	// /symbol has no previous-price field, so the oldest candle stands in —
	// the same number the chart's line starts from, so the percentage on
	// the card and the shape of the line always describe one movement.
	if q.PreviousPrice != 104000 {
		t.Errorf("previous price = %v, want the oldest candle's close", q.PreviousPrice)
	}
	// And it is cached afterwards: a second call costs nothing.
	before := bus.requestCount()
	if _, err := f.quote(context.Background(), variant{symbol: "eur"}); err != nil {
		t.Fatal(err)
	}
	if bus.requestCount() != before {
		t.Error("the second lookup should have come from the cache")
	}
}

// TestFeed_HistoryFailureStillYieldsAPrice: a symbol whose history is
// empty gets a card with its number on it, just without a line.
func TestFeed_HistoryFailureStillYieldsAPrice(t *testing.T) {
	bus := newFakeBus()
	bus.replies[subjectCurrencySymbol] = []byte(`{"symbol":"eur","price":105000,"currency":"IRT"}`)
	bus.errs[subjectCurrencyHistory] = errors.New("mongo down")

	f := newPriceFeed(bus.request, time.Second)
	q, err := f.quote(context.Background(), variant{symbol: "eur"})
	if err != nil {
		t.Fatalf("history being unavailable must not fail the lookup: %v", err)
	}
	if q.Price != 105000 || len(q.History) != 0 {
		t.Errorf("got %+v, want the price with no candles", q)
	}
}

// TestFeed_UnknownSymbolAndNoTransport are the two not-found shapes.
func TestFeed_UnknownSymbolAndNoTransport(t *testing.T) {
	bus := newFakeBus()
	bus.replies[subjectCurrencySymbol] = []byte(`{}`) // currency answered, with nothing
	f := newPriceFeed(bus.request, time.Second)
	if _, err := f.quote(context.Background(), variant{symbol: "nope"}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("got %v, want core.ErrNotFound", err)
	}

	offline := newPriceFeed(nil, time.Second)
	if _, err := offline.quote(context.Background(), variant{symbol: "usd"}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("got %v, want core.ErrNotFound with no way to ask", err)
	}
	if _, err := offline.quote(context.Background(), variant{symbol: " "}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("got %v, want core.ErrBadRequest for an empty symbol", err)
	}
}

// TestFeed_StaleCacheBeatsAFailedQuery: when currency is unreachable, a
// price we already know is a better answer than an error.
func TestFeed_StaleCacheBeatsAFailedQuery(t *testing.T) {
	bus := newFakeBus()
	bus.errs[subjectCurrencySymbol] = errors.New("nats timeout")
	f := newPriceFeed(bus.request, time.Second)
	f.store(Quote{Symbol: "usd", Price: 98000, Currency: "IRT"}) // no history, so quote() takes the request path

	q, err := f.quote(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatalf("got %v, want the stale cached quote", err)
	}
	if q.Price != 98000 {
		t.Errorf("got %v, want the cached 98000", q.Price)
	}
}

// TestFeed_SubscribeWithoutNATSIsNotAnError — an API-only or NATS-less
// process still runs, it just queries for everything.
func TestFeed_SubscribeWithoutNATSIsNotAnError(t *testing.T) {
	f := newPriceFeed(nil, time.Second)
	unsub, err := f.subscribe(nil)
	if err != nil {
		t.Errorf("got %v, want no error", err)
	}
	if unsub != nil {
		t.Error("got an unsubscribe func with no subscriber, want nil")
	}
}

// TestFeed_WallClockUpdatedAtDoesNotFailTheLookup reproduces a failure
// seen live against the real currency service: /symbol answers with
// "updated_at":"2026-09-17 00:00:00" — a zone-less wall clock, not an
// instant — and decoding that into a time.Time failed the entire price
// lookup, so every chart request returned an error over a field only used
// for a footer.
func TestFeed_WallClockUpdatedAtDoesNotFailTheLookup(t *testing.T) {
	bus := newFakeBus()
	bus.replies[subjectCurrencySymbol] = []byte(`{"symbol":"usd","label":"دلار آمریکا","price":98000,"currency":"IRT","updated_at":"2026-09-17 00:00:00"}`)
	bus.replies[subjectCurrencyHistory] = []byte(`{"history":[{"close":97000},{"close":97500}]}`)

	f := newPriceFeed(bus.request, time.Second)
	q, err := f.quote(context.Background(), variant{symbol: "usd"})
	if err != nil {
		t.Fatalf("a wall-clock timestamp must not fail the lookup: %v", err)
	}
	if q.Price != 98000 || q.Currency != "IRT" {
		t.Errorf("got %+v, want the price through intact", q)
	}
	// Left as the zero time, not guessed at: the card then stamps when it
	// was drawn instead of printing a time labelled UTC that is off by
	// whatever the producing upstream's zone happens to be.
	if !q.UpdatedAt.IsZero() {
		t.Errorf("UpdatedAt = %v, want the zero time for a zone-less stamp", q.UpdatedAt)
	}
}

func TestParseQuoteTime(t *testing.T) {
	got := parseQuoteTime("2026-09-17T08:30:00Z")
	if got.IsZero() || got.Format(time.RFC3339) != "2026-09-17T08:30:00Z" {
		t.Errorf("got %v, want the RFC3339 instant through", got)
	}
	for _, in := range []string{"", "2026-09-17 00:00:00", "not a time", "17/09/2026"} {
		if !parseQuoteTime(in).IsZero() {
			t.Errorf("parseQuoteTime(%q) should be the zero time", in)
		}
	}
}

// TestFetchTitleOverride is the guard on the actual reported defect: a
// chart asked for in a language the catalog has no alias for came back
// with a Persian title anyway, for some symbols and not others depending
// on pure luck of what happened to be backfilled — a mismatch a reader
// experienced as the chart and the message it sat under "not agreeing",
// or the card looking wrong for no visible reason.
//
// The fix does not depend on the catalog having the right alias at all:
// the caller's own title, once supplied, replaces whatever the currency
// service said outright.
func TestFetchTitleOverride(t *testing.T) {
	reply, _ := json.Marshal(map[string]any{
		"symbol": "bitcoin", "label": "بیت‌کوین", "price": 81000.0, "currency": "USD",
		"updated_at": "2026-09-20 12:00:00",
	})
	request := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		return reply, nil
	}
	feed := newPriceFeed(request, time.Second)

	t.Run("no title keeps the catalog's own label", func(t *testing.T) {
		q, err := feed.fetch(context.Background(), variant{symbol: "bitcoin"})
		if err != nil {
			t.Fatalf("fetch: %v", err)
		}
		if q.Label != "بیت‌کوین" {
			t.Errorf("Label = %q, want the catalog's own", q.Label)
		}
	})

	t.Run("a supplied title replaces it outright", func(t *testing.T) {
		q, err := feed.fetch(context.Background(), variant{symbol: "bitcoin", lang: "en", title: "Bitcoin"})
		if err != nil {
			t.Fatalf("fetch: %v", err)
		}
		if q.Label != "Bitcoin" {
			t.Errorf("Label = %q, want the caller's title Bitcoin — this is what keeps the chart and the message it sits under from disagreeing", q.Label)
		}
	})
}

// TestFetchSendsCurrencyAndLangOnlyWhenSet keeps the default request
// byte-identical to what this service has always sent, so a plain,
// unadorned symbol lookup still lands on the one shared, pre-warmed cache
// entry rather than a request the currency service (or a test fixture
// asserting on the old shape) doesn't recognise.
func TestFetchSendsCurrencyAndLangOnlyWhenSet(t *testing.T) {
	var lastBody map[string]any
	request := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject != subjectCurrencySymbol {
			return json.Marshal(map[string]any{}) // fetchHistory's own request — not what this test checks
		}
		_ = json.Unmarshal(data, &lastBody)
		reply, _ := json.Marshal(map[string]any{"symbol": "usd", "label": "دلار", "price": 1.0, "currency": "IRT"})
		return reply, nil
	}
	feed := newPriceFeed(request, time.Second)

	if _, err := feed.fetch(context.Background(), variant{symbol: "usd"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if _, ok := lastBody["currency"]; ok {
		t.Errorf("request body = %v, want no currency field for a default request", lastBody)
	}
	if _, ok := lastBody["lang"]; ok {
		t.Errorf("request body = %v, want no lang field for a default request", lastBody)
	}

	if _, err := feed.fetch(context.Background(), variant{symbol: "usd", currency: "USD", lang: "en"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if lastBody["currency"] != "USD" || lastBody["lang"] != "en" {
		t.Errorf("request body = %v, want currency=USD lang=en", lastBody)
	}
}

// TestFetchDefaultCurrencyHistoryIsNotScaled makes sure the scaling this
// service now does for a converted request never touches a plain,
// same-currency one — the history is the currency service's own numbers,
// verbatim.
func TestFetchDefaultCurrencyHistoryIsNotScaled(t *testing.T) {
	symbolReply, _ := json.Marshal(map[string]any{
		"symbol": "bitcoin", "label": "Bitcoin", "price": 18_700_000_000.0, "currency": "IRT",
		"updated_at": "2026-09-20 23:54:00",
	})
	historyReply, _ := json.Marshal(map[string]any{
		"history": []Candle{{Close: 18_737_173_592}},
	})
	request := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject == subjectCurrencyHistory {
			return historyReply, nil
		}
		return symbolReply, nil
	}
	feed := newPriceFeed(request, time.Second)

	q, err := feed.fetch(context.Background(), variant{symbol: "bitcoin"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(q.History) != 1 {
		t.Fatalf("History = %v, want the one scripted candle", q.History)
	}
	if q.History[0].Close != 18_737_173_592 {
		t.Errorf("History[0].Close = %v, want it untouched", q.History[0].Close)
	}
	if q.PreviousPrice != 18_737_173_592 {
		t.Errorf("PreviousPrice = %v, want the candle's close", q.PreviousPrice)
	}
}

// TestFetchDropsHistoryItCannotSafelyScale guards the division: a candle
// history whose most recent close is zero or negative (malformed upstream
// data) must not produce Inf/NaN scaled values — the line is dropped
// instead of drawing something meaningless.
func TestFetchDropsHistoryItCannotSafelyScale(t *testing.T) {
	symbolReply, _ := json.Marshal(map[string]any{
		"symbol": "bitcoin", "label": "Bitcoin", "price": 81103.0, "currency": "USD",
		"updated_at": "2026-09-20 23:54:00",
	})
	historyReply, _ := json.Marshal(map[string]any{
		"history": []Candle{{Close: 0}},
	})
	request := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject == subjectCurrencyHistory {
			return historyReply, nil
		}
		return symbolReply, nil
	}
	feed := newPriceFeed(request, time.Second)

	q, err := feed.fetch(context.Background(), variant{symbol: "bitcoin", currency: "USD"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(q.History) != 0 {
		t.Errorf("History = %v, want it dropped rather than scaled by a zero close", q.History)
	}
}

// TestFetchScalesHistoryForAConvertedCurrency replaces the earlier
// skip-history behaviour: a converted request now gets a chart line, and
// the shape of that line and the percentage badge derived from it must be
// EXACTLY what a native-currency reader sees — a uniform scale factor
// cancels out of every ratio between candles, so nothing about "did this
// move up or down, and by how much" can be changed by which currency the
// card happens to be drawn in.
func TestFetchScalesHistoryForAConvertedCurrency(t *testing.T) {
	symbolReply, _ := json.Marshal(map[string]any{
		"symbol": "bitcoin", "label": "Bitcoin", "price": 81103.0, "currency": "USD",
		"updated_at": "2026-09-20 23:54:00",
	})
	// Native (Toman) history: a candle at 18.5B, the most recent at 18.7B —
	// a real 18.7/18.5 ≈ +1.081% move.
	historyReply, _ := json.Marshal(map[string]any{
		"history": []Candle{{Close: 18_500_000_000}, {Close: 18_737_173_592}},
	})
	request := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
		if subject == subjectCurrencyHistory {
			return historyReply, nil
		}
		return symbolReply, nil
	}
	feed := newPriceFeed(request, time.Second)

	q, err := feed.fetch(context.Background(), variant{symbol: "bitcoin", currency: "USD"})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(q.History) != 2 {
		t.Fatalf("History = %v, want both candles scaled and kept, not dropped", q.History)
	}
	// The most recent candle must land on the real current price — that
	// is the scale factor's anchor point.
	if got := q.History[1].Close; got != 81103.0 {
		t.Errorf("most recent candle = %v, want it to equal the current price 81103", got)
	}
	// The percentage move must be preserved exactly, not just roughly.
	wantPct := (18_737_173_592.0 - 18_500_000_000.0) / 18_500_000_000.0
	gotPct := (q.History[1].Close - q.History[0].Close) / q.History[0].Close
	if diff := gotPct - wantPct; diff > 1e-9 || diff < -1e-9 {
		t.Errorf("pct change = %v, want %v (must survive the currency change exactly)", gotPct, wantPct)
	}
}
