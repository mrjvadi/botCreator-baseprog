package admin

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"sort"
	"sync"
	"time"
)

// Sample is one point in a service's latency/up-down history.
type Sample struct {
	Time      time.Time `json:"time"`
	Up        bool      `json:"up"`
	LatencyMS int64     `json:"latency_ms"`
}

// maxSamples caps each service's ring buffer — at the 30s poll interval
// Run uses, 200 samples is ~100 minutes of history, enough for an
// operator to see a recent trend without the buffer growing unbounded.
const maxSamples = 200

// maxHistoryServices caps distinct service keys loaded from the
// history file (ADMIN-05 round-2 amendment): a poisoned or stale
// file with hundreds of keys never grows memory unbounded.
const maxHistoryServices = 64

// historyPersistWindow coalesces file writes: recording a sample
// does not rewrite the whole file every time.
const historyPersistWindow = 5 * time.Second

// History accumulates status samples in memory, independent of whether
// any dashboard tab is open — Run (below) polls on its own schedule, so
// history exists even if nobody's watching. In-memory, not Redis: this
// panel deliberately has no Redis connection of its own (see the package
// doc comment) — history resets on restart, which is an acceptable
// trade for staying NATS-only. One process's view is also all that
// matters here (there's exactly one admin binary, unlike the
// multi-replica-aware services it monitors).
type History struct {
	mu        sync.Mutex
	samples   map[string][]Sample
	file      string // ADMIN_HISTORY_FILE; empty = in-memory only, stated in the page
	persisted bool   // true only after a write actually succeeded
	dirty     bool
	lastWrite time.Time
	timer     *time.Timer
}

func NewHistory() *History {
	h := &History{samples: make(map[string][]Sample), file: os.Getenv("ADMIN_HISTORY_FILE")}
	if h.file != "" {
		if data, err := os.ReadFile(h.file); err == nil {
			var saved map[string][]Sample
			if json.Unmarshal(data, &saved) == nil {
				type entry struct {
					svc    string
					buf    []Sample
					latest time.Time
				}
				entries := make([]entry, 0, len(saved))
				for svc, buf := range saved {
					if len(buf) > maxSamples {
						buf = buf[len(buf)-maxSamples:]
					}
					var latest time.Time
					if len(buf) > 0 {
						latest = buf[len(buf)-1].Time
					}
					entries = append(entries, entry{svc, buf, latest})
				}
				sort.Slice(entries, func(i, j int) bool {
					return entries[i].latest.After(entries[j].latest)
				})
				if len(entries) > maxHistoryServices {
					entries = entries[:maxHistoryServices]
				}
				for _, e := range entries {
					h.samples[e.svc] = e.buf
				}
			}
		}
	}
	return h
}

// Persisted reports whether history actually survives a panel
// restart: true only after a write succeeded, never merely
// because ADMIN_HISTORY_FILE is set.
func (h *History) Persisted() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.persisted
}

func (h *History) persistLocked() {
	if h.file == "" {
		h.persisted = false
		return
	}
	data, err := json.Marshal(h.samples)
	if err != nil {
		h.persisted = false
		return
	}
	tmp := h.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("admin: history persist failed: %v", err)
		h.persisted = false
		return
	}
	if err := os.Rename(tmp, h.file); err != nil {
		log.Printf("admin: history persist rename failed: %v", err)
		h.persisted = false
		return
	}
	h.persisted = true
	h.dirty = false
	h.lastWrite = time.Now()
}

// persistCoalescedLocked writes now when the window has elapsed,
// otherwise schedules one flush for the whole burst.
func (h *History) persistCoalescedLocked() {
	if h.file == "" {
		return
	}
	if h.lastWrite.IsZero() || time.Since(h.lastWrite) >= historyPersistWindow {
		h.persistLocked()
		return
	}
	h.dirty = true
	if h.timer == nil {
		h.timer = time.AfterFunc(historyPersistWindow, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.timer = nil
			if h.dirty {
				h.persistLocked()
			}
		})
	}
}

func (h *History) record(service string, s Sample) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, exists := h.samples[service]; !exists && len(h.samples) >= maxHistoryServices {
		return
	}
	buf := append(h.samples[service], s)
	if len(buf) > maxSamples {
		buf = buf[len(buf)-maxSamples:]
	}
	h.samples[service] = buf
	h.persistCoalescedLocked()
}

// Snapshot returns a copy of every service's accumulated samples — safe
// to hand to the JSON encoder without holding the lock while it runs.
func (h *History) Snapshot() map[string][]Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string][]Sample, len(h.samples))
	for svc, buf := range h.samples {
		cp := make([]Sample, len(buf))
		copy(cp, buf)
		out[svc] = cp
	}
	return out
}

// Run polls client.Probe on its own interval and records into h until ctx
// is cancelled — call it once as a goroutine from cmd/admin/main.go.
func (h *History) Run(ctx context.Context, client *Client, interval time.Duration) {
	record := func() {
		for _, s := range client.Probe(4 * time.Second) {
			h.record(s.Service, Sample{Time: time.Now().UTC(), Up: s.Up, LatencyMS: s.LatencyMS})
		}
	}
	record()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			record()
		}
	}
}
