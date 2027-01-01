package busid

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Identity names. Services connect as themselves; platform is the
// core (admin subjects, key management), traffic is the usage
// reporter, admin-panel is the operations panel, creatorbot is the
// named consumer project and traffic-balance owner. An agent has no
// bus connection of its own: it is a named sub-identity of its
// owning service (see Agents) and can only act through that
// service's credential and edges.
const (
	Platform   = "platform"
	Traffic    = "traffic"
	AdminPanel = "admin-panel"
	CreatorBot = "creatorbot"
)

// Services is every service identity in the app process.
var Services = []string{
	"currency", "news", "movies", "music", "jokes", "fortune",
	"weather", "dictionary", "translation", "telegram", "cdn", "chart",
	"nil", "stt", "toolkit", "validation", "links",
}

// Identities is every bus identity that may hold a credential.
// stt holds its own identity with its code (built locally, not yet
// deployed: LAW-BASEPROG-INTERNAL-10); provisioning must add its seed
// to the app bundle before the bus starts with it.
var Identities = append([]string{Platform, Traffic, AdminPanel, CreatorBot}, Services...)

// AppIdentities is the only seed bundle the app process may mount:
// platform, traffic, and the 17 built services (incl. nil, stt and the wave-1 API services). It deliberately excludes
// admin-panel and creatorbot, so an app compromise cannot read the
// panel or consumer credential from its identity mount.
var AppIdentities = append([]string{Platform, Traffic}, Services...)

// IdentityBundle returns the seed bundle for one deployment unit.
// Provisioning writes each seed into exactly one bundle directory;
// only that bundle is mounted into the corresponding process.
func IdentityBundle(name string) ([]string, bool) {
	switch name {
	case "app":
		return append([]string(nil), AppIdentities...), true
	case AdminPanel:
		return []string{AdminPanel}, true
	case CreatorBot:
		return []string{CreatorBot}, true
	default:
		if _, _, ok := ConsumerIdentityProject(name); ok {
			return []string{name}, true // own bundle per project instance
		}
		return nil, false
	}
}

func KnownIdentity(id string) bool {
	for _, known := range Identities {
		if id == known {
			return true
		}
	}
	_, _, ok := ConsumerIdentityProject(id)
	return ok
}

// ConsumerIdentity is the bus credential identity of one project
// instance: "<project>--<instance>". Each instance holds its own
// credential seed; the plain project id is never a nil credential.
func ConsumerIdentity(projectID, instanceID string) string {
	return projectID + "--" + instanceID
}

// Consumer project registry (LAW-BASEPROG-NIL-03 rounds 2-3): a
// consumer project is registered from real config with explicit nil
// scopes and explicit instances, never by code change and never by
// sharing another project's identity. Each instance gets its own
// credential identity "<project>--<instance>", its nil contract
// edges (only the subjects its registered scopes allow), its server
// ACL, and its own credential bundle. This includes creatorbot: its
// nil scope limit from config is fixed on these edges and the ACL,
// not only in the handler, and the plain creatorbot identity (kept
// for its non-nil consumer/traffic edges) has no nil contract edge.
// The credential seed is held by that instance; the public key
// enters the bus registry and ServerConfig refuses to render
// without it.
type consumerProject struct {
	scopes    []string
	instances []string
}

var (
	dynMu       sync.RWMutex
	dynProjects = map[string]consumerProject{} // project id -> scopes+instances
)

// nilSubjectScopes maps each nil contract subject to its scope.
var nilSubjectScopes = map[string]string{
	"svc.v1.nil.chat":         "nil.chat",
	"svc.v1.nil.status":       "nil.read",
	"svc.v1.nil.usage":        "nil.read",
	"svc.v1.nil.policy.get":   "nil.read",
	"svc.v1.nil.policy.put":   "nil.policy",
	"svc.v1.nil.settings.get": "nil.read",
	"svc.v1.nil.settings.put": "nil.settings",
}

