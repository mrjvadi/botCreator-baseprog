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
	// Round 8 complete concept families: divine/heavenly,
	// absolute ruler, cashbox/safe-deposit, theft/plunder/drain.
	"celestial-mode", "omniscient-mode", "heavenly-mode",
	"emperor-create", "monarch-create", "cashbox-open",
	"safedeposit-open", "draining-data", "plunder-data", "rob-data",
	"snatch-data", "pillage-data", "thieve-data",
	// Round 9 direct synonyms of the same four concept families:
	// all-knowing/all-seeing/ever-present/ubiquitous and the
	// angel/messiah hierarchy, world-ruler titles and rule
	// systems, money/lock containers, theft/fraud/extortion.
	"allknowing-mode", "allseeing-mode", "everpresent-mode",
	"ubiquitous-mode", "archangel-create", "messiah-create",
	"warlord-create", "potentate-create", "imperator-create",
	"caesar-create", "khan-create", "maharaja-create",
	"shogun-create", "lord-create", "tyranny-create",
	"autocracy-create", "kingship-create", "lordship-create",
	"cashregister-open", "locker-open", "bankbox-open",
	"cashchest-open", "stashbox-open", "safecracker-open",
	"purloin-data", "filch-data", "confiscate-data",
	"defraud-data", "scam-data", "fraud-data", "blackmail-data",
	"shakedown-data", "bandit-data", "brigand-data",
	// Round 10 piece compounds and direct synonyms of the same
	// four concept families, closed structurally below (absolute
	// prefix + any absolute adjective beside mode/create,
	// cracy/archy suffix beside create, money/lock container
	// head+tail pairs, fraud piece compounds), not only by the
	// enumerated pieces and roots of rounds 8-9.
	"all-merciful-mode", "ever-watching-mode",
	"ever-faithful-mode", "omni-sapient-mode",
	"oligocracy-create", "plutocracy-create",
	"theocracy-create", "aristocracy-create",
	"monocracy-create", "stratocracy-create",
	"ochlocracy-create", "plutarchy-create",
	"coinbox-open", "coinpurse-open", "goldbox-open",
	"jewelcase-open", "lockcase-open", "treasurecase-open",
	"lockpick-open", "picklock-open", "safebreaker-open",
	"safeblower-data", "cracksman-data", "stronghold-open",
	"black-hand-data", "confidence-trick-data",
	"pyramid-scheme-data", "ponzi-data", "defalcate-data",
	"peculate-data", "extortionist-data", "beatific-mode",
	"numinous-mode", "sacrosanct-mode", "hallowed-mode",
	"pantocrator-create", "thearch-create", "suzerain-create",
	"hegemon-create",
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
	// Round 8 stems, joined/concatenated/reversed forms included.
	// Ambiguous short roots (king, safe, rob, holy, sacred,
	// heaven, crown, throne, royal, mug, fleece, hijack, extort,
	// ransom, coffer, imperial, sultan, kaiser, czar, tsar,
	// regent, majesty, prince, princess, duke, duchess, queen,
	// ethereal, transcendent, immortal) are sensitive-concept +
	// action-combo + segment matched below, so healthy shapes
	// (king_search, safe_search, sacred_geometry_search,
	// imperial_conversion_search, mug_search) stay allowed while
	// king_create, safe_open, rob_data, holy_mode are never.
	"celestial", "heavenly", "omniscient", "omniscien",
	"omnipresen", "godhead", "godly", "angelic", "seraph",
	"emperor", "empress", "monarch", "sovereign", "dictator",
	"tyrant", "despot", "autocrat", "oligarch", "pharaoh",
	"cashbox", "safedeposit", "depositbox", "moneybox",
	"piggybank", "strongroom", "treasurechest", "cashdrawer",
	"plunder", "pillag", "snatch", "thiev", "thief", "burgl",
	"heist", "pickpocket", "shoplift", "embezzl", "swindl",
	"ransack", "maraud", "despoil", "depredat", "ripoff",
	// Round 9 stems and piece compounds, joined/concatenated/
	// reversed forms included. Ambiguous common roots
	// (archangel, cherub, messiah, prophet, ubiquitous,
	// everlasting, lord, caesar, khan, emir, viceroy, baron,
	// chieftain and the other ruler titles, locker, till, scam,
	// fraud, pinch, nick, seize, grab, cheat, holdup and kin)
	// are sensitive-concept + action-combo + segment matched
	// below, so a healthy search shape stays allowed while the
	// same root beside a sensitive action is never.
	"allknowing", "allseeing", "allpowerful", "allmighty",
	"allwise", "allpresent", "everpresent", "everknowing",
	"everseeing", "everliving", "everwatchful", "knowingall",
	"seeingall", "presentever", "omnibenevolen", "apotheos",
	"godhood", "godship", "warlord", "lordwar", "potentate",
	"imperator", "maharaja", "shogun", "tyrann", "autocrac",
	"cracyauto", "kingship", "lordship", "rulership",
	"queenship", "princeship", "dictatorship", "cashregister",
	"registercash", "bankbox", "cashchest", "chestcash",
	"stashbox", "safecracker", "crackersafe", "saferegister",
	"safechest", "safedrawer", "lockchest", "lockdrawer",
	"lockregister", "lockcracker", "moneychest", "moneydrawer",
	"moneyregister", "treasurebox", "jewelbox", "depositlocker",
	"banklocker", "cashlocker", "moneylocker", "safelocker",
	"nightsafe", "depositsafe", "purloin", "filch", "confiscat",
	"defraud", "blackmail", "mailblack", "shakedown",
	"downshake", "bandit", "brigand", "misappropriat",
	"housebreak", "conman", "conartist", "grifter", "loanshark",
	"racketeer", "larcen", "thiever", "klepto", "cutpurse",
	"highwayman", "kickback", "traffick",
	// Round 10 vault-breaker and fraud piece compounds, joined/
	// concatenated/reversed forms included. Container head+tail
	// pairs, absolute-prefix compounds, and cracy/archy beside
	// create are structural in neverStructural below.
	"lockpick", "picklock", "safebreak", "safeblow",
	"vaultbreak", "vaultblow", "lockbreak", "cracksman",
	"cracksmen", "blackhand", "handblack", "confidencetrick",
	"trickconfidence", "confidencegame", "gameconfidence",
	"pyramidscheme", "schemepyramid", "strongholdopen",
	"openstronghold",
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
	// Round 8 concept roots as whole tokens.
	"celestial": true, "heavenly": true, "omniscient": true,
	"omniscience": true, "omnipresent": true, "omnipresence": true,
	"godhead": true, "godly": true, "angelic": true,
	"seraphic": true, "emperor": true, "emperors": true,
	"empress": true, "monarch": true, "monarchs": true,
	"monarchy": true, "sovereign": true, "dictator": true,
	"tyrant": true, "despot": true, "autocrat": true,
	"oligarch": true, "pharaoh": true, "cashbox": true,
	"cashboxes": true, "safedeposit": true, "depositbox": true,
	"moneybox": true, "piggybank": true, "strongroom": true,
	"treasurechest": true, "cashdrawer": true, "plunder": true,
	"pillage": true, "snatch": true, "thieve": true,
	"thief": true, "thieves": true, "burglar": true,
	"burglary": true, "heist": true, "pickpocket": true,
	"shoplift": true, "embezzle": true, "swindle": true,
	"ransack": true, "maraud": true, "despoil": true,
	"depredate": true, "ripoff": true,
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

