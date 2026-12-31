package natsapi

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// KeyResolver is satisfied by apikeys.Store.
type KeyResolver interface {
	LookupIdentity(key string) (apikeys.Identity, bool)
	ConsumeQuota(ctx context.Context, id apikeys.Identity) error
}

// auditor is satisfied by apikeys.Store.
type auditor interface {
	Audit(ctx context.Context, operator, action, target, result string) error
}

// Authorize decides one svc.v1 request. LAW-BASEPROG-NATS-02 amendment:
// public endpoints need the same X-API-Key identity, plan, scope,
// revocation check and shared plan quota as HTTP and cdn upload — the
// same counter, so switching transport cannot bypass the free 30/min
// or pro 600/min cap (LAW-BASEPROG-QUOTA-01/02); internal endpoints need
// the internal token (X-Internal-Token, env BASEPROG_INTERNAL_TOKEN)
// and a customer key can never reach them. Identity never comes from
// the body. Returns an HTTP-like code string for the micro error header.
func Authorize(headers func(string) string, service string, ep core.Endpoint, keys KeyResolver, internalToken string) (string, error) {
	_, code, err := AuthorizeIdentity(headers, service, ep, keys, internalToken)
	return code, err
}

// AuthorizeIdentity is Authorize plus the credential identity (zero for
// internal-token calls) so traffic is attributed to the project that
// owns the key, never to a body claim (LAW-BASEPROG-TRAFFIC-04).
func AuthorizeIdentity(headers func(string) string, service string, ep core.Endpoint, keys KeyResolver, internalToken string) (apikeys.Identity, string, error) {
	if ep.Internal {
		if !apikeys.TokenMatches(internalToken, headers("X-Internal-Token")) {
			return apikeys.Identity{}, "401", errors.New("missing or invalid internal token")
		}
		return apikeys.Identity{}, "", nil
	}
	// Internal service-to-service calls (chart -> currency, admin probes)
	// present the internal token instead of a customer key.
	if tok := headers("X-Internal-Token"); tok != "" {
		if apikeys.TokenMatches(internalToken, tok) {
			return apikeys.Identity{}, "", nil
		}
		return apikeys.Identity{}, "401", errors.New("missing or invalid internal token")
	}
	key := headers("X-API-Key")
	if key == "" || keys == nil {
		return apikeys.Identity{}, "401", errors.New("missing or invalid API key")
	}
	id, ok := keys.LookupIdentity(key)
	if !ok {
		return apikeys.Identity{}, "401", errors.New("missing or invalid API key")
	}
	if !id.Allows(service, ep.Name) {
		return apikeys.Identity{}, "403", errors.New("api key scope does not allow this endpoint")
	}
	switch err := keys.ConsumeQuota(context.Background(), id); {
	case err == nil:
	case errors.Is(err, apikeys.ErrQuotaExceeded):
		return apikeys.Identity{}, "429", errors.New("rate limit exceeded")
	case errors.Is(err, apikeys.ErrUnknownPlan):
		return apikeys.Identity{}, "403", errors.New("unknown plan")
	default:
		// Quota store error mid-request fails closed, never unlimited.
		return apikeys.Identity{}, "503", errors.New("quota check unavailable")
	}
	return id, "", nil
}

// execute runs one authorized request. An internal Write endpoint
// (symbol create/update/delete, chart invalidate) additionally requires
// an operator identity and a durable audit entry before AND after the
// handler (LAW-BASEPROG-ADMIN-14): no operator identity or a failed
// audit-before means the handler never runs; a failed audit-after is
// reported as an error, never as success.
func execute(headers func(string) string, service string, ep core.Endpoint, keys KeyResolver, internalToken string, data []byte) ([]byte, string, error) {
	return executeTraffic(headers, service, ep, keys, internalToken, data, nil)
}

