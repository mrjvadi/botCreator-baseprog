package natsapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/busid"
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

// Caller is the authorized identity of one svc.v1 request.
// BusIdentity is always the signed credential identity; APIKey is
// additionally set for the named consumer project. Identity never
// comes from the body.
type Caller struct {
	BusIdentity string
	Operator    string
	Role        string
	APIKey      apikeys.Identity
}

// Authorize decides one svc.v1 request (LAW-BASEPROG-INTERNAL-12).
// Every svc.v1 request carries a signed envelope from an identity
// with a registered edge to this exact subject: internal endpoints
// admit only the admin-panel delegation (operator, admin/readonly
// role, and scope equal to the subject; writes need admin), an
// internal chain such as chart is authorized by its edge alone, and
// the named consumer project must additionally present the same
// X-API-Key identity, plan, scope, revocation check, and shared
// plan quota as HTTP. There is no shared internal token and an
// identity field in the body is rejected, never trusted.
func Authorize(msg *nats.Msg, service string, ep core.Endpoint, keys KeyResolver, verifier *busid.Verifier) (Caller, string, error) {
	subject := "svc.v1." + service + "." + ep.Name
	if msg == nil || msg.Header == nil || msg.Header.Get(busid.HeaderIdentity) == "" {
		return Caller{}, "401", errors.New("signed bus identity required")
	}
	claims, err := verifier.Verify(msg, subject)
	if err != nil {
		return Caller{}, "401", errors.New("missing or invalid bus identity")
	}
	if !busid.CanRequest(claims.Identity, subject) {
		return Caller{}, "403", errors.New("bus identity has no edge to this endpoint")
	}
	if err := busid.RejectBodyIdentity(msg.Data); err != nil {
		return Caller{}, "400", err
	}
	switch claims.Identity {
	case busid.AdminPanel:
		if claims.Operator == "" || claims.Scope != subject ||
			(claims.Role != "admin" && claims.Role != "readonly") {
			return Caller{}, "403", errors.New("invalid operator delegation")
		}
		if ep.Write && claims.Role != "admin" {
			return Caller{}, "403", errors.New("write requires an admin operator delegation")
		}
		return Caller{BusIdentity: claims.Identity, Operator: claims.Operator, Role: claims.Role}, "", nil
	case busid.CreatorBot:
		if ep.Internal || claims.Operator != "" || claims.Role != "" || claims.Scope != "" {
			return Caller{}, "403", errors.New("consumer identity cannot claim an operator delegation")
		}
		// Fall through to the customer API-key check below: the bus
		// credential alone never bypasses key scope, quota, or
		// traffic attribution.
	default:
		if claims.Operator != "" || claims.Role != "" || claims.Scope != "" {
			return Caller{}, "403", errors.New("internal chain cannot claim an operator delegation")
		}
		if ep.Write {
			return Caller{}, "403", errors.New("write requires an admin operator delegation")
		}
		return Caller{BusIdentity: claims.Identity}, "", nil
	}
	key := msg.Header.Get("X-API-Key")
	if key == "" || keys == nil {
		return Caller{}, "401", errors.New("missing or invalid API key")
	}
	id, ok := keys.LookupIdentity(key)
	if !ok {
		return Caller{}, "401", errors.New("missing or invalid API key")
	}
	if !id.Allows(service, ep.Name) {
		return Caller{}, "403", errors.New("api key scope does not allow this endpoint")
	}
	switch err := keys.ConsumeQuota(context.Background(), id); {
	case err == nil:
	case errors.Is(err, apikeys.ErrQuotaExceeded):
		return Caller{}, "429", errors.New("rate limit exceeded")
	case errors.Is(err, apikeys.ErrUnknownPlan):
		return Caller{}, "403", errors.New("unknown plan")
	default:
		// Quota store error mid-request fails closed, never unlimited.
		return Caller{}, "503", errors.New("quota check unavailable")
	}
	return Caller{BusIdentity: claims.Identity, APIKey: id}, "", nil
}

