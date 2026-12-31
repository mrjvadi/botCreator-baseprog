package core

import (
	"context"
	"errors"
)

// HandlerFunc is a transport-agnostic request handler: it receives a raw
// JSON payload and returns a raw JSON response. The same handler serves
// both HTTP and NATS.
type HandlerFunc func(ctx context.Context, req []byte) ([]byte, error)

// Sentinel errors that transports map to proper status codes.
var (
	ErrNotFound   = errors.New("not found")
	ErrBadRequest = errors.New("bad request")
)

// Endpoint is a single callable method of a service.
type Endpoint struct {
	Name    string
	Handler HandlerFunc

	// Internal keeps this endpoint off the public HTTP gateway: it is
	// still registered on NATS (svc.<version>.<service>.<name>) but gets
	// no /<version>/<service>/<name> route, so an API-key holder can
	// never reach it.
	//
	// That split is the trust boundary this platform already has, not a
	// new one: the HTTP gateway is where customer API keys live, while
	// NATS has no auth at all and network access to it is already treated
	// as equivalent to admin access (see ARCHITECTURE.md). So "admin and
	// internal services only" is exactly "NATS only".
	//
	// Used for endpoints that necessarily expose raw provider keys (which
	// are provider-prefixed, e.g. wallex_btctmn, and so name the upstream
	// a price came from). Consumers get the canonical, source-free
	// surface instead — symbols and symbol events.
	Internal bool

	// Write marks an internal endpoint that mutates state (symbol
	// create/update/delete, chart invalidate). The NATS transport
	// refuses it without an operator identity (X-Operator-Id) and a
	// durable audit entry before and after the handler runs
	// (LAW-BASEPROG-ADMIN-14): no operator or no audit, no write.
	Write bool
}

// Service is a self-contained capability (currency, news, movies, ...).
type Service interface {
	Name() string
	Version() string
	Endpoints() []Endpoint
	Agents() []Agent
}

// Registry holds all registered services; transports and the scheduler
// are wired from it, so adding a service is a single Register call.
type Registry struct {
	services []Service
}

func NewRegistry() *Registry { return &Registry{} }

func (r *Registry) Register(s Service) { r.services = append(r.services, s) }

func (r *Registry) Services() []Service { return r.services }
