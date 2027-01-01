package movies

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

type Publisher func(string, []byte)

type tmdbAgent struct {
	provider                   movieProvider
	store                      *Store
	interval, timeout, overlap time.Duration
	publish                    Publisher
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
	if err := a.store.SetCursor(ctx, cycleEnd); err != nil {
		return err
	}
	log.Printf("movies: %s fetched %d records (%d changed)", a.provider.Name(), len(movies), len(changed))
	if a.publish != nil && len(changed) > 0 {
		summaries := make(map[int64]MovieSummary, len(changed))
		for id, movie := range changed {
			summaries[id] = movie.Summary()
		}
		if payload, marshalErr := json.Marshal(summaries); marshalErr == nil {
			a.publish("events.movies.updated", payload)
		}
	}
	return nil
}
