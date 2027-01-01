package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Subscriber lets an agent react to a NATS subject instead of running on
// a timer — structurally identical to telegram's own Subscriber
// (internal/services/telegram/agent.go), declared separately rather than
// imported so services stay decoupled from each other's internals, same
// reasoning as Publisher being declared once per package that needs it.
type Subscriber func(subject string, handler func(data []byte)) (unsubscribe func(), err error)

// symbolChangeAgent is the bridge between the two namespaces: it consumes
// the noisy, raw-keyed internal stream (subjectRawUpdated) and emits one
// clean consumer event per canonical symbol on
// subjectSymbolPriceChangedV1 — no source attribution (a subscriber never
// learns whether a move came from tgju, Wallex, or one of the others), no
// event at all when the symbol's combined price didn't actually move, and
// an explicit "up"/"down" direction. Built because a multi-source symbol
// (tgju + several crypto exchanges) fires one raw batch per underlying
// tick — fine for this service's own agents, wrong for a consumer that
// just wants "did the dollar move, and which way".
//
// A raw key can legitimately back more than one canonical symbol (e.g. a
// Tether/Toman quote could be added as an extra source under "usd" as
// well as "tether" — the exchange-rate blend the user asked about in
// this session, applied by editing the catalog, not this agent), so one
// incoming raw-key change can trigger a recompute for more than one
// symbol.
type symbolChangeAgent struct {
	svc            *Service
	redis          *redis.Client
	subscribe      Subscriber
	publish        Publisher
	reconnectDelay time.Duration

	// failureMu guards lastFailureLog, which samples the aggregate-failure
	// line above — see aggregateFailureLogInterval.
	failureMu      sync.Mutex
	lastFailureLog map[string]time.Time
}

func (a *symbolChangeAgent) Name() string            { return "symbol-change-notifier" }
func (a *symbolChangeAgent) Interval() time.Duration { return a.reconnectDelay }

// Run mirrors telegram's notifyAgent.Run: a persistent subscription, not
// a poll timer — blocks until ctx is cancelled or the subscription
// itself fails, and the Scheduler restarts it after Interval() (the
// reconnect delay) if it ever returns an error.
func (a *symbolChangeAgent) Run(ctx context.Context) error {
	if a.subscribe == nil {
		return fmt.Errorf("currency: NATS unavailable, symbol-change-notifier cannot subscribe")
	}
	unsubscribe, err := a.subscribe(subjectRawUpdated, func(data []byte) {
		a.handleUpdate(ctx, data)
	})
	if err != nil {
		return fmt.Errorf("currency: symbol-change-notifier subscribe: %w", err)
	}
	defer unsubscribe()
	log.Printf("symbol-change-notifier: subscribed to %s", subjectRawUpdated)

	<-ctx.Done()
	return nil
}

// handleUpdate decodes one raw batch, finds every
// canonical symbol it touches, and recomputes+re-emits at most one event
// per affected symbol — never one event per raw key.
func (a *symbolChangeAgent) handleUpdate(ctx context.Context, data []byte) {
	var changed map[string]Quote
	if err := json.Unmarshal(data, &changed); err != nil {
		log.Printf("symbol-change-notifier: decode %s: %v", subjectRawUpdated, err)
		return
	}
	if len(changed) == 0 {
		return
	}
	idx := a.svc.symbolIndexSnapshot()
	for _, sym := range a.affectedSymbols(idx, changed) {
		a.emitIfChanged(ctx, sym)
	}
}

// affectedSymbols uses the reverse key index (direct sources plus
// conversion dependency) so a conversion-only move still emits and a
// batch never scans the whole catalog (B2-P1-03/B2-P1-13).
func (a *symbolChangeAgent) affectedSymbols(idx symbolIndex, changed map[string]Quote) []SymbolRecord {
	seen := map[string]bool{}
	var out []SymbolRecord
	if rev := a.svc.reverseIdx.Load(); rev != nil {
		for key := range changed {
			for _, slug := range (*rev)[key] {
				if seen[slug] {
					continue
				}
				seen[slug] = true
				if sym, ok := idx[slug]; ok {
					out = append(out, sym)
				}
			}
		}
		return out
	}
	for _, sym := range idx {
		for _, src := range sym.Sources {
			if _, ok := changed[src.Key]; ok {
				out = append(out, sym)
				break
			}
		}
	}
	return out
}

