package fortune

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// disables events.
type Publisher = svcx.Publisher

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
	box      *outbox.Box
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
	// A poison relay never blocks the fetch cycle (NEWS-16
	// round-2 amendment): log it and fetch fresh data; only an
	// unacked Enqueue of the new event keeps the cursor back.
	if err := a.relayPending(ctx); err != nil {
		log.Printf("fortune: outbox relay: %v", err)
	}
	fetchCtx, cancel := context.WithTimeout(ctx, timeout)
	items, err := a.client.FetchAll(fetchCtx)
	cancel()
	if err != nil {
		return err
	}

	storeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	changed, deleted, err := a.store.UpsertAll(storeCtx, items)
	if err != nil {
		return err
	}
	log.Printf("fortune: ganjoor sync fetched %d ghazals (%d changed, %d deleted)", len(items), len(changed), len(deleted))
	// A deletion-only sync is still a corpus change (E2-P1-04): without
	// invalidation the deleted ghazal would be served from the corpus
	// cache (10m) and its item cache (1h) until TTL expiry.
	if len(changed) == 0 && len(deleted) == 0 {
		return nil
	}
	if a.cache != nil {
		keys := []string{corpusCacheKey}
		for id := range changed {
			keys = append(keys, "fortune:item:"+id)
		}
		for _, id := range deleted {
			keys = append(keys, "fortune:item:"+id)
		}
		if err := a.cache.Del(context.Background(), keys...).Err(); err != nil {
			log.Printf("fortune: cache invalidation failed: %v", err)
		}
		if err := a.cache.Incr(context.Background(), corpusVersionKey).Err(); err != nil {
			log.Printf("fortune: corpus version bump failed: %v", err)
		}
	}
	// The payload is the new/changed map; a deletion-only sync
	// publishes an empty map as the corpus-changed signal and never
	// includes the deleted ghazal, so consumers cannot resurrect it.
	data, err := json.Marshal(changed)
	if err != nil {
		return err
	}
	return a.emit(storeCtx, "events.fortune.updated", data)
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *syncAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "fortune", subject, payload)
	}
	if a.publish != nil {
		return a.publish(subject, payload)
	}
	return nil
}

func (a *syncAgent) relayPending(ctx context.Context) error {
	if a.box != nil {
		return a.box.Relay(ctx)
	}
	return nil
}