// execute runs one authorized request. An internal Write endpoint
// (symbol create/update/delete, chart invalidate) additionally requires
// an operator identity and a durable audit entry before AND after the
// handler (LAW-BASEPROG-ADMIN-14): no operator identity or a failed
// audit-before means the handler never runs; a failed audit-after is
// reported as an error, never as success.
func execute(msg *nats.Msg, service string, ep core.Endpoint, keys KeyResolver, verifier *busid.Verifier) ([]byte, string, error) {
	return executeTraffic(msg, service, ep, keys, verifier, nil)
}

func executeTraffic(msg *nats.Msg, service string, ep core.Endpoint, keys KeyResolver, verifier *busid.Verifier, rec *traffic.Recorder) ([]byte, string, error) {
	caller, code, err := Authorize(msg, service, ep, keys, verifier)
	id := caller.APIKey
	data := msg.Data
	if err != nil {
		return nil, code, err
	}
	ctx := context.Background()
	owner, keyID := traffic.PlatformOwner, id.KeyID
	if !id.Legacy {
		owner = traffic.CredentialOwner(id.Owner, false)
		if owner != traffic.PlatformOwner {
			ctx = traffic.WithOwner(ctx, owner, keyID)
		}
	}
	// Fail-closed chunk credit (TRAFFIC-12/14): public project
	// requests reserve before the handler runs; insufficient balance
	// or an unavailable reserver rejects (402) and the handler never
	// runs. Internal endpoints, signed internal chains and legacy keys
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
			ReportID: credit.OperationID(), OperationID: credit.OperationID(),
			ReservationIDs: credit.ReservationIDs(),
			Owner:          owner, KeyID: keyID, Service: service, Endpoint: ep.Name,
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
		operator := caller.Operator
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

// Start registers every service on its own identity connection
// using the micro services API (LAW-BASEPROG-INTERNAL-12): a service
// can only subscribe its own endpoints and publish replies, exactly
// as the generated server ACL allows. An endpoint missing from the
// edge registry is startup drift and fails closed here, before any
// subject is served.
func Start(conns map[string]*nats.Conn, signers map[string]*busid.Signer, reg *core.Registry, keys KeyResolver, verifier *busid.Verifier, recorders ...*traffic.Recorder) ([]micro.Service, error) {
	var rec *traffic.Recorder
	if len(recorders) > 0 {
		rec = recorders[0]
	}
	if verifier == nil {
		return nil, errors.New("natsapi: bus verifier not configured")
	}
	var out []micro.Service
	for _, svc := range reg.Services() {
		nc := conns[svc.Name()]
		if nc == nil {
			continue // no bus in this process; HTTP still serves
		}
		for _, ep := range svc.Endpoints() {
			known := false
			for _, name := range append(append([]string{}, busid.PublicEndpoints[svc.Name()]...), busid.InternalEndpoints[svc.Name()]...) {
				if name == ep.Name {
					known = true
				}
			}
			if !known {
				return out, fmt.Errorf("natsapi: endpoint %s.%s missing from bus edge registry", svc.Name(), ep.Name)
			}
			if ep.Internal && !contains(busid.InternalEndpoints[svc.Name()], ep.Name) {
				return out, fmt.Errorf("natsapi: internal endpoint %s.%s registered as public in bus edge registry", svc.Name(), ep.Name)
			}
		}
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
			endpointVerifier := verifier.Clone()
			err := ms.AddEndpoint(ep.Name, micro.HandlerFunc(func(req micro.Request) {
				msg := &nats.Msg{Subject: subject, Data: req.Data(), Header: nats.Header(req.Headers())}
				res, code, err := executeTraffic(msg, svcName, endpoint, keys, endpointVerifier, rec)
				if err != nil {
					req.Error(code, err.Error(), nil)
					return
				}
				// Sign the reply as this service so a forged reply
				// from another bus identity is rejected by internal
				// callers (panel, chart); consumer callers may ignore
				// the additive headers.
				req.Respond(res, func(reply *nats.Msg) {
					if signer := signers[svcName]; signer != nil {
						reply.Data = res
						_ = signer.Sign(reply, subject, busid.Claims{}, time.Minute)
					}
				})
			}), micro.WithEndpointSubject(subject))
			if err != nil {
				return out, err
			}
			log.Printf("nats: %s as %s", subject, svcName)
		}
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func semver(v string) string {
	if strings.HasPrefix(v, "v") && !strings.Contains(v, ".") {
		return v[1:] + ".0.0"
	}
	return v
}
