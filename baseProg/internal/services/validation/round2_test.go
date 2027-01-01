package validation

import (
	"encoding/json"
	"strings"
	"testing"
)

// Round 2 (checkpoint 104): IP signal unknown is explicit when
// the operator CIDR lists are empty, a space in the email local
// part is invalid syntax, and a disposable subdomain counts.
func TestRound2UnknownIPAndEmailShape(t *testing.T) {
	svc := testService(t)
	// testService configures only the VPN list: proxy and
	// datacenter are unknown and must be said out loud.
	out, err := svc.risk(callerCtx(), []byte(`{"ip":"198.51.100.7"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp riskResponse
	if json.Unmarshal(out, &resp) != nil {
		t.Fatalf("risk = %s", out)
	}
	found := false
	for _, sig := range resp.Signals {
		if sig.Name == "ip_signal_unknown" && sig.Points == 0 {
			found = true
		}
	}
	if !found || resp.Score != 0 || resp.Decision != "allow" {
		t.Fatalf("unknown ip signal not explicit: %s", out)
	}
	// Space in local part: syntax invalid, not clean.
	out, err = svc.risk(callerCtx(), []byte(`{"email":"user name@example.com"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "email_syntax_invalid") {
		t.Fatalf("space email not invalid: %s", out)
	}
	// Disposable subdomain counts as disposable.
	out, err = svc.risk(callerCtx(), []byte(`{"email":"user@sub.mailinator.com"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "email_disposable_domain") {
		t.Fatalf("disposable subdomain missed: %s", out)
	}
	if !isDisposableDomain("a.b.mailinator.com") || isDisposableDomain("notmailinator.com") ||
		isDisposableDomain("mailinator.com.evil.example") {
		t.Fatal("isDisposableDomain boundary wrong")
	}
	if _, _, ok := validEmailShape("user name@example.com"); ok {
		t.Fatal("validEmailShape accepted space")
	}
}
