package nilagent

import (
	"sort"
	"strings"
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
	mu sync.Mutex
	// validateIdentity, set by Service.New, is the round 6
	// registered-instance gate: every identity-bearing store path
	// rejects a fabricated instance (inst-999) itself, so shared
	// knowledge, settings, and policy never reach an identity that
	// is not a registered instance of the same project.
	validateIdentity func(id Identity) error
	records          map[string]Record
	settings         map[string]Settings
	policies         map[string]Policy
	livePolicy       map[string]bool // project -> versioned owner export applied
	liveHistory      map[string][]PolicyExportRecord
}

func (s *store) valid(id Identity) bool {
	return s.validateIdentity == nil || s.validateIdentity(id) == nil
}

func newStore() *store {
	return &store{records: map[string]Record{}, settings: map[string]Settings{},
		policies: map[string]Policy{}, livePolicy: map[string]bool{},
		liveHistory: map[string][]PolicyExportRecord{}}
}

// PutRecord writes only inside the caller project+instance scope. A
// write can never create shared knowledge: Shared is forced false here
// and promotion is the separate gated PromoteShared path. Rewriting a
// record that is already shared is refused here: it would silently
// un-share and change shared content without confirmation or audit
// (LAW-BASEPROG-NIL-04 round 3). The gated UpdateSharedRecord /
// UnshareRecord service paths are the only way to change or un-share
// a shared record. An identical rewrite keeps it shared (no-op).
func (s *store) PutRecord(id Identity, rec Record) error {
	if !s.valid(id) {
		return ErrForbidden
	}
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
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key(rec.ProjectID, rec.InstanceID, rec.Kind, rec.ID)
	if cur, exists := s.records[k]; exists && cur.Shared {
		if cur.Text == rec.Text && cur.OwnerRef == rec.OwnerRef && cur.Quarantine == rec.Quarantine {
			return nil // identical rewrite: stays shared, nothing changes
		}
		return wrapSentinel(ErrForbidden, "shared record rewrite requires confirmation and audit")
	}
	rec.Shared = false
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	s.records[k] = rec
	return nil
}

// putRecordGated is the store write behind the confirmed+audited
// shared update/unshare service paths only.
func (s *store) putRecordGated(rec Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	s.records[key(rec.ProjectID, rec.InstanceID, rec.Kind, rec.ID)] = rec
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
	if !s.valid(id) {
		return nil
	}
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
	if !s.valid(id) {
		return Record{}, ErrForbidden
	}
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
	if !s.valid(id) {
		return Settings{}
	}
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
	if !s.valid(id) {
		return Settings{}, ErrForbidden
	}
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
	if !s.valid(id) {
		return Policy{Sample: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.policies[id.ProjectID]; ok {
		// The sample/live label, export hash, and history are
		// server-side only.
		p.Sample = !s.livePolicy[id.ProjectID]
		if s.livePolicy[id.ProjectID] {
			p.ExportHash = PolicyExportHash(p)
			p.History = append([]PolicyExportRecord(nil), s.liveHistory[id.ProjectID]...)
		} else {
			p.ExportHash = ""
			p.History = nil
		}
		return p
	}
	// Sample-labelled empty policy until the versioned live export.
	return Policy{ProjectID: id.ProjectID, Sample: true}
}

// livePrompt returns the owner's live policy prompt for the model
// after a versioned export is applied, and whether it is live. Before
// the export the labelled sample prompt is used and live=false.
func (s *store) livePrompt(id Identity) (string, bool) {
	if !s.valid(id) {
		return SamplePrompt, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.livePolicy[id.ProjectID] {
		return SamplePrompt, false
	}
	p := s.policies[id.ProjectID]
	var b strings.Builder
	b.WriteString(p.Rules)
	if p.LearningGuide != "" {
		b.WriteString("\n\n[learning guide]\n" + p.LearningGuide)
	}
	if p.ReviewGuide != "" {
		b.WriteString("\n\n[review guide]\n" + p.ReviewGuide)
	}
	return b.String(), true
}

// PutPolicy stores a customer policy draft. The sample label is forced
// server-side: a customer can never register sample=false, and once the
// versioned owner export is live a customer put cannot overwrite it.
func (s *store) PutPolicy(id Identity, p Policy) (Policy, error) {
	if !s.valid(id) {
		return Policy{}, ErrForbidden
	}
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
	p.ExportHash = ""
	p.History = nil
	p.Version = cur.Version + 1
	s.policies[id.ProjectID] = p
	return p, nil
}

// applyLivePolicy installs the versioned owner export; only the gated
// Service.ApplyLivePolicyExport path reaches it. The export version
// must strictly increase over the applied history: a stale or replayed
// export (same or older version) is rejected, and every applied
// export is appended to the history with its section hash.
func (s *store) applyLivePolicy(id Identity, p Policy) (Policy, error) {
	if !s.valid(id) {
		return Policy{}, ErrForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	history := s.liveHistory[id.ProjectID]
	if p.Version <= 0 {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export needs a positive version")
	}
	if len(history) > 0 && p.Version <= history[len(history)-1].Version {
		return Policy{}, wrapSentinel(ErrVersion, "stale live policy export version")
	}
	hash := PolicyExportHash(p)
	if p.ExportHash != "" && p.ExportHash != hash {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export hash mismatch")
	}
	p.ProjectID = id.ProjectID
	p.Sample = false
	p.ExportHash = hash
	s.policies[id.ProjectID] = p
	s.livePolicy[id.ProjectID] = true
	s.liveHistory[id.ProjectID] = append(history,
		PolicyExportRecord{Version: p.Version, Hash: hash, At: time.Now().UTC()})
	p.History = append([]PolicyExportRecord(nil), s.liveHistory[id.ProjectID]...)
	return p, nil
}

// livePolicyState returns version/hash/history/sample for Status.
func (s *store) livePolicyState(id Identity) (version int64, hash string, history []PolicyExportRecord, live bool) {
	if !s.valid(id) {
		return 0, "", nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	live = s.livePolicy[id.ProjectID]
	history = append([]PolicyExportRecord(nil), s.liveHistory[id.ProjectID]...)
	if live {
		p := s.policies[id.ProjectID]
		version = p.Version
		hash = PolicyExportHash(p)
	}
	return version, hash, history, live
}
