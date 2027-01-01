package news

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"log"
	"time"
)

type Publisher = svcx.Publisher

type articleFetcher interface {
	Name() string
	FetchAll(context.Context) (map[string]Article, error)
}

// fetchAgent pulls the current top stories on an interval, upserts them
// into the store, and publishes only the new/changed articles on
// events.news.updated — the same control-flow shape as currency's
// snapshotAgent, just calling UpsertAll (Mongo) instead of
// diff+SetAll (Redis).
type fetchAgent struct {
	client   articleFetcher
	store    *Store
	interval time.Duration
	timeout  time.Duration
	publish  Publisher
	box      *outbox.Box
}

func (a *fetchAgent) Name() string            { return a.client.Name() + "-fetcher" }
func (a *fetchAgent) Interval() time.Duration { return a.interval }

func (a *fetchAgent) Run(ctx context.Context) error {
	timeout := a.timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// A poison relay never blocks the fetch cycle (NEWS-16
	// round-2 amendment): log it and fetch fresh data; only an
	// unacked Enqueue of the new event keeps the cursor back.
	if err := a.relayPending(ctx); err != nil {
		log.Printf("news: outbox relay: %v", err)
	}
	articles, err := a.client.FetchAll(ctx)
	if err != nil {
		return err
	}
	changed, err := a.store.UpsertAll(ctx, articles)
	// Publish what was written even on partial failure, then report the
	// error: a written change must not lose its event forever (D2-P1-07).
	log.Printf("news: %s fetched %d articles (%d changed)", a.client.Name(), len(articles), len(changed))
	if len(changed) > 0 {
		summaries := make(map[string]ArticleSummary, len(changed))
		for id, article := range changed {
			summaries[id] = article.SummaryView()
		}
		data, merr := json.Marshal(summaries)
		if merr != nil {
			return merr
		}
		if eerr := a.emit(ctx, "events.news.updated", data); eerr != nil && err == nil {
			err = eerr
		}
	}
	return err
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *fetchAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "news", subject, payload)
	}
	if a.publish != nil {
		return a.publish(subject, payload)
	}
	return nil
}

func (a *fetchAgent) relayPending(ctx context.Context) error {
	if a.box != nil {
		return a.box.Relay(ctx)
	}
	return nil
}