// validProjectID forbids the credential separator "--" (and
// leading/trailing hyphens) inside a project or instance id
// (round 4), so "<project>--<instance>" is unambiguous and two
// projects can never collide on one credential identity/ACL.
func validProjectID(id string) bool {
	if id == "" || len(id) > 64 || strings.Contains(id, "--") ||
		strings.HasPrefix(id, "-") || strings.HasSuffix(id, "-") {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func cleanStringSet(values []string) []string {
	seen := map[string]bool{}
	clean := []string{}
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			clean = append(clean, v)
		}
	}
	sort.Strings(clean)
	return clean
}

// RegisterConsumerProject registers one config consumer project with
// its scopes and instances. Re-registering with the same scopes and
// instances is idempotent; different scopes/instances, a missing
// instance list, or a reserved/service identity (other than
// creatorbot, whose nil registration this is) is rejected.
func RegisterConsumerProject(id string, scopes, instances []string) error {
	if !validProjectID(id) {
		return fmt.Errorf("busid: invalid consumer project id %q", id)
	}
	for _, known := range Identities {
		if id == known && id != CreatorBot {
			return fmt.Errorf("busid: consumer project %s collides with a built-in identity", id)
		}
	}
	if len(scopes) == 0 {
		return fmt.Errorf("busid: consumer project %s needs explicit scopes", id)
	}
	if len(instances) == 0 {
		return fmt.Errorf("busid: consumer project %s needs explicit instances", id)
	}
	allowed := map[string]bool{"nil.chat": true, "nil.read": true,
		"nil.policy": true, "nil.settings": true, "nil.crm": true}
	seenScope := map[string]bool{}
	for _, sc := range scopes {
		if !allowed[sc] {
			return fmt.Errorf("busid: consumer project %s scope %s is not a consumer scope", id, sc)
		}
		if seenScope[sc] {
			return fmt.Errorf("busid: consumer project %s duplicate scope %s", id, sc)
		}
		seenScope[sc] = true
	}
	seenInst := map[string]bool{}
	for _, inst := range instances {
		if !validProjectID(inst) {
			return fmt.Errorf("busid: consumer project %s instance %q invalid", id, inst)
		}
		if seenInst[inst] {
			return fmt.Errorf("busid: consumer project %s duplicate instance %q", id, inst)
		}
		seenInst[inst] = true
	}
	cleanScopes := cleanStringSet(scopes)
	cleanInstances := cleanStringSet(instances)
	dynMu.Lock()
	defer dynMu.Unlock()
	// Credential identity collision across projects (round 4):
	// one identity must never carry two projects' edge/ACL union.
	for otherID, other := range dynProjects {
		if otherID == id {
			continue
		}
		for _, inst := range cleanInstances {
			for _, otherInst := range other.instances {
				if ConsumerIdentity(id, inst) == ConsumerIdentity(otherID, otherInst) {
					return fmt.Errorf("busid: credential identity %s collides with project %s",
						ConsumerIdentity(id, inst), otherID)
				}
			}
		}
	}
	if existing, ok := dynProjects[id]; ok {
		if strings.Join(existing.scopes, ",") != strings.Join(cleanScopes, ",") ||
			strings.Join(existing.instances, ",") != strings.Join(cleanInstances, ",") {
			return fmt.Errorf("busid: consumer project %s already registered with different scopes or instances", id)
		}
		return nil
	}
	dynProjects[id] = consumerProject{scopes: cleanScopes, instances: cleanInstances}
	return nil
}

// ConsumerProjectScopes returns the registered scopes of a project.
func ConsumerProjectScopes(id string) ([]string, bool) {
	dynMu.RLock()
	defer dynMu.RUnlock()
	proj, ok := dynProjects[id]
	return append([]string(nil), proj.scopes...), ok
}

