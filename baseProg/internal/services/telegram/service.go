package telegram

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// Config combines this service's own typed settings with the runtime
// handle main.go builds once and injects (see currency's Config for the
// convention this follows). No Redis/Mongo — this service has no
// storage of any kind. cfg.Enabled is computed by the platform config
// loader from whether BotTokenEnv/ChatID resolve to non-empty values
// (see internal/platform/config/loader.go) — the exact same "no-op
// service if unconfigured" condition this file checked inline before.
type Config struct {
	platformconfig.TelegramConfig
	Subscribe Subscriber
	// Queue runtime handles (LAW-BASEPROG-API-16): shared Redis
	// and Mongo from main; Sender injects the fake simulator in
	// tests/local mode, nil builds the real Bot API sender.
	Redis  *redis.Client
	Mongo  *mongo.Database
	Sender Sender
}

type Service struct {
	agent *notifyAgent // nil disables the notifier entirely
	queue *queue       // nil when the send queue is disabled
	// accounts is the telegram account/lease section core. It is
	// test-data only in this wave: real accounts and handover stay
	// blocked until owner decisions 1 and 2 (TELEGRAM-09..16).
	accounts *accountSection
}

// New returns a Service with no agents (not fatal) if cfg.Enabled is
// false (bot token/chat id unset), NATS is unavailable, or no symbols
// are configured — this is a narrow, optional notifier, not something
// every deployment needs configured.
func New(cfg Config) *Service {
	svc := &Service{accounts: newAccountSection(nil)}
	if cfg.QueueEnabled {
		svc.queue = newQueue(cfg)
	}
	notifierConfigured := os.Getenv(cfg.BotTokenEnv) != "" && cfg.ChatID != ""
	if !notifierConfigured {
		log.Printf("telegram: TELEGRAM_BOT_TOKEN/TELEGRAM_CHAT_ID not set — price notifier disabled")
		return svc
	}
	if cfg.Subscribe == nil {
		log.Printf("telegram: NATS unavailable — price notifier disabled")
		return svc
	}
	symbols := make(map[string]bool, len(cfg.Symbols))
	for _, s := range cfg.Symbols {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			symbols[s] = true
		}
	}
	if len(symbols) == 0 {
		log.Printf("telegram: no symbols configured (TELEGRAM_SYMBOLS) — price notifier disabled")
		return svc
	}
	// Half-configured is fail-closed: enabled but token/chat/base
	// incomplete disables loudly, never builds a tokenless URL.
	token := os.Getenv(cfg.BotTokenEnv)
	apiBase := strings.TrimRight(cfg.APIBaseURL, "/")
	if apiBase == "" {
		apiBase = "https://api.telegram.org"
	}
	if token == "" || strings.TrimSpace(cfg.ChatID) == "" || !validAPIBaseURL(apiBase) {
		log.Printf("telegram: incomplete or insecure config (token/chat/https) — price notifier disabled")
		return svc
	}

	svc.agent = &notifyAgent{
		subscribe: cfg.Subscribe,
		bot: &botClient{
			baseURL: apiBase + "/bot" + token,
			token:   token,
			chatID:  cfg.ChatID,
			http:    &http.Client{Timeout: cfg.Timeout},
		},
		symbols:        symbols,
		reconnectDelay: cfg.ReconnectDelay,
	}
	return svc
}

func (s *Service) Name() string    { return "telegram" }
func (s *Service) Version() string { return "v1" }

// Endpoints is the send-queue consumer surface
// (LAW-BASEPROG-API-16) when the queue is enabled; the price
// notifier itself stays a pure subscriber.
func (s *Service) Endpoints() []core.Endpoint {
	if s.queue == nil {
		return nil
	}
	return []core.Endpoint{
		{Name: "bot-register", Handler: s.queue.botRegister},
		{Name: "bot-list", Handler: s.queue.botList},
		{Name: "bot-delete", Handler: s.queue.botDelete},
		{Name: "send", Handler: s.queue.send},
		{Name: "status", Handler: s.queue.status},
		{Name: "cancel", Handler: s.queue.cancel},
		{Name: "usage", Handler: s.queue.usage},
	}
}

func (s *Service) Agents() []core.Agent {
	var agents []core.Agent
	if s.agent != nil {
		agents = append(agents, s.agent)
	}
	if s.queue != nil {
		agents = append(agents, &queueAgent{q: s.queue})
	}
	return agents
}
