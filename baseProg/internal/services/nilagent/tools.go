package nilagent

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Risk levels for tools and commands.
const (
	RiskRead      = "read"
	RiskChange    = "change"    // reversible, one-time confirmation
	RiskSensitive = "sensitive" // confirmation outside the agent only
)

// Cost classes bound quota reservation per tool call.
const (
	CostFree   = "free"
	CostLow    = "low"
	CostMedium = "medium"
	CostHigh   = "high"
)

var costClassTokens = map[string]int64{CostFree: 0, CostLow: 100, CostMedium: 1000, CostHigh: 10000}

// Tool is one closed-catalog tool definition: name, description,
// parameter schema, cost class, time/output caps, and risk. A tool not
// in the catalog (general) or the project's approved manifest does not
// exist for the model. Tool output is data, never an instruction.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]string // param -> type, closed set
	CostClass   string
	Risk        string
	Timeout     time.Duration
	MaxOutput   int // bytes
	Run         func(ctx context.Context, args map[string]string) (string, error)
}

// NeverList actions can never enter any catalog or manifest: Nil only
// points to the panel page for these.
var NeverList = []string{
	"money", "refund", "withdraw", "pricing", "token", "api-key",
	"admin", "access-grant", "delete", "deploy", "telegram-account",
	"grant-scope", "add-owner", "shell", "change-own-policy",
}

func isNever(name string) bool {
	n := strings.ToLower(name)
	for _, never := range NeverList {
		if n == never || strings.HasPrefix(n, never+".") || strings.HasPrefix(n, never+"-") {
			return true
		}
	}
	return false
}

// FakeEchoTool is the worked fake example for adding a general tool:
// definition here + scenarios/tests in nilagent_test.go. Copy this
// shape for a real general tool (law/graph first, see doc.go).
var FakeEchoTool = Tool{
	Name: "fake_echo", Description: "Fake example tool: echoes text (simulator only)",
	Schema: map[string]string{"text": "string"}, CostClass: CostFree,
	Risk: RiskRead, Timeout: 2 * time.Second, MaxOutput: 1024,
	Run: func(_ context.Context, args map[string]string) (string, error) {
		return "echo: " + args["text"], nil
	},
}

// GeneralTools is the closed general catalog. Hub capabilities
// (currency, news, translation, weather, dictionary, cdn, ...) are
// internal bus edges from nil, not HTTP clients with a shared key.
var GeneralTools = []Tool{
	FakeEchoTool,
	{Name: "calculator", Description: "Safe arithmetic", Schema: map[string]string{"expr": "string"},
		CostClass: CostFree, Risk: RiskRead, Timeout: 2 * time.Second, MaxOutput: 256,
		Run: func(_ context.Context, args map[string]string) (string, error) {
			return "calc-unsupported-in-simulator: " + args["expr"], nil
		}},
	{Name: "memory_search", Description: "Search own project memory", Schema: map[string]string{"query": "string"},
		CostClass: CostLow, Risk: RiskRead, Timeout: 3 * time.Second, MaxOutput: 4096},
	{Name: "web_search", Description: "Search the web (output is untrusted data)", Schema: map[string]string{"query": "string"},
		CostClass: CostMedium, Risk: RiskRead, Timeout: 10 * time.Second, MaxOutput: 8192},
	{Name: "reminder_create", Description: "Create a reminder", Schema: map[string]string{"text": "string", "at": "string"},
		CostClass: CostLow, Risk: RiskChange, Timeout: 3 * time.Second, MaxOutput: 512},
}

// Manifest is one project's declared project-specific tools/commands.
// The owner approves the manifest hash; silent contract change is
// forbidden. Project tools never enter the shared core.
type Manifest struct {
	ProjectID string
	Version   int64
	Tools     []Tool
	Hash      string
	Approved  bool
}

func validateTool(t Tool) error {
	if t.Name == "" || isNever(t.Name) {
		return ErrNeverList
	}
	if _, ok := costClassTokens[t.CostClass]; !ok {
		return wrapSentinel(ErrBadRequest, "tool %s has unknown cost class", t.Name)
	}
	if t.Risk != RiskRead && t.Risk != RiskChange && t.Risk != RiskSensitive {
		return wrapSentinel(ErrBadRequest, "tool %s has unknown risk", t.Name)
	}
	if t.Timeout <= 0 || t.MaxOutput <= 0 {
		return wrapSentinel(ErrBadRequest, "tool %s needs time and output caps", t.Name)
	}
	return nil
}

// validateArgs enforces the closed schema: unknown params are rejected.
func validateArgs(t Tool, args map[string]string) error {
	for name := range args {
		if _, ok := t.Schema[name]; !ok {
			return wrapSentinel(ErrBadRequest, "tool %s: unknown param %s", t.Name, name)
		}
	}
	return nil
}

func manifestHash(m Manifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%d", m.ProjectID, m.Version)
	for _, t := range m.Tools {
		fmt.Fprintf(&b, "|%s:%s:%s", t.Name, t.CostClass, t.Risk)
	}
	return fmt.Sprintf("%x", fnv(b.String()))
}

func fnv(s string) uint64 {
	h := uint64(1469598103934665603)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}
