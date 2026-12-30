package jokes

import (
	"context"
	"encoding/json"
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
	for _, p := range a.providers {
		fetched, err := p.FetchAll(ctx)
		if err != nil {
			log.Printf("jokes: %s: %v", p.Name(), err)
			continue
		}
		accepted := 0
		for id, j := range fetched {
			if !a.acceptable(j) {
				continue
			}
			all[id] = j
			accepted++
		}
		log.Printf("jokes: %s fetched %d, accepted %d", p.Name(), len(fetched), accepted)
	}
	if len(all) == 0 {
		return nil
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
