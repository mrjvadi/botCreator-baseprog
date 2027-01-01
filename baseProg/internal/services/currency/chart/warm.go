package chart

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/telegramapi"
	"baseprog/internal/platform/traffic"
)

// warmer makes Telegram fetch a chart's URL before anyone shows it.
//
// This exists because of a specific, measured failure. A chart is
// delivered to an inline result as a link preview, and Telegram renders a
// preview by fetching the URL itself — on its own schedule, and evidently
// not in time the first time it sees one. So a freshly rendered chart,
// which by definition has a URL Telegram has never seen, showed no
// picture at all; asking again a minute later worked, because by then
// Telegram had fetched it.
//
// Uploading the image to a Telegram chat by URL forces that fetch
// immediately. Verified as an A/B in a real channel: a warmed URL's
// preview rendered, an identical cold one's did not.
//
// The chat is an archive, not an audience — every chart this service
// renders is posted there and nobody is expected to read it. Warming is
// best-effort: a failure means one chart might show without a preview,
// never that the chart itself fails.
type warmer struct {
	apiBaseURL string
	token      string
	chatID     string
	http       *http.Client
	traffic    *traffic.Recorder

	mu       sync.Mutex
	tokens   float64
	lastWarm time.Time
}

// newWarmer returns nil when warming isn't configured, which is a
// perfectly good way to run this service — it just means consumers get
// whatever preview behaviour Telegram gives them.
func newWarmer(apiBaseURL, token, chatID string, timeout time.Duration) *warmer {
	if token == "" || chatID == "" {
		return nil
	}
	if apiBaseURL == "" {
		apiBaseURL = "https://api.telegram.org"
	}
	if !telegramapi.ValidBaseURL(apiBaseURL) {
		log.Printf("chart: warm api base url must be https (or internal single-label host) — warming disabled")
		return nil
	}
	return &warmer{
		apiBaseURL: strings.TrimRight(apiBaseURL, "/"),
		token:      token,
		chatID:     chatID,
		http:       &http.Client{Timeout: timeout},
	}
}

// warm posts imageURL to the archive chat so Telegram fetches and caches
// it, via the shared telegramapi client (C-P2-16).
func (w *warmer) warm(ctx context.Context, imageURL, caption string) error {
	w.mu.Lock()
	now := time.Now()
	if w.lastWarm.IsZero() {
		w.tokens = 20
	} else {
		w.tokens += now.Sub(w.lastWarm).Seconds() * 5
		if w.tokens > 20 {
			w.tokens = 20
		}
	}
	w.lastWarm = now
	if w.tokens < 1 {
		w.mu.Unlock()
		return nil
	}
	w.tokens--
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := &telegramapi.Client{
		BaseURL: w.apiBaseURL, Token: w.token, ChatID: w.chatID, HTTP: w.http,
		OnLeg: func(upload, download int64) { w.recordWarmTraffic(ctx, upload, download) },
	}
	if err := client.SendPhotoByURL(ctx, imageURL, caption); err != nil {
		return fmt.Errorf("sendPhoto: %s", w.redact(strings.TrimPrefix(err.Error(), "telegram: ")))
	}
	return nil
}

// warmImage is the call site's whole view of warming: safe on a nil
// warmer, never returns anything, never blocks longer than the client's
// own timeout.
func (s *Service) warmImage(ctx context.Context, q Quote, img Image) {
	if s.warm == nil {
		return
	}
	caption := fmt.Sprintf("%s — %s %s", strings.ToUpper(q.Symbol), formatNumber(q.Price), strings.ToUpper(q.Currency))
	if err := s.warm.warm(ctx, img.URL, caption); err != nil {
		log.Printf("chart: could not warm %s (%v) — its first preview may not render", q.Symbol, err)
	}
}

func (w *warmer) redact(s string) string { return telegramapi.Redact(s, w.token) }

// recordWarmTraffic records the warm legs in the platform bucket.
// A record failure does not fail the chart (warming is best-effort)
// but is always logged explicitly, token-redacted.
func (w *warmer) recordWarmTraffic(ctx context.Context, upload, download int64) {
	if w.traffic == nil {
		return
	}
	legs := []traffic.LegBytes{{Leg: traffic.LegExternalUpload, Bytes: upload}}
	if download > 0 {
		legs = append(legs, traffic.LegBytes{Leg: traffic.LegExternalDownload, Bytes: download})
	}
	if _, err := w.traffic.Record(ctx, traffic.Operation{
		Owner: traffic.PlatformOwner, Service: "currency", Endpoint: "chart-warm",
		Legs: legs,
	}); err != nil {
		log.Printf("chart: record chart-warm traffic: %s", w.redact(err.Error()))
	}
}
