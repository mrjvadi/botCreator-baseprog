package nilagent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Official bus contract subjects (LAW-BASEPROG-NIL-02). No external
// HTTP route exists until a separate court verdict.
const (
	SubjectChat        = "svc.v1.nil.chat"
	SubjectStatus      = "svc.v1.nil.status"
	SubjectUsage       = "svc.v1.nil.usage"
	SubjectPolicyGet   = "svc.v1.nil.policy.get"
	SubjectPolicyPut   = "svc.v1.nil.policy.put"
	SubjectSettingsGet = "svc.v1.nil.settings.get"
	SubjectSettingsPut = "svc.v1.nil.settings.put"
	// Nil is only a client of CreatorBot's nilops broker (two subjects).
	SubjectNilopsRun     = "svc.v1.nilops.run"
	SubjectNilopsConfirm = "svc.v1.nilops.confirm"
)

// ErrorCode maps a sentinel to the safe contract error code returned
// on the bus, so callers can distinguish confirmation, quota, and
// never-list rejections without internal text leaking.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrConfirm):
		return "confirmation_required"
	case errors.Is(err, ErrNeverList):
		return "never_list"
	case errors.Is(err, ErrQuota), errors.Is(err, ErrUnknownPlan):
		return "quota_exceeded"
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrBodyIdentity):
		return "forbidden"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrVersion):
		return "version_conflict"
	case errors.Is(err, ErrAudit):
		return "audit_unavailable"
	default:
		return "bad_request"
	}
}

var ContractSubjects = []string{
	SubjectChat, SubjectStatus, SubjectUsage,
	SubjectPolicyGet, SubjectPolicyPut, SubjectSettingsGet, SubjectSettingsPut,
}

func subjectScope(subject string) string {
	switch subject {
	case SubjectChat:
		return ScopeChat
	case SubjectStatus, SubjectUsage, SubjectPolicyGet, SubjectSettingsGet:
		return ScopeRead
	case SubjectPolicyPut:
		return ScopePolicy
	case SubjectSettingsPut:
		return ScopeSettings
	}
	return ""
}

// identityBodyFields claim an identity in the body. In an effectful
// command they are rejected outright, never trusted.
var identityBodyFields = []string{
	"project_id", "instance_id", "owner", "owner_id", "user_id",
	"customer_id", "operator", "actor", "identity", "role", "from_service",
}

func rejectBodyIdentity(body []byte) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return ErrBadRequest
	}
	for _, f := range identityBodyFields {
		if _, present := obj[f]; present {
			return ErrBodyIdentity
		}
	}
	return nil
}

// HandleBus is the bus contract handler. The caller (cmd/server) has
// already verified the signed envelope and the registered busid edge;
// identity here comes only from those claims. projectOf maps the
// credential identity to its project and scopes.
func (s *Service) HandleBus(ctx context.Context, id Identity, subject string, body []byte) ([]byte, error) {
	scope := subjectScope(subject)
	if scope == "" {
		return nil, ErrBadRequest
	}
	if id.InstanceID == "" {
		// The bus credential/envelope always carries an instance;
		// an empty instance would merge two instances into one
		// shared domain (round 3).
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
			Action: subject, Result: "rejected", Reason: "empty-instance", Origin: "bus"})
		return nil, ErrForbidden
	}
	if !id.Has(scope) {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID, Actor: actorOf(id),
			Action: subject, Result: "rejected", Reason: "scope", Origin: "bus"})
		return nil, ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: subject, Result: "rejected",
			Reason: "unregistered-or-suspended-project", Origin: "bus"})
		return nil, err
	}
	effectful := subject == SubjectChat || strings.HasSuffix(subject, ".put")
	if effectful {
		if err := rejectBodyIdentity(body); err != nil {
			_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID, Actor: actorOf(id),
				Action: subject, Result: "rejected", Reason: "body-identity", Origin: "bus"})
			return nil, err
		}
	}
	switch subject {
	case SubjectChat:
		var req ChatRequest
		var raw struct {
			RequestID      string            `json:"request_id"`
			IdempotencyKey string            `json:"idempotency_key"`
			Text           string            `json:"text"`
			ToolName       string            `json:"tool"`
			ToolArgs       map[string]string `json:"tool_args"`
			DownloadBytes  int64             `json:"download_bytes"`
			ConfirmProof   string            `json:"confirm_token"`
			InGroup        bool              `json:"in_group"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, ErrBadRequest
		}
		req = ChatRequest{RequestID: raw.RequestID, IdempotencyKey: raw.IdempotencyKey,
			Text: raw.Text, ToolName: raw.ToolName, ToolArgs: raw.ToolArgs, DownloadBytes: raw.DownloadBytes,
			ConfirmProof: raw.ConfirmProof, InGroup: raw.InGroup}
		if req.RequestID == "" {
			return nil, wrapSentinel(ErrBadRequest, "request_id required")
		}
		reply, err := s.Chat(ctx, id, req)
		if err != nil {
			return nil, err
		}
		return json.Marshal(reply)
	case SubjectStatus:
		st, err := s.Status(id)
		if err != nil {
			return nil, err
		}
		return json.Marshal(st)
	case SubjectUsage:
		u, err := s.Usage(id)
		if err != nil {
			return nil, err
		}
		return json.Marshal(u)
	case SubjectPolicyGet:
		return json.Marshal(s.store.GetPolicy(id))
	case SubjectPolicyPut:
		var p Policy
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, ErrBadRequest
		}
		out, err := s.store.PutPolicy(id, p)
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	case SubjectSettingsGet:
		return json.Marshal(s.store.GetSettings(id))
	case SubjectSettingsPut:
		var st Settings
		if err := json.Unmarshal(body, &st); err != nil {
			return nil, ErrBadRequest
		}
		out, err := s.store.PutSettings(id, st)
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	}
	return nil, ErrBadRequest
}
