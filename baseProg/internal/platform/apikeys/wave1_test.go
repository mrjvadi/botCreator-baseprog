package apikeys

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A2-P1-02 round 5: a manual customer key is forbidden in any
// shape; only server generation creates a key, and generated keys
// are unique bp_ values.
func TestWeakCustomerKeyRejectedAndGeneratedKeyStrong(t *testing.T) {
	s := NewStore(newTestRedis(t), nil)
	ctx := context.Background()
	for _, weak := range []string{"short", "password123456789012345678901234",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "change-me-X9kQ2mZ7pL4vN8wR3tY6sD1f"} {
		if _, _, err := s.CreateV2(ctx, CreateInput{Key: weak, Owner: "proj-a",
			Plan: "free", Scopes: []string{"news"}}); !errors.Is(err, ErrManualKeyForbidden) {
			t.Fatalf("manual key %q err=%v, want ErrManualKeyForbidden", weak, err)
		}
	}
	k1, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := GenerateKey()
	if k1 == k2 || !strings.HasPrefix(k1, "bp_") {
		t.Fatalf("generated keys weak or repeated: %q %q", k1, k2)
	}
	// Even a generated-looking value supplied manually is forbidden:
	// generation happens inside the store, not by the caller.
	if _, _, err := s.CreateV2(ctx, CreateInput{Key: k1, Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}}); !errors.Is(err, ErrManualKeyForbidden) {
		t.Fatalf("manual generated-looking key err=%v, want ErrManualKeyForbidden", err)
	}
	rec, generated, err := s.CreateV2(ctx, CreateInput{Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}})
	if err != nil || !strings.HasPrefix(generated, "bp_") || rec.KeyID != HashID(generated) {
		t.Fatalf("server-generated create rec=%+v err=%v", rec, err)
	}
	if _, ok := s.LookupIdentity(generated); !ok {
		t.Fatal("server-generated key does not resolve")
	}
}

// A2-P1-12: rotating a revoked key must not resurrect it, and no
// destination key is created.
func TestRotateRevokedKeyRejectedAtomically(t *testing.T) {
	s := NewStore(newTestRedis(t), nil)
	ctx := context.Background()
	rec, old, err := s.CreateV2(ctx, CreateInput{Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeByID(ctx, rec.KeyID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Rotate(ctx, rec.KeyID, CreateInput{}); !errors.Is(err, ErrKeyNotActive) {
		t.Fatalf("rotate revoked err=%v, want ErrKeyNotActive", err)
	}
	recs, err := s.List(ctx)
	if err != nil || len(recs) != 1 {
		t.Fatalf("destination created by rejected rotate: recs=%+v err=%v", recs, err)
	}
	if _, ok := s.LookupIdentity(old); ok {
		t.Fatal("revoked key resurrected by rotate")
	}
}

// A2-P1-12: migration deadline is capped, and migrating a revoked
// legacy key fails without creating the destination.
func TestMigrateDeadlineCapAndRevokedLegacy(t *testing.T) {
	legacy := "legacy-strong-X9kQ2mZ7pL4vN8wR3tY6sD1fG5E7uI"
	s := NewStore(newTestRedis(t), map[string]string{legacy: "free"})
	ctx := context.Background()
	if _, _, err := s.MigrateLegacy(ctx, legacy, CreateInput{Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}}, time.Now().Add(31*24*time.Hour)); err == nil {
		t.Fatal("migration deadline beyond cap accepted")
	}
	if err := s.Revoke(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.MigrateLegacy(ctx, legacy, CreateInput{Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}}, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("migration of revoked legacy key accepted")
	}
	recs, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if r.Version == 2 {
			t.Fatal("destination created by rejected migration")
		}
	}
	if _, ok := s.LookupIdentity(legacy); ok {
		t.Fatal("revoked legacy key resurrected by migration stamp")
	}
}

// A2-P1-11: hand-written inconsistent records never resolve.
func TestHandWrittenInconsistentRecordsRejected(t *testing.T) {
	rdb := newTestRedis(t)
	s := NewStore(rdb, nil)
	ctx := context.Background()
	cases := map[string]map[string]any{
		"revoked-legacy":  {"plan": "free", "enabled": "1", "status": "revoked"},
		"missing-enabled": {"plan": "free", "status": "legacy"},
		"disabled-legacy": {"plan": "free", "enabled": "0", "status": "legacy"},
		"weird-status":    {"plan": "free", "enabled": "1", "status": "active"},
		"v2-revoked": {"version": "2", "owner": "proj-a", "scopes": "news",
			"plan": "free", "enabled": "1", "status": "revoked"},
		"v2-star": {"version": "2", "owner": "proj-a", "scopes": "*",
			"plan": "free", "enabled": "1", "status": "active"},
		"v2-no-owner": {"version": "2", "owner": "", "scopes": "news",
			"plan": "free", "enabled": "1", "status": "active"},
	}
	for name, fields := range cases {
		key := name + "-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5"
		if err := rdb.HSet(ctx, recordKey(key), fields).Err(); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.LookupIdentity(key); ok {
			t.Fatalf("hand-written record %s resolved to an identity", name)
		}
	}
}

// A2-P1-02: the failed-auth brake trips and a success clears the pair.
func TestAuthBrakeTripsAndSuccessClears(t *testing.T) {
	b := NewAuthBrake(newTestRedis(t))
	ctx := context.Background()
	for i := 0; i < MaxAuthFailures; i++ {
		if !b.Allowed(ctx, "1.2.3.4", "bad-key") {
			t.Fatalf("braked early at %d failures", i)
		}
		b.Fail(ctx, "1.2.3.4", "bad-key")
	}
	if b.Allowed(ctx, "1.2.3.4", "bad-key") {
		t.Fatal("brake did not trip after MaxAuthFailures")
	}
	// Round 2: guessing against one presented key is braked on
	// every source, but a different key is unaffected.
	if b.Allowed(ctx, "5.6.7.8", "bad-key") {
		t.Fatal("guessed key not braked from another source")
	}
	if !b.Allowed(ctx, "5.6.7.8", "other-key") {
		t.Fatal("brake leaked to another key")
	}
	b.Success(ctx, "1.2.3.4", "bad-key")
	if !b.Allowed(ctx, "1.2.3.4", "bad-key") {
		t.Fatal("success did not clear the pair counter")
	}
}

// A2-P2-13/A2-P2-14: displayed quota is the enforced plan quota and a
// corrupt index entry is reported, not silently dropped.
func TestListQuotaAndCorruptIndex(t *testing.T) {
	rdb := newTestRedis(t)
	s := NewStore(rdb, nil)
	ctx := context.Background()
	rec, key, err := s.CreateV2(ctx, CreateInput{Owner: "proj-a",
		Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := rdb.HSet(ctx, recordKey(key), "quota_per_minute", "99999").Err(); err != nil {
		t.Fatal(err)
	}
	recs, err := s.List(ctx)
	if err != nil || len(recs) != 1 || recs[0].QuotaPerMinute != 30 {
		t.Fatalf("list quota = %+v err=%v, want enforced 30", recs, err)
	}
	_ = rec
	if err := rdb.SAdd(ctx, indexSetKey, "not-a-hash").Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx); err == nil {
		t.Fatal("corrupt index entry silently dropped")
	}
}