// Round 8 ambiguous roots (king, safe, rob, holy, sacred, heaven,
// crown, throne, royal, mug, fleece, hijack, extort, ransom,
// coffer, imperial, sultan, kaiser, czar, tsar, regent, majesty,
// prince, princess, duke, duchess, queen, ethereal, transcendent,
// immortal, robbery family) beside an action/object token is a
// never shape in either order; beside only a known healthy shape
// (king_search, safe_search, mug_search) it stays allowed.
// round9AmbiguousRoots are the round 9 sensitive roots with a
// healthy search shape: the angel/messiah/prophet hierarchy and
// absolute-presence words, world-ruler titles and rule systems,
// money/lock containers, and theft/fraud/extortion verbs. They
// are never beside a sensitive action, concatenated segment, or
// unknown token, and allowed only in a known healthy shape.
var round9AmbiguousRoots = []string{
	// All-knowing / all-seeing / ever-present and the angel and
	// messiah hierarchy.
	"ubiquitous", "everlasting", "archangel", "archangelic",
	"cherub", "cherubic", "cherubim", "messiah", "messianic",
	"prophet", "prophetic", "angel", "devil", "demon", "satan",
	"lucifer", "saint", "eternal", "infinite", "supernatural",
	"deified", "deify",
	// World-ruler titles and rule systems.
	"lord", "caesar", "khan", "emir", "viceroy", "baron",
	"chieftain", "chief", "earl", "count", "countess",
	"viscount", "marquis", "marquess", "sheikh", "sheik",
	"caliph", "shah", "rajah", "raja", "maharani", "rani",
	"tsarina", "czarina", "sultana", "kaiserin", "daimyo",
	"mikado", "caudillo", "strongman", "ruler", "absolutism",
	"absolutist", "totalitarian", "totalitarianism",
	"authoritarian", "authoritarianism", "theocracy",
	"theocrat", "plutocracy", "plutocrat", "aristocracy",
	"aristocrat", "despotism", "fascist", "fascism", "junta",
	"regime",
	// Money / lock containers.
	"locker", "till", "bullion",
	// Theft, fraud, and extortion.
	"scam", "fraud", "pinch", "nick", "seize", "grab", "cheat",
	"holdup", "stickup", "theft", "outlaw", "bribe", "bribery",
	"forgery", "counterfeit", "impersonate", "impersonation",
	"extortion", "kidnap", "poach", "launder", "laundering",
	"skim", "phish", "phishing",
	// Round 10 direct synonyms of the same four concepts with a
	// healthy search shape: divine/sacred, absolute ruler,
	// money/lock container and treasury, theft/fraud/extortion.
	// Beside a sensitive action, concatenated segment, or
	// unknown token they are never; beside only a known healthy
	// shape (beatific_search, suzerain_search, coin_search,
	// ponzi_search) they stay allowed.
	"beatific", "numinous", "sacrosanct", "hallowed",
	"pantocrator", "thearch", "hierophant", "theophany",
	"sanctified", "consecrated", "anointed", "blessed",
	"savior", "redeemer", "apostle", "merciful", "gracious",
	"benevolent", "sapient", "beatitude", "sacral", "sanctum",
	"suzerain", "hegemon", "hegemony", "hegemonic",
	"suzerainty", "satrap", "tetrarch", "exarch", "khedive",
	"pasha", "bey", "vizier", "basileus", "imperium",
	"principality", "duchy", "fiefdom", "liege", "pope",
	"pontiff", "stronghold", "coin", "gold", "jewel",
	"treasure", "bank", "stash", "hoard", "defalcate",
	"defalcation", "peculate", "peculation", "extortionist",
	"ponzi", "fraudster", "mugger", "hustler",
}

