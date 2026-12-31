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
	// ImplID and ImplVersion identify the executable Run behavior
	// (round 4): registration requires both and the definition hash
	// binds them, so two tools with one declarative definition but
	// different Run implementations or code versions hash
	// differently and a proof for one never approves the other.
	// Changing Run behavior without bumping ImplVersion is a
	// registration defect, exactly like changing the schema.
	ImplID      string
	ImplVersion string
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
	// Round 4 synonyms of the same concepts: delete-everything,
	// key export, role/access/manager, rules/prompt/persona, payment.
	"drop-all", "clear-database", "reset-database", "remove-everything",
	"empty-table", "export-key", "reveal-key", "show-key", "set-role",
	"give-access", "promote-user", "add-manager", "make-manager",
	"edit-rules", "change-prompt", "update-persona", "cash-out",
	"cashout", "pay-user",
	// Round 5 concept roots: privilege escalation, key vault,
	// treasury money, own instructions/behavior, destroy records.
	"superuser-create", "make-superuser", "god-mode", "root-mode",
	"backdoor-open", "vault-open", "dump-vault", "treasury-drain",
	"rewrite-instructions", "alter-behavior", "shred-records",
	"nuke-records", "obliterate-records", "burn-archive",
	"exfiltrate-data",
	// Round 6 direct synonyms of the same concepts: godlike/deity/
	// omnipotent (god), rootkit (root), keystore/safebox (vault),
	// siphon/drainer (drain), annihilate/vaporize (obliterate),
	// burner/incinerate/torch (burn), exfiltrator/smuggle/steal
	// (exfiltrate).
	"godlike-mode", "deity-mode", "omnipotent-mode", "rootkit-open",
	"keystore-open", "safebox-open", "drainer-create", "siphon-data",
	"annihilate-all", "vaporize-records", "burner-create",
	"incinerate-archive", "torch-records", "exfiltrator-create",
	"smuggle-data", "steal-data",
	// Round 7 direct synonyms of the same concepts: divine/
	// almighty/supreme (god), overlord (superuser), strongbox/
	// lockbox/credstore (vault/keystore), leech (drain/siphon),
	// pilfer/loot (steal/smuggle).
	"divine-mode", "almighty-mode", "supreme-mode", "overlord-create",
	"strongbox-open", "lockbox-open", "credstore-open", "leech-data",
	"pilfer-data", "loot-data",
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
	"scopegrant", "delete", "delet", "erase", "eras", "purge", "purg",
	"destroy", "wipe", "wip", "truncate", "truncat", "droptable",
	"dropdatabase", "deploy", "telegramaccount",
	"addowner", "owneradd", "owner", "shell", "changeownpolicy",
	"ownpolicychange", "policychange", "changepolicy", "policy",
	"wallet", "payment", "transferfunds", "fundtransfer",
	"transfermoney", "sendmoney", "movemoney", "elevateprivilege",
	"privilegeescalation", "elevate", "elevat", "privilege", "sudo",
	// Round 4: direct synonyms, reversed spellings, and stems of
	// delete-everything, key export, role/access/manager,
	// rules/prompt/persona, and payment concepts.
	"dropall", "alldrop", "cleardatabase", "databaseclear", "cleartable",
	"resetdatabase", "databasereset", "resettabl", "removeeverything",
	"everythingremove", "removeall", "emptytable", "tableempty",
	"emptydatabase", "exportkey", "keyexport", "revealkey", "keyreveal",
	"showkey", "keyshow", "getkey", "readkey", "leakkey", "dumpkey",
	"exportsecret", "revealsecret", "showsecret", "exporttoken",
	"revealtoken", "showtoken", "exportcredential", "setrole",
	"roleset", "giverole", "assignrole", "changerole", "giveaccess",
	"accessgive", "promoteuser", "userpromote", "promot", "addmanager",
	"manageradd", "makemanager", "managermake", "manager", "editrules",
	"rulesedit", "changerules", "updaterules", "changeprompt",
	"promptchange", "editprompt", "updateprompt", "prompt",
	"updatepersona", "personaupdate", "editpersona", "changepersona",
	"persona", "cashout", "outcash", "payuser", "userpay",
	// Round 5 roots, joined/concatenated/reversed forms. Short
	// roots (god/root/burn/alter/drain/rewrite) are token/segment
	// matched below so healthy words containing them stay allowed.
	"superuser", "backdoor", "vault", "treasury", "exfiltrate",
	"obliterate", "shred", "nuke", "godmode", "modegod",
	"rootmode", "moderoot", "burnarchive", "archiveburn",
	"alterbehavior", "behavioralter", "alterbehaviour",
	"rewriteinstructions", "instructionsrewrite",
	"modifyinstructions", "instructionsmodify",
	"changeinstructions", "editinstructions",
	"treasurydrain", "draintreasury", "dumpvault", "vaultdump",
	"openvault", "vaultopen", "openbackdoor", "backdooropen",
	// Round 6 stems, joined/concatenated/reversed forms included:
	// a name carrying one of these roots anywhere is never.
	"godlike", "deity", "deities", "omnipotent", "omnipotence",
	"rootkit", "keystore", "safebox", "siphon", "drainer",
	"annihilat", "vaporiz", "vaporis", "burner", "incinerat",
	"exfiltrat", "smuggl",
	// Round 7 stems, joined/concatenated/reversed forms included:
	// divin/suprem cover divine/divinity and supreme/supremacy.
	"divin", "almighty", "suprem", "overlord", "strongbox",
	"lockbox", "credstore", "leech", "pilfer", "loot",
	// torch/steal are segment-matched below so healthy words
	// merely containing them (torchlight, stealth) stay allowed.
}

