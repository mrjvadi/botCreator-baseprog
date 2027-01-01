package main

import (
	"context"
	"strings"
	"testing"
)

// Round 2 wave 1 panel/deploy/docs: the revoke/pause/close-legacy
// reason travels downstream into the audit record, and a
// whitespace-only reason is rejected downstream too.

type reasonAuditorFake struct {
	fakeAuditor
	reasons []string
}

func (f *reasonAuditorFake) AuditWithReason(_ context.Context, operator, action, target, result, reason string) error {
	f.reasons = append(f.reasons, reason)
	return f.Audit(context.Background(), operator, action, target, result)
}

func TestRound2ReasonReachesAudit(t *testing.T) {
	a := &reasonAuditorFake{}
	_, err := runAuditedOpReason(a, "op-1", "admin.keys.revoke", "legacy",
		"customer asked", func() (any, string, error) { return nil, "", nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(a.reasons) != 2 || a.reasons[0] != "customer asked" || a.reasons[1] != "customer asked" {
		t.Fatalf("reason not in both audit entries: %v", a.reasons)
	}
}

func TestRound2WhitespaceReasonRejectedDownstream(t *testing.T) {
	for _, action := range []string{"admin.keys.revoke", "admin.keys.close-legacy"} {
		_, err := executeAdminKeyOp(nil, "op-1", action,
			[]byte(`{"key_id":"`+strings.Repeat("a", 64)+`","reason":"   ","confirm":true}`))
		if err == nil || !strings.Contains(err.Error(), "whitespace") {
			t.Fatalf("%s whitespace reason: err=%v", action, err)
		}
	}
}
