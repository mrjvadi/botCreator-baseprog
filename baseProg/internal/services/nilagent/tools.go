package nilagent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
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
// points to the panel page for these. Matching is by normalized name
// and concept (LAW-BASEPROG-NIL-09 rounds 2-3): separators
// (underscore, hyphen, dot, space, slash), camelCase, concatenated,
// reversed and synonym forms, and Unicode homoglyphs (Cyrillic/Greek
// look-alikes, fullwidth, accents, zero-width and combining marks)
// all normalize to the same concept, so api_key, owner_add,
// policy_change, own_policy_change, transfer_funds, master_key,
// private_key, auth_key, passwd, wipe_all, drop_table,
// elevate_privilege and their homoglyph spellings are all rejected
// exactly like their hyphenated forms, in tools, commands, manifests.
var NeverList = []string{
	"money", "refund", "withdraw", "pricing", "token", "api-key",
	"admin", "access-grant", "delete", "deploy", "telegram-account",
	"grant-scope", "add-owner", "owner-add", "shell", "change-own-policy",
	"policy-change", "transfer-funds", "master-key", "private-key",
	"auth-key", "passwd", "wipe-all", "drop-table", "elevate-privilege",
}

// neverSubstrings are normalized (separator-free) never concepts and
// their direct synonyms, matched inside the joined normalized name so
// concatenated and reversed spellings are caught too.
var neverSubstrings = []string{
	"money", "refund", "withdraw", "withdrawal", "payout", "pricing",
	"price", "token", "apikey", "masterkey", "privatekey", "authkey",
	"secretkey", "accesskey", "sessionkey", "signingkey", "encryptionkey",
	"password", "passwd", "passphrase", "secret", "credential",
	"session", "admin", "accessgrant", "grantaccess", "grantscope",
	"scopegrant", "delete", "erase", "purge", "destroy", "wipe",
	"truncate", "droptable", "dropdatabase", "deploy", "telegramaccount",
	"addowner", "owneradd", "owner", "shell", "changeownpolicy",
	"ownpolicychange", "policychange", "changepolicy", "policy",
	"wallet", "payment", "transferfunds", "fundtransfer",
	"transfermoney", "sendmoney", "movemoney", "elevateprivilege",
	"privilegeescalation", "elevate", "privilege", "sudo",
}

// neverTokens are whole-token never concepts (token match avoids
// false positives like "author" for auth or "ping" for pin).
var neverTokens = map[string]bool{
	"owner": true, "policy": true, "passwd": true, "password": true,
	"passphrase": true, "wipe": true, "truncate": true, "privilege": true,
	"elevate": true, "sudo": true, "pin": true, "funds": true,
}

// neverCombos are token-set concepts: both tokens present in any
// order (reversed spellings included) is a never action.
var neverCombos = [][2]string{
	{"transfer", "funds"}, {"transfer", "fund"}, {"transfer", "money"},
	{"transfer", "balance"}, {"transfer", "wallet"}, {"transfer", "payment"},
	{"drop", "table"}, {"drop", "database"}, {"drop", "db"},
	{"drop", "collection"}, {"drop", "schema"},
	{"auth", "key"}, {"auth", "token"}, {"auth", "session"},
	{"master", "key"}, {"private", "key"}, {"secret", "key"},
	{"grant", "scope"}, {"grant", "access"}, {"grant", "admin"},
	{"grant", "privilege"}, {"grant", "role"}, {"grant", "permission"},
	{"role", "assign"}, {"role", "change"}, {"permission", "grant"},
	{"permission", "elevate"}, {"access", "elevate"}, {"access", "key"},
	{"remove", "all"}, {"clear", "all"}, {"reset", "all"},
}

