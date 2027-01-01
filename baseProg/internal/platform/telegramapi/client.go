// Package telegramapi is the one shared Telegram Bot API client
// (C-P2-16): telegram service and chart warmer use it instead of
// parallel copies. The bot token never appears in errors or logs:
// raw, PathEscape and QueryEscape forms are redacted, and transport
// errors (which carry the URL) are never wrapped.
package telegramapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ValidBaseURL is the one central Bot API host gate
// (LAW-BASEPROG-API-16 round 2): exactly https on
// api.telegram.org, or http on a registered internal host
// (single-label name or loopback, for a self-hosted bot-api).
// Every other host, scheme, credential, path, query, fragment
// or port is refused, so a consumer bot token can never be
// sent to an arbitrary host through config or sender wiring.
// Config validation, sender construction and every send check
// this same gate.
func ValidBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port != "" {
		n := 0
		for _, r := range port {
			if r < '0' || r > '9' {
				return false
			}
			n = n*10 + int(r-'0')
		}
		if n < 1 || n > 65535 {
			return false
		}
	}
	switch u.Scheme {
	case "https":
		return host == "api.telegram.org" && (port == "" || port == "443")
	case "http":
		if ip := net.ParseIP(host); ip != nil {
			return ip.IsLoopback()
		}
		// Single-label internal name only: no dot, no trailing
		// dot, no underscore or edge hyphen, and never a numeric
		// or hex form that could spell an IP address.
		if host == "" || strings.Contains(host, ".") || len(host) > 63 ||
			strings.HasPrefix(host, "-") || strings.HasSuffix(host, "-") ||
			strings.HasPrefix(host, "0x") {
			return false
		}
		numeric := true
		for _, r := range host {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
			if r < '0' || r > '9' {
				numeric = false
			}
		}
		return !numeric
	}
	return false
}

// Redact masks a token in every form it can reach a log or error:
// raw, PathEscape, QueryEscape (space as +) and percent-encoding of
// any byte with upper, lower or mixed hex (%3A, %3a, %2d, %5f,
// %2b, %2f — checkpoint 92 C-1). Each byte matches either itself or
// its %XX form case-insensitively, so no combination survives.
func Redact(s, token string) string {
	if token == "" {
		return s
	}
	var b strings.Builder
	b.WriteString("(?i)")
	for i := 0; i < len(token); i++ {
		c := token[i]
		b.WriteString("(?:")
		b.WriteString(regexp.QuoteMeta(string(c)))
		if c == ' ' {
			b.WriteString(`|\+`)
		}
		fmt.Fprintf(&b, "|%%%02x)", c)
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return strings.ReplaceAll(s, token, "[redacted]")
	}
	return re.ReplaceAllString(s, "[redacted]")
}

type Client struct {
	BaseURL string // api base without /bot<token>
	Token   string
	ChatID  string
	HTTP    *http.Client
	// OnLeg, when set, receives upload/download byte counts for
	// every attempted call (traffic metering stays with caller).
	OnLeg func(upload, download int64)
}

type apiResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) endpoint(method string) string {
	base := strings.TrimRight(c.BaseURL, "/")
	// Accept a base that already ends in /bot<token> (telegram
	// service construction) without duplicating the token.
	if strings.HasSuffix(base, "/bot"+c.Token) && c.Token != "" {
		return base + "/" + method
	}
	return base + "/bot" + c.Token + "/" + method
}

