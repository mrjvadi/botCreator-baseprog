package currency

import (
	"context"
	"errors"
	"log"
	"time"
)

// errEmptyFetch: an empty snapshot is a provider failure, never a
// health success (B2-P2-01).
var errEmptyFetch = errors.New("empty fetch: no usable quotes")

// Publisher lets the agent announce updates (e.g. on NATS) and reports
// failure: a lost publish must be visible, never silently swallowed
// (B2-P1-13). Nil disables events.
type Publisher func(subject string, data []byte) error

// fetchFunc pulls a full snapshot of quotes from one source.
type fetchFunc func(ctx context.Context) (map[string]Quote, error)

// snapshotAgent pulls a full snapshot from one source on an interval,
// merges it into the shared store, and publishes only the changed quotes
// on the internal raw subject. Every source (tgju, Wallex, Tabdeal, ...)
// runs its own snapshotAgent against the same Store.
type snapshotAgent struct {
	name       string
	providerID string // e.g. "tgju" — distinct from name ("tgju-fetcher"), used for health/quality/lineage, not logging
	fetch      fetchFunc
	store      *Store
	interval   time.Duration
	timeout    time.Duration // zero = 30s default; a source with a genuinely slow single call (e.g. coinmarketcap's 5000-item listing) can override this
	publish    Publisher
	health     *healthTracker
	quality    qualityConfig
}

func (a *snapshotAgent) Name() string            { return a.name }
func (a *snapshotAgent) Interval() time.Duration { return a.interval }

func (a *snapshotAgent) Run(ctx context.Context) error {
	timeout := a.timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	quotes, err := a.fetch(ctx)
	if err != nil {
		a.health.record(ctx, a.providerID, false, time.Since(start), err.Error())
		return err
	}
	if len(quotes) == 0 {
		err := errEmptyFetch
		a.health.record(ctx, a.providerID, false, time.Since(start), err.Error())
		return err
	}
	quotes = applyQuality(ctx, a.store, a.providerID, quotes, a.quality)
	if len(quotes) == 0 {
		err := errEmptyFetch
		a.health.record(ctx, a.providerID, false, time.Since(start), err.Error())
		return err
	}
	changed, err := a.store.UpsertAll(ctx, quotes)
	if err != nil {
		a.health.record(ctx, a.providerID, false, time.Since(start), err.Error())
		return err
	}
	a.health.record(ctx, a.providerID, true, time.Since(start), "")
	log.Printf("%s: fetched %d quotes (%d changed)", a.name, len(quotes), len(changed))
	publishChanged(a.publish, changed)
	publishQuoteUpdatedV1(a.publish, changed)
	return nil
}
