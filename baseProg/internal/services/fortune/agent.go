package fortune

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// Publisher lets the agent announce corpus changes (e.g. on NATS). Nil
// disables events.
type Publisher func(subject string, data []byte)

type corpusFetcher interface {
	FetchAll(ctx context.Context) (map[string]Fortune, error)
}

// syncAgent pulls the current Hafez ghazal corpus from Ganjoor on an
// interval, upserts it into the store, and — only when something
// actually changed — invalidates the corpus cache and publishes on
// events.fortune.updated. This is a corpus-sync event, not a per-user
// selection event: plans/010 step 4 is explicit that individual
// hafez/daily picks must never be published, only corpus changes.
type syncAgent struct {
	client   corpusFetcher
	store    *Store
	cache    *redis.Client // nil disables cache invalidation, not fatal
	interval time.Duration
	timeout  time.Duration
	publish  Publisher
}

func (a *syncAgent) Name() string            { return "ganjoor-hafez-sync" }
func (a *syncAgent) Interval() time.Duration { return a.interval }

func (a *syncAgent) Run(ctx context.Context) error {
	timeout := a.timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}

	// Fetch and store each get their own fresh budget rather than
	// sharing one deadline. Both phases make hundreds of individual
	// round trips (one HTTP request per ghazal, one FindOneAndReplace
	// per ghazal) and are each slow enough alone to need the full
	// timeout — observed live against the real Ganjoor API: fetching
	// the whole divan can take most of a 5-minute budget, leaving the
	// Mongo upsert loop with ~0ms and failing every write with "context
	// deadline exceeded" even though the fetch itself fully succeeded.
	fetchCtx, cancel := context.WithTimeout(ctx, timeout)
	items, err := a.client.FetchAll(fetchCtx)
	cancel()
	if err != nil {
		return err
	}

	storeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	changed, err := a.store.UpsertAll(storeCtx, items)
	if err != nil {
		return err
	}
	log.Printf("fortune: ganjoor sync fetched %d ghazals (%d changed)", len(items), len(changed))
	if len(changed) == 0 {
		return nil
	}
	if a.cache != nil {
		keys := []string{corpusCacheKey}
		for id := range changed {
			keys = append(keys, "fortune:item:"+id)
		}
		if err := a.cache.Del(context.Background(), keys...).Err(); err != nil {
			log.Printf("fortune: cache invalidation failed: %v", err)
		}
		if err := a.cache.Incr(context.Background(), corpusVersionKey).Err(); err != nil {
			log.Printf("fortune: corpus version bump failed: %v", err)
		}
	}
	if a.publish != nil {
		if data, err := json.Marshal(changed); err == nil {
			a.publish("events.fortune.updated", data)
		}
	}
	return nil
}
