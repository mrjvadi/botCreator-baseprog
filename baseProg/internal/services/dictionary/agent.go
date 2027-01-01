package dictionary

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"log"
	"time"
)

// updates on NATS. Nil disables events.
type Publisher = svcx.Publisher

// syncAgent keeps a small, explicitly configured set of "popular words" warm
// in the store, per the plan's "sync only configured popular words
// optionally; request-time lookup remains bounded" — this is a convenience
// pre-warm, not the primary way words end up in the store (lookup does that
// too, on demand). An empty word list makes each run a no-op.
type syncAgent struct {
	words     []string
	languages []string
	providers []provider
	store     *Store
	interval  time.Duration
	timeout   time.Duration
	publish   Publisher
	box       *outbox.Box
}

func (a *syncAgent) Name() string            { return "dictionary-sync" }
func (a *syncAgent) Interval() time.Duration { return a.interval }

func (a *syncAgent) Run(ctx context.Context) error {
	if len(a.words) == 0 || len(a.languages) == 0 || len(a.providers) == 0 {
		return nil
	}
	timeout := a.timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// A poison relay never blocks the fetch cycle (NEWS-16
	// round-2 amendment): log it and fetch fresh data; only an
	// unacked Enqueue of the new event keeps the cursor back.
	if err := a.relayPending(ctx); err != nil {
		log.Printf("dictionary: outbox relay: %v", err)
	}

	fetched := 0
	changed := make(map[string]Entry)
	for _, word := range a.words {
		display, key, err := normalizeWord(word)
		if err != nil {
			continue
		}
		for _, language := range a.languages {
			if existing, err := a.store.ByWord(ctx, key, language, ""); err == nil && len(existing) > 0 {
				fresh := true
				for _, e := range existing {
					if e.UpdatedAt.IsZero() || time.Since(e.UpdatedAt) > entryFreshness {
						fresh = false
					}
				}
				if fresh {
					continue // already warm; do not hit the provider
				}
			}
			for _, p := range a.providers {
				entries, err := p.Lookup(ctx, display, language)
				if err != nil {
					continue // errProviderNotFound or a transient failure — try the next provider/word
				}
				fetched += len(entries)
				batch := make(map[string]Entry, len(entries))
				for _, e := range entries {
					e.WordKey, e.UpdatedAt = key, nowUTC()
					batch[e.ID] = e
				}
				diff, err := a.store.UpsertAll(ctx, batch)
				for id, e := range diff {
					changed[id] = e
				}
				if err != nil {
					log.Printf("dictionary: sync upsert failed for language %s", language)
					continue
				}
				break // this language is covered — don't also ask the fallback provider
			}
		}
	}
	log.Printf("dictionary: sync fetched %d entries across %d words (%d changed)", fetched, len(a.words), len(changed))
	if len(changed) > 0 {
		data, err := json.Marshal(changed)
		if err != nil {
			return err
		}
		return a.emit(ctx, "events.dictionary.updated", data)
	}
	return nil
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *syncAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "dictionary", subject, payload)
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