// emitIfChanged recomputes sym's combined price (the exact same
// aggregation /symbol itself uses) and publishes an event only if it
// genuinely differs from the last value this agent emitted for sym — a
// symbol seen for the first time (nothing to compare against yet) is
// silently baselined, not announced as a "change".
// emitIfChanged publishes sym's price if it differs from the last one
// published, and reports whether it did.
func (a *symbolChangeAgent) emitIfChanged(ctx context.Context, sym SymbolRecord) bool {
	target := a.svc.resolveTargetCurrency("", sym.DefaultCurrency)
	res, err := a.svc.converter().aggregate(ctx, sym, target)
	if err != nil {
		// Usually genuine and uninteresting — a symbol whose sources
		// haven't been ingested yet reports this on every batch until
		// they are. It is logged anyway, sampled, because the silent
		// version of this return once hid a symbol serving a three-day-old
		// price: every other stage here logs its failures, and this was
		// the one place a symbol could fall out of the pipeline leaving
		// nothing behind to find.
		a.logAggregateFailure(sym.Symbol, err)
		return false
	}
	prev, hadPrev, err := a.lastPrice(ctx, sym.Symbol)
	if err != nil {
		log.Printf("symbol-change-notifier: %s: %v", sym.Symbol, err)
		return false
	}
	if !hadPrev {
		// First observation is recorded in history and baselined,
		// not announced as a change (B2-P1-03).
		a.svc.store.RecordSymbolPrice(ctx, sym.Symbol, res.Price)
		if err := a.setLastPrice(ctx, sym.Symbol, res.Price); err != nil {
			log.Printf("symbol-change-notifier: %s: baseline: %v", sym.Symbol, err)
		}
		return false
	}
	if prev == res.Price {
		return false
	}
	direction := "up"
	if res.Price < prev {
		direction = "down"
	}
	// Record this event's own price before reading history/daily
	// range, so the event's newest candle closes at its own price
	// (checkpoint 92 B-1). Baseline still moves only after a
	// successful publish below; a failed publish retries the same
	// change and re-recording the same price only folds into the
	// same minute candle.
	a.svc.store.RecordSymbolPrice(ctx, sym.Symbol, res.Price)
	dailyMin, dailyMax, haveDailyRange, err := a.svc.store.DailyRange(ctx, sym.Symbol)
	if err != nil {
		log.Printf("symbol-change-notifier: %s: daily range: %v", sym.Symbol, err)
		haveDailyRange = false // publish the price change regardless — the daily range is additive, not required
	}
	since := time.Now().UTC().Add(-eventHistoryDays * 24 * time.Hour)
	history, err := a.svc.store.Candles(ctx, sym.Symbol, since, eventHistoryDays*eventHistoryCandlesPerDay)
	if err != nil {
		// errHistoryUnavailable just means Mongo wasn't configured — same
		// "quietly degrade" behavior as DailyRange, not worth a log line on
		// every single price change. A genuine query error still is.
		if err != errHistoryUnavailable {
			log.Printf("symbol-change-notifier: %s: history: %v", sym.Symbol, err)
		}
		history = nil // publish the price change regardless — history is additive, not required
	}
	// Baseline moves only after a successful publish: a failed
	// publish leaves prev untouched so the next batch retries the
	// same change instead of losing it (B2-P1-03).
	if err := publishSymbolPriceChangedV1(a.publish, sym, res, prev, direction, dailyMin, dailyMax, haveDailyRange, history); err != nil {
		log.Printf("symbol-change-notifier: %s: publish failed, baseline kept: %v", sym.Symbol, err)
		return false
	}
	if err := a.setLastPrice(ctx, sym.Symbol, res.Price); err != nil {
		log.Printf("symbol-change-notifier: %s: baseline: %v", sym.Symbol, err)
		return false
	}
	return true
}

// aggregateFailureLogInterval is how often one symbol's aggregate failure
// is allowed to reach the log. Raw batches arrive several times a second,
// and a symbol with no data yet fails on every one of them; unsampled,
// a handful of such symbols would bury every other line in the service.
const aggregateFailureLogInterval = 10 * time.Minute

func (a *symbolChangeAgent) logAggregateFailure(symbol string, err error) {
	a.failureMu.Lock()
	defer a.failureMu.Unlock()
	if a.lastFailureLog == nil {
		a.lastFailureLog = make(map[string]time.Time)
	}
	if at, seen := a.lastFailureLog[symbol]; seen && time.Since(at) < aggregateFailureLogInterval {
		return
	}
	a.lastFailureLog[symbol] = time.Now()
	log.Printf("symbol-change-notifier: %s: cannot price it right now, no event published: %v", symbol, err)
}

// lastPriceSwapScript atomically reads the last price recorded for a
// symbol and overwrites it with the new one in a single round trip —
// this codebase's standing "use Lua for Redis" rule (see store.go's
// upsertScript), not a separate GET then SET that could race against a
// concurrent write to the very same key.
var lastPriceSwapScript = redis.NewScript(`
local old = redis.call('GET', KEYS[1])
redis.call('SET', KEYS[1], ARGV[1])
return old
`)

// swapLastPrice returns the previously recorded price for symbol (and
// hadPrev=true) while atomically storing price as the new baseline;
// hadPrev=false means this symbol has never been observed by this agent
// before (a fresh key, or the first run after a restart — Redis-backed
// specifically so a restart doesn't treat "no memory of the last price"
// as "the price just changed"). Prices are compared as the exact same
// formatted string store.go's own upsertScript uses, not floats, for the
// same reason: a stable, unambiguous equality check.
func (a *symbolChangeAgent) swapLastPrice(ctx context.Context, symbol string, price float64) (prev float64, hadPrev bool, err error) {
	priceStr := strconv.FormatFloat(price, 'f', -1, 64)
	res, err := lastPriceSwapScript.Run(ctx, a.redis, []string{"currency:symbol_events:last:" + symbol}, priceStr).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	s, ok := res.(string)
	if !ok {
		return 0, false, fmt.Errorf("unexpected script result type %T", res)
	}
	prev, err = strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false, fmt.Errorf("parse stored price %q: %w", s, err)
	}
	return prev, true, nil
}

func (a *symbolChangeAgent) lastPrice(ctx context.Context, symbol string) (float64, bool, error) {
	s, err := a.redis.Get(ctx, "currency:symbol_events:last:"+symbol).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	prev, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false, fmt.Errorf("parse stored price %q: %w", s, err)
	}
	return prev, true, nil
}

func (a *symbolChangeAgent) setLastPrice(ctx context.Context, symbol string, price float64) error {
	return a.redis.Set(ctx, "currency:symbol_events:last:"+symbol,
		strconv.FormatFloat(price, 'f', -1, 64), 0).Err()
}

// affectedSymbols is the scan form kept for tests; production uses
// the reverse index above.
func affectedSymbols(idx symbolIndex, changed map[string]Quote) []SymbolRecord {
	var out []SymbolRecord
	for _, sym := range idx {
		for _, src := range sym.Sources {
			if _, ok := changed[src.Key]; ok {
				out = append(out, sym)
				break
			}
		}
	}
	return out
}
