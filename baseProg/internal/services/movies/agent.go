package movies

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"log"
	"time"
)

type Publisher = svcx.Publisher

type tmdbAgent struct {
	provider                   movieProvider
	store                      *Store
	interval, timeout, overlap time.Duration
	publish                    Publisher
	box                        *outbox.Box
	now                        func() time.Time
}

func (a *tmdbAgent) Name() string            { return a.provider.Name() + "-movies-fetcher" }
func (a *tmdbAgent) Interval() time.Duration { return a.interval }
func (a *tmdbAgent) Run(ctx context.Context) error {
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
		log.Printf("movies: outbox relay: %v", err)
	}
	now := time.Now
	if a.now != nil {
		now = a.now
	}
	cycleEnd := now().UTC()
	cursor, exists, err := a.store.Cursor(ctx)
	if err != nil {
		return err
	}
	movies, failedDetails, err := a.provider.Snapshot(ctx)
	if err != nil {
		return err
	}
	for _, id := range failedDetails {
		// Detail failed: keep the previous complete record and update
		// only its list flags; never overwrite it with the list version
		// (E2-P1-06). A brand-new movie keeps its list version.
		if prev, ok, err := a.store.Get(ctx, id); err == nil && ok {
			list := movies[id]
			prev.Trending, prev.Upcoming, prev.NowPlaying = list.Trending, list.Upcoming, list.NowPlaying
			prev.UpdatedAt = cycleEnd
			movies[id] = prev
		}
	}
	if len(failedDetails) > 0 {
		log.Printf("movies: %d detail fetches failed; previous complete records kept", len(failedDetails))
	}
	resets, err := a.store.ModeResets(ctx, movies)
	if err != nil {
		return err
	}
	for id, movie := range resets {
		movies[id] = movie
	}
	if exists {
		overlap := a.overlap
		if overlap <= 0 {
			overlap = 48 * time.Hour
		}
		incremental, changeErr := a.provider.Changed(ctx, cursor.Add(-overlap), cycleEnd)
		if changeErr != nil {
			return changeErr
		}
		for id, movie := range incremental {
			if snapshotMovie, ok := movies[id]; ok {
				mergeFlags(&movie, snapshotMovie)
			}
			movies[id] = movie
		}
	}
	changed, created, err := a.store.UpsertAll(ctx, movies)
	if err != nil {
		return err
	}
	if err := a.store.RecordChanges(ctx, changed, created); err != nil {
		return err
	}
	// Outbox before cursor: an unacked event keeps the cursor back
	// so the window is re-walked and the event relays (E2-P1-07).
	if len(changed) > 0 {
		summaries := make(map[int64]MovieSummary, len(changed))
		for id, movie := range changed {
			summaries[id] = movie.Summary()
		}
		payload, err := json.Marshal(summaries)
		if err != nil {
			return err
		}
		if err := a.emit(ctx, "events.movies.updated", payload); err != nil {
			return err
		}
	}
	if err := a.store.SetCursor(ctx, cycleEnd); err != nil {
		return err
	}
	log.Printf("movies: %s fetched %d records (%d changed)", a.provider.Name(), len(movies), len(changed))
	return nil
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *tmdbAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "movies", subject, payload)
	}
	if a.publish != nil {
		return a.publish(subject, payload)
	}
	return nil
}

func (a *tmdbAgent) relayPending(ctx context.Context) error {
	if a.box != nil {
		return a.box.Relay(ctx)
	}
	return nil
}
