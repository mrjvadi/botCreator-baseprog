package busid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

func testSigner(t *testing.T, identity string) *Signer {
	t.Helper()
	kp, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := kp.Seed()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := SignerFromSeed(identity, seed)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func testRegistry(signers ...*Signer) *Registry {
	reg := &Registry{Keys: map[string]string{}}
	for _, s := range signers {
		reg.Keys[s.Identity] = s.PublicKey()
	}
	return reg
}

// LAW-BASEPROG-INTERNAL-12: a signed envelope verifies only for its
// own identity, subject, and body; forgery, tampering, expiry, and
// replay are all rejected.
func TestEnvelopeVerifyForgeryTamperReplayExpiry(t *testing.T) {
	panel := testSigner(t, AdminPanel)
	news := testSigner(t, "news")
	verifier := NewVerifier(testRegistry(panel, news))

	msg := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{"owner":"o"}`), Header: nats.Header{}}
	if err := panel.Sign(msg, "admin.keys.create", Claims{Operator: "op-1", Role: "admin"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(msg, "admin.keys.create")
	if err != nil || claims.Identity != AdminPanel || claims.Operator != "op-1" {
		t.Fatalf("valid envelope rejected: %+v %v", claims, err)
	}
	// Replay of the same envelope.
	if _, err := verifier.Verify(msg, "admin.keys.create"); err == nil {
		t.Fatal("replayed envelope accepted")
	}
	// A second in-process subscriber (fresh replay cache via Clone)
	// accepts the same broadcast once, then rejects its replay.
	second := verifier.Clone()
	if _, err := second.Verify(msg, "admin.keys.create"); err != nil {
		t.Fatalf("second subscriber rejected legitimate broadcast: %v", err)
	}
	if _, err := second.Verify(msg, "admin.keys.create"); err == nil {
		t.Fatal("second subscriber accepted replay")
	}
	// Forged operator: another identity signs claiming to be panel.
	forged := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{}`), Header: nats.Header{}}
	if err := news.Sign(forged, "admin.keys.create", Claims{Operator: "op-1", Role: "admin"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	forged.Header.Set(HeaderIdentity, AdminPanel)
	if _, err := verifier.Verify(forged, "admin.keys.create"); err == nil {
		t.Fatal("forged operator envelope accepted")
	}
	// Tampered body after signing.
	tampered := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{"owner":"o"}`), Header: nats.Header{}}
	if err := panel.Sign(tampered, "admin.keys.create", Claims{Operator: "op-1", Role: "admin"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	tampered.Data = []byte(`{"owner":"attacker"}`)
	if _, err := verifier.Verify(tampered, "admin.keys.create"); err == nil {
		t.Fatal("tampered body accepted")
	}
	// Moved to another subject.
	moved := &nats.Msg{Subject: "admin.keys.revoke", Data: []byte(`{}`), Header: nats.Header{}}
	if err := panel.Sign(moved, "admin.keys.create", Claims{Operator: "op-1", Role: "admin"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(moved, "admin.keys.revoke"); err == nil {
		t.Fatal("envelope moved to another subject accepted")
	}
	// Unsigned and unknown identity.
	if _, err := verifier.Verify(&nats.Msg{Data: []byte(`{}`)}, "admin.keys.create"); err == nil {
		t.Fatal("unsigned message accepted")
	}
	// Expired: verifier clock two minutes ahead.
	expired := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{}`), Header: nats.Header{}}
	if err := panel.Sign(expired, "admin.keys.create", Claims{Operator: "op-1", Role: "admin"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	future := NewVerifier(testRegistry(panel))
	future.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if _, err := future.Verify(expired, "admin.keys.create"); err == nil {
		t.Fatal("expired envelope accepted")
	}
	// A signer cannot sign as another identity.
	if err := news.Sign(&nats.Msg{Data: []byte(`{}`)}, "admin.keys.create",
		Claims{Identity: AdminPanel, Operator: "op-1"}, time.Minute); err == nil {
		t.Fatal("signing as another identity accepted")
	}
}

func TestRejectBodyIdentity(t *testing.T) {
	for _, body := range []string{
		`{"operator":"op-1"}`, `{"operator_id":"op-1"}`, `{"actor":"x"}`,
		`{"identity":"admin-panel"}`, `{"role":"admin"}`,
	} {
		if err := RejectBodyIdentity([]byte(body)); err == nil {
			t.Fatalf("body identity accepted: %s", body)
		}
	}
	// Data fields that are not caller identity stay legal.
	if err := RejectBodyIdentity([]byte(`{"owner":"project","symbol":"usd","reason":"cleanup"}`)); err != nil {
		t.Fatalf("legal body rejected: %v", err)
	}
}

// The edge map is default-deny and not all-to-all: a service cannot
// publish another service's event, reach admin/internal subjects,
// or subscribe outside its edges; the consumer cannot reach
// internal/admin/raw subjects.
func TestEdgeMapDefaultDeny(t *testing.T) {
	acl := ACL()
	for _, id := range Identities {
		for _, subject := range acl[id].Publish {
			if subject == ">" || subject == "*" {
				t.Fatalf("%s has wildcard publish %s", id, subject)
			}
		}
		for _, subject := range acl[id].Subscribe {
			if subject == ">" || subject == "*" {
				t.Fatalf("%s has wildcard subscribe %s", id, subject)
			}
		}
	}
	if CanPublish("news", "currency.symbol.price_changed.v1") {
		t.Fatal("news can publish currency event")
	}
	if CanPublish(CreatorBot, "admin.keys.create") || CanRequest(CreatorBot, "svc.v1.currency.symbol-create") {
		t.Fatal("consumer can reach admin/internal")
	}
	if CanRequest("news", "svc.v1.currency.symbol") {
		t.Fatal("news has an unregistered request edge to currency")
	}
	if !CanRequest("chart", "svc.v1.currency.symbol") || !CanRequest(AdminPanel, "admin.keys.create") {
		t.Fatal("registered edges missing")
	}
	// Raw currency stream is never consumer-subscribable.
	for _, subject := range acl[CreatorBot].Subscribe {
		if strings.HasPrefix(subject, "internal.") {
			t.Fatalf("consumer subscribes internal subject %s", subject)
		}
	}
	// Every edge names direction, action, risk, and limit.
	for _, e := range Edges {
		if e.From == "" || e.Subject == "" || e.Action == "" || e.Risk == "" || e.Limit == "" {
			t.Fatalf("edge missing direction/action/risk/limit: %+v", e)
		}
		if e.Action == ActionRequest && e.To == "" {
			t.Fatalf("request edge without target: %+v", e)
		}
		if e.Action == ActionPublish && len(e.Subscribers) == 0 {
			t.Fatalf("publish edge without subscribers: %+v", e)
		}
	}
	// Only request targets may publish replies to an inbox; pure
	// requesters may not. Telegram is a request target since the
	// wave-1 send queue (LAW-BASEPROG-API-16).
	contains := func(list []string, want string) bool {
		for _, item := range list {
			if item == want {
				return true
			}
		}
		return false
	}
	for _, id := range []string{AdminPanel, Traffic, "chart"} {
		if contains(acl[id].Publish, "_INBOX.>") {
			t.Fatalf("%s may publish to any inbox", id)
		}
	}
	for _, id := range []string{Platform, CreatorBot, "currency", "telegram", "toolkit", "validation", "links"} {
		if !contains(acl[id].Publish, "_INBOX.>") {
			t.Fatalf("%s cannot publish request replies", id)
		}
	}
	// Agent sub-identities are bound to their owning service.
	if !KnownAgent("currency", "tgju-fetcher") || KnownAgent("news", "tgju-fetcher") {
		t.Fatal("agent sub-identity binding wrong")
	}
}

func TestServerConfigNoAnonymousAndRegistryValidation(t *testing.T) {
	reg := &Registry{Keys: map[string]string{}}
	for _, id := range Identities {
		reg.Keys[id] = testSigner(t, id).PublicKey()
	}
	cfg, err := ServerConfig(reg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg, "no_auth_user") || strings.Count(cfg, "nkey:") != len(Identities) {
		t.Fatalf("server config must have exactly one nkey user per identity and no anonymous user:\n%s", cfg)
	}
	// Shared key across identities is rejected.
	dup := &Registry{Keys: map[string]string{}}
	shared := testSigner(t, "news").PublicKey()
	dup.Keys["news"] = shared
	dup.Keys["music"] = shared
	if err := dup.Validate(); err == nil {
		t.Fatal("shared registry key accepted")
	}
	if _, err := ServerConfig(&Registry{Keys: map[string]string{}}); err == nil {
		t.Fatal("empty registry produced a server config")
	}
}

func TestConnectOptionsPlaintextRules(t *testing.T) {
	signer := testSigner(t, "news")
	if _, err := ConnectOptions("news", signer, "nats://nats:4222", "", true); err == nil {
		t.Fatal("plaintext to non-loopback accepted")
	}
	if _, err := ConnectOptions("news", signer, "nats://127.0.0.1:4222", "", false); err == nil {
		t.Fatal("plaintext loopback without override accepted")
	}
	if _, err := ConnectOptions("news", signer, "nats://127.0.0.1:4222", "", true); err != nil {
		t.Fatalf("plaintext loopback with override rejected: %v", err)
	}
	if _, err := ConnectOptions("news", signer, "tls://nats:4222", "", false); err == nil {
		t.Fatal("tls without CA accepted")
	}
	if _, err := ConnectOptions("news", signer, "tls://user:pass@nats:4222", "", false); err == nil {
		t.Fatal("bus URL with embedded credentials accepted")
	}
}

func TestValidateIdentityBundle(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"platform", "traffic"} {
		if err := os.WriteFile(filepath.Join(dir, id+".seed"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := ValidateIdentityBundle(dir, []string{"platform", "traffic"}); err != nil {
		t.Fatalf("exact bundle rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "admin-panel.seed"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateIdentityBundle(dir, []string{"platform", "traffic"}); err == nil {
		t.Fatal("bundle with panel seed accepted for app")
	}
	if err := ValidateIdentityBundle(dir, AppIdentities); err == nil {
		t.Fatal("incomplete app bundle accepted")
	}
}
