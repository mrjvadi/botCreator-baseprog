package chart

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

// entry is one symbol's slot in the cache. Everything on it is guarded by
// the registry's mutex, including inflight — which doubles as this
// service's singleflight: a non-nil inflight means some worker is already
// rendering this symbol, so a second request waits on that channel instead
// of starting a duplicate rasterize of the identical chart.
// variant is one renderable version of a symbol's card: the symbol, the
// currency its numbers are in, and the language its words are in.
//
// The cache is keyed by all three because they produce genuinely
// different pictures. It used to be keyed by symbol alone, which meant a
// reader who asked for gold in dollars, and one who asked in Toman, were
// served the same image — and since the card takes its text direction
// from the label the currency service returns, and that label was always
// Persian, every reader got a Persian card whatever they had asked in.
type variant struct {
	symbol   string
	currency string // "" — the symbol's own default
	lang     string // "" — the label's own language

	// title overrides the catalog label and IS part of the cache
	// key and of isDefault: a custom-title card is a different
	// picture and must never populate the shared default entry.
	title string
	// owner is the requesting credential owner for a custom
	// variant (file owner + traffic); empty for the platform
	// default variant. Part of the key so customers never share a
	// custom file.
	owner string
}

// key is the variant's identity in the cache. The default variant keys on
// the bare symbol, so everything that already refers to a symbol by name
// — the stats endpoint, invalidate, the warm set — keeps working on it
// unchanged.
func (v variant) key() string {
	if v.isDefault() {
		return v.symbol
	}
	return v.symbol + "|" + v.currency + "|" + v.lang + "|" + v.title + "|" + v.owner
}

// statsKey identifies a variant in stats without leaking a custom
// title or owner.
func (v variant) statsKey() string {
	if v.isDefault() {
		return v.symbol
	}
	return v.symbol + "|" + v.currency + "|" + v.lang + "|custom"
}

// fileOwner is who owns the rendered cdn file.
func (v variant) fileOwner() string {
	if v.isDefault() || v.owner == "" {
		return "platform"
	}
	return v.owner
}

// isDefault reports whether this is the canonical version of a symbol.
// Only default variants are kept warm in the background: the others are
// rendered on request and left to the idle eviction, which is what stops
// one popular symbol from turning into a rendered, uploaded image per
// currency per language on every price tick.
// isDefault also requires an empty title: a request that supplies one is
// asking for a specific name regardless of what currency/lang it
// otherwise matches, and must never be mistaken for — or allowed to
// populate — the one shared default entry every other reader is served
// from.
func (v variant) isDefault() bool {
	return v.currency == "" && v.lang == "" && v.title == ""
}

type entry struct {
	symbol string
	v      variant

	// hits is the popularity counter the hot set is ranked by. It counts
	// requests, not renders, deliberately: a symbol that is asked for
	// constantly and therefore always served from cache is exactly the one
	// most worth keeping warm.
	hits uint64

	// lastHit is when someone last asked for this symbol. It is what
	// eviction goes by — hits alone can't answer "is anyone still
	// interested?", only "how interested were they".
	lastHit time.Time

	img      Image
	lastErr  error
	inflight chan struct{}
}

// fresh reports whether this entry can be served without re-rendering.
func (e *entry) fresh(ttl time.Duration, now time.Time) bool {
	return e.img.Valid() && now.Sub(e.img.RenderedAt) < ttl
}

type registry struct {
	mu      sync.Mutex
	entries map[string]*entry
}

// maxRegistryEntries bounds variant growth; a new variant beyond
// the cap evicts the coldest idle entry or is rejected explicitly.
const maxRegistryEntries = 512

func newRegistry() *registry { return &registry{entries: make(map[string]*entry)} }

// entryLocked returns symbol's slot, creating it on first sight. Callers
// must already hold r.mu — the name says so because every read of an
// entry's fields is made under that same lock.
func (r *registry) entryLocked(v variant) *entry {
	e, _ := r.entryLockedCapped(v)
	return e
}

// entryLockedCapped returns nil when the registry is full of
// in-flight entries and no cold entry can be evicted. Evicted
// images are returned for retirement by the caller.
func (r *registry) entryLockedCapped(v variant) (*entry, []Image) {
	key := v.key()
	if e, ok := r.entries[key]; ok {
		return e, nil
	}
	var evicted []Image
	if len(r.entries) >= maxRegistryEntries {
		var coldKey string
		var cold *entry
		for k, e := range r.entries {
			if e.inflight != nil {
				continue
			}
			if cold == nil || e.lastHit.Before(cold.lastHit) {
				coldKey, cold = k, e
			}
		}
		if cold == nil {
			return nil, nil
		}
		delete(r.entries, coldKey)
		if cold.img.Valid() {
			evicted = append(evicted, cold.img)
		}
	}
	e := &entry{symbol: v.symbol, v: v}
	r.entries[key] = e
	return e, evicted
}