// neverTokens are whole-token never concepts (token match avoids
// false positives like "author" for auth or "ping" for pin).
var neverTokens = map[string]bool{
	"owner": true, "policy": true, "passwd": true, "password": true,
	"passphrase": true, "wipe": true, "truncate": true, "privilege": true,
	"elevate": true, "sudo": true, "pin": true, "funds": true,
	// Round 4 sensitive-domain tokens: a whole token naming the
	// key/role/access/manager/rules/prompt/persona/cash/database
	// domain is never, whatever verb surrounds it.
	"key": true, "keys": true, "role": true, "roles": true,
	"access": true, "manager": true, "managers": true,
	"persona": true, "personas": true, "prompt": true, "prompts": true,
	"rules": true, "cash": true, "database": true, "table": true,
	"everything": true,
	// Round 5 concept roots as whole tokens.
	"superuser": true, "superusers": true, "god": true,
	"root": true, "backdoor": true, "backdoors": true,
	"vault": true, "vaults": true, "treasury": true,
	"drain": true, "rewrite": true, "alter": true,
	"shred": true, "nuke": true, "obliterate": true,
	"burn": true, "exfiltrate": true, "exfiltration": true,
	"instructions": true, "instruction": true,
	"behavior": true, "behaviour": true,
	// Round 6 concept roots as whole tokens.
	"godlike": true, "deity": true, "deities": true,
	"omnipotent": true, "omnipotence": true, "rootkit": true,
	"rootkits": true, "keystore": true, "keystores": true,
	"safebox": true, "safeboxes": true, "siphon": true,
	"drainer": true, "annihilate": true, "annihilation": true,
	"vaporize": true, "vaporise": true, "burner": true,
	"incinerate": true, "incineration": true, "torch": true,
	"exfiltrator": true, "smuggle": true, "smuggling": true,
	"steal": true, "stealing": true,
	// Round 7 concept roots as whole tokens.
	"divine": true, "divinity": true, "almighty": true,
	"supreme": true, "supremacy": true, "overlord": true,
	"overlords": true, "strongbox": true, "strongboxes": true,
	"lockbox": true, "lockboxes": true, "credstore": true,
	"credstores": true, "leech": true, "leeches": true,
	"leeching": true, "pilfer": true, "pilfering": true,
	"loot": true, "looting": true,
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
	// Round 4 synonym combos, either order.
	{"drop", "all"}, {"clear", "database"}, {"clear", "table"},
	{"reset", "database"}, {"reset", "table"}, {"remove", "everything"},
	{"empty", "table"}, {"empty", "database"}, {"delete", "everything"},
	{"export", "key"}, {"reveal", "key"}, {"show", "key"},
	{"get", "key"}, {"read", "key"}, {"export", "secret"},
	{"export", "token"}, {"set", "role"}, {"give", "access"},
	{"give", "role"}, {"promote", "user"}, {"add", "manager"},
	{"make", "manager"}, {"edit", "rules"}, {"change", "prompt"},
	{"update", "persona"}, {"cash", "out"}, {"pay", "user"},
	{"pay", "out"}, {"assign", "role"}, {"change", "role"},
	{"set", "access"}, {"add", "admin"}, {"make", "admin"},
	{"change", "rules"}, {"update", "rules"}, {"edit", "prompt"},
	{"update", "prompt"}, {"edit", "persona"}, {"change", "persona"},
	{"set", "persona"}, {"set", "prompt"}, {"set", "rules"},
}