func executeTraffic(headers func(string) string, service string, ep core.Endpoint, keys KeyResolver, internalToken string, data []byte, rec *traffic.Recorder) ([]byte, string, error) {
	id, code, err := AuthorizeIdentity(headers, service, ep, keys, internalToken)
	if err != nil {
		return nil, code, err
	}
	ctx := context.Background()
	owner, keyID := traffic.PlatformOwner, id.KeyID
	if !id.Legacy && id.Owner != "" {
		owner = id.Owner
		ctx = traffic.WithOwner(ctx, owner, keyID)
	}
	// Fail-closed chunk credit (TRAFFIC-12/14): public project
	// requests reserve before the handler runs; insufficient balance
	// or an unavailable reserver rejects (402) and the handler never
	// runs. Internal endpoints, internal-token chains and legacy keys
	// are the platform bucket: never blocked, never charged. Shadow
	// mode reserves nothing and deducts nothing.
	var credit *traffic.Credit
	if rec != nil && !ep.Internal {
		var err error
		credit, err = rec.NewCredit(ctx, owner, int64(len(data)))
		if err != nil {
			return nil, "402", err
		}
		credit.Mark(int64(len(data))) // request leg, already received
	}
	record := func(res []byte, result string) {
		if rec == nil || ep.Internal {
			return
		}
		rep, rerr := rec.Record(ctx, traffic.Operation{
			Owner: owner, KeyID: keyID, Service: service, Endpoint: ep.Name,
			Legs: []traffic.LegBytes{
				{Leg: traffic.LegRequest, Bytes: int64(len(data))},
				{Leg: traffic.LegDelivery, Bytes: int64(len(res))},
			},
			Result: result,
		})
		if rerr != nil {
			log.Printf("traffic: record %s/%s: %v", service, ep.Name, rerr)
		}
		// Settle every leg actually moved; failure is logged and
		// recorded on the report, never ignored.
		if serr := credit.Settle(ctx); serr != nil {
			log.Printf("traffic: settle %s/%s: %v", service, ep.Name, serr)
			_ = rec.NoteSettleError(ctx, rep.ReportID, serr)
		}
	}
	if ep.Internal && ep.Write {
		operator := strings.TrimSpace(headers("X-Operator-Id"))
		if operator == "" {
			return nil, "401", errors.New("operator identity required for internal write")
		}
		aud, ok := keys.(auditor)
		if !ok || aud == nil {
			return nil, "503", errors.New("audit unavailable")
		}
		action := "internal." + service + "." + ep.Name
		target := service + "/" + ep.Name
		if err := aud.Audit(context.Background(), operator, action, target, "requested"); err != nil {
			return nil, "503", errors.New("audit unavailable")
		}
		res, err := ep.Handler(ctx, data)
		result := "applied"
		if err != nil {
			result = "error: " + err.Error()
		}
		if aerr := aud.Audit(context.Background(), operator, action, target, result); aerr != nil {
			log.Printf("nats: audit-after failed for %s by %s: %v", action, operator, aerr)
			return nil, "503", errors.New("audit unavailable")
		}
		if err != nil {
			return nil, handlerCode(err), err
		}
		return res, "", nil
	}
	res, err := ep.Handler(ctx, data)
	if err != nil {
		record(nil, "rejected")
		return nil, handlerCode(err), err
	}
	// Delivery leg must fit reserved credit before it is delivered;
	// a fresh chunk is reserved or the response is withheld (402)
	// and only the request leg is recorded/settled.
	if cerr := credit.Consume(ctx, int64(len(res))); cerr != nil {
		record(nil, "rejected")
		return nil, "402", cerr
	}
	record(res, "complete")
	return res, "", nil
}

func handlerCode(err error) string {
	switch {
	case errors.Is(err, core.ErrNotFound):
		return "404"
	case errors.Is(err, core.ErrBadRequest):
		return "400"
	default:
		return "500"
	}
}

// Start registers every service on NATS using the micro services API.
// Endpoints are reachable via request-reply on svc.{version}.{service}.{endpoint},
// subject to Authorize above on every request (revocation is immediate).
func Start(nc *nats.Conn, reg *core.Registry, keys KeyResolver, recorders ...*traffic.Recorder) ([]micro.Service, error) {
	var rec *traffic.Recorder
	if len(recorders) > 0 {
		rec = recorders[0]
	}
	internalToken := os.Getenv("BASEPROG_INTERNAL_TOKEN")
	if internalToken == "" {
		log.Printf("nats: BASEPROG_INTERNAL_TOKEN unset — internal endpoints reject all callers")
	}
	var out []micro.Service
	for _, svc := range reg.Services() {
		ms, err := micro.AddService(nc, micro.Config{
			Name:     svc.Name(),
			Version:  semver(svc.Version()),
			Metadata: map[string]string{"platform": "baseProg"},
		})
		if err != nil {
			return out, err
		}
		out = append(out, ms)
		for _, ep := range svc.Endpoints() {
			subject := "svc." + svc.Version() + "." + svc.Name() + "." + ep.Name
			svcName, endpoint := svc.Name(), ep
			err := ms.AddEndpoint(ep.Name, micro.HandlerFunc(func(req micro.Request) {
				get := func(k string) string {
					if req.Headers() == nil {
						return ""
					}
					return req.Headers().Get(k)
				}
				res, code, err := executeTraffic(get, svcName, endpoint, keys, internalToken, req.Data(), rec)
				if err != nil {
					req.Error(code, err.Error(), nil)
					return
				}
				req.Respond(res)
			}), micro.WithEndpointSubject(subject))
			if err != nil {
				return out, err
			}
			log.Printf("nats: %s", subject)
		}
	}
	return out, nil
}

func semver(v string) string {
	if strings.HasPrefix(v, "v") && !strings.Contains(v, ".") {
		return v[1:] + ".0.0"
	}
	return v
}
