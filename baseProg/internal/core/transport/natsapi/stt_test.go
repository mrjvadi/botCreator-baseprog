package natsapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"

	"baseprog/internal/core"
	"baseprog/internal/platform/busid"
)

// LAW-BASEPROG-STT-06/07 and INTERNAL-10: only the music identity
// with a signed instance+scope delegation reaches
// svc.v1.stt.transcribe. Consumer, admin-panel, and other services
// have no edge; a missing or wrong delegation is forbidden; identity
// in the body is rejected; the handler receives identity from the
// credential delegation only.
func TestAuthorizeSTTEdgeOnlyMusicDelegation(t *testing.T) {
	signers := map[string]*busid.Signer{}
	reg := &busid.Registry{Keys: map[string]string{}}
	for _, id := range []string{busid.AdminPanel, busid.CreatorBot, "music", "stt", "news"} {
		kp, err := nkeys.CreateUser()
		if err != nil {
			t.Fatal(err)
		}
		seed, _ := kp.Seed()
		signer, err := busid.SignerFromSeed(id, seed)
		if err != nil {
			t.Fatal(err)
		}
		signers[id] = signer
		reg.Keys[id] = signer.PublicKey()
	}
	verifier := busid.NewVerifier(reg)
	ep := core.Endpoint{Name: "transcribe", Internal: true,
		Handler: func(ctx context.Context, req []byte) ([]byte, error) { return []byte(`{}`), nil }}
	subject := "svc.v1.stt.transcribe"
	instance := strings.Repeat("a", 64)
	sign := func(id string, claims busid.Claims, body string) *nats.Msg {
		msg := &nats.Msg{Subject: subject, Data: []byte(body), Header: nats.Header{}}
		if err := signers[id].Sign(msg, subject, claims, time.Minute); err != nil {
			t.Fatal(err)
		}
		return msg
	}
	good := busid.Claims{Instance: instance, Scope: "stt.transcribe"}
	caller, code, err := Authorize(sign("music", good, `{}`), "stt", ep, nil, verifier)
	if err != nil || caller.BusIdentity != "music" || caller.Instance != instance || caller.Scope != "stt.transcribe" {
		t.Fatalf("music delegation: caller=%+v code=%s err=%v", caller, code, err)
	}
	for name, msg := range map[string]*nats.Msg{
		"consumer":      sign(busid.CreatorBot, good, `{}`),
		"admin":         sign(busid.AdminPanel, busid.Claims{Operator: "op", Role: "admin", Scope: subject, Instance: instance}, `{}`),
		"other svc":     sign("news", good, `{}`),
		"no delegation": sign("music", busid.Claims{}, `{}`),
		"wrong scope":   sign("music", busid.Claims{Instance: instance, Scope: "music.search"}, `{}`),
		"no instance":   sign("music", busid.Claims{Scope: "stt.transcribe"}, `{}`),
		"operator":      sign("music", busid.Claims{Instance: instance, Scope: "stt.transcribe", Operator: "op", Role: "admin"}, `{}`),
		"body identity": sign("music", good, `{"instance_id":"forged"}`),
	} {
		if _, _, err := Authorize(msg, "stt", ep, nil, verifier); err == nil {
			t.Fatalf("%s: authorized, want rejection", name)
		}
	}
	// A delegation claim on an edge that does not declare it is
	// still rejected (chart -> currency shape).
	chartEP := core.Endpoint{Name: "symbol", Handler: ep.Handler}
	msg := &nats.Msg{Subject: "svc.v1.currency.symbol", Data: []byte(`{}`), Header: nats.Header{}}
	// music has no edge to currency.symbol at all; use chart signer.
	kp, _ := nkeys.CreateUser()
	seed, _ := kp.Seed()
	chartSigner, _ := busid.SignerFromSeed("chart", seed)
	reg.Keys["chart"] = chartSigner.PublicKey()
	if err := chartSigner.Sign(msg, "svc.v1.currency.symbol", good, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Authorize(msg, "currency", chartEP, nil, verifier); err == nil {
		t.Fatal("delegation claim on non-delegation edge authorized")
	}
}
