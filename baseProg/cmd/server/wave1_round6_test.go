package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
)

// A2-P1-02 round 6: the internal admin API rejects a manual key in
// EITHER field (key or new_key, any case/underscore variant) on
// create, rotate, and migrate — before any record change and
// before audit — while valid panel bodies and the other admin key
// paths keep working.
func TestAdminAlternateManualKeyFieldRejected(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	store := apikeys.NewStore(rdb, map[string]string{"legacy-source-key": "free"})

	count := func() int {
		recs, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(recs)
	}
	auditCount := func() int {
		entries, err := store.AuditEntries(ctx, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	generatedOf := func(v any) string {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("reply type %T", v)
		}
		g, _ := m["generated_key"].(string)
		return g
	}
	keyIDOf := func(v any) string {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("reply type %T", v)
		}
		rec, ok := m["key"].(apikeys.Record)
		if !ok {
			t.Fatalf("reply key type %T", m["key"])
		}
		return rec.KeyID
	}

	// Valid panel create body stays compatible and delivers the
	// server-generated key exactly once.
	v, err := executeAdminKeyOp(store, "op-1", "admin.keys.create",
		[]byte(`{"owner":"proj-a","plan":"free","scopes":["news"]}`))
	if err != nil {
		t.Fatalf("valid create: %v", err)
	}
	existing := generatedOf(v)
	existingID := keyIDOf(v)
	if existing == "" || count() != 1 {
		t.Fatalf("valid create generated=%q count=%d", existing, count())
	}
	if _, ok := store.LookupIdentity(existing); !ok {
		t.Fatal("existing generated key does not resolve")
	}
	if _, ok := store.LookupIdentity("legacy-source-key"); !ok {
		t.Fatal("legacy key does not resolve before migrate")
	}

	manual := "manual-alternate-field-value-0123456789"
	until := time.Now().Add(7 * 24 * time.Hour).Unix()
	cases := []struct{ name, action, body string }{
		{"create new_key", "admin.keys.create", fmt.Sprintf(`{"new_key":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create key", "admin.keys.create", fmt.Sprintf(`{"key":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create both", "admin.keys.create", fmt.Sprintf(`{"key":%q,"new_key":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual, manual)},
		{"create KEY", "admin.keys.create", fmt.Sprintf(`{"KEY":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create New_Key", "admin.keys.create", fmt.Sprintf(`{"New_Key":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create newKey", "admin.keys.create", fmt.Sprintf(`{"newKey":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create NEW-KEY", "admin.keys.create", fmt.Sprintf(`{"NEW-KEY":%q,"owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create duplicate overwritten empty", "admin.keys.create", fmt.Sprintf(`{"key":%q,"key":"","owner":"o","plan":"free","scopes":["news"]}`, manual)},
		{"create non-string new_key", "admin.keys.create", `{"new_key":12345,"owner":"o","plan":"free","scopes":["news"]}`},
		{"rotate key", "admin.keys.rotate", fmt.Sprintf(`{"key_id":%q,"key":%q}`, existingID, manual)},
		{"rotate new_key", "admin.keys.rotate", fmt.Sprintf(`{"key_id":%q,"new_key":%q}`, existingID, manual)},
		{"rotate both", "admin.keys.rotate", fmt.Sprintf(`{"key_id":%q,"key":%q,"new_key":%q}`, existingID, manual, manual)},
		{"rotate Key case", "admin.keys.rotate", fmt.Sprintf(`{"key_id":%q,"Key":%q}`, existingID, manual)},
		{"migrate key", "admin.keys.migrate", fmt.Sprintf(`{"legacy_key":"legacy-source-key","key":%q,"owner":"o","plan":"free","scopes":["news"],"legacy_until":%d}`, manual, until)},
		{"migrate new_key", "admin.keys.migrate", fmt.Sprintf(`{"legacy_key":"legacy-source-key","new_key":%q,"owner":"o","plan":"free","scopes":["news"],"legacy_until":%d}`, manual, until)},
		{"migrate both", "admin.keys.migrate", fmt.Sprintf(`{"legacy_key":"legacy-source-key","key":%q,"new_key":%q,"owner":"o","plan":"free","scopes":["news"],"legacy_until":%d}`, manual, manual, until)},
		{"migrate NEW_KEY case", "admin.keys.migrate", fmt.Sprintf(`{"legacy_key":"legacy-source-key","NEW_KEY":%q,"owner":"o","plan":"free","scopes":["news"],"legacy_until":%d}`, manual, until)},
	}
	for _, tc := range cases {
		beforeCount, beforeAudit := count(), auditCount()
		_, err := executeAdminKeyOp(store, "op-1", tc.action, []byte(tc.body))
		if !errors.Is(err, apikeys.ErrManualKeyForbidden) {
			t.Fatalf("%s: err=%v, want ErrManualKeyForbidden", tc.name, err)
		}
		if strings.Contains(err.Error(), manual) ||
			!strings.Contains(adminSafeError(err).Error(), "کلید فقط سروری تولید می‌شود") {
			t.Fatalf("%s: error leaks value or is not explicit: %v", tc.name, err)
		}
		if count() != beforeCount {
			t.Fatalf("%s: record count %d -> %d, want unchanged", tc.name, beforeCount, count())
		}
		if auditCount() != beforeAudit {
			t.Fatalf("%s: audit entries %d -> %d, want rejection before audit", tc.name, beforeAudit, auditCount())
		}
		if _, ok := store.LookupIdentity(existing); !ok {
			t.Fatalf("%s: existing key disturbed", tc.name)
		}
		if _, ok := store.LookupIdentity("legacy-source-key"); !ok {
			t.Fatalf("%s: legacy key disturbed", tc.name)
		}
		if _, ok := store.LookupIdentity(manual); ok {
			t.Fatalf("%s: manual value resolves", tc.name)
		}
	}

	// Unknown fields on the 3 strict paths are rejected, not
	// silently ignored, and create no record.
	beforeCount := count()
	if _, err := executeAdminKeyOp(store, "op-1", "admin.keys.create",
		[]byte(`{"owner":"o","plan":"free","scopes":["news"],"surprise":true}`)); err == nil {
		t.Fatal("create with unknown field accepted")
	}
	if count() != beforeCount {
		t.Fatal("unknown-field create made a record")
	}

	// Compatibility: empty key/new_key fields (panel omits them,
	// but an explicit empty value is not a manual key) and the
	// exact valid rotate/migrate/list/revoke bodies still work.
	v, err = executeAdminKeyOp(store, "op-1", "admin.keys.create",
		[]byte(`{"key":"","new_key":"","owner":"proj-b","plan":"free","scopes":["news"]}`))
	if err != nil || generatedOf(v) == "" {
		t.Fatalf("create with empty manual fields: v=%v err=%v", v, err)
	}
	v, err = executeAdminKeyOp(store, "op-1", "admin.keys.rotate",
		[]byte(fmt.Sprintf(`{"key_id":%q}`, existingID)))
	if err != nil || generatedOf(v) == "" {
		t.Fatalf("valid rotate: v=%v err=%v", v, err)
	}
	if _, ok := store.LookupIdentity(existing); ok {
		t.Fatal("rotated-away key still resolves")
	}
	rotated := generatedOf(v)
	v, err = executeAdminKeyOp(store, "op-1", "admin.keys.migrate",
		[]byte(fmt.Sprintf(`{"legacy_key":"legacy-source-key","owner":"proj-c","plan":"free","scopes":["news"],"legacy_until":%d}`, until)))
	if err != nil || generatedOf(v) == "" {
		t.Fatalf("valid migrate: v=%v err=%v", v, err)
	}
	if _, ok := store.LookupIdentity("legacy-source-key"); !ok {
		t.Fatal("legacy key should work until its deadline after migrate")
	}
	// Other admin paths are not broken by strict decode: list
	// tolerates its valid body, revoke by key_id and by key value
	// (the legitimate key field there) both work.
	if _, err := executeAdminKeyOp(store, "op-1", "admin.keys.list",
		[]byte(`{"limit":200,"offset":0}`)); err != nil {
		t.Fatalf("valid list: %v", err)
	}
	if _, err := executeAdminKeyOp(store, "op-1", "admin.keys.revoke",
		[]byte(fmt.Sprintf(`{"key":%q}`, rotated))); err != nil {
		t.Fatalf("revoke by key value: %v", err)
	}
	if _, ok := store.LookupIdentity(rotated); ok {
		t.Fatal("revoked key still resolves")
	}
	if _, err := executeAdminKeyOp(store, "op-1", "admin.keys.close-legacy",
		[]byte(`{}`)); err != nil {
		t.Fatalf("valid close-legacy: %v", err)
	}
	if _, ok := store.LookupIdentity("legacy-source-key"); ok {
		t.Fatal("legacy key resolves after close-legacy")
	}
}
