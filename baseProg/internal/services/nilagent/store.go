package nilagent

import (
	"sort"
	"sync"
	"time"
)

// Record is one domain-scoped row. Every record carries project_id and
// optional instance_id; the composite key is (project, instance, kind,
// id). The production schema (migrations/0001_nil.sql) enforces the
// same with composite PK/FK and forced RLS; this in-memory store is the
// local-transfer implementation and proves isolation in tests. Scope
// filtering happens before retrieval/ranking/prompt entry, never after.
type Record struct {
	ProjectID  string
	InstanceID string
	Kind       string // memory|knowledge|learned|profile|person|group|request|reminder
	ID         string
	OwnerRef   string // channel-neutral person/conversation id
	Text       string
	Shared     bool // explicitly promoted shared knowledge (no personal data)
	Quarantine bool // legacy unclassified knowledge: invisible until classified
	CreatedAt  time.Time
}

type store struct {
	mu         sync.Mutex
	records    map[string]Record
	settings   map[string]Settings
	policies   map[string]Policy
	livePolicy map[string]bool // project -> versioned owner export applied
}

func newStore() *store {
	return &store{records: map[string]Record{}, settings: map[string]Settings{}, policies: map[string]Policy{}, livePolicy: map[string]bool{}}
}

// PutRecord writes only inside the caller project+instance scope. A
// write can never create shared knowledge: Shared is forced false here
// and promotion is the separate gated PromoteShared path.
func (s *store) PutRecord(id Identity, rec Record) error {
	if rec.ProjectID != id.ProjectID {
		return ErrForbidden
	}
	if rec.InstanceID == "" {
		rec.InstanceID = id.InstanceID
	}
	if rec.InstanceID != id.InstanceID {
		return ErrForbidden
	}
	if rec.Kind == "" || rec.ID == "" {
		return ErrBadRequest
	}
	rec.Shared = false
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	s.records[key(rec.ProjectID, rec.InstanceID, rec.Kind, rec.ID)] = rec
	return nil
}

// visibleTo is the single scope filter, applied before retrieval: same
// project AND same instance, or explicitly promoted shared knowledge.
func visibleTo(id Identity, kind string, rec Record) bool {
	if rec.Quarantine || rec.Kind != kind {
		return false
	}
	if rec.ProjectID == id.ProjectID && rec.InstanceID == id.InstanceID {
		return true
	}
	return kind == "knowledge" && rec.Shared
}

// ListRecords returns only the caller project+instance records of one
// kind, plus explicitly shared, non-quarantined knowledge.
func (s *store) ListRecords(id Identity, kind string) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, rec := range s.records {
		if visibleTo(id, kind, rec) {
			out = append(out, rec)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *store) GetRecord(id Identity, kind, recID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.records {
		if rec.ID == recID && visibleTo(id, kind, rec) {
			return rec, nil
		}
	}
	return Record{}, ErrNotFound
}

func (s *store) GetSettings(id Identity) Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.settings[key(id.ProjectID, id.InstanceID)]; ok {
		return st
	}
	return Settings{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		EnabledTools: map[string]bool{}, Language: "fa"}
}

// PutSettings is version-checked (optimistic concurrency).
func (s *store) PutSettings(id Identity, st Settings) (Settings, error) {
	if st.ProjectID != "" && st.ProjectID != id.ProjectID {
		return Settings{}, ErrBodyIdentity
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key(id.ProjectID, id.InstanceID)
	cur := s.settings[k]
	if st.Version != cur.Version {
		return Settings{}, ErrVersion
	}
	st.ProjectID, st.InstanceID = id.ProjectID, id.InstanceID
	st.Version = cur.Version + 1
	if st.EnabledTools == nil {
		st.EnabledTools = map[string]bool{}
	}
	s.settings[k] = st
	return st, nil
}

func (s *store) GetPolicy(id Identity) Policy {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.policies[id.ProjectID]; ok {
		// The sample/live label is server-side only.
		p.Sample = !s.livePolicy[id.ProjectID]
		return p
	}
	// Sample-labelled empty policy until the versioned live export.
	return Policy{ProjectID: id.ProjectID, Sample: true}
}

// PutPolicy stores a customer policy draft. The sample label is forced
// server-side: a customer can never register sample=false, and once the
// versioned owner export is live a customer put cannot overwrite it.
func (s *store) PutPolicy(id Identity, p Policy) (Policy, error) {
	if p.ProjectID != "" && p.ProjectID != id.ProjectID {
		return Policy{}, ErrBodyIdentity
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.livePolicy[id.ProjectID] {
		return Policy{}, ErrForbidden
	}
	cur := s.policies[id.ProjectID]
	if p.Version != cur.Version {
		return Policy{}, ErrVersion
	}
	p.ProjectID = id.ProjectID
	p.Sample = true
	p.Version = cur.Version + 1
	s.policies[id.ProjectID] = p
	return p, nil
}

// applyLivePolicy installs the versioned owner export; only the gated
// Service.ApplyLivePolicyExport path reaches it.
func (s *store) applyLivePolicy(id Identity, p Policy) Policy {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.policies[id.ProjectID]
	p.ProjectID = id.ProjectID
	p.Sample = false
	p.Version = cur.Version + 1
	s.policies[id.ProjectID] = p
	s.livePolicy[id.ProjectID] = true
	return p
}
