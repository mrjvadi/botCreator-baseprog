package nilagent

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Service is the nil shared agent service. One logical agent,
// project-scoped and stateful; every project connects with its own
// credential, scope, and quota.
type Service struct {
	mu        sync.Mutex
	projects  map[string]Project
	configs   map[string]ProjectConfig // registered config per project (conflict detection)
	manifests map[string]Manifest
	store     *store
	quota     *quotaLedger
	providers *providerStore
	audit     *auditLog
	queue     *jobQueue
	model     ModelClient
	confirms  *confirmVerifier
	idem      map[string]*idemCall // project+instance+key -> atomic claim
	crm       *crmStore
	monitor   map[string]MonitorSource
}

func New(model ModelClient, sealKey []byte) *Service {
	if model == nil {
		model = &FakeModel{}
	}
	return &Service{
		projects: map[string]Project{}, configs: map[string]ProjectConfig{},
		manifests: map[string]Manifest{},
		store:     newStore(), quota: newQuotaLedger(),
		providers: newProviderStore(sealKey), audit: &auditLog{},
		queue: newJobQueue(), model: model, confirms: &confirmVerifier{},
		idem: map[string]*idemCall{},
		crm:  newCRMStore(), monitor: map[string]MonitorSource{},
	}
}

// RegisterProject adds a new project: project_id, owner, plan, then its
// own credential/ACL edges, manifest approval, simulator contract
// tests, shadow quota, and staged rollout (see doc.go). Unknown plan
// is rejected; re-registering is a conflict, not a silent overwrite.
func (s *Service) RegisterProject(projectID, owner, plan string) (Project, error) {
	if !validID(projectID) || owner == "" {
		return Project{}, ErrBadRequest
	}
	if _, ok := Plans[plan]; !ok {
		return Project{}, ErrUnknownPlan
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.projects[projectID]; exists {
		return Project{}, ErrVersion
	}
	p := Project{ProjectID: projectID, Owner: owner, Plan: plan, CreatedAt: time.Now().UTC()}
	s.projects[projectID] = p
	return p, nil
}

func (s *Service) project(id Identity) (Project, error) {
	if id.InstanceID == "" {
		// Identity always carries an instance from the credential/
		// envelope; an empty instance would merge instances into one
		// shared domain and never reaches any service path (round 3).
		return Project{}, ErrForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id.ProjectID]
	if !ok {
		return Project{}, ErrForbidden
	}
	if p.Suspended {
		return Project{}, ErrForbidden
	}
	return p, nil
}

// SuspendProject is the immediate project kill switch.
func (s *Service) SuspendProject(projectID string, suspended bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.projects[projectID]; ok {
		p.Suspended = suspended
		s.projects[projectID] = p
	}
}

// PutManifest validates and stores a project manifest. Never-list
// tools are rejected by normalized concept. Approval is never a bool:
// only a one-time signed proof minted outside the agent, bound to the
// manifest hash, marks it approved; without a valid proof the manifest
// is stored unapproved and its tools do not exist for the model.
func (s *Service) PutManifest(id Identity, m Manifest, approveProof string) (Manifest, error) {
	if !id.Has(ScopeAdmin) {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "manifest.put", Result: "rejected",
			Reason: "scope", Origin: "admin"})
		return Manifest{}, ErrForbidden
	}
	if m.ProjectID != "" && m.ProjectID != id.ProjectID {
		return Manifest{}, ErrBodyIdentity
	}
	if _, err := s.project(id); err != nil {
		return Manifest{}, err
	}
	for _, t := range m.Tools {
		if err := validateTool(t); err != nil {
			return Manifest{}, err
		}
	}
	m.ProjectID = id.ProjectID
	m.Hash = manifestHash(m)
	m.Approved = false
	if approveProof != "" {
		if err := s.confirms.verify(id, approveProof, "manifest.approve", m.Hash, false); err != nil {
			_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
				Actor: actorOf(id), Action: "manifest.approve", Result: "rejected",
				Reason: "confirmation-invalid", Origin: "admin"})
			return Manifest{}, err
		}
		m.Approved = true
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "manifest.put", Target: m.Hash, Result: "ok",
		Reason: map[bool]string{true: "approved", false: "unapproved"}[m.Approved],
		Origin: "admin"}); err != nil {
		return Manifest{}, err
	}
	if approveProof != "" {
		if err := s.confirms.verify(id, approveProof, "manifest.approve", m.Hash, true); err != nil {
			return Manifest{}, err
		}
	}
	s.mu.Lock()
	s.manifests[id.ProjectID] = m
	s.mu.Unlock()
	return m, nil
}

