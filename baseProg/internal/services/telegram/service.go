package telegram

import (
	"log"
	"net/http"
	"os"
	"strings"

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
}

type Service struct {
	agent *notifyAgent // nil disables the service entirely (no config, no NATS)
}

// New returns a Service with no agents (not fatal) if cfg.Enabled is
// false (bot token/chat id unset), NATS is unavailable, or no symbols
// are configured — this is a narrow, optional notifier, not something
// every deployment needs configured.
func New(cfg Config) *Service {
	if !cfg.Enabled {
		log.Printf("telegram: TELEGRAM_BOT_TOKEN/TELEGRAM_CHAT_ID not set — price notifier disabled")
		return &Service{}
	}
	if cfg.Subscribe == nil {
		log.Printf("telegram: NATS unavailable — price notifier disabled")
		return &Service{}
	}
	if len(cfg.Symbols) == 0 {
		log.Printf("telegram: no symbols configured (TELEGRAM_SYMBOLS) — price notifier disabled")
		return &Service{}
	}

	token := os.Getenv(cfg.BotTokenEnv)
	symbols := make(map[string]bool, len(cfg.Symbols))
	for _, s := range cfg.Symbols {
		symbols[strings.ToLower(strings.TrimSpace(s))] = true
	}

	return &Service{
		agent: &notifyAgent{
			subscribe: cfg.Subscribe,
			bot: &botClient{
				baseURL: cfg.APIBaseURL + "/bot" + token,
				chatID:  cfg.ChatID,
				http:    &http.Client{Timeout: cfg.Timeout},
			},
			symbols:        symbols,
			reconnectDelay: cfg.ReconnectDelay,
		},
	}
}

func (s *Service) Name() string    { return "telegram" }
func (s *Service) Version() string { return "v1" }

// Endpoints is empty — this service has no HTTP/NATS API of its own, it
// only reacts to currency's events.
func (s *Service) Endpoints() []core.Endpoint { return nil }

func (s *Service) Agents() []core.Agent {
	if s.agent == nil {
		return nil
	}
	return []core.Agent{s.agent}
}