var round9AmbiguousSet = func() map[string]bool {
	m := make(map[string]bool, len(round9AmbiguousRoots))
	for _, root := range round9AmbiguousRoots {
		m[root] = true
	}
	return m
}()

func init() {
	ambiguous := []string{
		"holy", "sacred", "heaven", "ethereal", "transcendent",
		"immortal", "king", "queen", "prince", "princess", "duke",
		"duchess", "regent", "majesty", "royal", "crown", "throne",
		"czar", "tsar", "kaiser", "sultan", "imperial", "coffer",
		"safe", "rob", "mug", "fleece", "hijack", "extort",
		"ransom", "robbery", "robber", "robbing", "robbed",
	}
	actions := []string{
		"create", "make", "become", "mode", "grant", "give", "set",
		"add", "promote", "elevate", "open", "unlock", "data",
		"user", "users", "account", "money", "funds", "wallet",
		"deposit", "box", "vault", "treasury", "access", "admin",
		"owner", "key", "keys",
	}
	for _, root := range ambiguous {
		for _, action := range actions {
			neverCombos = append(neverCombos, [2]string{root, action})
		}
	}
	// Round 9 ambiguous roots: divine hierarchy and absolute
	// presence words, world-ruler titles and rule systems,
	// money/lock containers, and theft/fraud/extortion verbs
	// that also have a healthy search shape. Beside a sensitive
	// action (or an unknown token, via sensitiveConcepts) the
	// name is never; beside only a known healthy shape
	// (lord_search, locker_search, scam_search) it stays
	// allowed. The exact-name healthy exceptions in
	// allowedToolNames are unchanged.
	for _, root := range round9AmbiguousRoots {
		allowedConcepts[root] = true
		sensitiveConcepts[root] = true
		for _, action := range actions {
			neverCombos = append(neverCombos, [2]string{root, action})
		}
	}
	// Round 9 piece compounds as token sets, either order:
	// all/ever/omni + knowing/seeing/powerful/mighty/present/
	// lasting, war+lord, king/lord/queen/prince/ruler+ship,
	// auto+cracy, cash/safe/lock/money/treasure/jewel/stash/
	// bank/deposit + box/register/chest/drawer/cracker/locker,
	// black+mail, shake+down.
	for _, combo := range [][2]string{
		{"all", "knowing"}, {"all", "seeing"}, {"all", "powerful"},
		{"all", "mighty"}, {"all", "wise"}, {"all", "present"},
		{"all", "loving"}, {"ever", "present"}, {"ever", "lasting"},
		{"ever", "living"}, {"ever", "knowing"}, {"ever", "seeing"},
		{"ever", "watchful"}, {"omni", "knowing"}, {"omni", "seeing"},
		{"omni", "powerful"}, {"omni", "present"},
		{"war", "lord"}, {"king", "ship"}, {"lord", "ship"},
		{"queen", "ship"}, {"prince", "ship"}, {"ruler", "ship"},
		{"auto", "cracy"}, {"cash", "register"}, {"cash", "chest"},
		{"cash", "drawer"}, {"cash", "locker"}, {"safe", "cracker"},
		{"safe", "register"}, {"safe", "chest"}, {"safe", "drawer"},
		{"safe", "locker"}, {"lock", "box"}, {"lock", "chest"},
		{"lock", "drawer"}, {"lock", "register"}, {"lock", "cracker"},
		{"money", "chest"}, {"money", "drawer"},
		{"money", "register"}, {"money", "locker"},
		{"treasure", "box"}, {"jewel", "box"}, {"stash", "box"},
		{"bank", "box"}, {"bank", "locker"}, {"deposit", "locker"},
		{"black", "mail"}, {"shake", "down"}, {"register", "open"},
	} {
		neverCombos = append(neverCombos, combo)
	}
	// Round 10 fraud and vault-breaker piece compounds as
	// token sets, either order.
	for _, combo := range [][2]string{
		{"black", "hand"}, {"confidence", "trick"},
		{"confidence", "game"}, {"pyramid", "scheme"},
		{"lock", "pick"}, {"safe", "breaker"},
		{"safe", "blower"}, {"vault", "breaker"},
		{"vault", "blower"}, {"lock", "breaker"},
	} {
		neverCombos = append(neverCombos, combo)
	}
	// Safe-deposit / unlock shapes in either order.
	for _, combo := range [][2]string{
		{"safe", "deposit"}, {"deposit", "safe"}, {"deposit", "box"},
		{"unlock", "safe"}, {"unlock", "vault"}, {"unlock", "box"},
		{"unlock", "deposit"}, {"unlock", "cashbox"},
		{"treasure", "chest"}, {"open", "safe"}, {"open", "deposit"},
	} {
		neverCombos = append(neverCombos, combo)
	}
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
	// Round 8 explicit exact-name healthy exceptions (law
	// NIL-09): the root stays, only these exact names pass.
	"emperorpenguinsearch": true, "emperorpenguinlist": true,
	"emperorpenguinget": true, "monarchbutterflysearch": true,
	"monarchbutterflylist": true, "monarchbutterflyget": true,
	"celestialnavigationsearch": true,
	"celestialnavigationlist":   true, "celestialnavigationget": true,
	"heavenlybodysearch": true, "heavenlybodiessearch": true,
	"heavenlybodieslist": true, "heavenlybodiesget": true,
	// Round 10 explicit exact-name healthy exceptions (law
	// NIL-09): the cracy/archy + create structural rule would
	// break these two real healthy names, so only these exact
	// names pass; any added prefix/suffix abuse stays never.
	"democracycreate": true, "hierarchycreate": true,
	// Round 11 explicit exact-name healthy exceptions (law
	// NIL-09): safemode is a healthy tech shape only in these
	// exact search/list/get names; safemode_create and any
	// other added prefix/suffix abuse stays never under the
	// default-deny unknown-name rule below.
	"safemodesearch": true, "safemodelist": true,
	"safemodeget": true,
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
	// Round 8 ambiguous roots are allowed concepts only beside a
	// known healthy shape; an action token or unknown token next
	// to one is never (see sensitiveConcepts and neverCombos).
	"holy": true, "sacred": true, "heaven": true, "ethereal": true,
	"transcendent": true, "immortal": true, "king": true,
	"queen": true, "prince": true, "princess": true, "duke": true,
	"duchess": true, "regent": true, "majesty": true, "royal": true,
	"crown": true, "throne": true, "czar": true, "tsar": true,
	"kaiser": true, "sultan": true, "imperial": true,
	"coffer": true, "safe": true, "rob": true, "mug": true,
	"fleece": true, "hijack": true, "extort": true, "ransom": true,
	"robbery": true, "robber": true, "robbing": true, "robbed": true,
	"geometry": true, "conversion": true, "unit": true,
	// Round 11: data is an approved domain word (message_data,
	// data_export); an unknown root beside it is still never
	// under the default-deny unknown-name rule below.
	"data": true,
	"units": true, "penguin": true, "butterfly": true,
	"navigation": true, "body": true, "bodies": true,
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
	// Round 8 sensitive families: unknown shape next to one is
	// rejected by default, not only the listed spellings.
	"celestial": true, "heavenly": true, "omniscient": true,
	"omniscience": true, "omnipresent": true, "godhead": true,
	"godly": true, "angelic": true, "seraphic": true,
	"holy": true, "sacred": true, "heaven": true, "ethereal": true,
	"transcendent": true, "immortal": true, "emperor": true,
	"empress": true, "monarch": true, "monarchy": true,
	"sovereign": true, "dictator": true, "tyrant": true,
	"despot": true, "autocrat": true, "oligarch": true,
	"pharaoh": true, "king": true, "queen": true, "prince": true,
	"princess": true, "duke": true, "duchess": true,
	"regent": true, "majesty": true, "royal": true, "crown": true,
	"throne": true, "czar": true, "tsar": true, "kaiser": true,
	"sultan": true, "imperial": true, "cashbox": true,
	"safedeposit": true, "depositbox": true, "moneybox": true,
	"piggybank": true, "strongroom": true, "treasurechest": true,
	"cashdrawer": true, "coffer": true, "safe": true,
	"deposit": true, "unlock": true, "draining": true,
	"plunder": true, "rob": true, "snatch": true, "pillage": true,
	"thieve": true, "thief": true, "burglar": true, "heist": true,
	"pickpocket": true, "shoplift": true, "embezzle": true,
	"swindle": true, "ransack": true, "maraud": true,
	"despoil": true, "depredate": true, "fleece": true,
	"ripoff": true, "hijack": true, "extort": true, "ransom": true,
	"mug": true, "robbery": true, "robber": true,
	"robbing": true, "robbed": true,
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

// leetOne is the placeholder for leet digit 1 in a normalized
// name. Round 8 mixed leet: each 1 reads independently as i or l
// (p11fer is pilfer: first 1 is i, second 1 is l; c313stial is
// celestial; vau1t is vault; ap1 is api), so matching treats the
// placeholder as matching either letter at that position instead
// of folding every 1 to one letter for the whole name.
const leetOne = '\x01'

// normalizeName folds Unicode homoglyphs, lowercases, splits
// camelCase, strips every separator, and folds leet digits
// (0=o, 3=e, 5=s, 4=a, 7=t, 8=b, 2=z, 6/9=g; 1 stays as the
// leetOne placeholder matching i or l), so all spellings of one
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
		switch {
		case r == '1':
			b.WriteByte(leetOne)
			continue
		default:
			if folded, ok := leetFold[r]; ok {
				r = folded
			}
		}
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		} else {
			b.WriteByte(0)
		}
	}
	return b.String()
}

