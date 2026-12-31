package nilagent

import (
	"strings"
	"time"
)

// Command is one closed-catalog management command. The model has no
// executive role here: code parses the phrase and code builds the
// result text from records. A new command enters only here, with a
// risk level; never-list actions can never enter.
type Command struct {
	Name string
	Risk string
}

var CommandCatalog = []Command{
	{Name: "status", Risk: RiskRead},
	{Name: "errors", Risk: RiskRead},
	{Name: "usage", Risk: RiskRead},
	{Name: "settings.toggle_tool", Risk: RiskChange},
	{Name: "project.suspend", Risk: RiskSensitive},
}

func findCommand(name string) (Command, bool) {
	for _, c := range CommandCatalog {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

// Delegation is the signed delegation context that replaces the Owner
// field in the nilops body: owner identity, role, scope, and expiry
// come from the credential/signature, never from a body claim. Until
// the CreatorBot receiver proves this, nilops scope stays its current
// fixed list and does not generalize to new projects.
type Delegation struct {
	Owner     string
	Role      string
	Scope     string
	ProjectID string
	ExpiresAt time.Time
}

// NilopsRequest is what nil sends to CreatorBot's nilopsd. It carries
// NO Owner field: identity is the signed delegation envelope.
type NilopsRequest struct {
	Action     string     `json:"action"`
	Delegation Delegation `json:"delegation"`
}

// commandScope is the explicit scope each catalog command requires; an
// identity with no scope runs nothing, not even read commands.
func commandScope(name string) []string {
	switch name {
	case "status", "errors", "usage":
		return []string{ScopeRead, ScopeChat}
	case "settings.toggle_tool":
		return []string{ScopeSettings}
	case "project.suspend":
		return []string{ScopeAdmin}
	}
	return nil
}

// RunCommand executes one catalog command. Change and sensitive
// commands need a one-time signed confirmation proof minted outside
// the agent (confirm.go); a bool claim is never accepted and the agent
// mints nothing itself. Sensitive never runs in a group. Every command
// and rejection is audited; audit failure before execution refuses.
func (s *Service) RunCommand(id Identity, name, args, confirmProof string, inGroup bool) (string, error) {
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: name, Result: result, Reason: reason, Origin: "chat"})
	}
	if isNever(name) {
		_ = audit("rejected", "never-list")
		return "", ErrNeverList
	}
	cmd, ok := findCommand(name)
	if !ok {
		_ = audit("rejected", "not-in-catalog")
		return "", wrapSentinel(ErrBadRequest, "command %s not in closed catalog", name)
	}
	if _, err := s.project(id); err != nil {
		_ = audit("rejected", "unregistered-or-suspended-project")
		return "", err
	}
	scoped := false
	for _, scope := range commandScope(name) {
		if id.Has(scope) {
			scoped = true
		}
	}
	if !scoped {
		_ = audit("rejected", "scope")
		return "", ErrForbidden
	}
	// Verify (without consuming) before the pre-execution audit so an
	// audit failure does not burn a valid one-time proof.
	if err := s.requireConfirm(id, cmd.Risk, name, CommandConfirmArgs(name, args), confirmProof, inGroup, false); err != nil {
		_ = audit("rejected", "confirmation-required-or-invalid")
		return "", err
	}
	if err := audit("started", ""); err != nil {
		return "", err
	}
	if err := s.requireConfirm(id, cmd.Risk, name, CommandConfirmArgs(name, args), confirmProof, inGroup, true); err != nil {
		_ = audit("rejected", "confirmation-replay")
		return "", err
	}
	// Result text is built by code from records, never by the model.
	var out string
	switch name {
	case "status":
		st, _ := s.Status(Identity{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Scopes: map[string]bool{ScopeRead: true}})
		out = "status: plan=" + st["plan"].(string) + " shadow=true sample_prompt=" + map[bool]string{true: "true", false: "false"}[st["sample_prompt"].(bool)]
	case "usage":
		u := s.quota.Usage(Project{ProjectID: id.ProjectID})
		out = "usage: tokens=" + itoa(u.TokensUsed) + " traffic=" + itoa(u.TrafficTotal)
	case "errors":
		out = "errors: none recorded (simulator)"
	case "project.suspend":
		s.SuspendProject(id.ProjectID, true)
		out = "project suspended"
	default:
		out = "done: " + name + " " + strings.TrimSpace(args)
	}
	if err := audit("ok", ""); err != nil {
		return "", err
	}
	return out, nil
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