// ConsumerProjectInstances returns the registered instances of a project.
func ConsumerProjectInstances(id string) ([]string, bool) {
	dynMu.RLock()
	defer dynMu.RUnlock()
	proj, ok := dynProjects[id]
	return append([]string(nil), proj.instances...), ok
}

// ConsumerIdentityProject maps a bus credential identity back to its
// registered project+instance. Only an exact registered
// "<project>--<instance>" identity matches.
func ConsumerIdentityProject(identity string) (string, string, bool) {
	dynMu.RLock()
	defer dynMu.RUnlock()
	for projectID, proj := range dynProjects {
		for _, inst := range proj.instances {
			if ConsumerIdentity(projectID, inst) == identity {
				return projectID, inst, true
			}
		}
	}
	return "", "", false
}

// IdentitiesList is every identity that may hold a credential: the
// built-in set plus each registered consumer project instance.
func IdentitiesList() []string {
	dynMu.RLock()
	defer dynMu.RUnlock()
	out := append([]string(nil), Identities...)
	for projectID, proj := range dynProjects {
		for _, inst := range proj.instances {
			out = append(out, ConsumerIdentity(projectID, inst))
		}
	}
	sort.Strings(out)
	return out
}

func isConsumerProject(id string) bool {
	dynMu.RLock()
	defer dynMu.RUnlock()
	_, ok := dynProjects[id]
	return ok
}

// EdgesList is the full edge map including registered consumer
// project instances: each instance identity may request only the nil
// contract subjects its project's registered scopes allow, never nil
// admin or internal surfaces. The plain creatorbot identity gets no
// nil edge here or in buildEdges, so its config scope limit holds on
// the fixed edges and ACL.
func EdgesList() []Edge {
	out := append([]Edge(nil), Edges...)
	dynMu.RLock()
	defer dynMu.RUnlock()
	ids := make([]string, 0, len(dynProjects))
	for id := range dynProjects {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		proj := dynProjects[id]
		scopeSet := map[string]bool{}
		for _, sc := range proj.scopes {
			scopeSet[sc] = true
		}
		for _, inst := range proj.instances {
			identity := ConsumerIdentity(id, inst)
			for subject, scope := range nilSubjectScopes {
				if scopeSet[scope] {
					out = append(out, req(identity, "nil", subject, "medium",
						"body<=1MiB, own instance credential + registered scope + quota + traffic attribution"))
				}
			}
		}
	}
	return out
}

// Agents maps each service to its agent sub-identities. An agent
// control command (admin.trigger/pause/resume) names one of these;
// the platform rejects a service/agent pair outside this map, and an
// agent's event publication is bounded by its service's edges.
var Agents = map[string][]string{
	"currency": {
		"tgju-fetcher", "wallex-ws", "tabdeal-ws", "binance-ws",
		"kraken-ws", "nobitex-ws", "bitpin-fetcher", "alanchand-fetcher",
		"coinmarketcap-fetcher", "symbol-change-notifier",
		"usdt-peg-adjuster", "fiat-rate-adjuster", "catalog-refresh",
		"crypto-catalog-sync", "market-catalog-sync",
		"service-product-pricing", "symbol-reconciler", "history-rollup", "chart-refresher",
	},
	"news":       {"global-news-fetcher", "media-retention"},
	"movies":     {"tmdb-movies-fetcher"},
	"music":      {"musicbrainz-music-fetcher"},
	"jokes":      {"jokes-fetcher"},
	"fortune":    {"ganjoor-hafez-sync"},
	"dictionary": {"dictionary-sync"},
	"telegram":   {"price-notifier", "send-queue"},
}

// KnownAgent reports whether service/agent is a registered pair.
func KnownAgent(service, agent string) bool {
	for _, a := range Agents[service] {
		if a == agent {
			return true
		}
	}
	return false
}

