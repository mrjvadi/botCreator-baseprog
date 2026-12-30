package chart

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"baseprog/internal/core"
)

// job is one unit of work for the render pool. done is the entry's
// inflight channel: whoever runs the job closes it, which is how both the
// waiting requester and any later arrival learn the render finished.
type job struct {
	v    variant
	done chan struct{}
}

// startWorkers launches the render pool. Config.Workers of them, because
// resvg is the expensive part of this service and an unbounded pool would
// let a burst of cold symbols take the whole box — the limit is the point.
//
// Priority is structural, not a field on job: each worker drains the
// priority channel to empty before it will even look at the background
// one, so a person waiting on a chart never queues behind twenty warm-ups
// nobody is waiting for.
func (s *Service) startWorkers(ctx context.Context) {
	for range s.cfg.Workers {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-s.priority:
					s.run(ctx, j)
				default:
				}
				select {
				case <-ctx.Done():
					return
				case j := <-s.priority:
					s.run(ctx, j)
				case j := <-s.background:
					s.run(ctx, j)
				}
			}
		}()
	}
}

// image is the on-demand path: the endpoint's whole implementation. It
// returns the cached image when it is still fresh, and otherwise renders
// one at priority and waits for it.
//
// cached reports whether the answer came back without a render having just
// happened — which includes the case where a render failed but a stale
// image was still on hand. A slightly old chart is a far better answer
// than an error, so a failure is only surfaced when there is nothing at
// all to return.
func (s *Service) image(ctx context.Context, v variant) (img Image, cached bool, err error) {
	v.symbol = normalizeSymbol(v.symbol)
	if v.symbol == "" {
		return Image{}, false, fmt.Errorf("%w: missing \"symbol\"", core.ErrBadRequest)
	}

	s.reg.mu.Lock()
	e := s.reg.entryLocked(v)
	e.hits++
	e.lastHit = time.Now()
	if e.fresh(s.cfg.CacheTTL, time.Now()) {
		img = e.img
		s.reg.mu.Unlock()
		return img, true, nil
	}
	wait := e.inflight
	mine := wait == nil
	if mine {
		wait = make(chan struct{})
		e.inflight = wait
	}
	s.reg.mu.Unlock()

	if mine {
		s.dispatch(ctx, job{v: v, done: wait})
	}

	select {
	case <-wait:
	case <-ctx.Done():
		// The render itself is not abandoned — it finishes and populates
		// the cache for whoever asks next. Only this caller gives up.
		return Image{}, false, ctx.Err()
	}

	// Look the entry up again rather than reusing the pointer from above:
	// an invalidate that landed while the render was running removed that
	// slot from the map, and the finished image is on its replacement.
	s.reg.mu.Lock()
	e = s.reg.entryLocked(v)
	img, err = e.img, e.lastErr
	s.reg.mu.Unlock()
	switch {
	case img.Valid() && err == nil:
		return img, false, nil
	case img.Valid():
		return img, true, nil // the render failed, but an older image survives
	case err != nil:
		return Image{}, false, err
	default:
		return Image{}, false, fmt.Errorf("%w: no chart for %q", core.ErrNotFound, v.key())
	}
}

// dispatch hands a priority job to the pool, or runs it here when the pool
// can't take it. Running it inline deliberately exceeds Config.Workers:
// the alternative, under a burst big enough to fill a 128-deep queue, is
// making every waiting caller sit behind the same two workers, and a
// caller that is already blocked is the right place to spend a render.
// (It also covers a process with no pool at all — see New.)
func (s *Service) dispatch(ctx context.Context, j job) {
	select {
	case s.priority <- j:
	default:
		s.run(ctx, j)
	}
}

// enqueueBackground offers a symbol to the refresher's queue and returns
// the channel that closes when its render is done, so the refresher can
// wait for a whole batch. Never blocks: a full queue means the pool is
// already behind, and dropping a warm-up is exactly the right response —
// the next tick offers it again. ok is false when the symbol was skipped,
// either because the queue was full or because a render for it is already
// in flight (an on-demand request got there first, and duplicating it
// would render the same chart twice).
func (s *Service) enqueueBackground(v variant) (<-chan struct{}, bool) {
	s.reg.mu.Lock()
	e := s.reg.entryLocked(v)
	if e.inflight != nil {
		s.reg.mu.Unlock()
		return nil, false
	}
	done := make(chan struct{})
	e.inflight = done
	s.reg.mu.Unlock()

	select {
	case s.background <- job{v: v, done: done}:
		return done, true
	default:
		s.finish(v, done)
		return nil, false
	}
}

// finish releases an entry's inflight slot and wakes everyone waiting on
// it. Always called exactly once per job, whatever the outcome.
func (s *Service) finish(v variant, done chan struct{}) {
	s.reg.mu.Lock()
	if e, ok := s.reg.entries[v.key()]; ok && e.inflight == done {
		e.inflight = nil
	}
	s.reg.mu.Unlock()
	close(done)
}

