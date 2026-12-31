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
	s := NewStore(newTestRedis(t), nil)

	if err := mustCreate(t, s, "newkey-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9", "pro"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	plan, ok := s.Lookup("newkey-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9")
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
	s := NewStore(newTestRedis(t), map[string]string{"shared-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9": "free"})
	if err := mustCreate(t, s, "shared-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9", "pro"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Revoke(ctx, "shared-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, ok := s.Lookup("shared-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9"); ok {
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
	if err := mustCreate(t, s, "a-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW", "free"); err != nil {
		t.Fatalf("Create a: %v", err)
	}
	if err := mustCreate(t, s, "b-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW", "pro"); err != nil {
		t.Fatalf("Create b: %v", err)
	}
	if err := s.Revoke(ctx, "b-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW"); err != nil {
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
		byKey[r.KeyID] = r
	}
	if !byKey[HashID("a-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW")].Enabled || byKey[HashID("a-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW")].Plan != "free" {
		t.Fatalf("record a = %+v, want enabled/free", byKey["a"])
	}
	if byKey[HashID("b-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW")].Enabled || byKey[HashID("b-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW")].Plan != "pro" {
		t.Fatalf("record b = %+v, want disabled/pro", byKey["b"])
	}
	if byKey[HashID("a-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW")].CreatedAt.IsZero() {
		t.Fatal("record a: CreatedAt is zero, want a real timestamp")
	}
}

func TestLookupUnknownKeyNotFound(t *testing.T) {
	s := NewStore(newTestRedis(t), nil)
	if _, ok := s.Lookup("nope"); ok {
		t.Fatal("Lookup(nope) = ok, want not found")
	}
}

// LAW-BASEPROG-AUTH-03: raw key never appears in Redis names, index, or List.
func TestRawKeyNeverStoredOrListed(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	s := NewStore(rdb, nil)
	if err := mustCreate(t, s, "raw-secret-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc", "pro"); err != nil {
		t.Fatal(err)
	}
	for _, k := range mr.Keys() {
		if k == "apikeys:raw-secret-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc" {
			t.Fatal("raw key in redis key name")
		}
	}
	members, _ := rdb.SMembers(ctx, indexSetKey).Result()
	for _, m := range members {
		if m == "raw-secret-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc" {
			t.Fatal("raw key in index")
		}
	}
	recs, err := s.List(ctx)
	if err != nil || len(recs) != 1 || recs[0].KeyID != HashID("raw-secret-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc") {
		t.Fatalf("List = %+v, %v; want one hashed record", recs, err)
	}
}

// LAW-BASEPROG-AUTH-03 fail-closed: Redis error must not revive a fallback key.
func TestLookupFailsClosedOnRedisError(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: 0})
	defer rdb.Close()
	s := NewStore(rdb, map[string]string{"envkey": "pro"})
	mr.Close() // Redis outage
	if _, ok := s.Lookup("envkey"); ok {
		t.Fatal("Lookup during Redis outage = ok, want fail-closed denial")
	}
}

// Revoking a fallback-only key writes a tombstone that denies it.
func TestRevokeFallbackOnlyKeyDenies(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), map[string]string{"envkey": "pro"})
	if err := s.Revoke(ctx, "envkey"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup("envkey"); ok {
		t.Fatal("revoked fallback key still authorized")
	}
}

func mustCreate(t *testing.T, s *Store, key, plan string) error {
	t.Helper()
	_, err := s.CreateV2(context.Background(), CreateInput{Key: key, Owner: "owner-1", Plan: plan, Scopes: []string{"currency"}})
	return err
}
