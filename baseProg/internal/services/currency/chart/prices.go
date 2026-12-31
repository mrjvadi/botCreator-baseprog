package chart

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"baseprog/internal/core"
)

// Subscriber/Publisher/Requester are the three NATS handles this service
// needs, declared as function types and injected by main.go — the same
// convention every other service here follows (currency.Publisher,
// telegram.Subscriber), so nothing in this package ever touches
// *nats.Conn. Any of them may be nil: without a subscriber the feed is
// request-only, without a requester it is event-only, without a publisher
// no update events go out. All three nil is still a working service for
// whatever is already cached.
type (
	Publisher  func(subject string, data []byte)
	Subscriber func(subject string, handler func(data []byte)) (unsubscribe func(), err error)
	Requester  func(ctx context.Context, subject string, data []byte) ([]byte, error)
)

// The currency service's subjects this one consumes. price_changed.v1 is
// the consumer-facing event (canonical symbols, no provider identity) and
// it already carries a week of OHLC candles, which is exactly what a chart
// needs — so in steady state this service draws from the event stream
// alone and never has to ask anyone anything.
const (
	subjectCurrencyPriceChangedV1 = "currency.symbol.price_changed.v1"
	subjectCurrencySymbol         = "svc.v1.currency.symbol"
	subjectCurrencyHistory        = "svc.v1.currency.history"
)

// historyWindow is what the request fallback asks for when a symbol hasn't
// come through on the event stream yet: the same 7 days × 7 candles/day
// the event itself carries, so a chart looks identical no matter which of
// the two paths produced its data.
const (
	historyDays    = 7
	historyCandles = 49
)

// priceFeed is this service's own view of current prices. It is a cache
// fed by subscription, with a request fallback for anything the stream
// hasn't mentioned yet (a rarely-traded symbol can go a long while between
// price changes, and a chart request must not have to wait for one).
type priceFeed struct {
	request Requester
	timeout time.Duration

	mu     sync.RWMutex
	quotes map[string]Quote
}

func newPriceFeed(request Requester, timeout time.Duration) *priceFeed {
	return &priceFeed{request: request, timeout: timeout, quotes: make(map[string]Quote)}
}

// normalizeSymbol is the one place a caller-supplied symbol is folded, so
// "USD", "usd" and " usd " are one cache entry and not three.
func normalizeSymbol(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// subscribe wires the feed to the currency event stream. A nil subscriber
// (no NATS in this process) is not an error: the feed just falls back to
// requests for everything. The returned unsubscribe is nil in that case.
func (f *priceFeed) subscribe(sub Subscriber) (func(), error) {
	if sub == nil {
		return nil, nil
	}
	return sub(subjectCurrencyPriceChangedV1, func(data []byte) {
		var ev struct {
			Symbol             string    `json:"symbol"`
			Label              string    `json:"label"`
			Price              float64   `json:"price"`
			PreviousPrice      float64   `json:"previous_price"`
			Currency           string    `json:"currency"`
			OccurredAt         time.Time `json:"occurred_at"`
			EffectiveUpdatedAt string    `json:"effective_updated_at"`
			AgeSeconds         *int64    `json:"age_seconds"`
			Stale              bool      `json:"stale"`
			History            []Candle  `json:"history"`
		}
		if err := json.Unmarshal(data, &ev); err != nil || ev.Symbol == "" {
			return
		}
		if !validQuote(ev.Price, ev.Label, ev.History) {
			return
		}
		// Freshness is currency's real verdict, not occurred_at
		// (publish time): a stale price republished now is stale.
		priceAt, age, stale := resolveFreshness(ev.EffectiveUpdatedAt, ev.AgeSeconds, ev.Stale, time.Now())
		q := Quote{
			Symbol:        normalizeSymbol(ev.Symbol),
			Label:         ev.Label,
			Price:         ev.Price,
			PreviousPrice: ev.PreviousPrice,
			Currency:      ev.Currency,
			UpdatedAt:     priceAt,
			AgeSeconds:    age,
			Stale:         stale,
			History:       ev.History,
		}
		f.store(q)
	})
}

// store replaces the cached quote for one symbol. History is only
// overwritten when the incoming event actually carries some: the currency
// service omits the array entirely when its own history store is
// unavailable, and dropping a good chart's data because of one such event
// would blank the picture for no reason.
// validQuote rejects a poisoned price feed entry: non-finite or
// non-positive price, oversized label/history, invalid candles.
func validQuote(price float64, label string, history []Candle) bool {
	if price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return false
	}
	if len([]rune(label)) > 200 || len(history) > 200 {
		return false
	}
	for _, c := range history {
		for _, v := range []float64{c.Open, c.High, c.Low, c.Close} {
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return false
			}
		}
	}
	return true
}

