package apikeys

import (
	"context"
	"strings"
	"testing"
)

// A2-P1-13 round 3: the store audit guard re-checks every target
// independently of spacing/format. A raw 64-hex key, a non-hex raw
// key and a nonexistent key_id never land verbatim (including in
// "<target> op=<id>" form); a real indexed key_id stays, while an
// index-only or record-only id does not.
func TestStoreAuditGuardHashesRawAndNonexistent(t *testing.T) {
	rdb := newTestRedis(t)
	s := NewStore(rdb, nil)
	ctx := context.Background()
	rec, err := s.CreateV2(ctx, CreateInput{
		Key:   "9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f",
		Owner: "proj-a", Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	rawHex := "1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f9f2c7a41b8e03d65"
	rawNonHex := "bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2E7uI"
	nonexistent := HashID("never-created")
	op := "0123456789abcdef0123456789abcdef"
	// Corrupt halves: index entry without record, record without index.
	indexOnly := HashID("index-only")
	if err := rdb.SAdd(ctx, indexSetKey, indexOnly).Err(); err != nil {
		t.Fatal(err)
	}
	recordOnly := HashID("record-only")
	if err := rdb.HSet(ctx, recordKeyByID(recordOnly), "version", "2").Err(); err != nil {
		t.Fatal(err)
	}

	targets := []string{
		rawHex, rawHex + " op=" + op, rawNonHex, rawNonHex + " op=" + op,
		nonexistent, nonexistent + " op=" + op,
		indexOnly, recordOnly,
		rawHex + " extra words", // spacing must not bypass the guard
		rec.KeyID, rec.KeyID + " op=" + op, "keys",
	}
	for _, target := range targets {
		if err := s.Audit(ctx, "op-1", "admin.keys.revoke", target, "requested"); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := s.AuditEntries(ctx, 100)
	if err != nil || len(entries) != len(targets) {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
	joined := ""
	for _, e := range entries {
		joined += e["target"].(string) + "\n"
	}
	for _, raw := range []string{rawHex, rawNonHex, nonexistent, indexOnly, recordOnly} {
		if strings.Contains(joined, raw) {
			t.Fatalf("raw/nonexistent value %q in audit targets:\n%s", raw, joined)
		}
	}
	if !strings.Contains(joined, rec.KeyID) || !strings.Contains(joined, rec.KeyID+" op="+op) {
		t.Fatalf("real key_id not preserved:\n%s", joined)
	}
	if !strings.Contains(joined, HashID(rawHex)+" op="+op) {
		t.Fatalf("raw hex with op suffix not hashed with suffix kept:\n%s", joined)
	}
	// Revoke/rotate of the real record still work after the guard.
	if _, err := s.Rotate(ctx, rec.KeyID, CreateInput{
		Key: "vK8mQ2zR7pL4wN9tY3sD6fG1hJ5kM8nB4cX7aS0dF3gH6jK9lP2qW5eR8tY1uI4o"}); err != nil {
		t.Fatalf("rotate real key: %v", err)
	}
	if _, err := s.RevokeByID(ctx, rec.KeyID); err != nil {
		t.Fatalf("revoke rotated-away key record: %v", err)
	}
}
