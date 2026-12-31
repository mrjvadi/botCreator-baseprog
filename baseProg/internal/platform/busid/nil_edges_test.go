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

// NIL-P1-10 round 2: a second consumer project registered from config
// gets its own identity, credential bundle, nil contract edges limited
// to its registered scopes, and server ACL; admin/internal stay closed.
func TestNilSecondProjectFromRegistryConfig(t *testing.T) {
	if err := RegisterConsumerProject("proj-b", []string{"nil.chat", "nil.read", "nil.crm"}); err != nil {
		t.Fatal(err)
	}
	// Idempotent re-registration, conflicting scopes rejected.
	if err := RegisterConsumerProject("proj-b", []string{"nil.crm", "nil.read", "nil.chat"}); err != nil {
		t.Fatal(err)
	}
	if err := RegisterConsumerProject("proj-b", []string{"nil.chat"}); err == nil {
		t.Fatal("re-register with different scopes must fail")
	}
	if err := RegisterConsumerProject("currency", []string{"nil.chat"}); err == nil {
		t.Fatal("service identity collision must fail")
	}
	if err := RegisterConsumerProject("proj-c", []string{"nil.admin"}); err == nil {
		t.Fatal("admin scope for consumer project must fail")
	}
	if !KnownIdentity("proj-b") {
		t.Fatal("proj-b identity must be known after registration")
	}
	for _, subj := range []string{"svc.v1.nil.chat", "svc.v1.nil.status", "svc.v1.nil.usage", "svc.v1.nil.settings.get"} {
		if !CanRequest("proj-b", subj) {
			t.Fatalf("proj-b edge missing: %s", subj)
		}
	}
	// Scope-limited: no policy/settings write, no admin, no internal.
	for _, subj := range []string{"svc.v1.nil.policy.put", "svc.v1.nil.settings.put",
		"svc.v1.nil.admin.runs", "svc.v1.nilops.run", "svc.v1.currency.keys"} {
		if CanRequest("proj-b", subj) {
			t.Fatalf("proj-b must not request %s", subj)
		}
	}
	bundle, ok := IdentityBundle("proj-b")
	if !ok || len(bundle) != 1 || bundle[0] != "proj-b" {
		t.Fatalf("proj-b own credential bundle: %v %v", bundle, ok)
	}
	acl := ACL()
	found := false
	for _, s := range acl["proj-b"].Publish {
		if s == "svc.v1.nil.chat" {
			found = true
		}
		if s == "svc.v1.nil.admin.runs" {
			t.Fatal("proj-b ACL must not publish nil admin")
		}
	}
	if !found {
		t.Fatal("proj-b ACL must publish svc.v1.nil.chat")
	}
	// Server config refuses to render without proj-b credential key.
	reg := &Registry{Keys: map[string]string{}}
	if _, err := ServerConfig(reg); err == nil {
		t.Fatal("server config without registered project credential must fail")
	}
}