const maxCachedQuotes = 4096

func (f *priceFeed) store(q Quote) {
	if !validQuote(q.Price, q.Label, q.History) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.quotes[q.Symbol]; !exists && len(f.quotes) >= maxCachedQuotes {
		var oldest string
		var oldestAt time.Time
		for sym, old := range f.quotes {
			if oldest == "" || old.UpdatedAt.Before(oldestAt) {
				oldest, oldestAt = sym, old.UpdatedAt
			}
		}
		delete(f.quotes, oldest)
	}
	if len(q.History) == 0 {
		if prev, ok := f.quotes[q.Symbol]; ok {
			q.History = prev.History
		}
	}
	f.quotes[q.Symbol] = q
}

// cached returns what the event stream has already told us, without
// asking anyone. Used by the refresher's "has the price actually moved?"
// check, which must never turn into a burst of requests.
func (f *priceFeed) cached(symbol string) (Quote, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	q, ok := f.quotes[normalizeSymbol(symbol)]
	return q, ok
}

// symbols lists every symbol the feed currently knows a price for.
func (f *priceFeed) symbols() []string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]string, 0, len(f.quotes))
	for s := range f.quotes {
		out = append(out, s)
	}
	return out
}

// quote returns a usable quote for symbol: the streamed one when it exists
// and already carries history, otherwise a direct query to the currency
// service. A streamed quote with no history still goes to the request path
// — for the history alone — because a chart with nothing to draw is the
// one case worth paying a round trip for.
func (f *priceFeed) quote(ctx context.Context, v variant) (Quote, error) {
	symbol := normalizeSymbol(v.symbol)
	if symbol == "" {
		return Quote{}, fmt.Errorf("%w: missing \"symbol\"", core.ErrBadRequest)
	}
	// The push-fed cache only ever holds the symbol's own default
	// currency and Persian label, so it can only answer for the default
	// variant. Anything else is a live lookup — which is the honest cost
	// of asking for a card in a unit or a language nothing is streaming.
	if v.isDefault() {
		if q, ok := f.cached(symbol); ok && len(q.History) >= 2 {
			return q, nil
		}
	}
	if f.request == nil {
		if q, ok := f.cached(symbol); ok && v.isDefault() {
			return q, nil // no way to enrich it; a flat-line chart beats no answer
		}
		return Quote{}, fmt.Errorf("%w: no price for %q", core.ErrNotFound, symbol)
	}
	q, err := f.fetch(ctx, v)
	if err != nil {
		if cached, ok := f.cached(symbol); ok && v.isDefault() {
			return cached, nil // stale but real; better than failing the render
		}
		return Quote{}, err
	}
	// Only the default variant belongs in the push-fed cache: storing a
	// dollar-priced or English-labelled card there would hand the next
	// caller who asked for the default one someone else's rendering.
	if v.isDefault() {
		f.store(q)
	}
	return q, nil
}