// PublicEndpoints is the consumer surface per service: the only
// svc.v1 subjects a consumer identity may request, always with its
// API key, scope, quota, and traffic attribution on top.
var PublicEndpoints = map[string][]string{
	"currency":    {"symbols", "symbol", "history", "chart"},
	"news":        {"latest", "item", "search"},
	"movies":      {"latest", "upcoming", "trending", "item", "search", "changes"},
	"music":       {"latest", "release", "recording", "artist", "search", "changes", "voice-search"},
	"jokes":       {"random", "item", "search", "categories"},
	"fortune":     {"hafez", "daily", "item", "about"},
	"weather":     {"geocode", "current", "forecast", "air-quality"},
	"dictionary":  {"lookup", "search", "languages", "related"},
	"translation": {"translate", "detect", "languages"},
	// telegram send queue (LAW-BASEPROG-API-16): consumer surface
	// with exact scopes for bot-register and send.
	"telegram": {"bot-register", "bot-list", "bot-delete", "send", "status", "cancel", "usage"},
	// Wave-1 API services (LAW-BASEPROG-API-06/07/08), built
	// locally and not deployed.
	"toolkit":    {"validate", "calendar", "normalize", "number-words"},
	"validation": {"risk", "appeal", "appeal-status"},
	"links":      {"create", "list", "get", "disable", "stats", "qr", "report"},
	"cdn":        {"list", "get", "delete", "fetch-external"},
	// nil official contract (LAW-BASEPROG-NIL-02): bus only, no HTTP.
	"nil": {"chat", "status", "usage", "policy.get", "policy.put", "settings.get", "settings.put"},
	// stt has no consumer surface at all: transcribe is internal
	// (music edge only), so creatorbot gets no edge to it.
	"stt": {},
}

// InternalEndpoints is the NATS-only surface per service. Only the
// admin panel edge reaches these; no consumer identity ever does.
var InternalEndpoints = map[string][]string{
	"currency": {
		"latest", "item", "keys", "history-raw", "history-rollup",
		"providers", "quality", "symbol-create", "symbol-update",
		"symbol-delete", "symbol-get", "chart-stats", "chart-invalidate",
	},
	// nil general management API: admin-panel edge only, never consumer.
	"nil": {"admin.status", "admin.usage", "admin.settings", "admin.people",
		"admin.groups", "admin.knowledge", "admin.learned", "admin.providers",
		"admin.runs", "admin.try"},
	// stt transcribe: internal chain surface; only the music edge
	// below reaches it, never admin-panel or a consumer identity.
	"stt": {"transcribe"},
	// links abuse cut/restore: admin-panel operator edge only,
	// never a consumer identity (LAW-BASEPROG-API-08).
	"links": {"abuse-disable", "abuse-enable"},
}

// Action is what the From identity may do on the subject.
type Action string

const (
	ActionRequest Action = "request" // publish subject, subscribe inbox; To subscribes subject, publishes inbox
	ActionPublish Action = "publish" // publish subject; each Subscriber subscribes it
)

// Edge is one registered internal edge: direction, action, risk,
// and limit. This registry is the single source the server ACL is
// generated from (LAW-BASEPROG-INTERNAL-04/09/12); an edge that is
// not here does not exist, even if the bus could route it.
type Edge struct {
	From        string
	To          string // request target; empty for publish edges
	Subject     string
	Action      Action
	Subscribers []string // publish edges only
	Risk        string   // low | medium | high
	Limit       string
	// DelegationScope, when set, is the exact signed scope claim a
	// request on this edge must carry together with a non-empty
	// signed instance claim (music -> stt). Edges without it admit
	// no delegation claims at all.
	DelegationScope string
}

func req(from, to, subject, risk, limit string) Edge {
	return Edge{From: from, To: to, Subject: subject, Action: ActionRequest, Risk: risk, Limit: limit}
}
func pub(from, subject, risk, limit string, subs ...string) Edge {
	return Edge{From: from, Subject: subject, Action: ActionPublish, Subscribers: subs, Risk: risk, Limit: limit}
}

