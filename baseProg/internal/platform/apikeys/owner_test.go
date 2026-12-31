package apikeys

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// A2-P1-01: a customer key can never claim a reserved bucket owner
// (platform traffic bucket, legacy, ...) at creation, rotation or
// migration, and a hand-written record with one never resolves.
func TestReservedOwnerKeyRejectedEverywhere(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	s := NewStore(rdb, nil)
	ctx := context.Background()
	for _, owner := range []string{"platform", "Platform", " legacy ", "baseprog",
		"creatorbot", "system", "internal", "admin", "a:b", "a/b", "a b", "", "x*"} {
		if _, err := s.CreateV2(ctx, CreateInput{
			Key: "k-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc-" + owner, Owner: owner, Plan: "free", Scopes: []string{"news"},
		}); !errors.Is(err, ErrInvalidOwner) {
			t.Fatalf("CreateV2 owner %q err=%v, want ErrInvalidOwner", owner, err)
		}
	}
	// Normal owner still works, and rotating it to a reserved owner fails.
	rec, err := s.CreateV2(ctx, CreateInput{
		Key: "good-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", Owner: "proj-a", Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rotate(ctx, rec.KeyID, CreateInput{
		Key: "rot-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI", Owner: "platform", Plan: "free", Scopes: []string{"news"},
	}); !errors.Is(err, ErrInvalidOwner) {
		t.Fatalf("Rotate to platform err=%v", err)
	}
	// Hand-written v2 record claiming the platform bucket never resolves.
	if err := rdb.HSet(ctx, recordKey("forged-key"),
		"version", "2", "owner", "platform", "scopes", "news",
		"plan", "pro", "enabled", "1", "status", "active").Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("forged-key"); ok {
		t.Fatal("hand-written platform-owner key resolved")
	}
	// Hand-written revoked-but-enabled and wildcard-scope records too.
	if err := rdb.HSet(ctx, recordKey("revoked-key"),
		"version", "2", "owner", "proj-a", "scopes", "news",
		"plan", "pro", "enabled", "1", "status", "revoked").Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("revoked-key"); ok {
		t.Fatal("revoked-status key resolved")
	}
	if err := rdb.HSet(ctx, recordKey("wild-key"),
		"version", "2", "owner", "proj-a", "scopes", "*",
		"plan", "pro", "enabled", "1", "status", "active").Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("wild-key"); ok {
		t.Fatal("wildcard-scope v2 key resolved")
	}
	if id, ok := s.LookupIdentity("good-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"); !ok || id.Owner != "proj-a" {
		t.Fatalf("good key identity=%+v ok=%v", id, ok)
	}
}
