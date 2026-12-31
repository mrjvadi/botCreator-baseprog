package natsapi

import (
	"context"
	"testing"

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
