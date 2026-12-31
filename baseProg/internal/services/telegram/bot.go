package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// botClient sends messages to one fixed Telegram chat via the Bot
// API. The token lives only in baseURL and never appears in any
// error or log: transport errors carry the full URL in Go, so they
// are deliberately not wrapped (TELEGRAM-05).
type botClient struct {
	baseURL string // "https://api.telegram.org/bot<token>"
	token   string
	chatID  string
	http    *http.Client
}

type sendMessageRequest struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type telegramAPIResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (c *botClient) redact(s string) string {
	if c.token == "" {
		// Derive from baseURL for test-constructed clients.
		if i := strings.Index(c.baseURL, "/bot"); i >= 0 {
			tok := strings.TrimPrefix(c.baseURL[i:], "/bot")
			if tok != "" {
				return strings.ReplaceAll(s, tok, "[redacted]")
			}
		}
		return s
	}
	return strings.ReplaceAll(s, c.token, "[redacted]")
}

// validAPIBaseURL requires https, except the explicit internal
// exception: single-label host or loopback (self-hosted bot-api).
func validAPIBaseURL(raw string) bool {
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

// SendMessage posts text with bounded retry on 429/5xx. Errors
// never include the bot token or the request URL.
func (c *botClient) SendMessage(ctx context.Context, text string) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		retryAfter, err := c.sendOnce(ctx, text)
		if err == nil {
			return nil
		}
		lastErr = err
		if retryAfter < 0 {
			return err // not retryable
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

// sendOnce returns (retryAfter, err); retryAfter < 0 means do not retry.
func (c *botClient) sendOnce(ctx context.Context, text string) (time.Duration, error) {
	body, err := json.Marshal(sendMessageRequest{ChatID: c.chatID, Text: text, ParseMode: "HTML"})
	if err != nil {
		return -1, fmt.Errorf("telegram: encode request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return -1, fmt.Errorf("telegram: build request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("telegram: request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, fmt.Errorf("telegram: read response failed")
	}
	var parsed telegramAPIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return -1, fmt.Errorf("telegram: malformed response (status %d)", resp.StatusCode)
	}
	if !parsed.OK {
		desc := c.redact(parsed.Description)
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
