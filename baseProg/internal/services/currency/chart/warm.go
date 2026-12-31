package chart

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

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

// validTelegramBaseURL requires https, except the explicit
// internal-network exception: a single-label host or loopback
// (the self-hosted bot-api on the private network).
func validTelegramBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return !strings.Contains(host, ".")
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
	if !validTelegramBaseURL(apiBaseURL) {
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
// it. Returns the error only for logging; no caller acts on it.
//
// sendPhoto is given the URL rather than the bytes on purpose: the point
// is to make Telegram's own servers pull from our CDN, which is exactly
// the request a link preview would later make.
func (w *warmer) warm(ctx context.Context, imageURL, caption string) error {
	// Rate cap + short separate deadline: warming never holds a
	// render to its own timeout.
	w.mu.Lock()
	now := time.Now()
	if w.lastWarm.IsZero() {
		w.tokens = 20
	} else {
		w.tokens += now.Sub(w.lastWarm).Seconds() * 5 // 5/s sustained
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
	form := url.Values{
		"chat_id":              {w.chatID},
		"photo":                {imageURL},
		"caption":              {caption},
		"disable_notification": {"true"},
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendPhoto", w.apiBaseURL, w.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		// The raw error carries the endpoint URL, token included
		// (a control character in the token lands here): never
		// return or log it (C-P1-09, same rule as telegram/bot.go).
		return fmt.Errorf("sendPhoto: create request failed")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := w.http.Do(req)
	if err != nil {
		// The token is only ever in the URL, and Go puts the URL in this
		// error — so it is deliberately not included in what gets logged.
		// The upload leg was still attempted: record it (below), then
		// report the failure. Warming stays best-effort for the chart,
		// but a traffic-record failure is logged explicitly, never
		// silently dropped and never with the token.
		w.recordWarmTraffic(ctx, int64(len(form.Encode())), 0)
		return fmt.Errorf("sendPhoto: request failed")
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	// Both legs count on every outcome, not only success: the form
	// went up and the response came down either way.
	w.recordWarmTraffic(ctx, int64(len(form.Encode())), int64(len(raw)))
	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return fmt.Errorf("sendPhoto: unreadable response (%s)", resp.Status)
	}
	if !body.OK {
		return fmt.Errorf("sendPhoto: %s", w.redact(body.Description))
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

// redact masks the bot token (raw and URL-escaped forms) in any
// text that could reach an error or a log.
func (w *warmer) redact(s string) string {
	if w.token == "" {
		return s
	}
	s = strings.ReplaceAll(s, w.token, "[redacted]")
	if esc := url.PathEscape(w.token); esc != w.token {
		s = strings.ReplaceAll(s, esc, "[redacted]")
	}
	return s
}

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
