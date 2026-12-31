package nilagent

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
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

// confirmation is a one-time, short-lived token bound to identity,
// action, canonical arguments, and target.
type confirmation struct {
	token     string
	projectID string
	actor     string
	action    string
	argsHash  string
	expires   time.Time
	used      bool
}

type confirmStore struct {
	mu    sync.Mutex
	items map[string]*confirmation
}

var confirms = &confirmStore{items: map[string]*confirmation{}}

func (c *confirmStore) mint(id Identity, action, args string) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	token := hex.EncodeToString(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[token] = &confirmation{token: token, projectID: id.ProjectID,
		actor: actorOf(id), action: action, argsHash: args,
		expires: time.Now().Add(2 * time.Minute)}
	return token
}

func (c *confirmStore) consume(id Identity, token, action, args string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[token]
	if !ok || item.used || time.Now().After(item.expires) ||
		item.projectID != id.ProjectID || item.actor != actorOf(id) ||
		item.action != action || item.argsHash != args {
		return ErrConfirm
	}
	item.used = true
	return nil
}

// RunCommand executes one catalog command. Change commands need a
// one-time confirmation; sensitive commands need confirmation from
// outside the agent (second channel/panel) and never run in a group.
// Every command and rejection is audited; audit failure refuses.
func (s *Service) RunCommand(id Identity, name, args, confirmToken string, externalConfirm, inGroup bool) (string, error) {
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
			Action: name, Result: result, Reason: reason, Origin: "chat"})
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
		return "", err
	}
	switch cmd.Risk {
	case RiskChange:
		if confirmToken == "" {
			token := confirms.mint(id, name, args)
			if err := audit("rejected", "confirmation-required"); err != nil {
				return "", err
			}
			return "confirm:" + token, ErrConfirm
		}
		if err := confirms.consume(id, confirmToken, name, args); err != nil {
			_ = audit("rejected", "bad-confirmation")
			return "", err
		}
	case RiskSensitive:
		if inGroup || !externalConfirm {
			_ = audit("rejected", "sensitive-needs-external-confirmation")
			return "", ErrConfirm
		}
	}
	if err := audit("ok", ""); err != nil {
		return "", err
	}
	// Result text is built by code from records, never by the model.
	switch name {
	case "status":
		st, _ := s.Status(Identity{ProjectID: id.ProjectID, Scopes: map[string]bool{ScopeRead: true}})
		return "status: plan=" + st["plan"].(string) + " shadow=true", nil
	case "usage":
		u := s.quota.Usage(Project{ProjectID: id.ProjectID})
		return "usage: tokens=" + itoa(u.TokensUsed) + " traffic=" + itoa(u.TrafficTotal), nil
	case "errors":
		return "errors: none recorded (simulator)", nil
	case "project.suspend":
		s.SuspendProject(id.ProjectID, true)
		return "project suspended", nil
	default:
		return "done: " + name + " " + strings.TrimSpace(args), nil
	}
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