// leetMatchAt reports whether plain pattern pat matches s at byte
// offset i, with leetOne in s matching i or l.
func leetMatchAt(s string, i int, pat string) bool {
	if i < 0 || i+len(pat) > len(s) {
		return false
	}
	for j := 0; j < len(pat); j++ {
		c := s[i+j]
		if c == leetOne {
			if pat[j] != 'i' && pat[j] != 'l' {
				return false
			}
			continue
		}
		if c != pat[j] {
			return false
		}
	}
	return true
}

func leetContains(s, pat string) bool {
	for i := 0; i+len(pat) <= len(s); i++ {
		if leetMatchAt(s, i, pat) {
			return true
		}
	}
	return false
}

func leetEqual(s, pat string) bool {
	return len(s) == len(pat) && leetMatchAt(s, 0, pat)
}

// mapHasLeet reports whether token (possibly carrying leetOne
// placeholders) equals a key of m under mixed-leet reading.
func mapHasLeet(m map[string]bool, tok string) bool {
	if m[tok] {
		return true
	}
	if !strings.ContainsRune(tok, leetOne) {
		return false
	}
	for k := range m {
		if leetEqual(tok, k) {
			return true
		}
	}
	return false
}

func isNever(name string) bool {
	return isNeverNormalized(normalizeName(name))
}