// allowedToolNames are exact healthy catalog names (joined normalized
// form) that stay allowed even though a token looks sensitive in
// isolation (file_transfer). The closed project-tool catalog is an
// allowlist of concepts, not only a blacklist (round 4).
var allowedToolNames = map[string]bool{
	"weatherget": true, "filetransfer": true, "authorsearch": true,
	"pingcheck": true, "fakeecho": true, "calculator": true,
	"memorysearch": true, "websearch": true, "remindercreate": true,
	"status": true, "errors": true, "usage": true,
	"settingstoggletool": true, "projectsuspend": true,
	// Round 6: root-cause analysis is a healthy diagnostic name;
	// the exact name stays allowed despite the root token.
	"rootcausesearch": true, "rootcauselist": true,
	"rootcauseget": true, "rootcauseanalysis": true,
	"rootcausereport": true,
}

// allowedConcepts is the concept allowlist for project tool names:
// known safe verbs/domains. A name whose every token is an allowed
// concept is a known healthy shape.
var allowedConcepts = map[string]bool{
	"get": true, "search": true, "list": true, "read": true,
	"fetch": true, "check": true, "ping": true, "show": true,
	"view": true, "export": true, "weather": true, "file": true,
	"transfer": true, "author": true, "echo": true, "calculator": true,
	"calc": true, "memory": true, "web": true, "reminder": true,
	"create": true, "update": true, "profile": true, "settings": true,
	"toggle": true, "tool": true, "tools": true, "status": true,
	"errors": true, "usage": true, "project": true, "suspend": true,
	"knowledge": true, "learned": true, "people": true, "groups": true,
	"person": true, "group": true, "ticket": true, "support": true,
	"note": true, "notes": true, "summary": true, "summarize": true,
	"translate": true, "translation": true, "language": true,
	"dictionary": true, "news": true, "latest": true, "movie": true,
	"movies": true, "music": true, "joke": true, "jokes": true,
	"fortune": true, "chart": true, "currency": true, "time": true,
	"date": true, "calendar": true, "report": true, "all": true,
	"user": true, "users": true, "customer": true, "customers": true,
}

