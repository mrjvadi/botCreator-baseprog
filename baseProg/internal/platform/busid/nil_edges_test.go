package busid

import (
	"strings"
	"testing"
)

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
	// Round 3: the plain creatorbot identity has no nil contract edge;
	// nil edges exist only per registered project instance with its
	// config scopes, fixed on the edges and ACL.
	for _, subj := range []string{
		"svc.v1.nil.chat", "svc.v1.nil.status", "svc.v1.nil.usage",
		"svc.v1.nil.policy.get", "svc.v1.nil.policy.put",
		"svc.v1.nil.settings.get", "svc.v1.nil.settings.put",
	} {
		if CanRequest(CreatorBot, subj) {
			t.Fatalf("plain creatorbot must not request nil subject %s", subj)
		}
		if CanRequest("currency", subj) {
			t.Fatalf("non-consumer must not request %s", subj)
		}
	}
	if err := RegisterConsumerProject(CreatorBot,
		[]string{"nil.chat", "nil.read"}, []string{"main", "second"}); err != nil {
		t.Fatal(err)
	}
	mainID := ConsumerIdentity(CreatorBot, "main")
	if !KnownIdentity(mainID) {
		t.Fatal("creatorbot instance identity must be known")
	}
	if project, instance, ok := ConsumerIdentityProject(mainID); !ok ||
		project != CreatorBot || instance != "main" {
		t.Fatalf("consumer identity mapping: %q %q %v", project, instance, ok)
	}
	// Config scope limit on fixed edges: chat/read yes, policy/settings
	// write no (not in registered scopes), for both instances.
	for _, identity := range []string{mainID, ConsumerIdentity(CreatorBot, "second")} {
		for _, subj := range []string{"svc.v1.nil.chat", "svc.v1.nil.status", "svc.v1.nil.usage"} {
			if !CanRequest(identity, subj) {
				t.Fatalf("%s edge missing: %s", identity, subj)
			}
		}
		for _, subj := range []string{"svc.v1.nil.policy.put", "svc.v1.nil.settings.put",
			"svc.v1.nil.admin.runs", "svc.v1.nilops.run"} {
			if CanRequest(identity, subj) {
				t.Fatalf("%s must not request %s beyond config scopes", identity, subj)
			}
		}
	}
	acl := ACL()
	for _, subj := range acl[CreatorBot].Publish {
		if strings.HasPrefix(subj, "svc.v1.nil.") {
			t.Fatalf("plain creatorbot ACL must not publish nil subject %s", subj)
		}
	}
	foundChat := false
	for _, subj := range acl[mainID].Publish {
		if subj == "svc.v1.nil.chat" {
			foundChat = true
		}
		if subj == "svc.v1.nil.policy.put" {
			t.Fatal("creatorbot instance ACL exceeds config scopes")
		}
	}
	if !foundChat {
		t.Fatal("creatorbot instance ACL must publish svc.v1.nil.chat")
	}
	bundle, ok := IdentityBundle(mainID)
	if !ok || len(bundle) != 1 || bundle[0] != mainID {
		t.Fatalf("creatorbot instance own credential bundle: %v %v", bundle, ok)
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

// NIL-P1-10 rounds 2-3: a second consumer project registered from
// config gets its own per-instance identities, credential bundles,
// nil contract edges limited to its registered scopes, and server
// ACL; admin/internal stay closed and the plain project id is not a
// credential.
func TestNilSecondProjectFromRegistryConfig(t *testing.T) {
	if err := RegisterConsumerProject("proj-b",
		[]string{"nil.chat", "nil.read", "nil.crm"}, []string{"inst-1", "inst-2"}); err != nil {
		t.Fatal(err)
	}
	// Idempotent re-registration, conflicting scopes/instances rejected.
	if err := RegisterConsumerProject("proj-b",
		[]string{"nil.crm", "nil.read", "nil.chat"}, []string{"inst-2", "inst-1"}); err != nil {
		t.Fatal(err)
	}
	if err := RegisterConsumerProject("proj-b", []string{"nil.chat"}, []string{"inst-1", "inst-2"}); err == nil {
		t.Fatal("re-register with different scopes must fail")
	}
	if err := RegisterConsumerProject("proj-b",
		[]string{"nil.chat", "nil.read", "nil.crm"}, []string{"inst-1"}); err == nil {
		t.Fatal("re-register with different instances must fail")
	}
	if err := RegisterConsumerProject("currency", []string{"nil.chat"}, []string{"main"}); err == nil {
		t.Fatal("service identity collision must fail")
	}
	if err := RegisterConsumerProject("proj-c", []string{"nil.admin"}, []string{"main"}); err == nil {
		t.Fatal("admin scope for consumer project must fail")
	}
	if err := RegisterConsumerProject("proj-d", []string{"nil.chat"}, nil); err == nil {
		t.Fatal("consumer project without instances must fail")
	}
	if KnownIdentity("proj-b") {
		t.Fatal("plain project id must not be a credential identity")
	}
	for _, inst := range []string{"inst-1", "inst-2"} {
		identity := ConsumerIdentity("proj-b", inst)
		if !KnownIdentity(identity) {
			t.Fatalf("%s identity must be known after registration", identity)
		}
		for _, subj := range []string{"svc.v1.nil.chat", "svc.v1.nil.status", "svc.v1.nil.usage", "svc.v1.nil.settings.get"} {
			if !CanRequest(identity, subj) {
				t.Fatalf("%s edge missing: %s", identity, subj)
			}
		}
		// Scope-limited: no policy/settings write, no admin, no internal.
		for _, subj := range []string{"svc.v1.nil.policy.put", "svc.v1.nil.settings.put",
			"svc.v1.nil.admin.runs", "svc.v1.nilops.run", "svc.v1.currency.keys"} {
			if CanRequest(identity, subj) {
				t.Fatalf("%s must not request %s", identity, subj)
			}
		}
		bundle, ok := IdentityBundle(identity)
		if !ok || len(bundle) != 1 || bundle[0] != identity {
			t.Fatalf("%s own credential bundle: %v %v", identity, bundle, ok)
		}
		acl := ACL()
		found := false
		for _, s := range acl[identity].Publish {
			if s == "svc.v1.nil.chat" {
				found = true
			}
			if s == "svc.v1.nil.admin.runs" {
				t.Fatalf("%s ACL must not publish nil admin", identity)
			}
		}
		if !found {
			t.Fatalf("%s ACL must publish svc.v1.nil.chat", identity)
		}
	}
	// Server config refuses to render without instance credential keys.
	reg := &Registry{Keys: map[string]string{}}
	if _, err := ServerConfig(reg); err == nil {
		t.Fatal("server config without registered project credential must fail")
	}
}
