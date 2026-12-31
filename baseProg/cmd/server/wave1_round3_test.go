package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"baseprog/internal/platform/apikeys"
)

// A2-P1-13 round 3: a raw 64-char hex key (exactly the shape the
// strength gate accepts) pasted into key_id, a non-hex raw key and
// a nonexistent key_id are all hashed in audit; only a key_id with
// an indexed record stays verbatim.
func TestAuditRawHexKeyNeverVerbatim(t *testing.T) {
	ctx := context.Background()
	rawHex := "9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f"
	rawNonHex := "bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2E7uI"
	nonexistent := apikeys.HashID("never-created")
	realID := apikeys.HashID("real-created-key")
	a := &fakeAuditor{recorded: map[string]bool{realID: true}}

	for _, supplied := range []string{rawHex, rawNonHex, nonexistent} {
		if got := auditKeyTarget(ctx, a, supplied, ""); got != apikeys.HashID(supplied) {
			t.Errorf("auditKeyTarget(%q) = %q, want its hash", supplied, got)
		}
		if got := auditTarget(ctx, a, supplied); strings.Contains(got, supplied) {
			t.Errorf("auditTarget(%q) kept raw value: %q", supplied, got)
		}
	}
	if got := auditKeyTarget(ctx, a, realID, ""); got != realID {
		t.Errorf("recorded key_id changed: %q", got)
	}
	// Full audited revoke/rotate shape with the raw hex in key_id:
	// neither audit entry may contain it.
	for _, action := range []string{"admin.keys.revoke", "admin.keys.rotate"} {
		b := &fakeAuditor{recorded: map[string]bool{realID: true}}
		target := auditKeyTarget(ctx, b, rawHex, "")
		if _, err := runAudited(b, "op-1", action, target, func() (any, error) {
			return nil, apikeys.ErrKeyNotFound
		}); !errors.Is(err, apikeys.ErrKeyNotFound) {
			t.Fatalf("%s err=%v", action, err)
		}
		// Also direct: even if a caller passes the raw value as the
		// target, runAudited sanitizes it.
		if _, err := runAudited(b, "op-1", action, rawHex, func() (any, error) {
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		for _, call := range b.calls {
			if strings.Contains(call, rawHex) {
				t.Fatalf("%s raw hex key in audit: %s", action, call)
			}
		}
	}
}

// A2-P1-13 round 3 regression: create/rotate/revoke of a real
// record audit the real key_id after the operation, and an
// audit-after failure still returns the recoverable operation id
// and real key_id without delivering success.
func TestAuditRealKeyIDAfterCreateRotateRevoke(t *testing.T) {
	for _, action := range []string{"admin.keys.create", "admin.keys.rotate", "admin.keys.revoke"} {
		realID := apikeys.HashID("real-" + action)
		a := &fakeAuditor{recorded: map[string]bool{}}
		if _, err := runAuditedOp(a, "op-1", action, "generated",
			func() (any, string, error) {
				a.recorded[realID] = true // record now exists in index
				return "ok", realID, nil
			}); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		if len(a.calls) != 2 || !strings.Contains(a.calls[1], realID) {
			t.Fatalf("%s audit-after missing real key_id: %v", action, a.calls)
		}
		// Audit-after failure: recoverable, real key_id, no success.
		b := &fakeAuditor{failAt: 2, recorded: map[string]bool{}}
		_, err := runAuditedOp(b, "op-1", action, "generated",
			func() (any, string, error) {
				b.recorded[realID] = true
				return "ok", realID, nil
			})
		var aerr *auditAfterError
		if !errors.As(err, &aerr) || aerr.opID == "" || aerr.keyID != realID {
			t.Fatalf("%s audit-after failure not recoverable: err=%v aerr=%+v", action, err, aerr)
		}
	}
}
