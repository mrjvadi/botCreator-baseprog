package natsapi

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
)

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
		Key: "nats-key", Owner: "o", Plan: "pro", Scopes: []string{"currency"}})
	if err != nil {
		t.Fatal(err)
	}
	hdr := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	pub := core.Endpoint{Name: "symbol"}
	internal := core.Endpoint{Name: "symbol-create", Internal: true}

	if code, err := Authorize(hdr(map[string]string{"X-API-Key": "nats-key"}), "currency", pub, store, "tok"); err != nil {
		t.Fatalf("valid public key rejected: %s %v", code, err)
	}
	if code, _ := Authorize(hdr(map[string]string{"X-API-Key": "nats-key"}), "news", core.Endpoint{Name: "latest"}, store, "tok"); code != "403" {
		t.Fatalf("out of scope code = %s, want 403", code)
	}
	if code, _ := Authorize(hdr(map[string]string{}), "currency", pub, store, "tok"); code != "401" {
		t.Fatalf("no key code = %s, want 401", code)
	}
	if code, _ := Authorize(hdr(map[string]string{"X-API-Key": "nats-key"}), "currency", internal, store, "tok"); code != "401" {
		t.Fatalf("customer key on internal code = %s, want 401", code)
	}
	if _, err := Authorize(hdr(map[string]string{"X-Internal-Token": "tok"}), "currency", internal, store, "tok"); err != nil {
		t.Fatalf("internal token rejected: %v", err)
	}
	if code, _ := Authorize(hdr(map[string]string{"X-Internal-Token": "tok"}), "currency", internal, store, ""); code != "401" {
		t.Fatalf("unset internal token must fail closed, code = %s", code)
	}
	if _, err := store.RevokeByID(context.Background(), rec.KeyID); err != nil {
		t.Fatal(err)
	}
	if code, _ := Authorize(hdr(map[string]string{"X-API-Key": "nats-key"}), "currency", pub, store, "tok"); code != "401" {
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
		Key: "free-nats", Owner: "o", Plan: "free", Scopes: []string{"currency"}}); err != nil {
		t.Fatal(err)
	}
	hdr := func(k string) string {
		if k == "X-API-Key" {
			return "free-nats"
		}
		return ""
	}
	pub := core.Endpoint{Name: "symbol"}
	if time.Now().Second() > 55 { // stay inside one fixed window
		time.Sleep(time.Duration(61-time.Now().Second()) * time.Second)
	}
	for i := 1; i <= 30; i++ {
		if code, err := Authorize(hdr, "currency", pub, store, "tok"); err != nil {
			t.Fatalf("request %d within free cap rejected: %s %v", i, code, err)
		}
	}
	if code, _ := Authorize(hdr, "currency", pub, store, "tok"); code != "429" {
		t.Fatalf("31st NATS request code = %s, want 429 (no unlimited quota)", code)
	}
}

// Checkpoint 13 P2: internal writes need operator identity and durable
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
	calls := 0
	ep := core.Endpoint{Name: "symbol-create", Internal: true, Write: true,
		Handler: func(ctx context.Context, req []byte) ([]byte, error) {
			calls++
			return []byte(`{"ok":true}`), nil
		}}
	hdr := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	// Internal token but no operator identity: rejected, no write.
	if _, code, err := execute(hdr(map[string]string{"X-Internal-Token": "tok"}),
		"currency", ep, store, "tok", []byte(`{}`)); err == nil || code != "401" || calls != 0 {
		t.Fatalf("no-operator write: code=%s err=%v calls=%d, want 401 and no call", code, err, calls)
	}
	// Operator identity but audit store unavailable: no write.
	dead := apikeys.NewStore(nil, nil)
	if _, code, err := execute(hdr(map[string]string{"X-Internal-Token": "tok", "X-Operator-Id": "op-1"}),
		"currency", ep, dead, "tok", []byte(`{}`)); err == nil || code != "503" || calls != 0 {
		t.Fatalf("no-audit write: code=%s err=%v calls=%d, want 503 and no call", code, err, calls)
	}
	// Operator + audit: write runs, audit has requested then applied.
	if _, _, err := execute(hdr(map[string]string{"X-Internal-Token": "tok", "X-Operator-Id": "op-1"}),
		"currency", ep, store, "tok", []byte(`{}`)); err != nil || calls != 1 {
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
