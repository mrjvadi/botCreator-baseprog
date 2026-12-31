package main

import (
	"testing"

	"baseprog/internal/platform/busid"
	"baseprog/internal/services/nilagent"
)

// Round 3: two instances of one project on the bus and admin wiring.
// Identity comes only from the credential identity + signed instance
// claim; empty instance and instance/credential mismatch are refused.
func TestNilRound3TwoInstancesBusAndAdminWiring(t *testing.T) {
	if err := busid.RegisterConsumerProject("proj-wiring",
		[]string{nilagent.ScopeChat, nilagent.ScopeRead}, []string{"inst-1", "inst-2"}); err != nil {
		t.Fatal(err)
	}
	scopes := map[string]map[string]bool{
		"proj-wiring": {nilagent.ScopeChat: true, nilagent.ScopeRead: true},
	}
	instances := map[string]map[string]bool{
		"proj-wiring": {"inst-1": true, "inst-2": true},
	}
	claimed := map[string]bool{nilagent.ScopeChat: true, nilagent.ScopePolicy: true}
	for _, inst := range []string{"inst-1", "inst-2"} {
		claims := busid.Claims{Identity: busid.ConsumerIdentity("proj-wiring", inst), Instance: inst}
		id, err := nilIdentityFromClaims(claims, claimed, scopes, instances, false, "", "")
		if err != nil {
			t.Fatalf("bus instance %s: %v", inst, err)
		}
		if id.ProjectID != "proj-wiring" || id.InstanceID != inst {
			t.Fatalf("bus identity mismatch: %+v", id)
		}
		// Scope intersection: policy claimed but not registered.
		if id.Has(nilagent.ScopePolicy) || !id.Has(nilagent.ScopeChat) {
			t.Fatalf("scope intersection failed: %+v", id.Scopes)
		}
	}
	// Empty instance never reaches the service.
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: busid.ConsumerIdentity("proj-wiring", "inst-1")},
		claimed, scopes, instances, false, "", ""); err == nil {
		t.Fatal("empty instance claim must be rejected")
	}
	// Credential of inst-1 with instance claim inst-2 rejected.
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: busid.ConsumerIdentity("proj-wiring", "inst-1"), Instance: "inst-2"},
		claimed, scopes, instances, false, "", ""); err == nil {
		t.Fatal("credential/instance mismatch must be rejected")
	}
	// Plain project identity is not a nil credential.
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: "proj-wiring", Instance: "inst-1"},
		claimed, scopes, instances, false, "", ""); err == nil {
		t.Fatal("plain project identity must be rejected on nil bus")
	}
	// Admin: signed nil.admin:<project> scope + registered instance.
	adminClaimed := map[string]bool{nilagent.ScopeAdmin + ":proj-wiring": true}
	for _, inst := range []string{"inst-1", "inst-2"} {
		claims := busid.Claims{Identity: busid.AdminPanel, Operator: "op-1", Instance: inst}
		id, err := nilIdentityFromClaims(claims, adminClaimed, scopes, instances, true, "", "")
		if err != nil || id.ProjectID != "proj-wiring" || id.InstanceID != inst || !id.Has(nilagent.ScopeAdmin) {
			t.Fatalf("admin instance %s: %v %+v", inst, err, id)
		}
	}
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: busid.AdminPanel, Operator: "op-1"},
		adminClaimed, scopes, instances, true, "", ""); err == nil {
		t.Fatal("admin with empty instance must be rejected")
	}
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: busid.AdminPanel, Operator: "op-1", Instance: "inst-9"},
		adminClaimed, scopes, instances, true, "", ""); err == nil {
		t.Fatal("admin with unregistered instance must be rejected")
	}
	if _, err := nilIdentityFromClaims(
		busid.Claims{Identity: busid.AdminPanel, Operator: "op-1", Instance: "inst-1"},
		adminClaimed, scopes, instances, true, "", "inst-2"); err == nil {
		t.Fatal("admin body instance disagreeing with envelope must be rejected")
	}
}
