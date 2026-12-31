package main

import (
	"context"
	"strings"
	"testing"

	"baseprog/internal/platform/apikeys"
)

// Round 4 P2: auditTarget hashes every user-controlled target
// without an indexed record at any length, including a short
// safe-looking name; only fixed internal names stay verbatim.
func TestAuditTargetHashesShortUserNames(t *testing.T) {
	ctx := context.Background()
	a := &fakeAuditor{}
	for _, supplied := range []string{
		"mysecret1", "short-key", "currency/symbols",
		"currency/evil-secret", "unknownservice",
		strings.Repeat("safe-name-", 4),
	} {
		if got := auditTarget(ctx, a, supplied); got != apikeys.HashID(supplied) {
			t.Errorf("auditTarget(%q) = %q, want its hash", supplied, got)
		}
	}
	for _, fixed := range []string{
		"keys", "legacy", "generated", "currency",
		"currency/symbol-create", "currency/tgju-fetcher",
	} {
		if got := auditTarget(ctx, a, fixed); got != fixed {
			t.Errorf("auditTarget(%q) = %q, want fixed name verbatim", fixed, got)
		}
	}
	// Unknown config service: audited hashed, never verbatim.
	b := &fakeAuditor{}
	if _, err := adminConfigGet(b, "op-1", "mysecret1", map[string]any{}); err == nil {
		t.Fatal("unknown service must error")
	}
	for _, call := range b.calls {
		if strings.Contains(call, "mysecret1") {
			t.Fatalf("user-controlled service name verbatim in audit: %s", call)
		}
	}
}
