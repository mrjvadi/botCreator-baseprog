package main

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/nats-io/nats.go"

	"baseprog/internal/platform/busid"
	"baseprog/internal/services/nilagent"
)

// subscribeNil wires the official svc.v1.nil.* contract and the
// internal admin management subjects on the nil identity connection
// (LAW-BASEPROG-NIL-02/03/14). Identity comes only from the verified
// signed envelope + registered busid edge; body identity is rejected
// inside the service for effectful commands. No HTTP route exists.
// Local-transfer state: fake model, shadow metering, sample prompt;
// real use stays closed until the court P0 conditions close.
func subscribeNil(bus *busWiring) {
	if bus == nil {
		return
	}
	svc := nilagent.New(&nilagent.FakeModel{}, nil)
	// The named consumer project; other projects register the same way
	// with their own credential, scope, manifest, and quota.
	_, _ = svc.RegisterProject(busid.CreatorBot, "owner", "pro")

	handle := func(subject string, admin bool) func(*nats.Msg) {
		verifier := bus.verifier.Clone()
		return func(m *nats.Msg) {
			claims, err := verifier.Verify(m, subject)
			if err != nil || !busid.CanRequest(claims.Identity, subject) {
				log.Printf("nil %s: forged/unsigned/no-edge request rejected", subject)
				return
			}
			scopes := map[string]bool{}
			for _, sc := range strings.Split(claims.Scope, ",") {
				if sc = strings.TrimSpace(sc); sc != "" {
					scopes[sc] = true
				}
			}
			id := nilagent.Identity{ProjectID: claims.Identity,
				Operator: claims.Operator, Role: claims.Role, Scopes: scopes}
			var out []byte
			var herr error
			if admin {
				if claims.Identity != busid.AdminPanel || claims.Operator == "" {
					log.Printf("nil %s: admin delegation required", subject)
					return
				}
				id.ProjectID = busid.CreatorBot
				id.Scopes = map[string]bool{nilagent.ScopeAdmin: true}
				action := strings.TrimPrefix(subject, "svc.v1.nil.admin.")
				if action == "settings" {
					action = "settings.get"
				}
				if action == "providers" {
					action = "providers.list"
				}
				out, herr = svc.AdminHandle(context.Background(), id, action, m.Data)
			} else {
				out, herr = svc.HandleBus(context.Background(), id, subject, m.Data)
			}
			if herr != nil {
				out, _ = json.Marshal(map[string]string{"error": "request rejected"})
			}
			reply := &nats.Msg{Subject: m.Reply, Data: out, Header: nats.Header{}}
			if err := bus.signers["nil"].Sign(reply, subject, busid.Claims{}, time.Minute); err != nil {
				return
			}
			_ = bus.conns["nil"].PublishMsg(reply)
		}
	}
	for _, subject := range nilagent.ContractSubjects {
		if _, err := bus.conns["nil"].Subscribe(subject, handle(subject, false)); err != nil {
			log.Fatalf("nil subscribe %s: %v", subject, err)
		}
	}
	for _, ep := range busid.InternalEndpoints["nil"] {
		subject := "svc.v1.nil." + ep
		if _, err := bus.conns["nil"].Subscribe(subject, handle(subject, true)); err != nil {
			log.Fatalf("nil subscribe %s: %v", subject, err)
		}
	}
}
