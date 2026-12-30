package currency

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

// Publisher lets the agent announce updates (e.g. on NATS). Nil disables events.
type Publisher func(subject string, data []byte)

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
	noPublish  bool // true skips the raw-subject publishes entirely — for a source whose "changed" set can be thousands of quotes in one cycle (coinmarketcap), which blows past NATS's max payload and which no real subscriber needs pushed anyway (see coinmarketcap.go); Redis/Mongo still get the full write either way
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
	quotes = applyQuality(ctx, a.store, a.providerID, quotes, a.quality)
	changed, err := a.store.UpsertAll(ctx, quotes)
	if err != nil {
		a.health.record(ctx, a.providerID, false, time.Since(start), err.Error())
		return err
	}
	a.health.record(ctx, a.providerID, true, time.Since(start), "")
	log.Printf("%s: fetched %d quotes (%d changed)", a.name, len(quotes), len(changed))
	if a.noPublish {
		return nil
	}
	if a.publish != nil && len(changed) > 0 {
		if data, err := json.Marshal(changed); err == nil {
			a.publish(subjectRawUpdated, data)
		}
	}
	publishQuoteUpdatedV1(a.publish, changed)
	return nil
}
