package core

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

// CodedError is a customer-safe contract error: Code is the stable
// machine-readable error code of the endpoint contract and Status is
// its HTTP/NATS status. Transports expose only Code, never the raw
// internal error text (CORE-03). Services return it for distinguishable
// contract failures (quota, queue full, model unavailable, ...)
// instead of collapsing them into a generic 500.
type CodedError struct {
	Code   string
	Status int
}

func (e *CodedError) Error() string { return e.Code }

// Caller is the credential-derived identity of one request, stamped
// into ctx by the transport after authorization. Identity never comes
// from the request body: BusIdentity is the signed bus credential,
// Instance and Scope are the signed delegation claims of a registered
// internal edge (for example music -> stt), and Operator/Role are the
// admin-panel delegation. Handlers that meter or quota per instance
// read identity from here only.
type Caller struct {
	BusIdentity string
	Instance    string
	Scope       string
	Operator    string
	Role        string
	// Owner, KeyID, Plan and Legacy are the API-key credential
	// identity resolved by the transport (wave-1 API services):
	// KeyID is the hash of the raw key, never the key itself.
	// Ownership and per-service unit quota derive from these
	// fields only, never from a body claim.
	Owner  string
	KeyID  string
	Plan   string
	Legacy bool
}

type ctxKeyCaller struct{}

// WithCaller stamps the authorized caller identity into ctx.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, ctxKeyCaller{}, c)
}

// CallerFromContext returns the transport-stamped caller, if any.
func CallerFromContext(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(ctxKeyCaller{}).(Caller)
	return c, ok
}

// Endpoint is a single callable method of a service.
type Endpoint struct {
	Name    string
	Handler HandlerFunc

	// Internal keeps this endpoint off the public HTTP gateway: it is
	// still registered on NATS (svc.<version>.<service>.<name>) but gets
	// no /<version>/<service>/<name> route, so an API-key holder can
	// never reach it.
	//
	// On NATS the endpoint additionally requires a signed
	// admin-panel delegation scoped to its subject and the server
	// ACL only lets that identity publish it
	// (LAW-BASEPROG-INTERNAL-12); network reach alone grants nothing.
	//
	// Used for endpoints that necessarily expose raw provider keys (which
	// are provider-prefixed, e.g. wallex_btctmn, and so name the upstream
	// a price came from). Consumers get the canonical, source-free
	// surface instead — symbols and symbol events.
	Internal bool

	// Write marks an internal endpoint that mutates state (symbol
	// create/update/delete, chart invalidate). The NATS transport
	// refuses it without a signed admin operator delegation and a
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

// namePattern is the only shape a service, version or endpoint name
// may take: it becomes a URL path segment and a NATS subject token,
// so separators and wildcards are rejected at registration, not as a
// panic or a smuggled subject later (A2-P2-01).
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var versionPattern = regexp.MustCompile(`^v[0-9]+$`)

// Register validates the service eagerly and panics with a clear
// message on a programming error (nil, duplicate, bad name, nil
// handler): a broken registry must fail at startup, never serve.
func (r *Registry) Register(s Service) {
	if s == nil {
		panic("core: Register(nil service)")
	}
	if !namePattern.MatchString(s.Name()) {
		panic(fmt.Sprintf("core: invalid service name %q", s.Name()))
	}
	if !versionPattern.MatchString(s.Version()) {
		panic(fmt.Sprintf("core: invalid service version %q", s.Version()))
	}
	for _, existing := range r.services {
		if existing.Name() == s.Name() {
			panic(fmt.Sprintf("core: duplicate service %q", s.Name()))
		}
	}
	seen := map[string]bool{}
	for _, ep := range s.Endpoints() {
		if !namePattern.MatchString(ep.Name) {
			panic(fmt.Sprintf("core: invalid endpoint name %q in %s", ep.Name, s.Name()))
		}
		if ep.Handler == nil {
			panic(fmt.Sprintf("core: endpoint %s.%s has nil handler", s.Name(), ep.Name))
		}
		if seen[ep.Name] {
			panic(fmt.Sprintf("core: duplicate endpoint %s.%s", s.Name(), ep.Name))
		}
		seen[ep.Name] = true
	}
	r.services = append(r.services, s)
}

// Services returns a copy so callers cannot mutate the registry.
func (r *Registry) Services() []Service {
	return append([]Service(nil), r.services...)
}
