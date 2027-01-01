package music

import (
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"log"
	"time"
)

type Publisher = svcx.Publisher

// musicAgent incrementally polls a MusicProvider for releases inside a
// date window, with an overlap so a provider's own eventual consistency
// (or our own downtime) doesn't silently drop releases at the boundary.
// The window's end (cursor) is persisted in Mongo so a restart, or a
// second API instance, resumes from the same point rather than re-walking
// history or losing ground.
type musicAgent struct {
	provider                   MusicProvider
	store                      *Store
	interval, timeout, overlap time.Duration
	publish                    Publisher
	box                        *outbox.Box
	now                        func() time.Time
}

func (a *musicAgent) Name() string            { return a.provider.Name() + "-music-fetcher" }
func (a *musicAgent) Interval() time.Duration { return a.interval }

func (a *musicAgent) Run(ctx context.Context) error {
	timeout := a.timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// A poison relay never blocks the fetch cycle (NEWS-16
	// round-2 amendment): log it and fetch fresh data; only an
	// unacked Enqueue of the new event keeps the cursor back.
	if err := a.relayPending(ctx); err != nil {
		log.Printf("music: outbox relay: %v", err)
	}

	now := time.Now
	if a.now != nil {
		now = a.now
	}
	cycleEnd := now().UTC()

	overlap := a.overlap
	if overlap <= 0 {
		overlap = 72 * time.Hour
	}

	cursor, exists, err := a.store.Cursor(ctx)
	if err != nil {
		return err
	}
	// First run: bound the initial fetch to the overlap window rather than
	// the provider's entire history — this service is explicit about being
	// an incremental scope, not a bulk import (see plan 008's maintenance
	// notes). Later runs: resume from the last cursor, minus overlap.
	from := cycleEnd.Add(-overlap)
	if exists {
		from = cursor.Add(-overlap)
	}
	if from.After(cycleEnd) {
		from = cycleEnd
	}

	batch, err := a.provider.FetchWindow(ctx, from, cycleEnd)
	if err != nil {
		return err
	}

	changedReleases, createdReleases, err := a.store.UpsertReleases(ctx, batch.Releases)
	if err != nil {
		return err
	}
	if err := a.store.UpsertRecordings(ctx, batch.Recordings); err != nil {
		return err
	}
	if err := a.store.UpsertArtists(ctx, batch.Artists); err != nil {
		return err
	}
	if err := a.store.RecordChanges(ctx, changedReleases, createdReleases); err != nil {
		return err
	}
	if len(changedReleases) > 0 {
		summaries := make(map[string]ReleaseSummary, len(changedReleases))
		for id, r := range changedReleases {
			summaries[id] = r.Summary()
		}
		payload, err := json.Marshal(summaries)
		if err != nil {
			return err
		}
		if err := a.emit(ctx, "events.music.updated", payload); err != nil {
			return err
		}
	}
	if err := a.store.SetCursor(ctx, cycleEnd); err != nil {
		return err
	}
	log.Printf("music: %s fetched %d releases (%d changed, %d recordings, %d artists)", a.provider.Name(), len(batch.Releases), len(changedReleases), len(batch.Recordings), len(batch.Artists))
	return nil
}

// emit writes the change event to the durable outbox and relays it;
// only an acked publish is marked sent (E2-P1-07). Without a box
// (unit tests) it falls back to the direct error-returning publish.
func (a *musicAgent) emit(ctx context.Context, subject string, payload []byte) error {
	if a.box != nil {
		return a.box.Enqueue(ctx, "music", subject, payload)
	}
	if a.publish != nil {
		return a.publish(subject, payload)
	}
	return nil
}

func (a *musicAgent) relayPending(ctx context.Context) error {
	if a.box != nil {
		return a.box.Relay(ctx)
	}
	return nil
}
