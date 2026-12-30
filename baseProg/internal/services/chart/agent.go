package chart

import (
	"context"
	"time"

	"baseprog/internal/core"
)

// idleRetention is how long a chart stays on the CDN after the last
// request for it. Not configurable on purpose: it is a safety margin, not
// a tuning knob. A consumer that was handed a URL may still be displaying
// it — a Telegram message holding the link, a page that hasn't reloaded —
// so the file has to outlive interest in it by a wide margin. Ten minutes
// is far past any cache that matters and still bounds CDN growth to the
// symbols actually in use.
const idleRetention = 10 * time.Minute

// replacedRetention is how long a chart that has been replaced by a newer
// render stays fetchable. It exists because handing out a URL and deleting
// the file behind it are separated by however long the consumer takes to
// fetch: Telegram fetches a link when the person picks the result, not
// when the bot answers. Deleting on replace made a fast-moving symbol's
// chart 404 within seconds of being handed out — seen live on
// bitcoin/ethereum/tether, whose prices move on nearly every refresh.
//
// Five minutes is far past any reasonable fetch delay. It costs, per hot
// symbol, at most replacedRetention/RefreshInterval files of a few tens of
// KB each — bounded, and bounded again by maxPendingDeletes.
const replacedRetention = 5 * time.Minute

// maxPendingDeletes caps how many superseded files may be waiting out
// their grace period at once, across all symbols. At the defaults the
// steady state is well under this (20 hot symbols × 20 refreshes per five
// minutes); reaching it means deletions are not keeping up, and then a
// slightly early delete is the better failure.
const maxPendingDeletes = 2000

// refreshAgent is the "keep the popular ones warm" half of this service.
// Each run takes the currently most-requested symbols, re-renders the ones
// whose price has moved, and waits for that whole batch to finish before
// returning — so the scheduler's next tick starts a fresh pass rather than
// stacking a second one on top of a pass still in progress. In effect the
// hot set is re-charted every RefreshInterval, or as soon as the previous
// list completes when a pass runs long.
//
// It intentionally competes with nothing: everything it queues goes on the
// background channel, which every worker drains only after the priority
// channel is empty (see startWorkers).
type refreshAgent struct{ svc *Service }

func (a *refreshAgent) Name() string            { return "chart-refresher" }
func (a *refreshAgent) Interval() time.Duration { return a.svc.cfg.RefreshInterval }

func (a *refreshAgent) Run(ctx context.Context) error {
	hot := a.svc.reg.hotSet(a.svc.cfg.HotSetSize)

	waits := make([]<-chan struct{}, 0, len(hot))
	for _, v := range hot {
		if done, ok := a.svc.enqueueBackground(v); ok {
			waits = append(waits, done)
		}
	}
	for _, done := range waits {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	// Ranking and cleanup happen after the batch, not before: a symbol
	// that was requested while this pass ran should count towards the
	// next ranking with its hits intact, and an entry should not be
	// evicted in the middle of being refreshed.
	now := time.Now()
	a.svc.reg.decay()
	for _, dead := range a.svc.reg.evictIdle(idleRetention, now) {
		a.svc.retire(dead)
	}
	a.svc.sweepRetired(now)
	return nil
}

var _ core.Agent = (*refreshAgent)(nil)