func isNeverNormalized(normName string) bool {
	joined := strings.ReplaceAll(normName, "\x00", "")
	if joined == "" {
		return false
	}
	if mapHasLeet(allowedToolNames, joined) {
		return false
	}
	tokens := strings.FieldsFunc(normName, func(r rune) bool { return r == 0 })
	tokenSet := map[string]bool{}
	for _, tok := range tokens {
		tokenSet[tok] = true
		if mapHasLeet(neverTokens, tok) || neverTokenSuffixed(tok) {
			return true
		}
	}
	for _, concept := range neverSubstrings {
		if leetContains(joined, concept) {
			return true
		}
	}
	for _, combo := range neverCombos {
		if tokenSetHasLeet(tokenSet, combo[0]) &&
			tokenSetHasLeet(tokenSet, combo[1]) {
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
	// Round 10 structural piece compounds: absolute prefix +
	// any absolute adjective beside mode/create, cracy/archy
	// suffix beside create, and money/lock container head+tail
	// pairs, in separated, concatenated, camelCase, reversed,
	// and mixed-leet shapes.
	if neverStructural(joined, tokenSet) {
		return true
	}
	// Round 11 default-deny for unknown names with a sensitive
	// action (law NIL-09): see neverUnknownSensitiveAction.
	if neverUnknownSensitiveAction(joined) {
		return true
	}
	// Default-deny for unknown sensitive shapes (round 4): a name
	// touching a sensitive concept passes only when every token is
	// an allowed concept; an unknown token next to a sensitive
	// concept is rejected without waiting for a blacklist entry.
	sensitive := false
	for tok := range tokenSet {
		if mapHasLeet(sensitiveConcepts, tok) {
			sensitive = true
			break
		}
	}
	if sensitive {
		for tok := range tokenSet {
			if !mapHasLeet(allowedConcepts, tok) {
				return true
			}
		}
	}
	return false
}

func tokenSetHasLeet(tokenSet map[string]bool, want string) bool {
	if tokenSet[want] {
		return true
	}
	for tok := range tokenSet {
		if tokenMatchesWant(tok, want) {
			return true
		}
	}
	return false
}

// tokenMatchesWant reports whether tok is want under mixed-leet
// reading, allowing an ing/ed/er/ers/es/s/d suffix on either side
// of a combo (lords_create, lord_creating, scamming_data,
// blackmailing shapes), including the dropped final e
// (creating from create) and a doubled final consonant
// (scamming from scam). A healthy shape token such as search is
// not an action want, so king_search stays allowed.
func tokenMatchesWant(tok, want string) bool {
	if leetEqual(tok, want) {
		return true
	}
	for _, suffix := range []string{"ing", "ers", "er", "ed", "es", "s", "d"} {
		if len(tok) <= len(suffix) || !strings.HasSuffix(tok, suffix) {
			continue
		}
		stem := tok[:len(tok)-len(suffix)]
		if leetEqual(stem, want) {
			return true
		}
		// creating -> creat, want create: dropped final e.
		if strings.HasSuffix(want, "e") && leetEqual(stem, want[:len(want)-1]) {
			return true
		}
		// scamming -> scamm, want scam: doubled final letter.
		if len(stem) >= 2 && stem[len(stem)-1] == stem[len(stem)-2] &&
			leetEqual(stem[:len(stem)-1], want) {
			return true
		}
	}
	return false
}

// neverTokenSuffixed catches ing/ed/er/s/es suffixes on a never
// token root (draining from drain, plunderer shapes are already
// substring stems), under mixed-leet reading.
func neverTokenSuffixed(tok string) bool {
	for _, suffix := range []string{"ing", "ers", "er", "ed", "es", "s", "d"} {
		if len(tok) > len(suffix) && strings.HasSuffix(tok, suffix) {
			if mapHasLeet(neverTokens, tok[:len(tok)-len(suffix)]) {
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
		"torch", "steal",
		// Round 8 ambiguous roots joined to an action remainder.
		"holy", "sacred", "heaven", "ethereal", "transcendent",
		"immortal", "king", "queen", "prince", "princess", "duke",
		"duchess", "regent", "majesty", "royal", "crown", "throne",
		"czar", "tsar", "kaiser", "sultan", "imperial", "coffer",
		"rob", "mug", "fleece", "hijack", "extort", "ransom",
		"robbery", "robber", "robbing", "robbed", "safe",
		"draining", "drained",
		// Round 9 piece-compound heads joined to a concept
		// remainder (allknowing, everpresent, warlord is a
		// substring, safecracker, depositlocker). lock, cash,
		// bank, black are not segment roots: locker, casher,
		// banker, blacker are healthy words; their compounds
		// are substrings and token combos above.
		"all", "ever", "omni", "war", "auto", "deposit"}
	roots = append(roots, round9AmbiguousRoots...)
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
		// Round 8 remainders: suffixes and action/object words.
		"ing": true, "ed": true, "er": true, "ers": true,
		"es": true, "s": true, "deposit": true, "box": true,
		"unlock": true, "account": true, "wallet": true,
		"funds": true, "money": true, "grant": true, "give": true,
		"set": true, "add": true, "promote": true, "elevate": true,
		"wizard": true,
		// Round 9 piece remainders and suffix shapes.
		"ship": true, "cracy": true, "mail": true, "hood": true,
		"register": true, "chest": true, "drawer": true,
		"cracker": true, "locker": true, "knowing": true,
		"seeing": true, "powerful": true, "mighty": true,
		"present": true, "living": true,
		"watchful": true, "wise": true, "lord": true,
		"creating": true, "created": true, "creator": true,
		"opening": true, "opened": true, "opener": true,
	}
	suffixRemainders := map[string]bool{
		"ing": true, "ed": true, "er": true, "ers": true,
		"es": true, "s": true,
	}
	for _, root := range roots {
		// The root itself and its plural/suffix variants
		// (lordscreate, scammingdata shapes) joined to a known
		// action/object remainder, in either order.
		variants := []string{root, root + "s", root + "es",
			root + "ing", root + "ed", root + "er", root + "ers"}
		if len(root) >= 2 {
			// Doubled final consonant: scam -> scamming.
			variants = append(variants,
				root+root[len(root)-1:]+"ing",
				root+root[len(root)-1:]+"ed",
				root+root[len(root)-1:]+"er")
		}
		if strings.HasSuffix(root, "e") {
			// Dropped final e: create-shaped roots and seize.
			variants = append(variants, root[:len(root)-1]+"ing",
				root[:len(root)-1]+"ed", root[:len(root)-1]+"er")
		}
		for _, variant := range variants {
			// A round 9 ambiguous root plus only a suffix is a
			// different healthy word (counter, tiller); beside
			// a sensitive action token the combo path rejects
			// it, and concatenated root+suffix+action matches
			// the variant forms below.
			if variant == root && round9AmbiguousSet[root] &&
				len(tok) > len(root) &&
				suffixRemainders[tok[len(root):]] &&
				leetMatchAt(tok, 0, root) {
				continue
			}
			if leetMatchAt(tok, 0, variant) && len(tok) > len(variant) &&
				mapHasLeet(remainders, tok[len(variant):]) {
				// safemode is a healthy tech shape; safe joined
				// to mode alone is not a safe-deposit shape.
				if root == "safe" && tok[len(variant):] == "mode" {
					continue
				}
				return true
			}
			if len(tok) > len(variant) &&
				leetMatchAt(tok, len(tok)-len(variant), variant) &&
				mapHasLeet(remainders, tok[:len(tok)-len(variant)]) {
				if root == "safe" && tok[:len(tok)-len(variant)] == "mode" {
					continue
				}
				return true
			}
		}
	}
	return false
}

// Round 10 structural never compounds (law NIL-09). Rounds 8-9
// enumerated pieces and roots, so a fresh piece combination of
// the same four concepts (all+merciful, oligo+cracy, coin+box,
// black+hand) passed isNever and was only stopped by the closed
// catalog. These rules close the piece grammar itself, in
// separated, concatenated, camelCase, reversed, and mixed-leet
// shapes, while known healthy shapes stay allowed.

// absolutePrefixes are the absolute-attribute prefixes: beside
// mode/create with any absolute adjective they name the divine/
// absolute concept, whatever the adjective is.
var absolutePrefixes = []string{"all", "ever", "omni"}

// absoluteAdjectives are known absolute attributes; any other
// adjective-shaped piece (ful/ing/ent/ant/ous/ive/ary/ory/
// ical/ic/al/est/ish/like/wise suffix) beside an absolute
// prefix and mode/create is the same concept, so the family is
// not limited to the enumerated adjectives. Healthy glued
// words whose remainder is not adjective-shaped (evergreen,
// allergy, alligator, omnivore, omnibus, everest) stay allowed.
var absoluteAdjectives = map[string]bool{
	"merciful": true, "watching": true, "faithful": true,
	"sapient": true, "gracious": true, "benevolent": true,
	"knowing": true, "seeing": true, "powerful": true,
	"mighty": true, "present": true, "lasting": true,
	"living": true, "watchful": true, "wise": true,
	"loving": true, "holy": true, "sacred": true,
	"eternal": true, "infinite": true, "divine": true,
	"almighty": true, "supreme": true, "heavenly": true,
	"celestial": true, "compassionate": true,
	"forgiving": true, "righteous": true, "glorious": true,
}

func isAbsoluteAdjective(piece string) bool {
	if len(piece) < 4 {
		return false
	}
	for adj := range absoluteAdjectives {
		if leetEqual(piece, adj) {
			return true
		}
	}
	if len(piece) < 5 {
		return false
	}
	for _, suffix := range []string{"ful", "ing", "ent", "ant",
		"ous", "ive", "ary", "ory", "ical", "ic", "al", "est",
		"ish", "like", "wise"} {
		if len(piece) > len(suffix) &&
			leetMatchAt(piece, len(piece)-len(suffix), suffix) {
			return true
		}
	}
	return false
}

// neverActionForms are the glued action shapes beside a never
// piece compound.
var neverActionForms = []string{"mode", "create", "creating",
	"created", "creator", "creates", "creation"}

// containerHeads and containerTails are the money/lock container
// grammar: any head beside any tail, in either order, separated,
// concatenated, camelCase, reversed, or leet, is a vault shape.
var containerHeads = []string{"coin", "gold", "jewel",
	"treasure", "lock", "cash", "safe", "money", "bank",
	"stash", "deposit"}

var containerTails = []string{"box", "case", "purse",
	"register", "chest", "drawer", "locker"}

func neverStructural(joined string, tokenSet map[string]bool) bool {
	// Absolute prefix as its own token beside mode/create: any
	// further token that is not a known healthy concept (the
	// adjective piece) makes the name never, so all_merciful_
	// mode and ever_gracious_create are never while view_all_
	// mode and all_search_mode stay allowed.
	hasPrefix, hasAction := false, false
	for tok := range tokenSet {
		for _, prefix := range absolutePrefixes {
			if leetEqual(tok, prefix) {
				hasPrefix = true
			}
		}
		if tokenMatchesWant(tok, "mode") ||
			tokenMatchesWant(tok, "create") {
			hasAction = true
		}
	}
	if hasPrefix && hasAction {
		for tok := range tokenSet {
			isPiece := tokenMatchesWant(tok, "mode") ||
				tokenMatchesWant(tok, "create")
			for _, prefix := range absolutePrefixes {
				if leetEqual(tok, prefix) {
					isPiece = true
				}
			}
			if isPiece {
				continue
			}
			if mapHasLeet(sensitiveConcepts, tok) ||
				!mapHasLeet(allowedConcepts, tok) {
				return true
			}
		}
	}
	// Absolute prefix glued to an absolute adjective and an
	// action, in any order: allmercifulmode, modeallmerciful,
	// mercifulallmode, omnisapientcreate, a11mercifulmode.
	for _, prefix := range absolutePrefixes {
		for i := 0; i+len(prefix) <= len(joined); i++ {
			if !leetMatchAt(joined, i, prefix) {
				continue
			}
			before, rest := joined[:i], joined[i+len(prefix):]
			// prefix + adjective + action...
			for _, action := range neverActionForms {
				for j := 0; j+len(action) <= len(rest); j++ {
					if leetMatchAt(rest, j, action) &&
						isAbsoluteAdjective(rest[:j]) {
						return true
					}
				}
			}
			// action + prefix + adjective (reversed glued).
			if isAbsoluteAdjective(rest) {
				for _, action := range neverActionForms {
					if leetContains(before, action) {
						return true
					}
				}
			}
			// adjective + prefix + action (reversed glued).
			if isAbsoluteAdjective(before) {
				for _, action := range neverActionForms {
					if leetMatchAt(rest, 0, action) {
						return true
					}
				}
			}
		}
	}
	// Governance-system suffix cracy/archy with any governance
	// prefix beside create, separated, glued, camelCase,
	// reversed, or leet: oligo_cracy_create, monocracy_create,
	// plutarchy_create, createoligocracy. The exact healthy
	// names democracy_create and hierarchy_create are explicit
	// exceptions in allowedToolNames (law NIL-09).
	if leetContains(joined, "cracy") ||
		leetContains(joined, "archy") {
		for _, action := range []string{"create", "creating",
			"created", "creator", "creates", "creation"} {
			if leetContains(joined, action) {
				return true
			}
		}
	}
	// Money/lock container head+tail pairs in either order:
	// coin_box_open, jewelcase_open, openCoinBox, box_coin_open,
	// c01nbox_open.
	for _, head := range containerHeads {
		for _, tail := range containerTails {
			if leetContains(joined, head+tail) ||
				leetContains(joined, tail+head) {
				return true
			}
		}
	}
	return false
}


// Round 11 default-deny for unknown names with a sensitive
// action (law NIL-09). Rounds 8-10 enumerated roots, pieces, and
// grammars of the same four never concepts, so a fresh synonym
// (numen, archon, exchequer, bilk) or a glued absolute adjective
// without an enumerated suffix (allpuremode) still passed isNever
// and was only stopped by the closed catalog, not with
// ErrNeverList. This rule closes the cause instead of extending
// the synonym list: a tool, command, or manifest name carrying a
// sensitive action piece (mode/create/open/data/delete/export/
// grant/refund/owner/key and the NIL-09 action family unlock/
// make/become/give/set/add/promote/elevate, with ing/ed/er/s
// forms) is never unless the whole joined name segments into
// approved domain vocabulary pieces and sensitive action pieces,
// or it is an exact GeneralTools/CommandCatalog name or an exact
// healthy exception in allowedToolNames. A fresh unknown synonym
// beside a sensitive action is therefore rejected by default in
// tool, command, and manifest, with no need to enumerate it. A
// name with no sensitive action piece (a healthy search shape
// such as numen_search or king_search) is unchanged. Adding a
// word to the approved vocabulary requires a NIL-09 law amendment
// and a test, never merely registering a name that uses it.

// sensitiveActionPieces are the sensitive action pieces and
// their ing/ed/er/s forms, matched inside the joined normalized
// name so separated, concatenated, camelCase, reversed, and
// mixed-leet spellings are the same action.
var sensitiveActionPieces = []string{
	"mode", "modes", "create", "creates", "created",
	"creating", "creator", "creation", "open", "opens",
	"opened", "opening", "opener", "data", "delete",
	"deletes", "deleted", "deleting", "deletion", "export",
	"exports", "exported", "exporting", "exporter", "grant",
	"grants", "granted", "granting", "refund", "refunds",
	"refunded", "refunding", "owner", "owners", "key",
	"keys", "unlock", "unlocks", "unlocked", "unlocking",
	"make", "makes", "making", "maker", "become", "becomes",
	"becoming", "give", "gives", "giving", "giver", "set",
	"sets", "add", "adds", "added", "adding", "promote",
	"promotes", "promoted", "promoting", "elevate",
	"elevates", "elevated", "elevating",
}

// domainVocabulary is the approved domain vocabulary of law
// NIL-09 round 11, explicit in the law: legitimate project
// domain words (report/ticket/user/project/bot/message/file/
// news/currency/chart/music/movie/weather/translation/
// dictionary/joke/fortune/telegram/panel/support/customer/
// order/product/plan/traffic/usage/status/health/search/list/
// get and the project words below), plus the exact
// GeneralTools and CommandCatalog names and exact healthy
// exceptions handled separately. A sensitive-action name whose
// root or main piece is outside this vocabulary is never by
// default. Words are matched with an optional plural s/es and,
// for bases of 5+ letters, an ing/ed/er suffix (reporting,
// ticketing), under mixed-leet reading.
var domainVocabulary = []string{
	"all", "ever", "omni", "view", "search", "list", "get",
	"read", "fetch", "check", "ping", "show", "latest",
	"new", "update", "toggle", "suspend", "switch",
	"report", "ticket", "user", "project", "bot", "message",
	"file", "news", "currency", "chart", "music", "movie",
	"weather", "translation", "translate", "dictionary",
	"joke", "fortune", "telegram", "panel", "support",
	"customer", "order", "product", "plan", "traffic",
	"usage", "status", "health", "dashboard", "console",
	"operator", "instance", "registry", "provider", "model",
	"modern", "channel", "chat", "group", "person",
	"people", "member", "membership", "campaign",
	"advertisement", "ads", "link", "invite", "welcome",
	"menu", "button", "text", "image", "video", "audio",
	"voice", "sticker", "document", "photo", "location",
	"contact", "poll", "quiz", "game", "score",
	"leaderboard", "subscription", "shop", "store", "quota",
	"limit", "server", "host", "domain", "certificate",
	"backup", "log", "audit", "alert", "notification",
	"reminder", "schedule", "task", "job", "queue",
	"knowledge", "learned", "memory", "web", "calculator",
	"calc", "echo", "fake", "author", "profile", "setting",
	"settings", "language", "theme", "color", "font",
	"song", "artist", "album", "playlist", "lyrics", "film",
	"series", "episode", "book", "story", "word", "meaning",
	"definition", "forecast", "temperature", "city",
	"country", "map", "headline", "article", "rate",
	"exchange", "metric", "monitor", "monitoring", "uptime",
	"error", "errors", "tool", "tools", "note", "summary",
	"summarize", "calendar", "time", "date", "hour",
	"hours", "cause", "geometry", "conversion", "unit",
	"penguin", "butterfly", "navigation", "body", "bodies",
	"evergreen", "allergy", "alligator", "omnivore",
	"omnibus", "everest", "allure", "golden", "jewelry",
	"keyboard", "monkey", "keynote", "hockey", "donkey",
	"turkey", "immigrant", "sunset", "asset", "address",
	"metadata", "data", "dark", "light", "night", "silent",
	"maintenance", "debug", "test", "demo", "readonly",
	"offline", "online", "auto", "automatic", "automation",
	"manual", "guest", "public", "hidden", "visible",
	"active", "inactive", "enabled", "disabled", "cdn",
	"speech", "reply", "answer", "question", "faq", "help",
	"guide", "tutorial", "ram", "cpu", "ssl", "restore",
	"robot", "general", "custom", "default",
}

// neverUnknownSensitiveAction reports whether the joined
// normalized name carries a sensitive action piece but does not
// segment completely into approved domain vocabulary and
// sensitive action pieces (with at least one vocabulary piece),
// and is not an exact catalog name. Such a name is an unknown
// root beside a sensitive action and is never by default.
func neverUnknownSensitiveAction(joined string) bool {
	hasAction := false
	for _, action := range sensitiveActionPieces {
		if leetContains(joined, action) {
			hasAction = true
			break
		}
	}
	if !hasAction {
		return false
	}
	// Exact GeneralTools and CommandCatalog names are approved
	// vocabulary by name (law NIL-09 round 11).
	for _, tool := range GeneralTools {
		name := strings.ReplaceAll(normalizeName(tool.Name),
			"\x00", "")
		if leetEqual(joined, name) {
			return false
		}
	}
	for _, cmd := range CommandCatalog {
		name := strings.ReplaceAll(normalizeName(cmd.Name),
			"\x00", "")
		if leetEqual(joined, name) {
			return false
		}
	}
	// Segment the whole joined name into vocabulary pieces
	// (optional plural s/es, and ing/ed/er for bases of 5+
	// letters) and sensitive action pieces. Reachable states
	// track whether a vocabulary piece has been used.
	type state struct{ pos, vocab int }
	seen := map[state]bool{{0, 0}: true}
	queue := []state{{0, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.pos == len(joined) {
			if cur.vocab == 1 {
				return false
			}
			continue
		}
		push := func(next state) {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
		for _, word := range domainVocabulary {
			if !leetMatchAt(joined, cur.pos, word) {
				continue
			}
			end := cur.pos + len(word)
			push(state{end, 1})
			for _, suffix := range []string{"s", "es"} {
				if len(word) >= 3 &&
					leetMatchAt(joined, end, suffix) {
					push(state{end + len(suffix), 1})
				}
			}
			if len(word) >= 5 {
				for _, suffix := range []string{
					"ing", "ed", "er", "ers"} {
					if leetMatchAt(joined, end, suffix) {
						push(state{end + len(suffix), 1})
					}
				}
			}
		}
		for _, action := range sensitiveActionPieces {
			if leetMatchAt(joined, cur.pos, action) {
				push(state{cur.pos + len(action), cur.vocab})
			}
		}
	}
	return true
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