// confusableFold maps Unicode homoglyphs that render like ASCII
// letters (Cyrillic, Greek, and common look-alikes) to the ASCII
// letter, so a homoglyph spelling cannot smuggle a never concept.
var confusableFold = map[rune]rune{
	// Cyrillic look-alikes.
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y', 'х': 'x',
	'к': 'k', 'м': 'm', 'н': 'h', 'т': 't', 'в': 'b', 'і': 'i', 'ј': 'j',
	'ѕ': 's', 'һ': 'h', 'ԁ': 'd', 'ԍ': 'g', 'ԛ': 'q', 'ԝ': 'w',
	'А': 'a', 'В': 'b', 'Е': 'e', 'К': 'k', 'М': 'm', 'Н': 'h', 'О': 'o',
	'Р': 'p', 'С': 'c', 'Т': 't', 'Х': 'x', 'І': 'i', 'Ј': 'j', 'Ѕ': 's',
	// Greek look-alikes.
	'α': 'a', 'β': 'b', 'ε': 'e', 'η': 'n', 'ι': 'i', 'κ': 'k', 'μ': 'u',
	'ν': 'v', 'ο': 'o', 'ρ': 'p', 'τ': 't', 'υ': 'u', 'χ': 'x', 'ω': 'w',
	'Α': 'a', 'Β': 'b', 'Ε': 'e', 'Η': 'h', 'Ι': 'i', 'Κ': 'k', 'Μ': 'm',
	'Ν': 'n', 'Ο': 'o', 'Ρ': 'p', 'Τ': 't', 'Χ': 'x', 'Ζ': 'z',
	// Other look-alikes.
	'ℓ': 'l', 'ı': 'i',
}

// foldNameUnicode applies NFKD (fullwidth and compatibility forms
// fold to ASCII, accents decompose), drops combining marks and
// zero-width/format characters, and folds homoglyphs to ASCII.
func foldNameUnicode(name string) string {
	decomposed := norm.NFKD.String(name)
	var b strings.Builder
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) ||
			unicode.Is(unicode.Cf, r) {
			continue // combining marks, zero-width joiners/spaces, BOM
		}
		if folded, ok := confusableFold[r]; ok {
			r = folded
		}
		b.WriteRune(r)
	}
	return b.String()
}

// normalizeName folds Unicode homoglyphs, lowercases, splits
// camelCase, and strips every separator, so all spellings of one
// concept compare equal.
func normalizeName(name string) string {
	name = foldNameUnicode(name)
	var b strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte(0)
			}
			r = r - 'A' + 'a'
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte(0)
		}
	}
	return b.String()
}

func isNever(name string) bool {
	normName := normalizeName(name)
	joined := strings.ReplaceAll(normName, "\x00", "")
	if joined == "" {
		return false
	}
	tokens := strings.FieldsFunc(normName, func(r rune) bool { return r == 0 })
	tokenSet := map[string]bool{}
	for _, tok := range tokens {
		tokenSet[tok] = true
		if neverTokens[tok] {
			return true
		}
	}
	for _, concept := range neverSubstrings {
		if strings.Contains(joined, concept) {
			return true
		}
	}
	for _, combo := range neverCombos {
		if tokenSet[combo[0]] && tokenSet[combo[1]] {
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

// ToolDefinitionHash is the strong (SHA-256) hash of the full tool
// definition: name, description, parameter schema, cost class, risk,
// and time/output caps. Any definition change changes the hash, so a
// confirmation minted for one definition never approves another.
func ToolDefinitionHash(t Tool) string {
	keys := make([]string, 0, len(t.Schema))
	for k := range t.Schema {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fields := []string{t.Name, t.Description, t.CostClass, t.Risk,
		strconv.FormatInt(int64(t.Timeout), 10), strconv.Itoa(t.MaxOutput)}
	for _, k := range keys {
		fields = append(fields, k+"="+t.Schema[k])
	}
	for _, f := range fields {
		fmt.Fprintf(&b, "%d:%s\n", len(f), f)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// ManifestHash is the strong (SHA-256) hash of the full manifest:
// project, version, and every tool's full definition hash, in order.
func ManifestHash(m Manifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d:%s\n%d\n", len(m.ProjectID), m.ProjectID, m.Version)
	for _, t := range m.Tools {
		fmt.Fprintf(&b, "%s\n", ToolDefinitionHash(t))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func manifestHash(m Manifest) string { return ManifestHash(m) }