// personalDataGate rejects knowledge that looks like personal data
// from shared promotion: owner reference, email, phone-like digit
// runs, a telegram-style handle, a person's name, or a street
// address (LAW-BASEPROG-NIL-04 round 3). Shared knowledge is general
// knowledge only; anything naming or locating a person stays private.
// The gate is deliberately fail-closed on name/address shapes.
var (
	emailLike = regexp.MustCompile(`[^\s@]+@[^\s@]+\.[^\s@]+`)
	phoneLike = regexp.MustCompile(`(\+?\d[\d\s-]{7,}\d)`)
	// "customer Ali Rezaei", "Mr. Smith", "نام: علی" style name mentions.
	nameLike  = regexp.MustCompile(`(?i:\b(customer|client|mr|mrs|ms|miss|dr)\.?)\s+\p{Lu}\p{Ll}+(\s+\p{Lu}\p{Ll}+)?`)
	nameLabel = regexp.MustCompile(`(?i)\b(name|نام|نام خانوادگی)\s*[:：]`)
	// "lives in Tehran street 12", "address: ...", "خیابان ... پلاک 12".
	addressLike = regexp.MustCompile(`(?i)(\b(lives?|living|resides?|address|postal|zip)\b|\b(street|avenue|road|alley|boulevard|st\.|ave\.)\s+\d|\d+\s+\p{L}+\s+(street|avenue|road|alley|boulevard)\b)`)
	addressFa   = regexp.MustCompile(`(خیابان|کوچه|پلاک|نشانی|آدرس|محله|شهرک)`)
	// Two consecutive capitalized words mid-sentence look like a
	// person's name (e.g. "Ali Rezaei").
	capitalName = regexp.MustCompile(`\b\p{Lu}\p{Ll}+\s+\p{Lu}\p{Ll}+\b`)
)

func personalDataGate(rec Record) error {
	text := rec.Text
	if rec.OwnerRef != "" || emailLike.MatchString(text) ||
		phoneLike.MatchString(text) || strings.Contains(text, "@") ||
		nameLike.MatchString(text) || nameLabel.MatchString(text) ||
		addressLike.MatchString(text) || addressFa.MatchString(text) ||
		capitalName.MatchString(text) {
		return wrapSentinel(ErrForbidden, "personal data cannot be promoted to shared knowledge")
	}
	return nil
}

// PromoteShared promotes one knowledge record to shared scope. It
// requires all of: the record in the caller project+instance, the
// personal-data gate, a signed external confirmation, a signed consent
// proof from the origin project, and an audit record. A write flag
// alone never shares (PutRecord forces Shared=false).
func (s *Service) PromoteShared(id Identity, recID, confirmProof, consentProof string) error {
	if !id.Has(ScopeAdmin) {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "knowledge.share", Target: recID,
			Result: "rejected", Reason: "scope", Origin: "admin"})
		return ErrForbidden
	}
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "knowledge.share", Target: recID,
			Result: result, Reason: reason, Origin: "admin"})
	}
	if _, err := s.project(id); err != nil {
		_ = audit("rejected", "unregistered-project")
		return err
	}
	rec, err := s.store.GetRecord(id, "knowledge", recID)
	if err != nil || rec.ProjectID != id.ProjectID || rec.InstanceID != id.InstanceID {
		_ = audit("rejected", "not-own-knowledge")
		return ErrNotFound
	}
	if err := personalDataGate(rec); err != nil {
		_ = audit("rejected", "personal-data-gate")
		return err
	}
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "confirmation-invalid")
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "origin-consent-invalid")
		return err
	}
	if err := audit("started", ""); err != nil {
		return err
	}
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	s.store.mu.Lock()
	k := key(rec.ProjectID, rec.InstanceID, rec.Kind, rec.ID)
	cur := s.store.records[k]
	cur.Shared = true
	s.store.records[k] = cur
	s.store.mu.Unlock()
	return audit("ok", "")
}

