package jokes

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/redis/go-redis/v9"
)

type Publisher = svcx.Publisher

// jokeFetcher is one joke source: the local corpus, JokeAPI, or
// icanhazdadjoke. Every adapter returns its jokes keyed by contentID so
// syncAgent can merge multiple providers' output before deduplicating.
type jokeFetcher interface {
	Name() string
	FetchAll(context.Context) (map[string]Joke, error)
}

// maxJokeBytes rejects absurdly long "jokes" — a sign of a malformed
// provider response, not real content worth serving.
const maxJokeBytes = 2000

// syncAgent pulls every enabled provider on an interval, filters what
// enters the store, upserts the survivors, and publishes only the
// new/changed jokes on events.jokes.updated — the same control-flow shape
// as news.fetchAgent and movies.tmdbAgent.
type syncAgent struct {
	providers   []jokeFetcher
	store       *Store
	es          *elasticsearch.Client // nil disables ES indexing — see elastic.go
	cache       *redis.Client         // nil disables search-cache invalidation
	allowUnsafe bool
	interval    time.Duration
	timeout     time.Duration
	publish     Publisher
	box         *outbox.Box
}

func (a *syncAgent) Name() string            { return "jokes-fetcher" }
func (a *syncAgent) Interval() time.Duration { return a.interval }

func (a *syncAgent) Run(ctx context.Context) error {
	timeout := a.timeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// A poison relay never blocks the fetch cycle (NEWS-16
	// round-2 amendment): log it and fetch fresh data; only an
	// unacked Enqueue of the new event keeps the cursor back.
	if err := a.relayPending(ctx); err != nil {
		log.Printf("jokes: outbox relay: %v", err)
	}

	// Phase 1: fetch every provider and decide the whole cycle before
	// any mutation. A failed cycle must apply no deletion and leave the
	// previous corpus intact (E2-P1-03/E2-P1-15), so nothing is written
	// or deleted until success is established below.
	type fetchedSet struct {
		name  string
		jokes map[string]Joke
	}
	var sets []fetchedSet
	var corpusIDs map[string]bool
	succeeded, failed := 0, 0
	unsafeSeen := map[string]bool{}
	for _, p := range a.providers {
		fetched, err := p.FetchAll(ctx)
		if err != nil {
			log.Printf("jokes: %s: %v", p.Name(), err)
			failed++
			continue
		}
		isCorpus := strings.HasPrefix(p.Name(), "corpus")
		if isCorpus && len(fetched) == 0 {
			// An empty corpus file is an incomplete sync (truncated or
			// half-written), never a licence to reconcile-delete the
			// stored corpus (E2-P1-03).
			log.Printf("jokes: %s: empty corpus counted as incomplete sync", p.Name())
			failed++
			continue
		}
		succeeded++
		if isCorpus {
			corpusIDs = make(map[string]bool, len(fetched))
			for id := range fetched {
				corpusIDs[id] = true
			}
		}
		for id, j := range fetched {
			if !j.Safe {
				unsafeSeen[id] = true
			}
		}
		sets = append(sets, fetchedSet{name: p.Name(), jokes: fetched})
	}

	// Phase 2: merge with the most restrictive safety winning in every
	// order (E2-P1-03). An ID any provider marked unsafe never enters
	// all when unsafe access is disabled — whether the safe copy came
	// first or last — so it is never upserted or indexed; it becomes a
	// removal candidate instead.
	all := make(map[string]Joke)
	removeSet := map[string]bool{}
	rejected := 0
	for _, set := range sets {
		accepted := 0
		for id, j := range set.jokes {
			if unsafeSeen[id] && !a.allowUnsafe {
				rejected++
				removeSet[id] = true
				continue
			}
			if !a.acceptable(j) {
				rejected++
				removeSet[id] = true
				continue
			}
			putJoke(all, j)
			accepted++
		}
		log.Printf("jokes: %s fetched %d, accepted %d", set.name, len(set.jokes), accepted)
	}
	log.Printf("jokes: cycle providers ok %d failed %d rejected %d accepted %d", succeeded, failed, rejected, len(all))

	// Corpus reconciliation candidates: the corpus file is the complete
	// local source, so stored corpus jokes no longer in it are removed —
	// but only as candidates until the cycle succeeds.
	if corpusIDs != nil && a.store != nil {
		stored, err := a.store.CorpusIDs(ctx)
		if err != nil {
			return err
		}
		for id := range stored {
			if !corpusIDs[id] {
				removeSet[id] = true
			}
		}
	}
	// An ID accepted from any provider is never removed: a corpus joke
	// now served by another provider, or an acceptable copy beside an
	// unacceptable one, stays.
	for id := range all {
		delete(removeSet, id)
	}
	removeIDs := make([]string, 0, len(removeSet))
	for id := range removeSet {
		removeIDs = append(removeIDs, id)
	}

	// Success gate: a failed cycle applies no deletion and no upsert.
	if len(a.providers) > 0 && (succeeded == 0 || len(all) == 0) {
		return fmt.Errorf("jokes: sync failed: %d providers ok, %d failed, %d jokes accepted", succeeded, failed, len(all))
	}

	// Phase 3: mutate. Upsert first, then delete, so a failed upsert
	// cannot take the previous corpus with it.
	changed, err := a.store.UpsertAll(ctx, all)
	if err != nil {
		return err
	}
	log.Printf("jokes: sync stored %d jokes (%d changed)", len(all), len(changed))
	if len(removeIDs) > 0 {
		if _, err := a.store.DeleteIDs(ctx, removeIDs); err != nil {
			a.bumpSearchCacheVersion()
			return err
		}
		deleteJokes(ctx, a.es, removeIDs)
		log.Printf("jokes: removed %d deleted/unsafe jokes", len(removeIDs))
	}
	if len(removeIDs) > 0 || len(changed) > 0 {
		// Orphan every cached search response: a removed or unsafe joke
		// must not be served from cache until TTL expiry (E2-P1-03).
		a.bumpSearchCacheVersion()
	}

	// Index every accepted joke into Elasticsearch every cycle, not just
	// the changed ones — self-healing: if Elasticsearch was unreachable
	// during an earlier cycle, an unchanged joke would never be
	// (re-)indexed otherwise. Best-effort, see indexJokes. Removed IDs
	// are disjoint from all, so indexing can never resurrect them.
	indexJokes(ctx, a.es, all)

	if len(changed) > 0 {
		data, err := json.Marshal(changed)
		if err != nil {
			return err
		}
		return a.emit(ctx, "events.jokes.updated", data)
	}
	return nil
}

