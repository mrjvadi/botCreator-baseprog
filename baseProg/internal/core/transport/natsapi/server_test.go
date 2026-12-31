package natsapi

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/busid"
)

func testBus(t *testing.T) (map[string]*busid.Signer, *busid.Verifier) {
	t.Helper()
	signers := map[string]*busid.Signer{}
	reg := &busid.Registry{Keys: map[string]string{}}
	for _, id := range []string{busid.AdminPanel, busid.CreatorBot, "chart", "news", "currency"} {
		kp, err := nkeys.CreateUser()
		if err != nil {
			t.Fatal(err)
		}
		seed, err := kp.Seed()
		if err != nil {
			t.Fatal(err)
		}
		signer, err := busid.SignerFromSeed(id, seed)
		if err != nil {
			t.Fatal(err)
		}
		signers[id] = signer
		reg.Keys[id] = signer.PublicKey()
	}
	return signers, busid.NewVerifier(reg)
}

func signedMsg(t *testing.T, signer *busid.Signer, subject string, claims busid.Claims, body string) *nats.Msg {
	t.Helper()
	msg := &nats.Msg{Subject: subject, Data: []byte(body), Header: nats.Header{}}
	if err := signer.Sign(msg, subject, claims, time.Minute); err != nil {
		t.Fatal(err)
	}
	return msg
}

// consumerMsg is a public request exactly as the named consumer
// project must send it: signed creatorbot envelope plus API key.
func consumerMsg(t *testing.T, signers map[string]*busid.Signer, subject, key, body string) *nats.Msg {
	t.Helper()
	msg := signedMsg(t, signers[busid.CreatorBot], subject, busid.Claims{}, body)
	if key != "" {
		msg.Header.Set("X-API-Key", key)
	}
	return msg
}

func keyMsg(key, body string) *nats.Msg {
	msg := &nats.Msg{Data: []byte(body), Header: nats.Header{}}
	if key != "" {
		msg.Header.Set("X-API-Key", key)
	}
	return msg
}

// LAW-BASEPROG-INTERNAL-12: public endpoints need the signed
// consumer credential plus API-key scope/quota/revocation; internal
// endpoints admit only a signed admin-panel delegation scoped to
// the subject — an unsigned key, the consumer credential without a
// key, another service's credential, a forged operator in the body,
// and the removed shared token all fail.
func TestAuthorizePublicInternalRevokedScope(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	store := apikeys.NewStore(rdb, nil)
	rec, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Key: "nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", Owner: "o", Plan: "pro", Scopes: []string{"currency"}})
	if err != nil {
		t.Fatal(err)
	}
	signers, verifier := testBus(t)
	pub := core.Endpoint{Name: "symbol"}
	internal := core.Endpoint{Name: "symbol-create", Internal: true, Write: true}

	if _, code, err := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol", "nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", `{}`), "currency", pub, store, verifier); err != nil {
		t.Fatalf("valid public key rejected: %s %v", code, err)
	}
	if _, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.news.latest", "nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", `{}`), "news", core.Endpoint{Name: "latest"}, store, verifier); code != "403" {
		t.Fatalf("out of scope code = %s, want 403", code)
	}
	if _, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol", "", `{}`), "currency", pub, store, verifier); code != "401" {
		t.Fatalf("consumer credential without API key code = %s, want 401", code)
	}
	if _, code, _ := Authorize(keyMsg("nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", `{}`), "currency", pub, store, verifier); code != "401" {
		t.Fatalf("unsigned API key code = %s, want 401", code)
	}
	if _, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol-create", "nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", `{}`), "currency", internal, store, verifier); code != "403" {
		t.Fatalf("consumer credential+key on internal code = %s, want 403", code)
	}
	// Removed shared token header grants nothing.
	legacy := keyMsg("", `{}`)
	legacy.Header.Set("X-Internal-Token", "anything")
	legacy.Header.Set("X-Operator-Id", "op-1")
	if _, code, _ := Authorize(legacy, "currency", internal, store, verifier); code != "401" {
		t.Fatalf("legacy shared token code = %s, want 401", code)
	}
	// Another service's credential has no edge to the internal write.
	newsMsg := signedMsg(t, signers["news"], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-create"}, `{}`)
	if _, code, _ := Authorize(newsMsg, "currency", internal, store, verifier); code != "403" {
		t.Fatalf("other-service credential code = %s, want 403", code)
	}
	// Panel delegation with operator works; readonly and forged
	// body operator do not.
	panelMsg := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-create"}, `{}`)
	caller, code, err := Authorize(panelMsg, "currency", internal, store, verifier)
	if err != nil || caller.Operator != "op-1" || caller.BusIdentity != busid.AdminPanel {
		t.Fatalf("panel delegation rejected: %+v %s %v", caller, code, err)
	}
	readonlyMsg := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-2", Role: "readonly", Scope: "svc.v1.currency.symbol-create"}, `{}`)
	if _, code, _ := Authorize(readonlyMsg, "currency", internal, store, verifier); code != "403" {
		t.Fatalf("readonly write code = %s, want 403", code)
	}
	wrongScope := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-delete"}, `{}`)
	if _, code, _ := Authorize(wrongScope, "currency", internal, store, verifier); code != "403" {
		t.Fatalf("wrong-scope delegation code = %s, want 403", code)
	}
	forgedBody := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-create"}, `{"operator":"victim"}`)
	if _, code, _ := Authorize(forgedBody, "currency", internal, store, verifier); code != "400" {
		t.Fatalf("body operator code = %s, want 400", code)
	}
	// Chart chain to public currency symbol is a registered edge.
	chartMsg := signedMsg(t, signers["chart"], "svc.v1.currency.symbol", busid.Claims{}, `{"symbol":"usd"}`)
	if _, _, err := Authorize(chartMsg, "currency", pub, store, verifier); err != nil {
		t.Fatalf("chart chain rejected: %v", err)
	}
	if _, err := store.RevokeByID(context.Background(), rec.KeyID); err != nil {
		t.Fatal(err)
	}
	if _, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol", "nats-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", `{}`), "currency", pub, store, verifier); code != "401" {
		t.Fatalf("revoked on NATS code = %s, want immediate 401", code)
	}
}