// UpdateSharedRecord is the only way to change a shared record:
// explicit admin scope, personal-data gate on the new content, signed
// external confirmation and origin consent bound to the new content,
// and audit before/after. The record stays shared; a plain PutRecord
// rewrite of a shared record is refused in the store.
func (s *Service) UpdateSharedRecord(id Identity, rec Record, confirmProof, consentProof string) error {
	return s.changeShared(id, rec, true, confirmProof, consentProof)
}

// UnshareRecord is the only way a record leaves shared scope:
// explicit admin scope, signed external confirmation and origin
// consent bound to the record, and audit before/after. It never
// happens silently as a side effect of a rewrite.
func (s *Service) UnshareRecord(id Identity, recID, confirmProof, consentProof string) error {
	if !id.Has(ScopeAdmin) {
		return ErrForbidden
	}
	cur, err := s.store.GetRecord(id, "knowledge", recID)
	if err != nil || cur.ProjectID != id.ProjectID || cur.InstanceID != id.InstanceID || !cur.Shared {
		return ErrNotFound
	}
	return s.changeShared(id, cur, false, confirmProof, consentProof)
}

func (s *Service) changeShared(id Identity, rec Record, stayShared bool, confirmProof, consentProof string) error {
	action := "knowledge.share.update"
	if !stayShared {
		action = "knowledge.unshare"
	}
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: action, Target: rec.ID,
			Result: result, Reason: reason, Origin: "admin"})
	}
	if !id.Has(ScopeAdmin) {
		_ = audit("rejected", "scope")
		return ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		_ = audit("rejected", "unregistered-project")
		return err
	}
	cur, err := s.store.GetRecord(id, "knowledge", rec.ID)
	if err != nil || cur.ProjectID != id.ProjectID || cur.InstanceID != id.InstanceID || !cur.Shared {
		_ = audit("rejected", "not-own-shared-knowledge")
		return ErrNotFound
	}
	rec.ProjectID = id.ProjectID
	rec.InstanceID = id.InstanceID
	rec.Kind = "knowledge"
	if stayShared {
		if err := personalDataGate(rec); err != nil {
			_ = audit("rejected", "personal-data-gate")
			return err
		}
	}
	if err := s.confirms.verify(id, confirmProof, action, SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "confirmation-invalid")
		return err
	}
	if err := s.confirms.verify(id, consentProof, action+".consent", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "origin-consent-invalid")
		return err
	}
	if err := audit("started", ""); err != nil {
		return err
	}
	if err := s.confirms.verify(id, confirmProof, action, SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	if err := s.confirms.verify(id, consentProof, action+".consent", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	rec.Shared = stayShared
	rec.CreatedAt = cur.CreatedAt
	s.store.putRecordGated(rec)
	return audit("ok", "")
}

// ApplyLivePolicyExport installs the versioned owner policy export.
// Only a signed external proof bound to the export hash can flip the
// server-side sample label to live; customer policy.put never can.
func (s *Service) ApplyLivePolicyExport(id Identity, p Policy, proof string) (Policy, error) {
	if !id.Has(ScopePolicy) && !id.Has(ScopeAdmin) {
		return Policy{}, ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return Policy{}, err
	}
	// Versioned export contract: positive strictly-increasing version,
	// non-empty owner rules, and a section hash that matches the
	// content when the export carries one. A stale or inconsistent
	// export is rejected before any proof is consumed.
	if p.Version <= 0 || strings.TrimSpace(p.Rules) == "" {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export needs version and owner rules")
	}
	if p.ExportHash != "" && p.ExportHash != PolicyExportHash(p) {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export hash mismatch")
	}
	if version, _, _, live := s.store.livePolicyState(id); live && p.Version <= version {
		return Policy{}, wrapSentinel(ErrVersion, "stale live policy export version")
	}
	if err := s.confirms.verify(id, proof, "policy.live-export", PolicyExportConfirmArgs(p), false); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "policy.live-export", Result: "rejected",
			Reason: "confirmation-invalid", Origin: "admin"})
		return Policy{}, err
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "policy.live-export", Result: "started", Origin: "admin"}); err != nil {
		return Policy{}, err
	}
	if err := s.confirms.verify(id, proof, "policy.live-export", PolicyExportConfirmArgs(p), true); err != nil {
		return Policy{}, err
	}
	out, err := s.store.applyLivePolicy(id, p)
	if err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "policy.live-export", Result: "rejected",
			Reason: "stale-or-inconsistent-export", Origin: "admin"})
		return Policy{}, err
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "policy.live-export", Result: "ok", Origin: "admin"}); err != nil {
		return Policy{}, err
	}
	return out, nil
}

