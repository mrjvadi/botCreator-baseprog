package busid

import "testing"

// LAW-BASEPROG-NIL-03: nil identity, contract edges, ACL, bundle.
func TestNilIdentityEdgesAndACL(t *testing.T) {
	if !KnownIdentity("nil") {
		t.Fatal("nil identity must be registered")
	}
	found := false
	for _, id := range AppIdentities {
		if id == "nil" {
			found = true
		}
	}
	if !found {
		t.Fatal("nil must be in the app identity bundle")
	}
	for _, subj := range []string{
		"svc.v1.nil.chat", "svc.v1.nil.status", "svc.v1.nil.usage",
		"svc.v1.nil.policy.get", "svc.v1.nil.policy.put",
		"svc.v1.nil.settings.get", "svc.v1.nil.settings.put",
	} {
		if !CanRequest(CreatorBot, subj) {
			t.Fatalf("consumer edge missing: %s", subj)
		}
		if CanRequest("currency", subj) {
			t.Fatalf("non-consumer must not request %s", subj)
		}
	}
	for _, subj := range []string{"svc.v1.nilops.run", "svc.v1.nilops.confirm"} {
		if !CanRequest("nil", subj) {
			t.Fatalf("nil nilops edge missing: %s", subj)
		}
	}
	if CanRequest("nil", "svc.v1.currency.symbol-delete") {
		t.Fatal("nil must not reach internal write surfaces")
	}
	if CanRequest(CreatorBot, "svc.v1.nil.admin.runs") {
		t.Fatal("consumer must not reach nil admin management")
	}
	if !CanRequest(AdminPanel, "svc.v1.nil.admin.runs") {
		t.Fatal("admin panel nil management edge missing")
	}
	acl := ACL()
	hasSub := false
	for _, s := range acl["nil"].Subscribe {
		if s == "svc.v1.nil.chat" {
			hasSub = true
		}
	}
	if !hasSub {
		t.Fatal("nil ACL must subscribe its contract subjects")
	}
}
