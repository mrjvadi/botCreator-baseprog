package natsapi

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/micro"

	"baseprog/internal/core"
)

// Start registers every service on NATS using the micro services API.
// Endpoints are reachable via request-reply on:
//
//	svc.{version}.{service}.{endpoint}
//
// Running multiple instances of the same binary gives automatic
// load balancing via NATS queue groups.
func Start(nc *nats.Conn, reg *core.Registry) ([]micro.Service, error) {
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
			h := ep.Handler
			err := ms.AddEndpoint(ep.Name, micro.HandlerFunc(func(req micro.Request) {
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

// semver maps API versions like "v1" to the semver form micro requires.
func semver(v string) string {
	if strings.HasPrefix(v, "v") && !strings.Contains(v, ".") {
		return v[1:] + ".0.0"
	}
	return v
}
