package main

import (
	"strings"
	"testing"

	"baseprog/internal/platform/apikeys"
)

// A2-P1-02 round 5: the explicit manual-key rejection reaches the
// operator through the signed admin reply error path, without
// echoing any supplied value.
func TestManualKeyErrorReachesOperator(t *testing.T) {
	got := adminSafeError(apikeys.ErrManualKeyForbidden).Error()
	if !strings.Contains(got, "کلید فقط سروری تولید می‌شود") ||
		!strings.Contains(got, "server-generated key only") {
		t.Fatalf("adminSafeError = %q, want explicit server-only error", got)
	}
	if err := apikeys.RejectManualCustomerKey("acegikmoqsuwy13579bdfhjlnprtvxz0"); err == nil ||
		strings.Contains(err.Error(), "acegikmoqsuwy") {
		t.Fatalf("manual rejection err=%v must not echo the value", err)
	}
	if err := apikeys.RejectManualCustomerKey(""); err != nil {
		t.Fatalf("empty (server generation) rejected: %v", err)
	}
}
