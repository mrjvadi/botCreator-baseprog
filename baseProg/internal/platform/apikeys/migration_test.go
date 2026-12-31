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
	if _, err := s.CreateV2(ctx, CreateInput{Key: "scoped", Owner: "o1", Plan: "free", Scopes: []string{"currency/symbol", "news"}}); err != nil {
		t.Fatal(err)
	}
	id, ok := s.LookupIdentity("scoped")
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
		CreateInput{Key: "new-key-1", Owner: "cust-1", Plan: "pro", Scopes: []string{"currency"}},
		now.Add(7*24*time.Hour))
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if rec.Owner != "cust-1" || rec.Status != "active" || rec.Masked == "" || strings.Contains(rec.Masked, "new-key-1") {
		t.Fatalf("migrated record = %+v", rec)
	}
	// Both work during the window, no downtime.
	if id, ok := s.LookupIdentity("old-redis"); !ok || !id.Legacy {
		t.Fatal("legacy key should work during migration window")
	}
	if id, ok := s.LookupIdentity("new-key-1"); !ok || id.Legacy || !id.Allows("currency", "symbol") || id.Allows("news", "latest") {
		t.Fatalf("migrated key identity = %+v ok=%v", id, ok)
	}
	// After the deadline the legacy key is rejected, new key still works.
	now = now.Add(8 * 24 * time.Hour)
	if _, ok := s.LookupIdentity("old-redis"); ok {
		t.Fatal("legacy key after deadline must be rejected")
	}
	if _, ok := s.LookupIdentity("new-key-1"); !ok {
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
	if _, ok := s.LookupIdentity("new-key-1"); !ok {
		t.Fatal("version 2 key must survive close-legacy")
	}
	recs, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(recs)
	for _, raw := range []string{"old-redis", "old-static", "new-key-1"} {
		if strings.Contains(string(blob), raw) {
			t.Fatalf("admin list leaks raw key %q", raw)
		}
	}
}

func TestRevokeImmediateAndRotateAndAudit(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), nil)
	rec, err := s.CreateV2(ctx, CreateInput{Key: "rot-old", Owner: "o", Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Audit(ctx, "operator-1", "admin.keys.create", rec.KeyID, "applied"); err != nil {
		t.Fatal(err)
	}
	newRec, err := s.Rotate(ctx, rec.KeyID, CreateInput{Key: "rot-new"})
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if _, ok := s.LookupIdentity("rot-old"); ok {
		t.Fatal("rotated-away key must be rejected immediately")
	}
	if id, ok := s.LookupIdentity("rot-new"); !ok || id.Owner != "o" || !id.Allows("news", "latest") {
		t.Fatalf("rotated key = %+v ok=%v", id, ok)
	}
	if _, err := s.RevokeByID(ctx, newRec.KeyID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("rot-new"); ok {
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
	if strings.Contains(string(blob), "rot-old") || strings.Contains(string(blob), "rot-new") {
		t.Fatal("audit leaks raw key")
	}
}
