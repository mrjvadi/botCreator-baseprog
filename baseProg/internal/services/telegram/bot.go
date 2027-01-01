package telegram

import (
	"context"
	"net/http"
	"strings"

	"baseprog/internal/platform/telegramapi"
)

// botClient is a thin adapter over the shared telegramapi client
// (C-P2-16). baseURL keeps the historical ".../bot<token>" shape
// tests construct; token is derived when not set explicitly.
type botClient struct {
	baseURL string
	token   string
	chatID  string
	http    *http.Client
}

type sendMessageRequest struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

func (c *botClient) client() *telegramapi.Client {
	token := c.token
	base := c.baseURL
	if token == "" {
		if i := strings.Index(base, "/bot"); i >= 0 {
			token = base[i+len("/bot"):]
			base = base[:i]
		}
	} else {
		base = strings.TrimSuffix(base, "/bot"+token)
	}
	return &telegramapi.Client{BaseURL: base, Token: token, ChatID: c.chatID, HTTP: c.http}
}

func (c *botClient) redact(s string) string {
	return telegramapi.Redact(s, c.client().Token)
}

func validAPIBaseURL(raw string) bool { return telegramapi.ValidBaseURL(raw) }

func (c *botClient) SendMessage(ctx context.Context, text string) error {
	return c.client().SendMessage(ctx, text)
}