// ProjectConfig is one consumer project registration from real config
// (BASEPROG_NIL_PROJECTS_FILE): project, owner, plan, and the explicit
// scopes its own credential may use. The credential itself is the
// per-project NKey seed held by that project; its public key lives in
// the bus registry and the server ACL is generated from these scopes.
type ProjectConfig struct {
	ProjectID string   `json:"project_id"`
	Owner     string   `json:"owner"`
	Plan      string   `json:"plan"`
	Scopes    []string `json:"scopes"`
	// Instances are the project's instance ids. Each instance gets
	// its own bus credential identity (project--instance) and the
	// signed envelope carries the instance; a config without
	// instances is incomplete and rejected (round 3).
	Instances []string `json:"instances"`
}

var consumerScopes = map[string]bool{
	ScopeChat: true, ScopeRead: true, ScopePolicy: true,
	ScopeSettings: true, ScopeCRM: true,
}

// ParseProjectConfigs validates the project registry config. Unknown
// plans, duplicate projects, empty scope sets, and admin scope in a
// consumer registration are rejected fail-closed.
func ParseProjectConfigs(raw []byte) ([]ProjectConfig, error) {
	var cfgs []ProjectConfig
	if err := json.Unmarshal(raw, &cfgs); err != nil {
		return nil, wrapSentinel(ErrBadRequest, "project registry config invalid")
	}
	if len(cfgs) == 0 {
		return nil, wrapSentinel(ErrBadRequest, "project registry config empty")
	}
	seen := map[string]bool{}
	for _, c := range cfgs {
		if !validID(c.ProjectID) || c.Owner == "" || seen[c.ProjectID] {
			return nil, wrapSentinel(ErrBadRequest, "project registry entry invalid or duplicate")
		}
		seen[c.ProjectID] = true
		if _, ok := Plans[c.Plan]; !ok {
			return nil, ErrUnknownPlan
		}
		if len(c.Scopes) == 0 {
			return nil, wrapSentinel(ErrBadRequest, "project %s needs explicit scopes", c.ProjectID)
		}
		for _, sc := range c.Scopes {
			if !consumerScopes[sc] {
				return nil, wrapSentinel(ErrBadRequest, "project %s scope %s not a consumer scope", c.ProjectID, sc)
			}
		}
		if len(c.Instances) == 0 {
			return nil, wrapSentinel(ErrBadRequest, "project %s needs explicit instances", c.ProjectID)
		}
		seenInst := map[string]bool{}
		for _, inst := range c.Instances {
			if !validID(inst) || seenInst[inst] {
				return nil, wrapSentinel(ErrBadRequest, "project %s instance %q invalid or duplicate", c.ProjectID, inst)
			}
			seenInst[inst] = true
		}
	}
	return cfgs, nil
}

// DefaultProjectConfigs is the single named consumer used when no
// registry config file is configured; a second project is added by
// config, never by code change.
func DefaultProjectConfigs() []ProjectConfig {
	return []ProjectConfig{{ProjectID: "creatorbot", Owner: "owner", Plan: "pro",
		Scopes:    []string{ScopeChat, ScopeRead, ScopePolicy, ScopeSettings, ScopeCRM},
		Instances: []string{"main"}}}
}

