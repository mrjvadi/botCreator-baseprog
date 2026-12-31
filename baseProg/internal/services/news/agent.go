package news

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

// Publisher lets the agent announce updates (e.g. on NATS). Nil disables events.
type Publisher func(subject string, data []byte)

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
	articles, err := a.client.FetchAll(ctx)
	if err != nil {
		return err
	}
	changed, err := a.store.UpsertAll(ctx, articles)
	// Publish what was written even on partial failure, then report the
	// error: a written change must not lose its event forever (D2-P1-07).
	log.Printf("news: %s fetched %d articles (%d changed)", a.client.Name(), len(articles), len(changed))
	if a.publish != nil && len(changed) > 0 {
		summaries := make(map[string]ArticleSummary, len(changed))
		for id, article := range changed {
			summaries[id] = article.SummaryView()
		}
		if data, err := json.Marshal(summaries); err == nil {
			a.publish("events.news.updated", data)
		}
	}
	return err
}
