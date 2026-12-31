package chart

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	pngdec "image/png"
	"log"
	"time"

	"baseprog/internal/core"
)

// maxPriceAge is the freshness cap: a price older than this is
// labelled stale and never restamps a cached image as fresh.
const maxPriceAge = 5 * time.Minute

func priceStale(priceAt, now time.Time) bool {
	// Zero (unknown), future-dated and older than the cap are all
	// stale: a future price is invalid, never fresh with age 0.
	return priceAt.IsZero() || priceAt.After(now) || now.Sub(priceAt) > maxPriceAge
}

// quoteStale is the full verdict: currency's own stale flag wins
// even when the instant looks recent.
func quoteStale(q Quote, now time.Time) bool {
	return q.Stale || priceStale(q.UpdatedAt, now)
}

// job is one unit of work for the render pool. done is the entry's
// inflight channel: whoever runs the job closes it, which is how both the
// waiting requester and any later arrival learn the render finished.
type job struct {
	v     variant
	done  chan struct{}
	entry *entry // identity guard: invalidate during render wins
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
	e, evicted := s.reg.entryLockedCapped(v)
	if e == nil {
		s.reg.mu.Unlock()
		return Image{}, false, fmt.Errorf("%w: chart variant capacity reached", core.ErrBadRequest)
	}
	e.hits++
	e.lastHit = time.Now()
	if e.fresh(s.cfg.CacheTTL, time.Now()) && !e.img.Stale && !priceStale(e.img.PriceAt, time.Now()) {
		img = e.img
		s.reg.mu.Unlock()
		for _, dead := range evicted {
			s.retire(dead)
		}
		return img, true, nil
	}
	wait := e.inflight
	mine := wait == nil
	if mine {
		wait = make(chan struct{})
		e.inflight = wait
	}
	s.reg.mu.Unlock()
	for _, dead := range evicted {
		s.retire(dead)
	}

	if mine {
		s.dispatch(ctx, job{v: v, done: wait, entry: e})
	}

	select {
	case <-wait:
	case <-ctx.Done():
		// The render itself is not abandoned — it finishes and populates
		// the cache for whoever asks next. Only this caller gives up.
		return Image{}, false, ctx.Err()
	}

	// Read the captured entry: an invalidate during render removes
	// it from the map (no resurrection) but the waiting caller
	// still receives the image it waited for.
	s.reg.mu.Lock()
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

// dispatch hands a priority job to the pool. A full queue is an
// explicit render-capacity rejection, never an inline render beyond
// the worker cap (CHART-04).
func (s *Service) dispatch(ctx context.Context, j job) {
	select {
	case s.priority <- j:
	default:
		s.recordErr(j, fmt.Errorf("%w: chart render capacity reached", core.ErrBadRequest))
		s.finish(j.v, j.done)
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
	e, _ := s.reg.entryLockedCapped(v)
	if e == nil || e.inflight != nil {
		s.reg.mu.Unlock()
		return nil, false
	}
	done := make(chan struct{})
	e.inflight = done
	s.reg.mu.Unlock()

	select {
	case s.background <- job{v: v, done: done, entry: e}:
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
		s.recordErr(j, err)
		return
	}

	// The cheap path, and the reason the refresher can run every 15
	// seconds over a whole hot set without melting anything: if the price
	// behind the cached image hasn't moved, the image is still correct.
	// Re-stamp it instead of producing a byte-identical PNG, and publish
	// nothing — no chart was updated.
	s.reg.mu.Lock()
	// Identity guard: an invalidate since dispatch removed the
	// entry; never resurrect it (P2-13). The captured entry still
	// serves the waiting caller.
	e, registered := s.reg.entries[j.v.key()]
	if !registered || (j.entry != nil && e != j.entry) {
		e = j.entry
		registered = false
	}
	if e != nil && e.img.Valid() && e.img.Price == q.Price && e.img.Currency == q.Currency && !quoteStale(q, time.Now()) {
		e.img.RenderedAt = time.Now()
		e.img.PriceAt = q.UpdatedAt
		e.img.Stale = false
		e.lastErr = nil
		s.reg.mu.Unlock()
		return
	}
	var previous Image
	if e != nil {
		previous = e.img
	}
	s.reg.mu.Unlock()

	png, err := s.renderPNG(ctx, q)
	if err != nil {
		s.recordErr(j, err)
		return
	}
	if s.saveFile == nil {
		s.recordErr(j, errors.New("chart: no CDN store configured — cannot publish an image URL"))
		return
	}

	// The filename carries a timestamp so a replacement never reuses its
	// predecessor's URL: anything that cached the old link keeps seeing
	// the old picture until it asks again, rather than seeing a changed
	// image under an unchanged address.
	name := fmt.Sprintf("%s-%d.png", j.v.symbol, time.Now().UTC().UnixNano())
	id, url, err := s.saveFile(png, name, "image/png", j.v.fileOwner())
	if err != nil {
		s.recordErr(j, fmt.Errorf("chart: upload %s: %w", j.v.statsKey(), err))
		return
	}

	width, height := s.cfg.Width, s.cfg.Height
	if cfg, derr := pngdec.DecodeConfig(bytes.NewReader(png)); derr == nil && cfg.Width > 0 && cfg.Height > 0 {
		width, height = cfg.Width, cfg.Height
	}
	img := Image{
		URL:        url,
		FileID:     id,
		Width:      width,
		Height:     height,
		Bytes:      len(png),
		Price:      q.Price,
		Currency:   q.Currency,
		RenderedAt: time.Now(),
		Owner:      j.v.fileOwner(),
		PriceAt:    q.UpdatedAt,
		Stale:      quoteStale(q, time.Now()),
	}
	// Warmed BEFORE the image is published as ready, not after. A caller
	// waiting on this render will use the URL within a second or two, and
	// a preview Telegram has not fetched yet renders as nothing at all —
	// so the second this costs on a cold render is what buys the picture
	// actually appearing. Every request inside the cache window pays none
	// of it.
	if j.v.isDefault() {
		s.warmImage(ctx, q, img)
	}

	s.reg.mu.Lock()
	current, ok := s.reg.entries[j.v.key()]
	if !ok || (j.entry != nil && current != j.entry) {
		// Invalidated while rendering: never resurrected into the
		// cache or announced; the waiting caller still gets it and
		// the file retires after the grace period.
		if j.entry != nil {
			j.entry.img, j.entry.lastErr = img, nil
		}
		s.reg.mu.Unlock()
		s.retire(img)
		return
	}
	e = current
	e.img, e.lastErr = img, nil
	s.reg.mu.Unlock()

	if j.v.isDefault() {
		s.publishImageUpdated(q, img, previous, j.v)
	}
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
	var due []pendingDelete
	keep := make([]pendingDelete, 0, len(s.pending))
	for _, p := range s.pending {
		if now.After(p.due) {
			due = append(due, p)
			continue
		}
		keep = append(keep, p)
	}
	if excess := len(keep) - maxPendingDeletes; excess > 0 {
		due = append(due, keep[:excess]...)
		keep = keep[excess:]
	}
	s.pending = keep
	s.pendingMu.Unlock()

	for _, p := range due {
		owner := p.img.Owner
		if owner == "" {
			owner = "platform"
		}
		if err := s.deleteFile(p.img.FileID, owner); err != nil {
			p.attempts++
			if p.attempts < 5 {
				p.due = now.Add(time.Minute)
				s.pendingMu.Lock()
				s.pending = append(s.pending, p)
				s.pendingMu.Unlock()
			} else {
				log.Printf("chart: could not delete replaced image %s after %d attempts: %v", p.img.FileID, p.attempts, err)
			}
		}
	}
}

// recordErr records a render failure on the job's own entry only.
// After an invalidate the entry is gone from the registry and must
// stay gone (P2-13): the error lands on the captured entry for the
// waiting caller, never on a resurrected registry entry that stats
// and the hot set would then report.
func (s *Service) recordErr(j job, err error) {
	log.Printf("chart: %s: %v", j.v.statsKey(), err)
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	if current, ok := s.reg.entries[j.v.key()]; ok && (j.entry == nil || current == j.entry) {
		current.lastErr = err
		return
	}
	if j.entry != nil {
		j.entry.lastErr = err
	}
}
