package currency

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// symbolReconcileAgent re-derives every catalog symbol's price on a timer
// and emits the ones whose last published value has drifted from what
// their sources actually say.
//
// It exists because symbolChangeAgent is edge-triggered and remembers
// what it published. Those two properties are each right on their own and
// together leave no way back: a symbol is only recomputed when a raw
// batch naming one of its sources arrives, and the "did it move" check
// compares against the last value this service *published*, not the last
// value it *saw*. So if one recompute is ever missed — the subscription
// was down, the publish didn't land, the aggregate failed that instant —
// the published price stays where it was, and nothing about the next
// batch repairs it, because by then the raw price has already settled at
// its new value and stops being reported as changed.
//
// How long that lasts depends entirely on how lively the symbol is. A
// crypto pair is repaired by its next tick a second later and nobody ever
// sees it. A symbol whose upstream moves a few times a day is not: gold18
// served a three-day-old price while the raw quote behind it was minutes
// fresh the whole time, with no error logged anywhere, because from the
// service's point of view nothing had changed.
//
// This is the level-triggered counterpart. It calls exactly the same emit
// path the event route calls and decides nothing about prices itself.
//
// What it must not do is compare published price against current price.
// That was the first version and it was wrong: a symbol priced in dollars
// is converted to Toman on the way out, so its Toman price moves whenever
// the dollar does, without any source of its own having moved. Comparing
// converted prices flagged several thousand coins as "drifted" on every
// pass and republished the dollar's own movement across the whole
// catalog — a flood, and none of it a missed update.
//
// So the comparison is made one level down, on the source quotes
// themselves. If no source has moved since the last pass, nothing was
// missed and there is nothing to do, whatever the converted price says.
// If a source has moved, the emit path is asked — and it still publishes
// only when the price it derives actually differs from the last one
// published, so a symbol the event route already handled costs one
// recomputation and stays silent.
type symbolReconcileAgent struct {
	svc      *Service
	emit     *symbolChangeAgent
	interval time.Duration
}

func (a *symbolReconcileAgent) Name() string { return "symbol-reconciler" }

func (a *symbolReconcileAgent) Interval() time.Duration {
	if a.interval <= 0 {
		return 5 * time.Minute
	}
	return a.interval
}

func (a *symbolReconcileAgent) Run(ctx context.Context) error {
	if a.emit == nil {
		return nil
	}
	start := time.Now()
	idx := a.svc.symbolIndexSnapshot()
	var healed, examined int
	for _, sym := range idx {
		if ctx.Err() != nil {
			return nil
		}
		moved, err := a.sourcesMoved(ctx, sym)
		if err != nil || !moved {
			continue
		}
		examined++
		if a.emit.emitIfChanged(ctx, sym) {
			healed++
		}
	}
	// Silence is the normal outcome. A pass that republished something is
	// worth a line, but the number is not a clean count of dropped events
	// and must not be read as one: a symbol whose source moved again
	// between the event route publishing it and this pass running is
	// counted here too, and so is one whose converted price drifted on an
	// exchange rate while its own source happened to move. Treat it as an
	// upper bound that should stay small and steady; a jump in it is the
	// signal worth chasing, not its absolute value.
	if healed > 0 {
		log.Printf("symbol-reconciler: republished %d of %d symbol(s) whose sources had moved (%d checked, %s)", healed, examined, len(idx), time.Since(start).Round(time.Millisecond))
	}
	return nil
}

// sourcesMoved reports whether any of sym's source quotes changed since
// the last pass, recording the current state as it goes.
//
// This is the pre-filter that keeps a pass cheap and, more importantly,
// honest: it looks only at the raw numbers the sources themselves
// published, before any currency conversion, so a symbol whose own
// sources are sitting still is skipped no matter how much its converted
// price has moved underneath it.
//
// A first sighting counts as "not moved". The alternative is to treat
// every symbol as moved on the first pass after a restart, which would
// republish the entire catalog for no reason — and a genuinely missed
// update will be caught on the next pass anyway, because the source will
// still be sitting at its new value while the published price is not.
func (a *symbolReconcileAgent) sourcesMoved(ctx context.Context, sym SymbolRecord) (bool, error) {
	if len(sym.Sources) == 0 {
		return false, nil
	}
	var fingerprint strings.Builder
	for _, src := range sym.Sources {
		q, ok, err := a.svc.store.Get(ctx, src.Key)
		if err != nil {
			return false, err
		}
		if !ok {
			continue
		}
		fingerprint.WriteString(src.Key)
		fingerprint.WriteByte('=')
		// Fingerprint is more than raw price (B2-P1-03): unit,
		// quality and range moves count as source movement.
		fingerprint.WriteString(strconv.FormatFloat(q.Price, 'f', -1, 64))
		fingerprint.WriteByte('|')
		fingerprint.WriteString(q.Currency)
		fingerprint.WriteByte('|')
		fingerprint.WriteString(q.Quality)
		fingerprint.WriteByte('|')
		fingerprint.WriteString(strconv.FormatFloat(q.High, 'f', -1, 64))
		fingerprint.WriteByte('|')
		fingerprint.WriteString(strconv.FormatFloat(q.Low, 'f', -1, 64))
		fingerprint.WriteByte('|')
		fingerprint.WriteString(strconv.FormatFloat(q.Change, 'f', -1, 64))
		fingerprint.WriteByte(';')
	}
	if fingerprint.Len() == 0 {
		return false, nil
	}
	current := fingerprint.String()
	key := "currency:symbol_events:src:" + sym.Symbol
	prev, err := a.svc.store.rdb.GetSet(ctx, key, current).Result()
	if err == redis.Nil {
		return false, nil // first sighting — see the doc comment
	}
	if err != nil {
		return false, err
	}
	return prev != current, nil
}
