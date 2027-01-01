package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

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
	"chart.image.updated.v1",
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
	// Dropped counts events this slow client missed since the last
	// delivered one; loss is explicit, never silent (ADMIN-06).
	Dropped int `json:"dropped,omitempty"`
}

const maxSSEClients = 32

type subscriber struct {
	ch      chan liveEvent
	dropped int
}

const maxPreview = 240

// Hub fans out live NATS events to every connected dashboard (SSE)
// client. One Hub per process, started once in cmd/admin/main.go.
type Hub struct {
	mu   sync.Mutex
	subs map[*subscriber]struct{}
	bus  *BusIdentity
}

func NewHub(bus *BusIdentity) *Hub {
	return &Hub{subs: make(map[*subscriber]struct{}), bus: bus}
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

// preview masks sensitive values and cuts on a rune boundary so a
// Persian payload is never split mid-character (F2-P2-04).
func preview(data []byte) string {
	s := maskPreview(data)
	if len(s) <= maxPreview {
		return s
	}
	cut := maxPreview
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func maskPreview(data []byte) string {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return string(data)
	}
	var mask func(any) any
	mask = func(x any) any {
		switch t := x.(type) {
		case map[string]any:
			out := make(map[string]any, len(t))
			for k, val := range t {
				lk := strings.ToLower(k)
				if strings.Contains(lk, "token") || strings.Contains(lk, "secret") ||
					strings.Contains(lk, "password") || strings.Contains(lk, "api_key") ||
					strings.Contains(lk, "apikey") || lk == "key" {
					out[k] = "[masked]"
				} else {
					out[k] = mask(val)
				}
			}
			return out
		case []any:
			out := make([]any, len(t))
			for i, val := range t {
				out[i] = mask(val)
			}
			return out
		default:
			return x
		}
	}
	b, err := json.Marshal(mask(v))
	if err != nil {
		return string(data)
	}
	return string(b)
}

func (h *Hub) broadcast(ev liveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		ev.Dropped = sub.dropped
		select {
		case sub.ch <- ev:
			sub.dropped = 0
		default: // a slow client never blocks the rest; loss is counted
			sub.dropped++
		}
	}
}

func (h *Hub) add() *subscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) >= maxSSEClients {
		return nil
	}
	sub := &subscriber{ch: make(chan liveEvent, 32)}
	h.subs[sub] = struct{}{}
	return sub
}

func (h *Hub) remove(sub *subscriber) {
	h.mu.Lock()
	delete(h.subs, sub)
	h.mu.Unlock()
}

// ServeSSE streams live events to one browser client as Server-Sent
// Events — plain text/event-stream, no library needed, just enough for
// a dashboard's own EventSource to consume.
func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	if !methodOnly(w, r, http.MethodGet) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	sub := h.add()
	if sub == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "too many event stream clients")
		return
	}
	defer h.remove(sub)
	ch := sub.ch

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