// Edges is the full internal edge map.
var Edges = buildEdges()

func buildEdges() []Edge {
	var edges []Edge
	// Admin panel -> platform core: agent control and key/config admin.
	for _, subject := range []string{"admin.trigger", "admin.pause", "admin.resume"} {
		edges = append(edges, req(AdminPanel, Platform, subject, "high",
			"body<=64KiB, timeout=4s, delegation<=60s, operator non-readonly, audit before/after, ack with paused state"))
	}
	edges = append(edges, req(AdminPanel, Platform, "admin.registry", "medium",
		"body<=1KiB, timeout=4s, operator delegation, live service/agent registry"))
	for _, subject := range []string{
		"admin.keys.list", "admin.keys.create", "admin.keys.revoke",
		"admin.keys.rotate", "admin.keys.migrate", "admin.keys.close-legacy",
		"admin.config.get",
	} {
		edges = append(edges, req(AdminPanel, Platform, subject, "high",
			"body<=64KiB, timeout=4s, delegation<=60s, audit before/after"))
	}
	// Admin panel -> currency internal surface and symbol catalog.
	for _, ep := range InternalEndpoints["currency"] {
		risk := "medium"
		if ep == "symbol-create" || ep == "symbol-update" || ep == "symbol-delete" || ep == "history-rollup" || ep == "chart-invalidate" {
			risk = "high"
		}
		edges = append(edges, req(AdminPanel, "currency", "svc.v1.currency."+ep, risk,
			"body<=1MiB, timeout=4s, write needs operator non-readonly + audit + reason"))
	}
	edges = append(edges, req(AdminPanel, "currency", "svc.v1.currency.symbols", "medium",
		"body<=1MiB, timeout=4s, operator delegation"))
	// Admin panel probes: one cheap read per probed service.
	for _, probe := range []struct{ svc, ep string }{
		{"news", "latest"}, {"movies", "latest"}, {"music", "latest"},
		{"jokes", "categories"}, {"fortune", "about"}, {"weather", "geocode"},
		{"dictionary", "languages"}, {"translation", "languages"},
		{"cdn", "list"}, {"currency", "chart"},
		{"toolkit", "normalize"}, {"links", "list"},
	} {
		edges = append(edges, req(AdminPanel, probe.svc, "svc.v1."+probe.svc+"."+probe.ep, "low",
			"body<=1KiB, timeout=4s, operator delegation"))
	}
	// Admin panel -> nil general management (internal only).
	for _, ep := range InternalEndpoints["nil"] {
		edges = append(edges, req(AdminPanel, "nil", "svc.v1.nil."+ep, "high",
			"body<=1MiB, timeout=4s, operator delegation, audit sensitive reads"))
	}
	// Admin panel -> links abuse cut/restore (write, operator only).
	for _, ep := range InternalEndpoints["links"] {
		edges = append(edges, req(AdminPanel, "links", "svc.v1.links."+ep, "high",
			"body<=64KiB, timeout=4s, write needs operator non-readonly + audit + reason"))
	}
	// Nil -> CreatorBot nilops broker: only the two fixed subjects,
	// signed delegation instead of a body Owner (LAW-BASEPROG-NIL-10).
	for _, subject := range []string{"svc.v1.nilops.run", "svc.v1.nilops.confirm"} {
		edges = append(edges, req("nil", CreatorBot, subject, "high",
			"body<=64KiB, timeout=20s, signed delegation, fixed catalog, confirm one-time"))
	}
	// Nil -> hub services as registered internal edges (no shared HTTP key).
	for _, target := range []struct{ svc, ep string }{
		{"currency", "symbol"}, {"news", "latest"}, {"translation", "translate"},
		{"weather", "current"}, {"dictionary", "lookup"},
	} {
		edges = append(edges, req("nil", target.svc, "svc.v1."+target.svc+"."+target.ep, "medium",
			"body<=64KiB, caller timeout, usage attributed once to initiating project"))
	}
	// Music -> stt central transcription (LAW-BASEPROG-INTERNAL-10,
	// LAW-BASEPROG-STT-06/07): the only edge into stt. The signed
	// delegation carries the initiating instance (key_id hash from
	// the API-key credential) and scope stt.transcribe; identity
	// never comes from the body and all-to-all stays forbidden.
	edges = append(edges, Edge{
		From: "music", To: "stt", Subject: "svc.v1.stt.transcribe",
		Action: ActionRequest, Risk: "high",
		Limit:           "body<=1MiB, audio<=716800B, duration<=180s, signed instance+scope delegation, per-instance quota reserve before transcribe, bounded queue, voice deleted after request",
		DelegationScope: "stt.transcribe",
	})
	// Chart -> currency canonical price/history (read-only chain).
	for _, ep := range []string{"symbol", "history"} {
		edges = append(edges, req("chart", "currency", "svc.v1.currency."+ep, "medium",
			"body<=64KiB, caller timeout, platform traffic bucket, no customer quota"))
	}
	// Traffic sender -> balance owner. Replies must be signed by
	// creatorbot; a forged ack/reserve is rejected by the sender.
	for _, subject := range []string{
		"traffic.v1.usage.report", "traffic.v1.usage.reserve",
		"traffic.v1.usage.settle", "traffic.v1.usage.release",
	} {
		edges = append(edges, req(Traffic, CreatorBot, subject, "high",
			"body<=64KiB, timeout=5s, signed reply required, dedup by report_id"))
	}
	// Consumer project -> public surface only, with API key on top.
	// Nil is excluded: nil contract edges exist only per registered
	// project instance with its config scopes (EdgesList), so the
	// plain creatorbot identity cannot reach nil beyond its config.
	for _, svc := range Services {
		if svc == "nil" || svc == "stt" {
			continue
		}
		for _, ep := range PublicEndpoints[svc] {
			edges = append(edges, req(CreatorBot, svc, "svc.v1."+svc+"."+ep, "medium",
				"body<=1MiB, API key + scope + quota + traffic attribution"))
		}
	}
	// Events: each service publishes only its own subjects.
	edges = append(edges,
		pub("currency", "currency.symbol.price_changed.v1", "medium",
			"signed envelope, replay-checked by subscribers", "telegram", "chart", AdminPanel, CreatorBot),
		pub("currency", "currency.provider.status_changed.v1", "medium",
			"signed envelope, operator view only", AdminPanel),
		pub("currency", "internal.currency.raw.updated", "high",
			"signed envelope, raw provider keys, never consumer-facing", "currency", AdminPanel),
		pub("currency", "internal.currency.raw.quote.updated.v1", "high",
			"signed envelope, raw provider keys, never consumer-facing", "currency", AdminPanel),
		pub("chart", "chart.image.updated.v1", "medium",
			"signed envelope, replay-checked by subscribers", AdminPanel, CreatorBot),
		pub("news", "events.news.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
		pub("movies", "events.movies.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
		pub("music", "events.music.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
		pub("jokes", "events.jokes.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
		pub("fortune", "events.fortune.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
		pub("dictionary", "events.dictionary.updated", "medium", "signed envelope", AdminPanel, CreatorBot),
	)
	return edges
}

// CanRequest reports whether identity may request subject on a
// registered edge (used by receivers after envelope verification).
func CanRequest(identity, subject string) bool {
	for _, e := range EdgesList() {
		if e.Action == ActionRequest && e.From == identity && e.Subject == subject {
			return true
		}
	}
	return false
}

// EdgeFor returns the registered request edge of identity to
// subject, if any.
func EdgeFor(identity, subject string) (Edge, bool) {
	for _, e := range EdgesList() {
		if e.Action == ActionRequest && e.From == identity && e.Subject == subject {
			return e, true
		}
	}
	return Edge{}, false
}

// CanPublish reports whether identity may publish subject.
func CanPublish(identity, subject string) bool {
	for _, e := range EdgesList() {
		if e.From == identity && e.Subject == subject {
			return true
		}
	}
	return false
}

// PublishersOf returns the identities allowed to publish subject.
func PublishersOf(subject string) []string {
	var out []string
	for _, e := range EdgesList() {
		if e.Subject == subject {
			out = append(out, e.From)
		}
	}
	sort.Strings(out)
	return out
}

// Permissions is one identity's server-side ACL.
type Permissions struct {
	Publish   []string
	Subscribe []string
}

// ACL derives every identity's publish/subscribe permissions from
// the edge map. Default deny: anything not listed is refused by
// the server. The only wildcard is the request inbox.
func ACL() map[string]Permissions {
	pub := map[string]map[string]bool{}
	sub := map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, id, subject string) {
		if m[id] == nil {
			m[id] = map[string]bool{}
		}
		m[id][subject] = true
	}
	for _, e := range EdgesList() {
		add(pub, e.From, e.Subject)
		if e.Action == ActionRequest {
			add(sub, e.From, "_INBOX.>")
			add(sub, e.To, e.Subject)
			add(pub, e.To, "_INBOX.>")
		}
		for _, s := range e.Subscribers {
			add(sub, s, e.Subject)
		}
	}
	// Each service subscribes its own endpoints (public + internal)
	// and its micro control subjects; nobody may publish $SRV.*.
	for _, svc := range Services {
		for _, ep := range PublicEndpoints[svc] {
			add(sub, svc, "svc.v1."+svc+"."+ep)
		}
		for _, ep := range InternalEndpoints[svc] {
			add(sub, svc, "svc.v1."+svc+"."+ep)
		}
		for _, verb := range []string{"PING", "INFO", "STATS"} {
			add(sub, svc, "$SRV."+verb)
			add(sub, svc, "$SRV."+verb+"."+svc)
			add(sub, svc, "$SRV."+verb+"."+svc+".*")
		}
	}
	out := map[string]Permissions{}
	for _, id := range IdentitiesList() {
		out[id] = Permissions{
			Publish:   sortedKeys(pub[id]),
			Subscribe: sortedKeys(sub[id]),
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ServerConfig renders the NATS server authorization block from the
// registry public keys and the edge ACL. No anonymous user exists:
// a client without a registered credential cannot connect at all.
// TLS listener settings are the operator's server file around this
// block (see deploy docs); this block is the identity boundary.
func ServerConfig(reg *Registry) (string, error) {
	if err := reg.Require(IdentitiesList()...); err != nil {
		return "", err
	}
	acl := ACL()
	var b strings.Builder
	b.WriteString("# Generated from the busid edge registry (LAW-BASEPROG-INTERNAL-12).\n")
	b.WriteString("# Do not edit by hand: regenerate with cmd/busacl. Public keys only.\n")
	b.WriteString("authorization {\n  users = [\n")
	for _, id := range IdentitiesList() {
		p := acl[id]
		fmt.Fprintf(&b, "    # identity: %s\n    { nkey: %s, permissions: {\n", id, reg.Keys[id])
		fmt.Fprintf(&b, "      publish: { allow: [%s] }\n", quoteList(p.Publish))
		fmt.Fprintf(&b, "      subscribe: { allow: [%s] }\n", quoteList(p.Subscribe))
		b.WriteString("    } }\n")
	}
	b.WriteString("  ]\n}\n")
	return b.String(), nil
}

func quoteList(subjects []string) string {
	quoted := make([]string, len(subjects))
	for i, s := range subjects {
		quoted[i] = quoteSubject(s)
	}
	return strings.Join(quoted, ", ")
}

func quoteSubject(s string) string { return "\"" + s + "\"" }
