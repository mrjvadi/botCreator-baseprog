package admin

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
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
	{"cdn", "list"},
	{"chart", "chart"},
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
	Service string `json:"service"`
	Up      bool   `json:"up"`
	// State is up, degraded (reachable but the probe reply was an
	// error) or down (no responder) — ADMIN-04 amendment: an error
	// reply is never displayed as plain health.
	State     string `json:"state"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
	// Detail carries the raw reply for services rich enough to be worth
	// surfacing directly (today: only currency's /providers) — nil for
	// every other service, which the dashboard just renders as up/down.
	Detail json.RawMessage `json:"detail,omitempty"`
}

// Client wraps *nats.Conn with exactly the operations this package
// needs. Every message is signed as the admin-panel identity with
// the operator/role delegation from the panel session, and every
// reply must be signed by the expected identity (platform for
// admin.*, the service itself for svc.v1.*) or it is forged and
// rejected (LAW-BASEPROG-INTERNAL-12). There is no shared token.
type Client struct {
	NC  *nats.Conn
	Bus *BusIdentity

	// Probe cache (F2-P2-05): dashboard polls and the history
	// recorder share one probe round instead of multiplying load.
	probeMu     sync.Mutex
	probeCache  []ServiceStatus
	probeCached time.Time
}

// requestAs signs and sends one request, then verifies the reply.
func (c *Client) requestAs(subject string, payload []byte, operator, role string) (*nats.Msg, error) {
	return c.requestScoped(subject, payload, operator, role, "", "")
}

// requestScoped is the general panel request path. With an empty
// scope it signs the plain delegation (and refuses nil admin
// subjects); with a scope+instance it signs through signScoped so
// the scope and instance travel inside the signed envelope.
func (c *Client) requestScoped(subject string, payload []byte, operator, role, scope, instance string) (*nats.Msg, error) {
	if c == nil || c.Bus == nil || c.NC == nil {
		return nil, errors.New("bus not connected")
	}
	m := &nats.Msg{Subject: subject, Data: payload, Header: nats.Header{}}
	var err error
	if scope == "" && instance == "" {
		err = c.Bus.sign(m, subject, operator, role)
	} else {
		err = c.Bus.signScoped(m, subject, operator, role, scope, instance)
	}
	if err != nil {
		return nil, err
	}
	msg, err := c.NC.RequestMsg(m, keysRequestTimeout)
	if err != nil {
		return nil, err
	}
	// A micro error reply (Nats-Service-Error header) is unsigned by
	// design of the transport; it can only report failure, never
	// data, so it is passed through for headerError handling. A
	// data reply must carry the expected identity's signature.
	if msg.Header.Get("Nats-Service-Error") == "" {
		expect := "platform"
		if parts := strings.Split(subject, "."); len(parts) >= 3 && parts[0] == "svc" {
			expect = parts[2]
		}
		sender, err := c.Bus.verify(msg, subject)
		if err != nil || sender != expect {
			return nil, errors.New("unsigned or forged bus reply")
		}
	}
	return msg, nil
}

// Probe checks every service in probes concurrently and returns their
// statuses in the same order — a slow/unreachable service never delays
// the others.
func (c *Client) Probe(timeout time.Duration) []ServiceStatus {
	c.probeMu.Lock()
	if c.probeCache != nil && time.Since(c.probeCached) < 10*time.Second {
		cached := append([]ServiceStatus(nil), c.probeCache...)
		c.probeMu.Unlock()
		return cached
	}
	c.probeMu.Unlock()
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
	c.probeMu.Lock()
	c.probeCache = append([]ServiceStatus(nil), out...)
	c.probeCached = time.Now()
	c.probeMu.Unlock()
	return out
}

// sanitizeProviderDetail keeps only id and status of each currency
// provider for the browser; the raw reply never leaves the server.
func sanitizeProviderDetail(raw []byte) json.RawMessage {
	var in struct {
		Providers []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil
	}
	type provider struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	out := struct {
		Providers []provider `json:"providers"`
	}{Providers: []provider{}}
	for _, pr := range in.Providers {
		out.Providers = append(out.Providers, provider{ID: pr.ID, Status: pr.Status})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return b
}

func (c *Client) probeOne(p serviceProbe, timeout time.Duration) ServiceStatus {
	subject := "svc.v1." + p.Service + "." + p.Endpoint
	if p.Service == "chart" {
		subject = "svc.v1.currency.chart"
	}
	start := time.Now()
	msg, err := c.requestAs(subject, []byte("{}"), "system:panel-probe", "readonly")
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return ServiceStatus{Service: p.Service, Up: false, State: "down", LatencyMS: latency, Error: "unreachable"}
	}
	if headerError(msg) != "" {
		return ServiceStatus{Service: p.Service, Up: false, State: "degraded", LatencyMS: latency, Error: "probe reply was an error"}
	}
	status := ServiceStatus{Service: p.Service, Up: true, State: "up", LatencyMS: latency}
	if p.Service == "currency" && p.Endpoint == "providers" {
		status.Detail = sanitizeProviderDetail(msg.Data)
	}
	return status
}

// Trigger publishes to admin.trigger, the subject cmd/server's main.go
// listens on (if it's running with NATS available) to call
// core.Scheduler.Trigger for the named agent — see internal/core/agent.go.
// AgentAck is the server's real reply to an agent control command:
// the command was applied (or refused) and the resulting paused
// state is readable here, never fire-and-forget (F2-P1-09).
type AgentAck struct {
	OK      bool   `json:"ok"`
	Service string `json:"service"`
	Agent   string `json:"agent"`
	Paused  bool   `json:"paused"`
	Error   string `json:"error,omitempty"`
}

func (c *Client) Trigger(operator, role, service, agent string) (AgentAck, error) {
	return c.publishControl(operator, role, "admin.trigger", service, agent, "")
}

// Pause/Resume are Trigger's siblings — same fire-and-forget shape,
// same "service/agent" addressing, calling core.Scheduler.Pause/Resume
// on the other end. There's no separate "disable this provider" NATS
// subject: currency's tgju/wallex/tabdeal providers each correspond
// 1:1 to one agent (tgju-fetcher/wallex-ws/tabdeal-ws — see
// ProviderAgents below), so pausing that agent IS disabling the
// provider, live, without inventing a second control mechanism.
func (c *Client) Pause(operator, role, service, agent, reason string) (AgentAck, error) {
	return c.publishControl(operator, role, "admin.pause", service, agent, reason)
}
func (c *Client) Resume(operator, role, service, agent string) (AgentAck, error) {
	return c.publishControl(operator, role, "admin.resume", service, agent, "")
}

func (c *Client) publishControl(operator, role, subject, service, agent, reason string) (AgentAck, error) {
	if c == nil || c.Bus == nil || c.NC == nil {
		return AgentAck{}, errors.New("bus not connected")
	}
	if !c.ValidAgentPair(operator, role, service, agent) {
		return AgentAck{}, errors.New("unknown agent pair")
	}
	payload, err := json.Marshal(map[string]any{
		"service": service, "agent": agent,
		"reason": reason, "confirm": reason != "",
	})
	if err != nil {
		return AgentAck{}, err
	}
	msg, err := c.requestAs(subject, payload, operator, role)
	if err != nil {
		return AgentAck{}, err
	}
	var ack AgentAck
	if err := json.Unmarshal(msg.Data, &ack); err != nil {
		return AgentAck{}, errors.New("invalid agent control ack")
	}
	if !ack.OK {
		return ack, errors.New("agent control refused by server")
	}
	return ack, nil
}

// Registry is the live server registry: services, endpoints and
// agents with paused state, read from admin.registry (F2-P1-07).
type Registry struct {
	Services []struct {
		Name      string   `json:"name"`
		Endpoints []string `json:"endpoints"`
	} `json:"services"`
	Agents []struct {
		Service string `json:"service"`
		Agent   string `json:"agent"`
		Paused  bool   `json:"paused"`
	} `json:"agents"`
}

func (c *Client) Registry(operator, role string) (Registry, error) {
	var reg Registry
	msg, err := c.requestAs("admin.registry", []byte("{}"), operator, role)
	if err != nil {
		return reg, err
	}
	if err := json.Unmarshal(msg.Data, &reg); err != nil {
		return reg, errors.New("invalid registry reply")
	}
	return reg, nil
}

// ValidAgentPair accepts a preset pair or a pair in the live server
// registry; a stale page naming an unknown agent is refused.
func (c *Client) ValidAgentPair(operator, role, service, agent string) bool {
	if validAgentPair(service, agent) {
		return true
	}
	reg, err := c.Registry(operator, role)
	if err != nil {
		return false
	}
	for _, a := range reg.Agents {
		if a.Service == service && a.Agent == agent {
			return true
		}
	}
	return false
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
	// cdn and chart have downstream config snapshots and are in
	// the panel list (round 2); nil has no config snapshot and
	// the page states that gap explicitly. Full management
	// coverage of cdn/chart/telegram/nil stays wave 2.
	"cdn", "chart",
}

// GetConfig fetches one service's read-only settings snapshot from
// admin.config.get — see cmd/server's subscribeAdminConfig. Read-only:
// there is no corresponding SetConfig, because no service in this
// platform has a way to change a setting live today (every Config is
// loaded once at process start) — see this repo's README.
func (c *Client) GetConfig(operator, role, service string) (json.RawMessage, error) {
	payload, err := json.Marshal(map[string]string{"service": service})
	if err != nil {
		return nil, err
	}
	msg, err := c.requestAs("admin.config.get", payload, operator, role)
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

// nilAdminActions is the closed nil general-management action set
// the panel may call (svc.v1.nil.admin.<action> internal edges).
// nilAdminWriteActions are the nil admin actions that write or
// execute (round 5): POST + CSRF in the panel route and the admin
// role on the server, regardless of HTTP method.
var nilAdminWriteActions = map[string]bool{"try": true}

var nilAdminActions = map[string]bool{
	"status": true, "usage": true, "settings": true, "people": true,
	"groups": true, "knowledge": true, "learned": true,
	"providers": true, "runs": true, "try": true,
}

// validNilID accepts a project/instance id without the credential
// separator "--" (round 4).
func validNilID(s string) bool {
	if s == "" || len(s) > 64 || strings.Contains(s, "--") ||
		strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// NilAdmin calls the nil general management API from the panel
// through the general request path with signScoped (round 4):
// scope nil.admin:<project> and the registered instance travel
// inside the signed envelope, never in the body, so the call
// reaches the server wiring (nilIdentityFromClaims admin path) as
// exactly that project+instance. An empty project or instance is
// refused before anything is signed.
func (c *Client) NilAdmin(operator, role, project, instance, action string, payload []byte) (json.RawMessage, error) {
	if !validNilID(project) || !validNilID(instance) {
		return nil, errors.New("nil admin requires a valid project and instance")
	}
	if !nilAdminActions[action] {
		return nil, errors.New("nil admin action not in closed catalog")
	}
	// Round 5: try is a write/execute action; a readonly operator
	// never reaches it, whatever route or method carried it.
	if nilAdminWriteActions[action] && role != "admin" {
		return nil, errors.New("readonly operator cannot perform nil admin write actions")
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	subject := "svc.v1.nil.admin." + action
	msg, err := c.requestScoped(subject, payload, operator, role,
		"nil.admin:"+project, instance)
	if err != nil {
		return nil, err
	}
	var res struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err == nil && res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return json.RawMessage(msg.Data), nil
}
