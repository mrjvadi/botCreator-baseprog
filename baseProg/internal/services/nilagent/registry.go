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
		projects: map[string]Project{}, manifests: map[string]Manifest{},
		store: newStore(), quota: newQuotaLedger(),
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

// personalDataGate rejects knowledge that looks like personal data from
// shared promotion: owner reference, email, phone-like digit runs, or
// a telegram-style handle.
var (
	emailLike = regexp.MustCompile(`[^\s@]+@[^\s@]+\.[^\s@]+`)
	phoneLike = regexp.MustCompile(`(\+?\d[\d\s-]{7,}\d)`)
)

func personalDataGate(rec Record) error {
	if rec.OwnerRef != "" || emailLike.MatchString(rec.Text) ||
		phoneLike.MatchString(rec.Text) || strings.Contains(rec.Text, "@") {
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
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", recID, false); err != nil {
		_ = audit("rejected", "confirmation-invalid")
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", recID, false); err != nil {
		_ = audit("rejected", "origin-consent-invalid")
		return err
	}
	if err := audit("started", ""); err != nil {
		return err
	}
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", recID, true); err != nil {
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", recID, true); err != nil {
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
	exportHash := argsHash(p.Rules + "\x00" + p.LearningGuide + "\x00" + p.ReviewGuide)
	if err := s.confirms.verify(id, proof, "policy.live-export", exportHash, false); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "policy.live-export", Result: "rejected",
			Reason: "confirmation-invalid", Origin: "admin"})
		return Policy{}, err
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "policy.live-export", Result: "started", Origin: "admin"}); err != nil {
		return Policy{}, err
	}
	if err := s.confirms.verify(id, proof, "policy.live-export", exportHash, true); err != nil {
		return Policy{}, err
	}
	out := s.store.applyLivePolicy(id, p)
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
	}
	return cfgs, nil
}

// DefaultProjectConfigs is the single named consumer used when no
// registry config file is configured; a second project is added by
// config, never by code change.
func DefaultProjectConfigs() []ProjectConfig {
	return []ProjectConfig{{ProjectID: "creatorbot", Owner: "owner", Plan: "pro",
		Scopes: []string{ScopeChat, ScopeRead, ScopePolicy, ScopeSettings, ScopeCRM}}}
}

// RegisterProjectConfig registers one config project in the service.
func (s *Service) RegisterProjectConfig(c ProjectConfig) error {
	_, err := s.RegisterProject(c.ProjectID, c.Owner, c.Plan)
	if err == ErrVersion {
		return nil // already registered with the same id
	}
	return err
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

func (s *Service) findTool(id Identity, name string) (Tool, bool) {
	for _, t := range s.toolsFor(id) {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}
