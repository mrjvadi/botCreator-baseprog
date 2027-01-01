package admin

import (
	"context"
	"encoding/json"
	"log"
	"os"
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

// History accumulates status samples in memory, independent of whether
// any dashboard tab is open — Run (below) polls on its own schedule, so
// history exists even if nobody's watching. In-memory, not Redis: this
// panel deliberately has no Redis connection of its own (see the package
// doc comment) — history resets on restart, which is an acceptable
// trade for staying NATS-only. One process's view is also all that
// matters here (there's exactly one admin binary, unlike the
// multi-replica-aware services it monitors).
type History struct {
	mu      sync.Mutex
	samples map[string][]Sample
	file    string // ADMIN_HISTORY_FILE; empty = in-memory only, stated in the page
}

func NewHistory() *History {
	h := &History{samples: make(map[string][]Sample), file: os.Getenv("ADMIN_HISTORY_FILE")}
	if h.file != "" {
		if data, err := os.ReadFile(h.file); err == nil {
			var saved map[string][]Sample
			if json.Unmarshal(data, &saved) == nil {
				for svc, buf := range saved {
					if len(buf) > maxSamples {
						buf = buf[len(buf)-maxSamples:]
					}
					h.samples[svc] = buf
				}
			}
		}
	}
	return h
}

// Persisted reports whether history survives a panel restart.
func (h *History) Persisted() bool { return h.file != "" }

func (h *History) persistLocked() {
	if h.file == "" {
		return
	}
	data, err := json.Marshal(h.samples)
	if err != nil {
		return
	}
	tmp := h.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("admin: history persist failed: %v", err)
		return
	}
	if err := os.Rename(tmp, h.file); err != nil {
		log.Printf("admin: history persist rename failed: %v", err)
	}
}

func (h *History) record(service string, s Sample) {
	h.mu.Lock()
	defer h.mu.Unlock()
	buf := append(h.samples[service], s)
	if len(buf) > maxSamples {
		buf = buf[len(buf)-maxSamples:]
	}
	h.samples[service] = buf
	h.persistLocked()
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