// run produces one image: get the price, decide whether anything actually
// changed, rasterize, upload, publish, and retire the file this one
// replaces.
func (s *Service) run(ctx context.Context, j job) {
	defer s.finish(j.v, j.done)

	ctx, cancel := context.WithTimeout(ctx, s.cfg.RenderTimeout)
	defer cancel()

	q, err := s.feed.quote(ctx, j.v)
	if err != nil {
		s.recordErr(j.v, err)
		return
	}

	// The cheap path, and the reason the refresher can run every 15
	// seconds over a whole hot set without melting anything: if the price
	// behind the cached image hasn't moved, the image is still correct.
	// Re-stamp it instead of producing a byte-identical PNG, and publish
	// nothing — no chart was updated.
	s.reg.mu.Lock()
	e := s.reg.entryLocked(j.v)
	if e.img.Valid() && e.img.Price == q.Price && e.img.Currency == q.Currency {
		e.img.RenderedAt = time.Now()
		e.lastErr = nil
		s.reg.mu.Unlock()
		return
	}
	previous := e.img
	s.reg.mu.Unlock()

	png, err := s.renderPNG(ctx, q)
	if err != nil {
		s.recordErr(j.v, err)
		return
	}
	if s.saveFile == nil {
		s.recordErr(j.v, errors.New("chart: no CDN store configured — cannot publish an image URL"))
		return
	}

	// The filename carries a timestamp so a replacement never reuses its
	// predecessor's URL: anything that cached the old link keeps seeing
	// the old picture until it asks again, rather than seeing a changed
	// image under an unchanged address.
	name := fmt.Sprintf("%s-%d.png", j.v.symbol, time.Now().UTC().UnixNano())
	id, url, err := s.saveFile(png, name, "image/png")
	if err != nil {
		s.recordErr(j.v, fmt.Errorf("chart: upload %s: %w", j.v.key(), err))
		return
	}

	img := Image{
		URL:        url,
		FileID:     id,
		Width:      s.cfg.Width,
		Height:     s.cfg.Height,
		Bytes:      len(png),
		Price:      q.Price,
		Currency:   q.Currency,
		RenderedAt: time.Now(),
	}
	// Warmed BEFORE the image is published as ready, not after. A caller
	// waiting on this render will use the URL within a second or two, and
	// a preview Telegram has not fetched yet renders as nothing at all —
	// so the second this costs on a cold render is what buys the picture
	// actually appearing. Every request inside the cache window pays none
	// of it.
	s.warmImage(ctx, q, img)

	s.reg.mu.Lock()
	e = s.reg.entryLocked(j.v)
	e.img, e.lastErr = img, nil
	s.reg.mu.Unlock()

	s.publishImageUpdated(q, img, previous)
	s.retire(previous)
	s.sweepRetired(time.Now())
}

// retire schedules the file a new render just replaced for deletion.
// Without deletion at all, every refresh of every hot symbol would leave a
// PNG behind forever — at one refresh per 15s that is thousands of dead
// files a day per symbol, which is why it is on by default and
// RetainOnReplace has to be asked for.
//
// But it is deliberately NOT deleted here and now. A caller was handed
// that URL a moment ago and has not necessarily fetched it yet: Telegram,
// for one, fetches a link only when the person actually picks the result,
// which can be a minute after the bot answered. Deleting on the spot made
// exactly that fail — a fast-moving symbol's chart 404'd within seconds of
// being handed out, observed live on bitcoin/ethereum/tether. So the
// superseded file stays reachable for replacedRetention and is swept
// afterwards (sweepRetired).
func (s *Service) retire(old Image) {
	if !old.Valid() || old.FileID == "" || s.cfg.RetainOnReplace || s.deleteFile == nil {
		return
	}
	s.pendingMu.Lock()
	s.pending = append(s.pending, pendingDelete{img: old, due: time.Now().Add(replacedRetention)})
	s.pendingMu.Unlock()
}

// sweepRetired deletes every superseded file whose grace period has run
// out. Called after each render and on every refresher tick, so it runs
// wherever this service does any work at all — including a process that
// runs no agents, which would otherwise never clean up after itself.
//
// The cap is the backstop: if deletions somehow can't keep up, the oldest
// entries go early rather than letting the queue grow without bound. A
// link that dies slightly early is a missing picture; an unbounded queue
// is an unbounded CDN.
func (s *Service) sweepRetired(now time.Time) {
	s.pendingMu.Lock()
	var due []Image
	keep := make([]pendingDelete, 0, len(s.pending))
	for _, p := range s.pending {
		if now.After(p.due) {
			due = append(due, p.img)
			continue
		}
		keep = append(keep, p)
	}
	if excess := len(keep) - maxPendingDeletes; excess > 0 {
		for _, p := range keep[:excess] {
			due = append(due, p.img)
		}
		keep = keep[excess:]
	}
	s.pending = keep
	s.pendingMu.Unlock()

	for _, img := range due {
		if err := s.deleteFile(img.FileID); err != nil {
			log.Printf("chart: could not delete replaced image %s: %v", img.FileID, err)
		}
	}
}

func (s *Service) recordErr(v variant, err error) {
	log.Printf("chart: %s: %v", v.key(), err)
	s.reg.mu.Lock()
	s.reg.entryLocked(v).lastErr = err
	s.reg.mu.Unlock()
}