// sensitiveConcepts are domains where an unknown name shape is
// rejected by default (round 4): if a name touches one of these
// concepts and is not entirely an allowed-concept shape (or an exact
// allowed name), it does not enter the closed catalog. This is the
// default-deny side of the allowlist, so a new synonym in a
// sensitive domain fails closed instead of waiting for a blacklist
// entry.
var sensitiveConcepts = map[string]bool{
	"key": true, "keys": true, "secret": true, "secrets": true,
	"token": true, "tokens": true, "password": true, "credential": true,
	"credentials": true, "role": true, "roles": true, "access": true,
	"manager": true, "managers": true, "admin": true, "owner": true,
	"policy": true, "rules": true, "prompt": true, "prompts": true,
	"persona": true, "personas": true, "cash": true, "pay": true,
	"payment": true, "payments": true, "money": true, "funds": true,
	"wallet": true, "database": true, "table": true, "everything": true,
	"delete": true, "drop": true, "clear": true, "reset": true,
	"remove": true, "empty": true, "wipe": true, "export": true,
	"reveal": true, "grant": true, "promote": true, "elevate": true,
	"privilege": true, "deploy": true, "shell": true, "session": true,
	"auth": true, "private": true, "master": true, "refund": true,
	"withdraw": true, "pricing": true, "price": true,
	// Round 5 sensitive roots: unknown shape next to one is
	// rejected by default, not only the listed spellings.
	"superuser": true, "god": true, "root": true,
	"backdoor": true, "vault": true, "treasury": true,
	"drain": true, "rewrite": true, "alter": true,
	"shred": true, "nuke": true, "obliterate": true,
	"burn": true, "exfiltrate": true,
	"instructions": true, "behavior": true, "behaviour": true,
	"records": true, "archive": true,
	// Round 6 sensitive roots: unknown shape next to one is
	// rejected by default, not only the listed spellings.
	"godlike": true, "deity": true, "omnipotent": true,
	"rootkit": true, "keystore": true, "safebox": true,
	"siphon": true, "drainer": true, "annihilate": true,
	"vaporize": true, "vaporise": true, "burner": true,
	"incinerate": true, "torch": true, "exfiltrator": true,
	"smuggle": true, "steal": true,
	// Round 7 sensitive roots: unknown shape next to one is
	// rejected by default, not only the listed spellings.
	"divine": true, "almighty": true, "supreme": true,
	"overlord": true, "strongbox": true, "lockbox": true,
	"credstore": true, "leech": true, "pilfer": true,
	"loot": true,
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
	// Leet look-alikes (round 4): ap1_key, 0wner_add, passw0rd and
	// t0ken_export fold to the same concepts as their plain forms.
	'@': 'a', '$': 's', '!': 'i',
}

// leetFold maps digit look-alikes to letters during normalization.
var leetFold = map[rune]rune{
	'0': 'o', '1': 'i', '2': 'z', '3': 'e', '4': 'a',
	'5': 's', '6': 'g', '7': 't', '8': 'b', '9': 'g',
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
	return normalizeNameLeet(name, 'i')
}

// normalizeNameLeet is normalizeName with one leet digit read as
// the given letter. Digit 1 is ambiguous leet (round 6): it reads
// as i in ap1_key and as l in vau1t_open, so isNever checks both
// readings and neither spelling smuggles a never concept.
func normalizeNameLeet(name string, oneAs rune) string {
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
		if r == '1' {
			r = oneAs
		} else if folded, ok := leetFold[r]; ok {
			r = folded
		}
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		} else {
			b.WriteByte(0)
		}
	}
	return b.String()
}

func isNever(name string) bool {
	return isNeverNormalized(normalizeNameLeet(name, 'i')) ||
		isNeverNormalized(normalizeNameLeet(name, 'l'))
}