// fetch queries the currency service over NATS: one call for the current
// price and one for the candles. The history call is best-effort — a
// symbol whose history store is empty still gets a card with its price on
// it, just without a line.
func (f *priceFeed) fetch(ctx context.Context, v variant) (Quote, error) {
	symbol := normalizeSymbol(v.symbol)
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	// currency and lang are omitted when empty so the request stays
	// byte-identical to the one this service has always sent for a
	// default card.
	body := map[string]any{"symbol": symbol}
	if v.currency != "" {
		body["currency"] = v.currency
	}
	if v.lang != "" {
		body["lang"] = v.lang
	}
	req, err := json.Marshal(body)
	if err != nil {
		return Quote{}, err
	}
	raw, err := f.request(ctx, subjectCurrencySymbol, req)
	if err != nil {
		return Quote{}, fmt.Errorf("chart: price lookup for %q: %w", symbol, err)
	}
	// updated_at is a bare zone-less wall clock ("2026-09-17
	// 00:00:00"), never an instant, and is not used for freshness.
	// Currency's real freshness is effective_updated_at (RFC3339
	// UTC) plus age_seconds (null = unknown) plus stale; chart
	// reads exactly that shape (C-P1-05 round 2).
	var sym struct {
		Symbol             string  `json:"symbol"`
		Label              string  `json:"label"`
		Price              float64 `json:"price"`
		Currency           string  `json:"currency"`
		UpdatedAt          string  `json:"updated_at"`
		EffectiveUpdatedAt string  `json:"effective_updated_at"`
		AgeSeconds         *int64  `json:"age_seconds"`
		Stale              bool    `json:"stale"`
	}
	if err := json.Unmarshal(raw, &sym); err != nil {
		return Quote{}, fmt.Errorf("chart: price lookup for %q: %w", symbol, err)
	}
	if sym.Symbol == "" {
		return Quote{}, fmt.Errorf("%w: unknown symbol %q", core.ErrNotFound, symbol)
	}
	if !validQuote(sym.Price, sym.Label, nil) {
		return Quote{}, fmt.Errorf("%w: invalid price for %q", core.ErrNotFound, symbol)
	}

	label := sym.Label
	if v.title != "" {
		// The caller (this bot's own DisplayName resolution, today) has
		// already decided what to call this symbol for the reader it is
		// answering — in whatever language that reader's message is in.
		// Overriding here is what stops the chart from independently
		// asking the currency service's catalog for a name of its own:
		// that catalog carries a real alias for only a fraction of its
		// ~6,000 crypto symbols in any language but Persian, so a card
		// asked for in English inconsistently came back Persian —
		// correct for a symbol the catalog happens to have an English
		// alias for, wrong for the rest, with no way for a reader to
		// know which they'd get. Trusting the caller's own name instead
		// makes the chart agree with the message it sits under by
		// construction, which is the property "consistent" actually
		// means here — not "always translated", which nothing short of
		// translating the whole catalog could promise.
		label = v.title
	}
	priceAt, age, stale := resolveFreshness(sym.EffectiveUpdatedAt, sym.AgeSeconds, sym.Stale, time.Now())
	q := Quote{
		Symbol:     normalizeSymbol(sym.Symbol),
		Label:      label,
		Price:      sym.Price,
		Currency:   sym.Currency,
		UpdatedAt:  priceAt,
		AgeSeconds: age,
		Stale:      stale,
	}
	// The currency service's history endpoint takes no currency parameter
	// at all — it always answers in the symbol's native unit — so history
	// is always fetched in that unit, then scaled to match when a
	// different one was requested.
	//
	// Scaling by one constant is not the approximation it looks like for
	// the two things a chart actually needs: the line's shape and the
	// percentage badge are both ratios between candles, and a uniform
	// scale factor cancels out of every ratio exactly — (a·k − b·k)/(b·k)
	// equals (a−b)/b for any k. What IS approximate is the absolute price
	// an old candle is labelled with, which uses today's conversion rate
	// throughout instead of that day's real one — the same trade every
	// "chart this in another currency" feature makes, because a platform
	// this size does not keep a full exchange-rate history to do
	// otherwise. That is a world apart from the bug this replaced: a
	// request converted to dollars used to plot a current price of
	// 81,103 against "history" still in Toman — 18.7 BILLION — which is
	// not an approximation of anything, it is two different scales on one
	// line, and it read as a -100% collapse because that is what it
	// mathematically was.
	//
	// The scale factor comes from the history itself — today's price
	// divided by the most recent candle's close — rather than a second
	// request for the native price: one more round trip per render for a
	// number this method already has a good stand-in for.
	history := f.fetchHistory(ctx, q.Symbol)
	if v.currency != "" && len(history) > 0 {
		if last := history[len(history)-1].Close; last > 0 && q.Price > 0 {
			scale := q.Price / last
			for i := range history {
				history[i].Open *= scale
				history[i].High *= scale
				history[i].Low *= scale
				history[i].Close *= scale
			}
		} else {
			history = nil // nothing safe to scale against
		}
	}
	q.History = history

	// The /symbol endpoint has no previous-price field, so rather than
	// invent one, take the oldest candle's close: that is what the chart
	// draws its line from anyway, so the percentage on the card and the
	// shape of the line always describe the same movement. Taken after
	// scaling, so it is already in whatever currency q.Price is in.
	if len(q.History) > 0 {
		q.PreviousPrice = q.History[0].Close
	}
	return q, nil
}

