package admin

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// eventSubjects is every NATS event subject a service in this platform
// actually publishes today — confirmed by grepping every service's own
// publish call sites, not guessed. telegram and translation publish
// nothing (telegram is a pure subscriber; translation's privacy
// contract forbids it), so they have no entry here.
var eventSubjects = []string{
	// currency's raw per-provider stream lives under internal.* on
	// purpose: its map keys are raw provider keys (wallex_btctmn, …), so
	// it names the upstream a price came from. Showing it here is fine —
	// this dashboard is the operator's own view — but it is deliberately
	// kept out of the consumer-facing namespace.
	"internal.currency.raw.updated",
	"internal.currency.raw.quote.updated.v1",
	// The consumer-facing counterpart: canonical symbols, no provider
	// identity anywhere in it. Worth watching next to the raw stream.
	"currency.symbol.price_changed.v1",
	"currency.provider.status_changed.v1",
	"events.news.updated",
	"events.movies.updated",
	"events.music.updated",
	"events.jokes.updated",
	"events.fortune.updated",
	"events.dictionary.updated",
}

// liveEvent is one NATS message re-shaped for the dashboard's event
// feed — subject plus a truncated preview of the payload (full
// payloads can be large batches of Quotes/articles/etc.; the feed is an
// activity indicator, not a data browser, so it only needs enough to
// show *that* and *roughly what* changed).
type liveEvent struct {
	Subject   string    `json:"subject"`
	Time      time.Time `json:"time"`
	SizeBytes int       `json:"size_bytes"`
	Preview   string    `json:"preview"`
}

const maxPreview = 240

// Hub fans out live NATS events to every connected dashboard (SSE)
// client. One Hub per process, started once in cmd/admin/main.go.
type Hub struct {
	mu   sync.Mutex
	subs map[chan liveEvent]struct{}
	bus  *BusIdentity
}

func NewHub(bus *BusIdentity) *Hub {
	return &Hub{subs: make(map[chan liveEvent]struct{}), bus: bus}
}

// eventPublishers is the only identity allowed to publish each
// feed subject; a forged or unsigned event is dropped, never shown
// as platform state (LAW-BASEPROG-INTERNAL-12).
var eventPublishers = map[string]string{
	"internal.currency.raw.updated":          "currency",
	"internal.currency.raw.quote.updated.v1": "currency",
	"currency.symbol.price_changed.v1":       "currency",
	"currency.provider.status_changed.v1":    "currency",
	"events.news.updated":                    "news",
	"events.movies.updated":                  "movies",
	"events.music.updated":                   "music",
	"events.jokes.updated":                   "jokes",
	"events.fortune.updated":                 "fortune",
	"events.dictionary.updated":              "dictionary",
}

// Subscribe registers nc's handlers for every known event subject and
// starts fanning them into the hub. Call once at startup.
func (h *Hub) Subscribe(nc *nats.Conn) error {
	for _, subject := range eventSubjects {
		subject := subject
		if _, err := nc.Subscribe(subject, func(m *nats.Msg) {
			sender, err := h.bus.verify(m, subject)
			if err != nil || sender != eventPublishers[subject] {
				return // forged or unsigned event: never displayed
			}
			h.broadcast(liveEvent{
				Subject:   subject,
				Time:      time.Now().UTC(),
				SizeBytes: len(m.Data),
				Preview:   preview(m.Data),
			})
		}); err != nil {
			return err
		}
	}
	return nil
}

func preview(data []byte) string {
	s := string(data)
	if len(s) <= maxPreview {
		return s
	}
	return s[:maxPreview] + "…"
}

func (h *Hub) broadcast(ev liveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default: // a slow/gone client must never block the broadcaster for everyone else
		}
	}
}

func (h *Hub) add() chan liveEvent {
	ch := make(chan liveEvent, 32)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) remove(ch chan liveEvent) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

// ServeSSE streams live events to one browser client as Server-Sent
// Events — plain text/event-stream, no library needed, just enough for
// a dashboard's own EventSource to consume.
func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := h.add()
	defer h.remove(ch)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if _, err := w.Write([]byte("data: " + string(data) + "\n\n")); err != nil {
				return
			}
			flusher.Flush()
		case <-time.After(25 * time.Second):
			// keep-alive comment: a mid client/proxy has no other reason to
			// know this connection is still alive during a quiet spell.
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
