package nilagent

import (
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
	idem      map[string]ChatReply // project+idempotency key -> reply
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
		queue: newJobQueue(), model: model, idem: map[string]ChatReply{},
		crm: newCRMStore(), monitor: map[string]MonitorSource{},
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
// tools are rejected; approval records the manifest hash.
func (s *Service) PutManifest(id Identity, m Manifest, approve bool) (Manifest, error) {
	if m.ProjectID != "" && m.ProjectID != id.ProjectID {
		return Manifest{}, ErrBodyIdentity
	}
	for _, t := range m.Tools {
		if err := validateTool(t); err != nil {
			return Manifest{}, err
		}
	}
	m.ProjectID = id.ProjectID
	m.Hash = manifestHash(m)
	m.Approved = approve
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manifests[id.ProjectID] = m
	return m, nil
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
