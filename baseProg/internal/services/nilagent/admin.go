package nilagent

import (
	"context"
	"encoding/json"
)

// AdminHandle is the general nil management API for baseprog-admin
// (internal only, never opened to an external consumer): settings,
// people, groups, knowledge, learned, providers, runs, try, status,
// usage. Identity is the project credential + operator delegation;
// sensitive reads are audited. The platform panel is only an adapter
// of the official contract, never of this internal API.
func (s *Service) AdminHandle(ctx context.Context, id Identity, action string, body []byte) ([]byte, error) {
	if !id.Has(ScopeAdmin) {
		return nil, ErrForbidden
	}
	if id.InstanceID == "" {
		// Admin always targets one project+instance from the signed
		// credential/envelope, never an empty instance (round 3).
		return nil, ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return nil, err
	}
	// Round 5: a write action and try require the admin role on the
	// server, whatever HTTP method carried them; a readonly
	// operator never executes a command through GET or POST.
	if isNilAdminWriteAction(action) && id.Role != "admin" {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "admin." + action, Result: "rejected",
			Reason: "readonly-role", Origin: "admin"})
		return nil, ErrForbidden
	}
	switch action {
	case "status":
		version, hash, history, live := s.store.livePolicyState(id)
		return json.Marshal(map[string]any{"service": "nil", "project_id": id.ProjectID,
			"instance_id": id.InstanceID, "shadow": true, "sample_prompt": !live,
			"policy_version": version, "policy_hash": hash, "policy_history": history})
	case "usage":
		return json.Marshal(s.quota.Usage(Project{ProjectID: id.ProjectID}))
	case "settings.get":
		return json.Marshal(s.store.GetSettings(id))
	case "people", "groups", "knowledge", "learned":
		kind := map[string]string{"people": "person", "groups": "group",
			"knowledge": "knowledge", "learned": "learned"}[action]
		if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID, Actor: actorOf(id),
			Action: "admin.read." + action, Result: "ok", Origin: "admin"}); err != nil {
			return nil, err
		}
		return json.Marshal(s.store.ListRecords(id, kind))
	case "providers.list":
		return json.Marshal(s.providers.ListProviders(id)) // has_key only, never the key
	case "providers.put":
		var req struct {
			Provider Provider `json:"provider"`
			APIKey   string   `json:"api_key"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, ErrBadRequest
		}
		out, err := s.providers.PutProvider(id, req.Provider, req.APIKey)
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	case "runs":
		return json.Marshal(s.audit.List(id.ProjectID, id.InstanceID))
	case "try":
		var req struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, ErrBadRequest
		}
		chatID := id
		chatID.Scopes = map[string]bool{ScopeChat: true, ScopeAdmin: true}
		reply, err := s.Chat(ctx, chatID, ChatRequest{RequestID: "admin-try", Text: req.Text})
		if err != nil {
			return nil, err
		}
		return json.Marshal(reply)
	}
	return nil, ErrBadRequest
}

// isNilAdminWriteAction reports whether an admin action writes or
// executes (try runs a chat/command; providers.put stores a key).
// Read actions stay available to a readonly operator.
func isNilAdminWriteAction(action string) bool {
	switch action {
	case "try", "providers.put", "settings.put", "policy.put":
		return true
	}
	return false
}

// AuditList exposes the project+instance audit trail to its
// operator (round 4). Explicit admin scope and a registered
// project are required; a scopeless or unregistered identity reads
// nothing, and another instance's audit is never included.
func (s *Service) AuditList(id Identity) []AuditEntry {
	if !id.Has(ScopeAdmin) {
		return nil
	}
	if _, err := s.project(id); err != nil {
		return nil
	}
	return s.audit.List(id.ProjectID, id.InstanceID)
}

// Outbox exposes shadow usage reports (deduction OFF). Explicit admin
// scope and a registered project are required.
func (s *Service) Outbox(id Identity) []OutboxReport {
	if !id.Has(ScopeAdmin) {
		return nil
	}
	if _, err := s.project(id); err != nil {
		return nil
	}
	s.quota.mu.Lock()
	defer s.quota.mu.Unlock()
	return s.quota.outboxFor(id.ProjectID)
}

// EnqueueJob adds durable work, idempotent by job id.
func (s *Service) EnqueueJob(id Identity, job Job) (Job, bool, error) {
	if job.ID == "" || job.Kind == "" {
		return Job{}, false, ErrBadRequest
	}
	if !id.Has(ScopeChat) && !id.Has(ScopeAdmin) {
		return Job{}, false, ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return Job{}, false, err
	}
	job.ProjectID = id.ProjectID
	job.InstanceID = id.InstanceID
	out, created := s.queue.Enqueue(job)
	return out, created, nil
}
