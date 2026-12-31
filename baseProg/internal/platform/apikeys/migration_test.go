package apikeys

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestUnknownPlanAndScopeRejected(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), map[string]string{"legacy-ent": "enterprise"})
	if _, err := s.CreateV2(ctx, CreateInput{Key: "k1", Owner: "o", Plan: "enterprise", Scopes: []string{"currency"}}); err == nil {
		t.Fatal("unknown plan create should fail")
	}
	if _, ok := s.LookupIdentity("legacy-ent"); ok {
		t.Fatal("legacy key with unknown plan must not get unlimited quota")
	}
	for _, scopes := range [][]string{nil, {"*"}, {"internal"}, {"admin/keys"}, {"currency/symbol/extra"}} {
		if _, err := s.CreateV2(ctx, CreateInput{Key: "k2", Owner: "o", Plan: "free", Scopes: scopes}); err == nil {
			t.Fatalf("scopes %v should be rejected", scopes)
		}
	}
}

func TestScopeEnforcementIdentity(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), nil)
	if _, err := s.CreateV2(ctx, CreateInput{Key: "scoped-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9", Owner: "o1", Plan: "free", Scopes: []string{"currency/symbol", "news"}}); err != nil {
		t.Fatal(err)
	}
	id, ok := s.LookupIdentity("scoped-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9")
	if !ok || id.Owner != "o1" || id.Quota != 30 {
		t.Fatalf("identity = %+v ok=%v", id, ok)
	}
	if !id.Allows("currency", "symbol") || !id.Allows("news", "latest") || id.Allows("currency", "history") || id.Allows("music", "latest") {
		t.Fatalf("scope allows wrong: %+v", id.Scopes)
	}
}

func TestMigrationWindowAndCloseLegacy(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	// Legacy v1 Redis record + static fallback key.
	if err := rdb.HSet(ctx, recordKey("old-redis"), "plan", "pro", "enabled", "1", "created_at", 1).Err(); err != nil {
		t.Fatal(err)
	}
	_ = rdb.SAdd(ctx, indexSetKey, HashID("old-redis")).Err()
	s := NewStore(rdb, map[string]string{"old-static": "free"})
	now := time.Now()
	s.now = func() time.Time { return now }

	rec, err := s.MigrateLegacy(ctx, "old-redis",
		CreateInput{Key: "new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", Owner: "cust-1", Plan: "pro", Scopes: []string{"currency"}},
		now.Add(7*24*time.Hour))
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if rec.Owner != "cust-1" || rec.Status != "active" || rec.Masked == "" || strings.Contains(rec.Masked, "new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7") {
		t.Fatalf("migrated record = %+v", rec)
	}
	// Both work during the window, no downtime.
	if id, ok := s.LookupIdentity("old-redis"); !ok || !id.Legacy {
		t.Fatal("legacy key should work during migration window")
	}
	if id, ok := s.LookupIdentity("new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7"); !ok || id.Legacy || !id.Allows("currency", "symbol") || id.Allows("news", "latest") {
		t.Fatalf("migrated key identity = %+v ok=%v", id, ok)
	}
	// After the deadline the legacy key is rejected, new key still works.
	now = now.Add(8 * 24 * time.Hour)
	if _, ok := s.LookupIdentity("old-redis"); ok {
		t.Fatal("legacy key after deadline must be rejected")
	}
	if _, ok := s.LookupIdentity("new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7"); !ok {
		t.Fatal("migrated key must keep working after legacy deadline")
	}
	// Static legacy still works until the path is closed, then never.
	if _, ok := s.LookupIdentity("old-static"); !ok {
		t.Fatal("static legacy should work before close-legacy")
	}
	closed, err := s.CloseLegacy(ctx)
	if err != nil || closed < 1 {
		t.Fatalf("close legacy = %d, %v", closed, err)
	}
	if _, ok := s.LookupIdentity("old-static"); ok {
		t.Fatal("static legacy after close-legacy must be rejected")
	}
	if _, ok := s.LookupIdentity("old-redis"); ok {
		t.Fatal("legacy redis key after close-legacy must be rejected")
	}
	if _, ok := s.LookupIdentity("new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7"); !ok {
		t.Fatal("version 2 key must survive close-legacy")
	}
	recs, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(recs)
	for _, raw := range []string{"old-redis", "old-static", "new-key-1-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7"} {
		if strings.Contains(string(blob), raw) {
			t.Fatalf("admin list leaks raw key %q", raw)
		}
	}
}