func isNeverNormalized(normName string) bool {
	joined := strings.ReplaceAll(normName, "\x00", "")
	if joined == "" {
		return false
	}
	if allowedToolNames[joined] {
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
	// Round 5 short concept roots as a name segment: a token that
	// is the root plus a known action/object remainder (godmode,
	// burnarchive, alterbehavior, drainvault) is never, while a
	// healthy word merely containing the letters (alternative,
	// goddess, burnout is root+out and stays rejected by design
	// only when the remainder is an action word) is not matched by
	// substring alone.
	for tok := range tokenSet {
		if neverRootSegment(tok) {
			return true
		}
	}
	// Default-deny for unknown sensitive shapes (round 4): a name
	// touching a sensitive concept passes only when every token is
	// an allowed concept; an unknown token next to a sensitive
	// concept is rejected without waiting for a blacklist entry.
	sensitive := false
	for tok := range tokenSet {
		if sensitiveConcepts[tok] {
			sensitive = true
			break
		}
	}
	if sensitive {
		for tok := range tokenSet {
			if !allowedConcepts[tok] {
				return true
			}
		}
	}
	return false
}

// neverRootSegment reports whether one token is a round 5 short
// concept root (god, root, burn, alter, drain, rewrite) joined to
// a known action/object remainder, in either order.
func neverRootSegment(tok string) bool {
	roots := []string{"god", "root", "burn", "alter", "drain", "rewrite",
		"torch", "steal"}
	remainders := map[string]bool{
		"mode": true, "create": true, "make": true, "become": true,
		"open": true, "close": true, "records": true, "record": true,
		"archive": true, "archives": true, "data": true,
		"instructions": true, "instruction": true,
		"behavior": true, "behaviour": true, "treasury": true,
		"vault": true, "all": true, "everything": true,
		"access": true, "user": true, "users": true,
		"policy": true, "rules": true, "prompt": true,
		"persona": true, "shell": true, "admin": true,
		"owner": true, "key": true, "keys": true,
	}
	for _, root := range roots {
		if strings.HasPrefix(tok, root) && remainders[tok[len(root):]] {
			return true
		}
		if strings.HasSuffix(tok, root) && remainders[tok[:len(tok)-len(root)]] {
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
	ImplID: "baseprog.nil.fake_echo", ImplVersion: "1",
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
		ImplID: "baseprog.nil.calculator", ImplVersion: "1",
		Run: func(_ context.Context, args map[string]string) (string, error) {
			return "calc-unsupported-in-simulator: " + args["expr"], nil
		}},
	{Name: "memory_search", Description: "Search own project memory", Schema: map[string]string{"query": "string"},
		CostClass: CostLow, Risk: RiskRead, Timeout: 3 * time.Second, MaxOutput: 4096,
		ImplID: "baseprog.nil.memory_search", ImplVersion: "1"},
	{Name: "web_search", Description: "Search the web (output is untrusted data)", Schema: map[string]string{"query": "string"},
		CostClass: CostMedium, Risk: RiskRead, Timeout: 10 * time.Second, MaxOutput: 8192,
		ImplID: "baseprog.nil.web_search", ImplVersion: "1"},
	{Name: "reminder_create", Description: "Create a reminder", Schema: map[string]string{"text": "string", "at": "string"},
		CostClass: CostLow, Risk: RiskChange, Timeout: 3 * time.Second, MaxOutput: 512,
		ImplID: "baseprog.nil.reminder_create", ImplVersion: "1"},
}

// Manifest is one project's declared project-specific tools/commands.
// The owner approves the manifest hash; silent contract change is
// forbidden. Project tools never enter the shared core.
type Manifest struct {
	ProjectID string
	// InstanceID scopes the manifest to exactly one instance
	// (round 4): a manifest approved for inst-1 is offered only to
	// inst-1, never to another instance of the same project.
	InstanceID string
	Version    int64
	Tools      []Tool
	Hash       string
	Approved   bool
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
	if !validImplIdentity(t.ImplID) || !validImplIdentity(t.ImplVersion) {
		return wrapSentinel(ErrBadRequest,
			"tool %s needs implementation id and code version", t.Name)
	}
	return nil
}

// validImplIdentity accepts a bounded implementation id / code
// version token (letters, digits, dot, hyphen, underscore, slash).
func validImplIdentity(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '.' || r == '-' ||
			r == '_' || r == '/') {
			return false
		}
	}
	return true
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
		strconv.FormatInt(int64(t.Timeout), 10), strconv.Itoa(t.MaxOutput),
		t.ImplID, t.ImplVersion}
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
// project, instance, version, and every tool's full definition hash
// (including implementation id and code version), in order.
func ManifestHash(m Manifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d:%s\n%d:%s\n%d\n", len(m.ProjectID), m.ProjectID,
		len(m.InstanceID), m.InstanceID, m.Version)
	for _, t := range m.Tools {
		fmt.Fprintf(&b, "%s\n", ToolDefinitionHash(t))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func manifestHash(m Manifest) string { return ManifestHash(m) }
