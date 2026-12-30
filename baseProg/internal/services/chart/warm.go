package chart

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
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
	form := url.Values{
		"chat_id":              {w.chatID},
		"photo":                {imageURL},
		"caption":              {caption},
		"disable_notification": {"true"},
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendPhoto", w.apiBaseURL, w.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := w.http.Do(req)
	if err != nil {
		// The token is only ever in the URL, and Go puts the URL in this
		// error — so it is deliberately not included in what gets logged.
		return fmt.Errorf("sendPhoto: request failed")
	}
	defer resp.Body.Close()

	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("sendPhoto: unreadable response (%s)", resp.Status)
	}
	if !body.OK {
		return fmt.Errorf("sendPhoto: %s", body.Description)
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
