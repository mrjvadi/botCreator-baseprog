package admin

import (
	"encoding/json"
	"net/http"
	"regexp"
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
	"chart.image.updated.v1":                 "chart",
}

// Subscribe registers nc's handlers for every known event subject and
// starts fanning them into the hub. Call once at startup.
func (h *Hub) Subscribe(nc *nats.Conn) error {
	for _, subject := range eventSubjects {
		subject := subject
		if _, err := nc.Subscribe(subject, func(m *nats.Msg) {
			h.handleEvent(subject, m)
		}); err != nil {
			return err
		}
	}
	return nil
}

// handleEvent verifies the publisher identity of one feed event
// and broadcasts it only when the signed sender is the registered
// publisher for that subject (round 2: chart included). A forged,
// unsigned, or wrong-publisher event is dropped, never displayed.
func (h *Hub) handleEvent(subject string, m *nats.Msg) bool {
	publisher, registered := eventPublishers[subject]
	if !registered || h.bus == nil {
		return false
	}
	sender, err := h.bus.verify(m, subject)
	if err != nil || sender != publisher {
		return false
	}
	h.broadcast(liveEvent{
		Subject:   subject,
		Time:      time.Now().UTC(),
		SizeBytes: len(m.Data),
		Preview:   preview(m.Data),
	})
	return true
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

// sensitiveKey reports whether a preview key names credential
// material in any common family (round 2): authorization,
// credential, seed, cookie, session, private, token, secret,
// password, api key, or a bare key. Matching is on the normalized
// key (lowercase, separators removed) so api-key, apiKey and
// API_KEY are the same family.
func sensitiveKey(k string) bool {
	lk := strings.ToLower(k)
	norm := strings.NewReplacer("-", "", "_", "", ".", "").Replace(lk)
	if norm == "key" {
		return true
	}
	for _, family := range []string{
		"authorization", "credential", "seed", "cookie", "session",
		"private", "token", "secret", "password", "passwd",
		"apikey", "accesskey", "signingkey", "bearer",
	} {
		if strings.Contains(norm, family) {
			return true
		}
	}
	return false
}

var credentialAssignment = regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?key|signing[_-]?key|private[_-]?key|password|passwd|secret|credential|authorization|cookie|session|seed)\s*[:=]\s*\S+`)

func maskPreview(data []byte) string {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		// A non-JSON payload is never shown raw (round 2): only a
		// fixed marker with its size reaches the browser.
		return "[non-JSON payload masked]"
	}
	// A JSON string or string-array payload is masked whole: a bare
	// string can carry a bearer token with no key to match.
	switch v.(type) {
	case string:
		return "[string payload masked]"
	case []any:
		allStrings := true
		for _, item := range v.([]any) {
			if _, ok := item.(string); !ok {
				allStrings = false
			}
		}
		if allStrings && len(v.([]any)) > 0 {
			return "[string payload masked]"
		}
	}
	var mask func(any) any
	mask = func(x any) any {
		switch t := x.(type) {
		case map[string]any:
			out := make(map[string]any, len(t))
			for k, val := range t {
				if sensitiveKey(k) {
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
		case string:
			lower := strings.ToLower(t)
			if strings.Contains(lower, "bearer ") || strings.Contains(lower, "token") ||
				credentialAssignment.MatchString(t) {
				// Credential assignments inside free text
				// (api_key=... / password: ... in a note) are
				// masked whole (ADMIN-21 round-2 amendment).
				return "[masked]"
			}
			return t
		default:
			return x
		}
	}
	b, err := json.Marshal(mask(v))
	if err != nil {
		return "[payload masked]"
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
