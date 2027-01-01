package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/nats-io/nats.go"

	"baseprog/internal/platform/busid"
)

// busWiring holds one authenticated connection and signer per bus
// identity in this process (LAW-BASEPROG-INTERNAL-12). There is no
// shared connection and no shared token: a service's publish,
// subscribe, and request closures are bound to its own credential
// and checked against the edge registry before anything touches the
// bus, and the server ACL enforces the same edges again.
type busWiring struct {
	conns    map[string]*nats.Conn
	signers  map[string]*busid.Signer
	verifier *busid.Verifier
}

// connectBus loads identities from BASEPROG_BUS_IDENTITY_DIR
// (<identity>.seed files + registry.json, see cmd/busacl). Without
// the directory the bus is disabled entirely and only HTTP serves —
// an unauthenticated bus connection is never made. With it, every
// identity must load and connect or startup fails closed.
func connectBus(natsURL string) *busWiring {
	loadNilProjectConfigs()
	dir := os.Getenv("BASEPROG_BUS_IDENTITY_DIR")
	if dir == "" {
		log.Printf("nats: BASEPROG_BUS_IDENTITY_DIR unset — bus disabled, HTTP only (no anonymous bus connection)")
		return nil
	}
	if err := busid.ValidateIdentityBundle(dir, busid.AppIdentities); err != nil {
		log.Fatalf("nats: %v", err)
	}
	registryPath := os.Getenv("BASEPROG_BUS_REGISTRY_FILE")
	if registryPath == "" {
		registryPath = filepath.Join(dir, "registry.json")
	}
	reg, err := busid.LoadRegistry(registryPath)
	if err != nil {
		log.Fatalf("nats: %v", err)
	}
	if err := reg.Require(busid.IdentitiesList()...); err != nil {
		log.Fatalf("nats: %v", err)
	}
	identities := busid.AppIdentities
	bus := &busWiring{
		conns:    map[string]*nats.Conn{},
		signers:  map[string]*busid.Signer{},
		verifier: busid.NewVerifier(reg),
	}
	for _, id := range identities {
		signer, err := busid.LoadSigner(dir, id)
		if err != nil {
			log.Fatalf("nats: %v", err)
		}
		if signer.PublicKey() != reg.Keys[id] {
			log.Fatalf("nats: identity %s seed does not match registry public key", id)
		}
		opts, err := busid.ConnectOptions(id, signer, natsURL,
			os.Getenv("BASEPROG_BUS_TLS_CA_FILE"),
			os.Getenv("BASEPROG_BUS_ALLOW_PLAINTEXT_LOOPBACK") == "1")
		if err != nil {
			log.Fatalf("nats: %v", err)
		}
		conn, err := nats.Connect(natsURL, opts...)
		if err != nil {
			log.Fatalf("nats: identity %s connect failed: %v", id, err)
		}
		bus.conns[id] = conn
		bus.signers[id] = signer
	}
	log.Printf("nats: %d identities connected with per-identity credentials", len(identities))
	return bus
}

func (b *busWiring) drain() {
	if b == nil {
		return
	}
	for _, conn := range b.conns {
		conn.Drain()
	}
}

// publishForErr returns service's signed event publisher with the
// failure reported to the caller: a lost publish is visible, never
// silently swallowed (currency's Publisher contract, B2-P1-13). A
// subject outside the service's edges is an error, never sent.
func (b *busWiring) publishForErr(service string) func(subject string, data []byte) error {
	if b == nil {
		return nil
	}
	return func(subject string, data []byte) error {
		if !busid.CanPublish(service, subject) {
			return fmt.Errorf("publish %s as %s: no registered edge", subject, service)
		}
		msg := &nats.Msg{Subject: subject, Data: data, Header: nats.Header{}}
		if err := b.signers[service].Sign(msg, subject, busid.Claims{}, 2*time.Minute); err != nil {
			return fmt.Errorf("publish %s as %s: sign: %w", subject, service, err)
		}
		if err := b.conns[service].PublishMsg(msg); err != nil {
			return fmt.Errorf("publish %s as %s: %w", subject, service, err)
		}
		return nil
	}
}

// publishFor is publishForErr for services whose Publisher shape does
// not yet return an error: failures are logged here instead.
func (b *busWiring) publishFor(service string) func(subject string, data []byte) {
	publish := b.publishForErr(service)
	if publish == nil {
		return nil
	}
	return func(subject string, data []byte) {
		if err := publish(subject, data); err != nil {
			log.Printf("%v", err)
		}
	}
}

// subscribeFor returns service's verified event subscriber: the
// envelope must verify and the sender must hold the publish edge
// for the subject, so a forged event from another identity (or an
// unsigned one) never reaches the handler.
func (b *busWiring) subscribeFor(service string) func(subject string, handler func(data []byte)) (func(), error) {
	if b == nil {
		return nil
	}
	return func(subject string, handler func(data []byte)) (func(), error) {
		allowed := false
		for _, e := range busid.EdgesList() {
			if e.Subject != subject {
				continue
			}
			for _, sub := range e.Subscribers {
				if sub == service {
					allowed = true
				}
			}
		}
		if !allowed {
			return nil, fmt.Errorf("bus: %s has no subscribe edge to %s", service, subject)
		}
		verifier := b.verifier.Clone()
		sub, err := b.conns[service].Subscribe(subject, func(m *nats.Msg) {
			claims, err := verifier.Verify(m, subject)
			if err != nil || !busid.CanPublish(claims.Identity, subject) {
				log.Printf("subscribe %s as %s: forged or unsigned event rejected", subject, service)
				return
			}
			handler(m.Data)
		})
		if err != nil {
			return nil, err
		}
		return func() { sub.Unsubscribe() }, nil
	}
}

// requestAs signs a request as identity and requires a reply signed
// by expectReplyFrom, so a forged ack/reserve/reply from any other
// bus identity is rejected by the caller.
func (b *busWiring) requestAs(ctx context.Context, identity, expectReplyFrom, subject string, data []byte) ([]byte, error) {
	return b.requestAsClaims(ctx, identity, expectReplyFrom, subject, data, busid.Claims{})
}

// requestAsClaims is requestAs with signed delegation claims, used
// only on edges that declare them (music -> stt instance+scope).
func (b *busWiring) requestAsClaims(ctx context.Context, identity, expectReplyFrom, subject string, data []byte, claims busid.Claims) ([]byte, error) {
	if !busid.CanRequest(identity, subject) {
		return nil, fmt.Errorf("bus: %s has no request edge to %s", identity, subject)
	}
	msg := &nats.Msg{Subject: subject, Data: data, Header: nats.Header{}}
	if err := b.signers[identity].Sign(msg, subject, claims, time.Minute); err != nil {
		return nil, err
	}
	reply, err := b.conns[identity].RequestMsgWithContext(ctx, msg)
	if err != nil {
		return nil, err
	}
	replyClaims, err := b.verifier.Verify(reply, subject)
	if err != nil || replyClaims.Identity != expectReplyFrom {
		return nil, fmt.Errorf("bus: unsigned or forged reply on %s", subject)
	}
	return reply.Data, nil
}
