package jokes

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
)

// Publisher lets the agent announce updates (e.g. on NATS). Nil disables events.
type Publisher func(subject string, data []byte)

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
	allowUnsafe bool
	interval    time.Duration
	timeout     time.Duration
	publish     Publisher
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

	all := make(map[string]Joke)
	var corpusIDs map[string]bool
	var removeIDs []string
	succeeded, failed, rejected := 0, 0, 0
	unsafeSeen := map[string]bool{}
	for _, p := range a.providers {
		fetched, err := p.FetchAll(ctx)
		if err != nil {
			log.Printf("jokes: %s: %v", p.Name(), err)
			failed++
			continue
		}
		succeeded++
		accepted := 0
		isCorpus := strings.HasPrefix(p.Name(), "corpus")
		if isCorpus {
			corpusIDs = make(map[string]bool, len(fetched))
		}
		for id, j := range fetched {
			if isCorpus {
				corpusIDs[id] = true
			}
			if !j.Safe {
				unsafeSeen[id] = true
			}
			if unsafeSeen[id] && j.Safe && !a.allowUnsafe {
				// An unsafe mark from any provider wins over a later safe
				// copy of the same content (E2-P1-03).
				rejected++
				removeIDs = append(removeIDs, id)
				continue
			}
			if !a.acceptable(j) {
				rejected++
				// A joke that became unsafe (or unlicensed/oversized) must
				// not stay stored from an earlier cycle (E2-P1-03).
				removeIDs = append(removeIDs, id)
				continue
			}
			if prev, ok := all[id]; ok {
				// Most restrictive safety wins in merge: a safe copy from
				// one provider never overrides an unsafe mark from
				// another (E2-P1-03).
				j.Safe = j.Safe && prev.Safe
				if !j.Safe && !a.allowUnsafe {
					delete(all, id)
					removeIDs = append(removeIDs, id)
					continue
				}
			}
			all[id] = j
			accepted++
		}
		log.Printf("jokes: %s fetched %d, accepted %d", p.Name(), len(fetched), accepted)
	}
	log.Printf("jokes: cycle providers ok %d failed %d rejected %d accepted %d", succeeded, failed, rejected, len(all))
	// Corpus reconciliation: the corpus file is the complete local
	// source, so corpus jokes no longer in it are deleted from Mongo
	// and Elasticsearch (E2-P1-03).
	if corpusIDs != nil && a.store != nil {
		stored, err := a.store.CorpusIDs(ctx)
		if err != nil {
			return err
		}
		for id := range stored {
			if !corpusIDs[id] {
				removeIDs = append(removeIDs, id)
			}
		}
	}
	if len(removeIDs) > 0 && a.store != nil {
		seen := map[string]bool{}
		uniq := removeIDs[:0]
		for _, id := range removeIDs {
			if !seen[id] {
				seen[id] = true
				uniq = append(uniq, id)
			}
		}
		if _, err := a.store.DeleteIDs(ctx, uniq); err != nil {
			return err
		}
		deleteJokes(ctx, a.es, uniq)
		log.Printf("jokes: removed %d deleted/unsafe jokes", len(uniq))
	}
	if len(a.providers) > 0 && (succeeded == 0 || len(all) == 0) {
		return fmt.Errorf("jokes: sync failed: %d providers ok, %d failed, %d jokes accepted", succeeded, failed, len(all))
	}
	changed, err := a.store.UpsertAll(ctx, all)
	if err != nil {
		return err
	}
	log.Printf("jokes: sync stored %d jokes (%d changed)", len(all), len(changed))

	// Index every accepted joke into Elasticsearch every cycle, not just
	// the changed ones — self-healing: if Elasticsearch was unreachable
	// during an earlier cycle, an unchanged joke would never be
	// (re-)indexed otherwise. Best-effort, see indexJokes.
	indexJokes(ctx, a.es, all)

	if a.publish != nil && len(changed) > 0 {
		if data, err := json.Marshal(changed); err == nil {
			a.publish("events.jokes.updated", data)
		}
	}
	return nil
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