// Checkpoint 13 P1: the free plan cap applies on public NATS too.
func TestAuthorizeQuotaFreeCapOnNATS(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	store := apikeys.NewStore(rdb, nil)
	if _, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Key: "free-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", Owner: "o", Plan: "free", Scopes: []string{"currency"}}); err != nil {
		t.Fatal(err)
	}
	signers, verifier := testBus(t)
	pub := core.Endpoint{Name: "symbol"}
	if time.Now().Second() > 55 { // stay inside one fixed window
		time.Sleep(time.Duration(61-time.Now().Second()) * time.Second)
	}
	for i := 1; i <= 30; i++ {
		if _, code, err := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol", "free-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", `{}`), "currency", pub, store, verifier); err != nil {
			t.Fatalf("request %d within free cap rejected: %s %v", i, code, err)
		}
	}
	if _, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.currency.symbol", "free-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", `{}`), "currency", pub, store, verifier); code != "429" {
		t.Fatalf("31st NATS request code = %s, want 429 (no unlimited quota)", code)
	}
}

// Internal writes need a signed operator delegation and durable
// audit before and after; without either the handler never runs.
func TestInternalWriteRequiresOperatorAndAudit(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	store := apikeys.NewStore(rdb, nil)
	signers, verifier := testBus(t)
	calls := 0
	ep := core.Endpoint{Name: "symbol-create", Internal: true, Write: true,
		Handler: func(ctx context.Context, req []byte) ([]byte, error) {
			calls++
			return []byte(`{"ok":true}`), nil
		}}
	// Panel identity but no operator delegation: rejected, no write.
	noOp := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create", busid.Claims{}, `{}`)
	if _, code, err := execute(noOp, "currency", ep, store, verifier); err == nil || code != "403" || calls != 0 {
		t.Fatalf("no-operator write: code=%s err=%v calls=%d, want 403 and no call", code, err, calls)
	}
	// Operator delegation but audit store unavailable: no write.
	dead := apikeys.NewStore(nil, nil)
	opMsg := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-create"}, `{}`)
	if _, code, err := execute(opMsg, "currency", ep, dead, verifier); err == nil || code != "503" || calls != 0 {
		t.Fatalf("no-audit write: code=%s err=%v calls=%d, want 503 and no call", code, err, calls)
	}
	// Operator + audit: write runs, audit has requested then applied.
	opMsg2 := signedMsg(t, signers[busid.AdminPanel], "svc.v1.currency.symbol-create",
		busid.Claims{Operator: "op-1", Role: "admin", Scope: "svc.v1.currency.symbol-create"}, `{}`)
	if _, _, err := execute(opMsg2, "currency", ep, store, verifier); err != nil || calls != 1 {
		t.Fatalf("audited write: err=%v calls=%d", err, calls)
	}
	entries, err := store.AuditEntries(context.Background(), 10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("audit entries = %v, %v; want requested+applied", entries, err)
	}
	if entries[0]["result"] != "applied" || entries[1]["result"] != "requested" ||
		entries[0]["operator"] != "op-1" || entries[0]["action"] != "internal.currency.symbol-create" {
		t.Fatalf("audit entries wrong: %v", entries)
	}
}
