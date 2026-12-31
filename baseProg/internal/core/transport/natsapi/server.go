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
)

// KeyResolver is satisfied by apikeys.Store.
type KeyResolver interface {
	LookupIdentity(key string) (apikeys.Identity, bool)
}

// Authorize decides one svc.v1 request. LAW-BASEPROG-NATS-02 amendment:
// public endpoints need the same X-API-Key identity, plan, scope and
// revocation check as HTTP; internal endpoints need the internal token
// (X-Internal-Token, env BASEPROG_INTERNAL_TOKEN) and a customer key can
// never reach them. Identity never comes from the body. Returns an HTTP-
// like code string for the micro error header.
func Authorize(headers func(string) string, service string, ep core.Endpoint, keys KeyResolver, internalToken string) (string, error) {
	if ep.Internal {
		if !apikeys.TokenMatches(internalToken, headers("X-Internal-Token")) {
			return "401", errors.New("missing or invalid internal token")
		}
		return "", nil
	}
	// Internal service-to-service calls (chart -> currency, admin probes)
	// present the internal token instead of a customer key.
	if tok := headers("X-Internal-Token"); tok != "" {
		if apikeys.TokenMatches(internalToken, tok) {
			return "", nil
		}
		return "401", errors.New("missing or invalid internal token")
	}
	key := headers("X-API-Key")
	if key == "" || keys == nil {
		return "401", errors.New("missing or invalid API key")
	}
	id, ok := keys.LookupIdentity(key)
	if !ok {
		return "401", errors.New("missing or invalid API key")
	}
	if !id.Allows(service, ep.Name) {
		return "403", errors.New("api key scope does not allow this endpoint")
	}
	return "", nil
}

// Start registers every service on NATS using the micro services API.
// Endpoints are reachable via request-reply on svc.{version}.{service}.{endpoint},
// subject to Authorize above on every request (revocation is immediate).
func Start(nc *nats.Conn, reg *core.Registry, keys KeyResolver) ([]micro.Service, error) {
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
			h, svcName, endpoint := ep.Handler, svc.Name(), ep
			err := ms.AddEndpoint(ep.Name, micro.HandlerFunc(func(req micro.Request) {
				get := func(k string) string {
					if req.Headers() == nil {
						return ""
					}
					return req.Headers().Get(k)
				}
				if code, err := Authorize(get, svcName, endpoint, keys, internalToken); err != nil {
					req.Error(code, err.Error(), nil)
					return
				}
				// Audit operator-driven internal writes (symbol CRUD from
				// the panel) when an operator identity is presented.
				if endpoint.Internal && get("X-Operator-Id") != "" {
					if store, ok := keys.(*apikeys.Store); ok {
						if err := store.Audit(context.Background(), get("X-Operator-Id"),
							"internal."+svcName+"."+endpoint.Name, svcName+"/"+endpoint.Name, "requested"); err != nil {
							req.Error("503", "audit unavailable", nil)
							return
						}
					}
				}
				res, err := h(context.Background(), req.Data())
				if err != nil {
					code := "500"
					switch {
					case errors.Is(err, core.ErrNotFound):
						code = "404"
					case errors.Is(err, core.ErrBadRequest):
						code = "400"
					}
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