// Stat is one symbol's cache state, as the stats endpoint reports it.
type Stat struct {
	Symbol string `json:"symbol"`
	// Key identifies the cached variant. It equals Symbol for the default
	// card and carries the currency and language otherwise, so the stats
	// output distinguishes two renderings of the same symbol instead of
	// showing what looks like a duplicate row.
	Key        string    `json:"key"`
	Lang       string    `json:"lang,omitempty"`
	Hits       uint64    `json:"hits"`
	URL        string    `json:"url,omitempty"`
	Price      float64   `json:"price,omitempty"`
	Currency   string    `json:"currency,omitempty"`
	RenderedAt time.Time `json:"rendered_at,omitempty"`
	Rendering  bool      `json:"rendering,omitempty"`
	Error      string    `json:"error,omitempty"`
}

// stats returns every known symbol, most-requested first — the same
// ordering hotSet ranks by, so the stats output literally shows which
// symbols the refresher is keeping warm and where the cutoff falls.
func (r *registry) stats() []Stat {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Stat, 0, len(r.entries))
	for _, e := range r.entries {
		s := Stat{
			Symbol:     e.symbol,
			Key:        e.v.statsKey(),
			Lang:       e.v.lang,
			Hits:       e.hits,
			URL:        e.img.URL,
			Price:      e.img.Price,
			Currency:   e.img.Currency,
			RenderedAt: e.img.RenderedAt,
			Rendering:  e.inflight != nil,
		}
		if e.lastErr != nil {
			s.Error = "render failed"
		}
		out = append(out, s)
	}
	sortByPopularity(out)
	return out
}

// hotSet is the refresher's work list: the n most-requested symbols. Ties
// break on the symbol name so the set is stable across ticks rather than
// shuffling with Go's map iteration order — a symbol shouldn't drop out of
// the warm set and back in just because another has the same hit count.
// Only default variants are eligible: see variant.isDefault for why.
func (r *registry) hotSet(n int) []variant {
	if n <= 0 {
		return nil
	}
	r.mu.Lock()
	entries := make([]*entry, 0, len(r.entries))
	for _, e := range r.entries {
		if e.v.isDefault() {
			entries = append(entries, e)
		}
	}
	r.mu.Unlock()
	sortEntriesByPopularity(entries)
	if len(entries) > n {
		entries = entries[:n]
	}
	out := make([]variant, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.v)
	}
	return out
}

func sortEntriesByPopularity(entries []*entry) {
	slices.SortFunc(entries, func(a, b *entry) int {
		if c := cmp.Compare(b.hits, a.hits); c != 0 {
			return c
		}
		return cmp.Compare(a.symbol, b.symbol)
	})
}

func sortByPopularity(s []Stat) {
	slices.SortFunc(s, func(a, b Stat) int {
		if c := cmp.Compare(b.Hits, a.Hits); c != 0 {
			return c
		}
		return cmp.Compare(a.Key, b.Key)
	})
}

// decay ages every hit counter down, once per refresh tick. Without it
// "popularity" would mean total requests since process start, so a symbol
// that was hammered an hour ago and forgotten would keep a slot in the hot
// set forever while a symbol that is busy right now waited behind it.
// Quartering per tick gives the ranking a memory of roughly the last
// minute or two at the default 15s interval — recent demand, which is the
// only kind that predicts the next request.
func (r *registry) decay() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.entries {
		e.hits = e.hits * 3 / 4
	}
}

// evictIdle drops entries nobody has asked for in idle and returns the
// images they were holding, for the caller to delete from the CDN. An
// entry with a render in flight is never evicted — some caller is waiting
// on it.
//
// The grace period matters: a consumer that was handed a URL may still be
// showing it, so a chart's file outlives the last request for it by a wide
// margin rather than being pulled the moment it goes cold.
func (r *registry) evictIdle(idle time.Duration, now time.Time) []Image {
	r.mu.Lock()
	defer r.mu.Unlock()
	var dead []Image
	for symbol, e := range r.entries {
		if e.inflight != nil || now.Sub(e.lastHit) < idle {
			continue
		}
		delete(r.entries, symbol)
		if e.img.Valid() {
			dead = append(dead, e.img)
		}
	}
	return dead
}

// forget drops one symbol's slot and returns the image it was holding, so
// the caller can delete that file from the CDN. The hit count goes with
// it: an explicitly invalidated symbol has no claim on the hot set until
// something asks for it again.
// forget drops every variant of one symbol — invalidating "gold18" has to
// mean all of it, not just the Persian Toman card that happens to key on
// the bare name.
func (r *registry) forget(symbol string) []Image {
	r.mu.Lock()
	defer r.mu.Unlock()
	var dead []Image
	for key, e := range r.entries {
		if e.symbol != symbol {
			continue
		}
		delete(r.entries, key)
		if e.img.Valid() {
			dead = append(dead, e.img)
		}
	}
	return dead
}

// defaultCardLang is the language the default card is labelled in — the
// currency service's own fallback, and therefore what this service has
// always rendered when asked for nothing in particular.
const defaultCardLang = "fa"