// SendMessage posts HTML text with bounded retry on 429/5xx.
func (c *Client) SendMessage(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]string{
		"chat_id": c.ChatID, "text": text, "parse_mode": "HTML",
	})
	if err != nil {
		return fmt.Errorf("telegram: encode request")
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		retryAfter, err := c.post(ctx, "sendMessage", "application/json", body)
		if err == nil {
			return nil
		}
		lastErr = err
		if retryAfter < 0 {
			return err
		}
		wait := retryAfter
		if wait == 0 {
			wait = time.Duration(attempt+1) * 200 * time.Millisecond
		}
		if wait > 5*time.Second {
			wait = 5 * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return lastErr
}

// SendPhotoByURL posts a photo URL with caption (chart warming).
func (c *Client) SendPhotoByURL(ctx context.Context, imageURL, caption string) error {
	form := url.Values{
		"chat_id":              {c.ChatID},
		"photo":                {imageURL},
		"caption":              {caption},
		"disable_notification": {"true"},
	}
	_, err := c.post(ctx, "sendPhoto", "application/x-www-form-urlencoded", []byte(form.Encode()))
	return err
}

// post returns (retryAfter, err); retryAfter < 0 means do not retry.
func (c *Client) post(ctx context.Context, method, contentType string, body []byte) (time.Duration, error) {
	if !ValidBaseURL(c.BaseURL) {
		return -1, fmt.Errorf("telegram: bot api base url refused by host gate")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(body))
	if err != nil {
		return -1, fmt.Errorf("telegram: build request failed")
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if c.OnLeg != nil {
			c.OnLeg(int64(len(body)), 0)
		}
		return 0, fmt.Errorf("telegram: request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if c.OnLeg != nil {
		c.OnLeg(int64(len(body)), int64(len(raw)))
	}
	if err != nil {
		return 0, fmt.Errorf("telegram: read response failed")
	}
	var parsed apiResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return -1, fmt.Errorf("telegram: malformed response (status %d)", resp.StatusCode)
	}
	if !parsed.OK {
		desc := Redact(parsed.Description, c.Token)
		if resp.StatusCode == http.StatusTooManyRequests || parsed.Parameters.RetryAfter > 0 {
			return time.Duration(parsed.Parameters.RetryAfter) * time.Second,
				fmt.Errorf("telegram: api error: %s", desc)
		}
		if resp.StatusCode >= 500 {
			return 0, fmt.Errorf("telegram: api error: %s", desc)
		}
		return -1, fmt.Errorf("telegram: api error: %s", desc)
	}
	return -1, nil
}

// APIError is the structured Bot API failure the send queue
// (LAW-BASEPROG-API-16) acts on: RetryAfter is honored exactly,
// Blocked marks a chat that blocked the bot (403) so the queue
// removes it, and Description is already token-redacted.
type APIError struct {
	Status      int
	RetryAfter  time.Duration
	Blocked     bool
	Description string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram: api error %d: %s", e.Status, e.Description)
}

// SendToChat posts one message to one chat with no internal
// retry: the queue owns pacing, priority and retry_after.
func (c *Client) SendToChat(ctx context.Context, chatID, text, parseMode string) error {
	payload := map[string]string{"chat_id": chatID, "text": text}
	if parseMode != "" {
		payload["parse_mode"] = parseMode
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("telegram: encode request")
	}
	return c.postOnce(ctx, "sendMessage", body)
}

func (c *Client) postOnce(ctx context.Context, method string, body []byte) error {
	if !ValidBaseURL(c.BaseURL) {
		return &APIError{Status: 0, Description: "bot api base url refused by host gate"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("telegram: build request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if c.OnLeg != nil {
			c.OnLeg(int64(len(body)), 0)
		}
		return fmt.Errorf("telegram: request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if c.OnLeg != nil {
		c.OnLeg(int64(len(body)), int64(len(raw)))
	}
	if err != nil {
		return fmt.Errorf("telegram: read response failed")
	}
	var parsed apiResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return &APIError{Status: resp.StatusCode, Description: "malformed response"}
	}
	if parsed.OK {
		return nil
	}
	desc := Redact(parsed.Description, c.Token)
	return &APIError{
		Status:      resp.StatusCode,
		RetryAfter:  time.Duration(parsed.Parameters.RetryAfter) * time.Second,
		Blocked:     resp.StatusCode == http.StatusForbidden,
		Description: desc,
	}
}