func TestRevokeImmediateAndRotateAndAudit(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), nil)
	rec, err := s.CreateV2(ctx, CreateInput{Key: "rot-old-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI", Owner: "o", Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Audit(ctx, "operator-1", "admin.keys.create", rec.KeyID, "applied"); err != nil {
		t.Fatal(err)
	}
	newRec, err := s.Rotate(ctx, rec.KeyID, CreateInput{Key: "rot-new-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI"})
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if _, ok := s.LookupIdentity("rot-old-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI"); ok {
		t.Fatal("rotated-away key must be rejected immediately")
	}
	if id, ok := s.LookupIdentity("rot-new-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI"); !ok || id.Owner != "o" || !id.Allows("news", "latest") {
		t.Fatalf("rotated key = %+v ok=%v", id, ok)
	}
	if _, err := s.RevokeByID(ctx, newRec.KeyID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("rot-new-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI"); ok {
		t.Fatal("revoked key must be rejected immediately")
	}
	if _, ok := s.LookupIdentity("never-existed"); ok {
		t.Fatal("invalid key must be rejected")
	}
	entries, err := s.AuditEntries(ctx, 10)
	if err != nil || len(entries) == 0 || entries[0]["operator"] != "operator-1" {
		t.Fatalf("audit = %v, %v", entries, err)
	}
	blob, _ := json.Marshal(entries)
	if strings.Contains(string(blob), "rot-old-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI") || strings.Contains(string(blob), "rot-new-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI") {
		t.Fatal("audit leaks raw key")
	}
}

// Checkpoint 13 P1: a legacy record outside apikeys:index must not
// survive close-legacy, and neither may one written after the close.
func TestLegacyRecordOutsideIndexRejectedAfterClose(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	// Legacy v1 record deliberately NOT added to apikeys:index.
	if err := rdb.HSet(ctx, recordKey("orphan-legacy"), "plan", "free", "enabled", "1", "created_at", 1).Err(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(rdb, nil)
	if id, ok := s.LookupIdentity("orphan-legacy"); !ok || !id.Legacy {
		t.Fatal("orphan legacy key should work before close-legacy")
	}
	if _, err := s.CloseLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("orphan-legacy"); ok {
		t.Fatal("legacy record outside index must be rejected after close-legacy")
	}
	// A legacy record written after the close (racing migration stamp
	// or hand-written) is rejected by the flag at lookup time.
	if err := rdb.HSet(ctx, recordKey("late-legacy"), "plan", "pro", "enabled", "1",
		"status", "migrated", "legacy_until", time.Now().Add(time.Hour).Unix()).Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("late-legacy"); ok {
		t.Fatal("legacy record written after close-legacy must be rejected")
	}
	// Version 2 keys are untouched by the close.
	if _, err := s.CreateV2(ctx, CreateInput{Key: "v2-after-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", Owner: "o", Plan: "free", Scopes: []string{"currency"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("v2-after-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"); !ok {
		t.Fatal("version 2 key must work after close-legacy")
	}
}

// Checkpoint 13 P2: migrating to the same value is rejected, for both
// legacy origins, so the old value cannot live on as a version 2 key.
func TestMigrateLegacySameValueRejected(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	if err := rdb.HSet(ctx, recordKey("old-redis-same"), "plan", "free", "enabled", "1").Err(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(rdb, map[string]string{"old-static-same": "free"})
	deadline := time.Now().Add(24 * time.Hour)
	for _, legacy := range []string{"old-redis-same", "old-static-same"} {
		_, err := s.MigrateLegacy(ctx, legacy,
			CreateInput{Key: legacy, Owner: "o", Plan: "free", Scopes: []string{"currency"}}, deadline)
		if err == nil {
			t.Fatalf("migrate %q to itself must be rejected", legacy)
		}
	}
	// The rejected same-value migration minted no version 2 record:
	// after close-legacy the old values are dead.
	if _, err := s.CloseLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"old-redis-same", "old-static-same"} {
		if _, ok := s.LookupIdentity(legacy); ok {
			t.Fatalf("legacy %q must be rejected after close-legacy", legacy)
		}
	}
}