// resolveFreshness turns currency's real freshness fields into
// price_at/age/stale. Rules: age_seconds (when present and >= 0)
// anchors price_at at now-age; effective_updated_at must agree
// with it (within 2 minutes) or the quote is invalid-stale; with
// no age, a parseable effective instant in the past anchors it; a
// future instant, a negative age, an unparseable effective stamp
// with no age, or no freshness fields at all is stale with no
// guessed age. Currency's own stale=true always wins, and age
// beyond the 5-minute cap is stale even if the flag says otherwise.
func resolveFreshness(effective string, age *int64, stale bool, now time.Time) (time.Time, *int64, bool) {
	now = now.UTC()
	eff := parseQuoteTime(effective)
	if age != nil {
		if *age < 0 {
			return time.Time{}, nil, true
		}
		priceAt := now.Add(-time.Duration(*age) * time.Second)
		if effective != "" {
			if eff.IsZero() || eff.After(now) || eff.Sub(priceAt) > 2*time.Minute || priceAt.Sub(eff) > 2*time.Minute {
				return priceAt, age, true
			}
		}
		return priceAt, age, stale || *age > int64(maxPriceAge/time.Second)
	}
	if !eff.IsZero() {
		if eff.After(now) {
			return eff, nil, true
		}
		computed := int64(now.Sub(eff).Seconds())
		return eff, &computed, stale || computed > int64(maxPriceAge/time.Second)
	}
	return time.Time{}, nil, true
}

// parseQuoteTime accepts only a real instant. A zone-less wall clock is
// left as the zero time on purpose rather than guessed at: the card would
// then print a time labelled UTC that is off by however far the producing
// upstream's zone happens to be, and a stamp that is quietly wrong is
// worse than one that says when the chart was drawn (which is what
// cardFor falls back to). The event path is unaffected — its occurred_at
// is a proper RFC3339 instant.
func parseQuoteTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func (f *priceFeed) fetchHistory(ctx context.Context, symbol string) []Candle {
	req, err := json.Marshal(map[string]any{"symbol": symbol, "days": historyDays, "candles": historyCandles})
	if err != nil {
		return nil
	}
	raw, err := f.request(ctx, subjectCurrencyHistory, req)
	if err != nil {
		log.Printf("chart: history for %s unavailable (%v) — drawing price only", symbol, err)
		return nil
	}
	var body struct {
		History []Candle `json:"history"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil
	}
	if len(body.History) > 200 {
		body.History = body.History[len(body.History)-200:]
	}
	for _, c := range body.History {
		if !validQuote(1, "", []Candle{c}) {
			return nil
		}
	}
	return body.History
}
