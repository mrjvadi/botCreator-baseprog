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
	if _, err := s.project(id); err != nil {
		return nil, err
	}
	switch action {
	case "status":
		return json.Marshal(map[string]any{"service": "nil", "project_id": id.ProjectID, "shadow": true})
	case "usage":
		return json.Marshal(s.quota.Usage(Project{ProjectID: id.ProjectID}))
	case "settings.get":
		return json.Marshal(s.store.GetSettings(id))
	case "people", "groups", "knowledge", "learned":
		kind := map[string]string{"people": "person", "groups": "group",
			"knowledge": "knowledge", "learned": "learned"}[action]
		if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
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
		return json.Marshal(s.audit.List(id.ProjectID))
	case "try":
		var req struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, ErrBadRequest
		}
		chatID := id
		chatID.Scopes = map[string]bool{ScopeChat: true}
		reply, err := s.Chat(ctx, chatID, ChatRequest{RequestID: "admin-try", Text: req.Text})
		if err != nil {
			return nil, err
		}
		return json.Marshal(reply)
	}
	return nil, ErrBadRequest
}

// AuditList exposes the project's audit trail to its operator.
func (s *Service) AuditList(id Identity) []AuditEntry { return s.audit.List(id.ProjectID) }

// Outbox exposes shadow usage reports (deduction OFF).
func (s *Service) Outbox(id Identity) []OutboxReport {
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
