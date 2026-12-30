package apikeys

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

func TestCreateThenLookup(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), nil)

	if err := s.Create(ctx, "newkey", "pro"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	plan, ok := s.Lookup("newkey")
	if !ok || plan != "pro" {
		t.Fatalf("Lookup(newkey) = %q, %v, want \"pro\", true", plan, ok)
	}
}

func TestRevokeDeniesEvenWithMatchingFallback(t *testing.T) {
	ctx := context.Background()
	// A key that exists both as a live Redis record AND in the static
	// fallback (e.g. an operator promoted an old env-seeded key into
	// Redis) — revoking the Redis record must deny it outright, not let
	// the stale fallback entry silently re-authorize it.
	s := NewStore(newTestRedis(t), map[string]string{"shared": "free"})
	if err := s.Create(ctx, "shared", "pro"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Revoke(ctx, "shared"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, ok := s.Lookup("shared"); ok {
		t.Fatal("Lookup(shared) after Revoke = ok, want denied despite a matching fallback entry")
	}
}

func TestLookupFallsBackWhenRedisHasNoRecord(t *testing.T) {
	s := NewStore(newTestRedis(t), map[string]string{"envkey": "pro"})
	plan, ok := s.Lookup("envkey")
	if !ok || plan != "pro" {
		t.Fatalf("Lookup(envkey) = %q, %v, want \"pro\", true (fallback)", plan, ok)
	}
}

func TestLookupFallsBackWhenRedisUnavailable(t *testing.T) {
	s := NewStore(nil, map[string]string{"envkey": "pro"})
	plan, ok := s.Lookup("envkey")
	if !ok || plan != "pro" {
		t.Fatalf("Lookup(envkey) with nil rdb = %q, %v, want \"pro\", true (fallback)", plan, ok)
	}
	if _, ok := s.Lookup("nope"); ok {
		t.Fatal("Lookup(nope) with nil rdb and no fallback entry should not be found")
	}
}

func TestListReflectsCreateAndRevoke(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), nil)
	if err := s.Create(ctx, "a", "free"); err != nil {
		t.Fatalf("Create a: %v", err)
	}
	if err := s.Create(ctx, "b", "pro"); err != nil {
		t.Fatalf("Create b: %v", err)
	}
	if err := s.Revoke(ctx, "b"); err != nil {
		t.Fatalf("Revoke b: %v", err)
	}

	recs, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("List returned %d records, want 2 (revoked keys stay listed, just disabled)", len(recs))
	}
	byKey := make(map[string]Record, len(recs))
	for _, r := range recs {
		byKey[r.Key] = r
	}
	if !byKey["a"].Enabled || byKey["a"].Plan != "free" {
		t.Fatalf("record a = %+v, want enabled/free", byKey["a"])
	}
	if byKey["b"].Enabled || byKey["b"].Plan != "pro" {
		t.Fatalf("record b = %+v, want disabled/pro", byKey["b"])
	}
	if byKey["a"].CreatedAt.IsZero() {
		t.Fatal("record a: CreatedAt is zero, want a real timestamp")
	}
}

func TestLookupUnknownKeyNotFound(t *testing.T) {
	s := NewStore(newTestRedis(t), nil)
	if _, ok := s.Lookup("nope"); ok {
		t.Fatal("Lookup(nope) = ok, want not found")
	}
}
