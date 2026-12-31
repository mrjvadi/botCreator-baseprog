package busid

import "testing"

// Round 4: credential separator collision and duplicate elements
// are rejected in the bus registry, so one credential never
// carries the union ACL of two projects.
func TestRound4ConsumerIdentityCollision(t *testing.T) {
	if err := RegisterConsumerProject("inspectalpha",
		[]string{"nil.chat"}, []string{"beta--main"}); err == nil {
		t.Fatal("instance containing -- must be rejected")
	}
	if err := RegisterConsumerProject("inspectalpha--beta",
		[]string{"nil.policy"}, []string{"main"}); err == nil {
		t.Fatal("project containing -- must be rejected")
	}
	if _, _, ok := ConsumerIdentityProject("inspectalpha--beta--main"); ok {
		t.Fatal("colliding identity must not resolve to a project")
	}
	if err := RegisterConsumerProject("proj-r4bus",
		[]string{"nil.chat", "nil.chat"}, []string{"main"}); err == nil {
		t.Fatal("duplicate scopes must be rejected")
	}
	if err := RegisterConsumerProject("proj-r4bus",
		[]string{"nil.chat"}, []string{"main", "main"}); err == nil {
		t.Fatal("duplicate instances must be rejected")
	}
	if err := RegisterConsumerProject("proj-r4bus",
		[]string{"nil.chat"}, []string{"main"}); err != nil {
		t.Fatal(err)
	}
	identity := ConsumerIdentity("proj-r4bus", "main")
	if !CanRequest(identity, "svc.v1.nil.chat") {
		t.Fatal("registered instance must keep its chat edge")
	}
	if CanRequest(identity, "svc.v1.nil.policy.put") ||
		CanRequest(identity, "svc.v1.nil.admin.status") {
		t.Fatal("instance identity must not gain another scope/project edge")
	}
	if acl := ACL()[identity]; len(acl.Publish) == 0 {
		t.Fatal("registered instance ACL missing")
	}
}
