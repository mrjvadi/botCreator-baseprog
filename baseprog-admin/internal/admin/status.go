package admin

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/nats-io/nats.go"
)

// serviceProbe is one service's "am I reachable" check: a cheap,
// already-existing NATS request-reply endpoint, called with an empty
// body. Which fields the reply actually has doesn't matter for the
// probe itself — ANY reply (even a core.ErrBadRequest/ErrNotFound
// business error) proves the service process is up and its NATS
// endpoint is registered; only a timeout (no responder at all) means
// down. This is why the probe endpoint doesn't need a valid request
// body per service — an empty "{}" is enough everywhere.
type serviceProbe struct {
	Service  string
	Endpoint string
}

// probes lists one endpoint per service that actually exists (see
// Endpoints() in each service's own service.go) — deliberately the
// cheapest read each service has, not a business-meaningful choice.
// telegram has no NATS endpoints of its own (Endpoints() returns nil,
// it's a pure subscriber) so it's not probed this way — see
// StatusReport's own note field for it.
var probes = []serviceProbe{
	{"currency", "providers"},
	{"news", "latest"},
	{"movies", "latest"},
	{"music", "latest"},
	{"jokes", "categories"},
	{"fortune", "about"},
	{"weather", "geocode"},
	{"dictionary", "languages"},
	{"translation", "languages"},
}

// TriggerableAgents lists (service, agent) pairs the admin dashboard
// offers a "run now" button for — only real background fetch agents,
// not event-driven subscribers (telegram) or services with none at all
// (weather, translation). Some names are provider-derived (see e.g.
// movies/agent.go's Name()) and could drift if a service's provider
// selection ever changes — this is a best-effort preset list, not the
// only way to trigger: the dashboard also exposes a free-form
// service/agent field for anything not listed here.
var TriggerableAgents = []struct{ Service, Agent string }{
	{"currency", "tgju-fetcher"},
	{"currency", "wallex-ws"},
	{"currency", "tabdeal-ws"},
	{"currency", "binance-ws"},
	{"currency", "kraken-ws"},
	{"currency", "nobitex-ws"},
	{"currency", "bitpin-fetcher"},
	{"currency", "symbol-change-notifier"},
	{"currency", "usdt-peg-adjuster"},
	{"news", "global-news-fetcher"},
	{"movies", "tmdb-movies-fetcher"},
	{"music", "musicbrainz-music-fetcher"},
	{"jokes", "jokes-fetcher"},
	{"fortune", "ganjoor-hafez-sync"},
	{"dictionary", "dictionary-sync"},
}