// RegisterProjectConfig registers one config project in the service.
// Re-registering the identical config is idempotent; re-registering
// with a different owner, plan, scope set, or instance set is an
// explicit conflict error with an audit record, never silently
// ignored (LAW-BASEPROG-NIL-03/08 round 3).
func (s *Service) RegisterProjectConfig(c ProjectConfig) error {
	if !validID(c.ProjectID) || c.Owner == "" {
		return ErrBadRequest
	}
	if _, ok := Plans[c.Plan]; !ok {
		return ErrUnknownPlan
	}
	if len(c.Instances) == 0 {
		return wrapSentinel(ErrBadRequest, "project %s needs explicit instances", c.ProjectID)
	}
	s.mu.Lock()
	if existing, ok := s.configs[c.ProjectID]; ok {
		same := existing.Owner == c.Owner && existing.Plan == c.Plan &&
			sameStringSet(existing.Scopes, c.Scopes) &&
			sameStringSet(existing.Instances, c.Instances)
		s.mu.Unlock()
		if same {
			return nil
		}
		_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
			Action: "project.register", Result: "rejected",
			Reason: "config-conflict", Origin: "admin"})
		return wrapSentinel(ErrVersion, "project %s already registered with different config", c.ProjectID)
	}
	if _, exists := s.projects[c.ProjectID]; exists {
		// Registered outside config (direct RegisterProject): adopting
		// it into config with a different owner/plan is a conflict.
		p := s.projects[c.ProjectID]
		if p.Owner != c.Owner || p.Plan != c.Plan {
			s.mu.Unlock()
			_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
				Action: "project.register", Result: "rejected",
				Reason: "config-conflict", Origin: "admin"})
			return wrapSentinel(ErrVersion, "project %s already registered with different config", c.ProjectID)
		}
		s.configs[c.ProjectID] = c
		s.mu.Unlock()
		return nil
	}
	s.projects[c.ProjectID] = Project{ProjectID: c.ProjectID, Owner: c.Owner,
		Plan: c.Plan, CreatedAt: time.Now().UTC()}
	s.configs[c.ProjectID] = c
	s.mu.Unlock()
	return s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
		Action: "project.register", Result: "ok", Origin: "admin"})
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := map[string]bool{}
	for _, v := range a {
		set[v] = true
	}
	for _, v := range b {
		if !set[v] {
			return false
		}
	}
	return true
}

// ProjectInstances returns the registered instance ids of a project.
func (s *Service) ProjectInstances(projectID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.configs[projectID]; ok {
		return append([]string(nil), c.Instances...)
	}
	return nil
}

// AdminProjectFromScopes resolves the admin target project only from
// signed nil.admin:<project> scopes. It never defaults to creatorbot:
// no admin scope, or several without an explicit requested project
// among them, is rejected.
func AdminProjectFromScopes(scopes map[string]bool, requested string) (string, error) {
	var projects []string
	for sc := range scopes {
		if strings.HasPrefix(sc, ScopeAdmin+":") {
			projects = append(projects, strings.TrimPrefix(sc, ScopeAdmin+":"))
		}
	}
	if requested != "" {
		for _, p := range projects {
			if p == requested {
				return p, nil
			}
		}
		return "", ErrForbidden
	}
	if len(projects) == 1 {
		return projects[0], nil
	}
	return "", ErrForbidden
}

// toolsFor returns the tools offered to the model for this project:
// enabled general tools + approved manifest tools, capped in count.
func (s *Service) toolsFor(id Identity) []Tool {
	settings := s.store.GetSettings(id)
	var out []Tool
	for _, t := range GeneralTools {
		if enabled, set := settings.EnabledTools[t.Name]; set && !enabled {
			continue
		}
		out = append(out, t)
	}
	s.mu.Lock()
	if m, ok := s.manifests[id.ProjectID]; ok && m.Approved {
		out = append(out, m.Tools...)
	}
	s.mu.Unlock()
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

// findTool returns the tool and, for a manifest tool, the full
// manifest hash the confirmation proof must be bound to ("" for a
// general catalog tool, whose definition hash still binds the proof).
func (s *Service) findTool(id Identity, name string) (Tool, string, bool) {
	for _, t := range s.toolsFor(id) {
		if t.Name == name {
			s.mu.Lock()
			defer s.mu.Unlock()
			if m, ok := s.manifests[id.ProjectID]; ok && m.Approved {
				for _, mt := range m.Tools {
					if mt.Name == name {
						return t, m.Hash, true
					}
				}
			}
			return t, "", true
		}
	}
	return Tool{}, "", false
}