// bumpSearchCacheVersion orphans all cached search responses (their keys
// carry the version, see jokeCacheKey). Best-effort: the TTL is 10s and
// hydrate re-checks safety, so a failed bump is logged, not fatal.
func (a *syncAgent) bumpSearchCacheVersion() {
	if a.cache == nil {
		return
	}
	if err := a.cache.Incr(context.Background(), searchCacheVersionKey).Err(); err != nil {
		log.Printf("jokes: search cache version bump failed: %v", err)
	}
}

// acceptable rejects empty, oversized, unlicensed, or — when unsafe
// access is globally disabled — unsafe records before they ever reach
// storage. This is deliberately enforced here (ingestion), not only at
// query time: plan 009's "unsafe content is impossible by default" done
// criterion means a future endpoint that forgets to filter still can't
// leak anything, because unsafe content was never persisted in the first
// place unless an operator turned JOKES_ALLOW_UNSAFE on.
func (a *syncAgent) acceptable(j Joke) bool {
	text := strings.TrimSpace(j.Text)
	if text == "" {
		text = strings.TrimSpace(j.Setup + " " + j.Delivery)
	}
	if text == "" || len(text) > maxJokeBytes {
		return false
	}
	if j.Language == "" || j.Category == "" || j.Source == "" || j.License == "" {
		return false
	}
	if !j.Safe && !a.allowUnsafe {
		return false
	}
	return true
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *syncAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "jokes", subject, payload)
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