// ServiceStatus is one probed service's result.
type ServiceStatus struct {
	Service   string `json:"service"`
	Up        bool   `json:"up"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
	// Detail carries the raw reply for services rich enough to be worth
	// surfacing directly (today: only currency's /providers) — nil for
	// every other service, which the dashboard just renders as up/down.
	Detail json.RawMessage `json:"detail,omitempty"`
}

// Client wraps *nats.Conn with exactly the operations this package
// needs (request, publish, subscribe) — a thin seam so the rest of the
// package never touches *nats.Conn directly, matching every other
// service's own Publisher/Subscriber pattern in this repo.
type Client struct {
	NC *nats.Conn
	// AdminToken/InternalToken mirror BASEPROG_ADMIN_TOKEN /
	// BASEPROG_INTERNAL_TOKEN on the baseProg side; empty means the
	// other side rejects admin/internal calls (fail-closed).
	AdminToken    string
	InternalToken string
}

// requestMsg builds a NATS request with identity headers. Operator is the
// panel-authenticated identity; it is never taken from a request body.
func (c *Client) requestMsg(subject string, payload []byte, operator string, admin bool) *nats.Msg {
	m := &nats.Msg{Subject: subject, Data: payload, Header: nats.Header{}}
	if admin && c.AdminToken != "" {
		m.Header.Set("X-Admin-Token", c.AdminToken)
	}
	if c.InternalToken != "" {
		m.Header.Set("X-Internal-Token", c.InternalToken)
	}
	if operator != "" {
		m.Header.Set("X-Operator-Id", operator)
	}
	return m
}

func (c *Client) request(subject string, timeout time.Duration) (*nats.Msg, error) {
	return c.NC.RequestMsg(c.requestMsg(subject, []byte("{}"), "", false), timeout)
}

func (c *Client) requestAs(subject string, payload []byte, operator string, admin bool) (*nats.Msg, error) {
	return c.NC.RequestMsg(c.requestMsg(subject, payload, operator, admin), keysRequestTimeout)
}

// Probe checks every service in probes concurrently and returns their
// statuses in the same order — a slow/unreachable service never delays
// the others.
func (c *Client) Probe(timeout time.Duration) []ServiceStatus {
	out := make([]ServiceStatus, len(probes))
	done := make(chan struct{}, len(probes))
	for i, p := range probes {
		go func(i int, p serviceProbe) {
			defer func() { done <- struct{}{} }()
			out[i] = c.probeOne(p, timeout)
		}(i, p)
	}
	for range probes {
		<-done
	}
	return out
}

func (c *Client) probeOne(p serviceProbe, timeout time.Duration) ServiceStatus {
	subject := "svc.v1." + p.Service + "." + p.Endpoint
	start := time.Now()
	msg, err := c.request(subject, timeout)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return ServiceStatus{Service: p.Service, Up: false, LatencyMS: latency, Error: err.Error()}
	}
	status := ServiceStatus{Service: p.Service, Up: true, LatencyMS: latency}
	if p.Service == "currency" && p.Endpoint == "providers" {
		status.Detail = json.RawMessage(msg.Data)
	}
	return status
}

// Trigger publishes to admin.trigger, the subject cmd/server's main.go
// listens on (if it's running with NATS available) to call
// core.Scheduler.Trigger for the named agent — see internal/core/agent.go.
func (c *Client) Trigger(operator, service, agent string) error {
	return c.publishControl(operator, "admin.trigger", service, agent)
}

// Pause/Resume are Trigger's siblings — same fire-and-forget shape,
// same "service/agent" addressing, calling core.Scheduler.Pause/Resume
// on the other end. There's no separate "disable this provider" NATS
// subject: currency's tgju/wallex/tabdeal providers each correspond
// 1:1 to one agent (tgju-fetcher/wallex-ws/tabdeal-ws — see
// ProviderAgents below), so pausing that agent IS disabling the
// provider, live, without inventing a second control mechanism.
func (c *Client) Pause(operator, service, agent string) error {
	return c.publishControl(operator, "admin.pause", service, agent)
}
func (c *Client) Resume(operator, service, agent string) error {
	return c.publishControl(operator, "admin.resume", service, agent)
}

func (c *Client) publishControl(operator, subject, service, agent string) error {
	payload, err := json.Marshal(map[string]string{"service": service, "agent": agent})
	if err != nil {
		return err
	}
	return c.NC.PublishMsg(c.requestMsg(subject, payload, operator, true))
}

// ProviderAgents maps each currency provider id (as shown in /providers'
// Detail) to the one agent that fetches it — see the Pause/Resume doc
// comment above for why this is how "disable a provider" works.
var ProviderAgents = map[string]string{
	"tgju":    "tgju-fetcher",
	"wallex":  "wallex-ws",
	"tabdeal": "tabdeal-ws",
	"binance": "binance-ws",
	"kraken":  "kraken-ws",
	"nobitex": "nobitex-ws",
	"bitpin":  "bitpin-fetcher",
}

// AllServices is every real service in the platform (see
// internal/platform/config/services.go's ServicesConfig) — the dashboard
// uses this for its per-service settings page, which every service has
// (even weather/translation/telegram, which have no probe or agents).
var AllServices = []string{
	"currency", "news", "movies", "music", "weather",
	"jokes", "fortune", "dictionary", "translation", "telegram",
}

// GetConfig fetches one service's read-only settings snapshot from
// admin.config.get — see cmd/server's subscribeAdminConfig. Read-only:
// there is no corresponding SetConfig, because no service in this
// platform has a way to change a setting live today (every Config is
// loaded once at process start) — see this repo's README.
func (c *Client) GetConfig(operator, service string) (json.RawMessage, error) {
	payload, err := json.Marshal(map[string]string{"service": service})
	if err != nil {
		return nil, err
	}
	msg, err := c.requestAs("admin.config.get", payload, operator, true)
	if err != nil {
		return nil, err
	}
	var res struct {
		Config json.RawMessage `json:"config"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return nil, err
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return res.Config, nil
}
