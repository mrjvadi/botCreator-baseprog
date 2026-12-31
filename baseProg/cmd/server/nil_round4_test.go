package main

import (
	"context"
	"strings"
	"testing"

	"baseprog/internal/platform/busid"
	"baseprog/internal/services/nilagent"
)

// Round 4: a panel nil-admin envelope (admin-panel identity, scope
// nil.admin:<project>, signed instance claim, as minted by
// baseprog-admin Client.NilAdmin via signScoped) reaches the
// server wiring and the service as exactly that project+instance;
// the old general-path shape (scope = subject, empty instance)
// is rejected.
func TestRound4PanelNilAdminReachesServerWiring(t *testing.T) {
	cfg := nilagent.ProjectConfig{ProjectID: "proj-panel4", Owner: "o", Plan: "pro",
		Scopes:    []string{nilagent.ScopeChat, nilagent.ScopeRead},
		Instances: []string{"inst-1", "inst-2"}}
	if err := busid.RegisterConsumerProject(cfg.ProjectID, cfg.Scopes, cfg.Instances); err != nil {
		t.Fatal(err)
	}
	svc := nilagent.New(&nilagent.FakeModel{}, nil)
	if err := svc.RegisterProjectConfig(cfg); err != nil {
		t.Fatal(err)
	}
	scopes := map[string]map[string]bool{
		cfg.ProjectID: {nilagent.ScopeChat: true, nilagent.ScopeRead: true},
	}
	instances := map[string]map[string]bool{
		cfg.ProjectID: {"inst-1": true, "inst-2": true},
	}
	// Panel envelope claims after busid verification.
	claimed := map[string]bool{nilagent.ScopeAdmin + ":" + cfg.ProjectID: true}
	claims := busid.Claims{Identity: busid.AdminPanel, Operator: "op-1",
		Role: "admin", Scope: nilagent.ScopeAdmin + ":" + cfg.ProjectID,
		Instance: "inst-1"}
	id, err := nilIdentityFromClaims(claims, claimed, scopes, instances, true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := svc.AdminHandle(context.Background(), id, "status", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"instance_id":"inst-1"`) {
		t.Fatalf("panel nil admin status must target inst-1: %s", out)
	}
	runs, err := svc.AdminHandle(context.Background(), id, "runs", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(runs), `"InstanceID":"inst-2"`) {
		t.Fatalf("panel nil admin runs leaked inst-2: %s", runs)
	}
	// Old general-path shape: scope = subject, empty instance.
	oldClaimed := map[string]bool{"svc.v1.nil.admin.status": true}
	oldClaims := busid.Claims{Identity: busid.AdminPanel, Operator: "op-1",
		Scope: "svc.v1.nil.admin.status"}
	if _, err := nilIdentityFromClaims(oldClaims, oldClaimed, scopes, instances,
		true, "", ""); err == nil {
		t.Fatal("empty-instance subject-scope envelope must be rejected")
	}
	// Scoped but empty instance is rejected too.
	noInst := claims
	noInst.Instance = ""
	if _, err := nilIdentityFromClaims(noInst, claimed, scopes, instances,
		true, "", ""); err == nil {
		t.Fatal("scoped envelope with empty instance must be rejected")
	}
}
