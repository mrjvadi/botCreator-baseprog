package nilagent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// TelegramChannel is the general Telegram conversation channel: one
// separate bot per project, token from that project's credential
// (sealed, never shared). In the local transfer this is a simulator:
// no real token, no network. Projects that keep their own bot use the
// chat contract instead; both paths reach one core and one catalog.
type TelegramChannel struct {
	ProjectID string
	hasToken  bool // token itself is sealed in the provider store
}

type TelegramSimulator struct {
	mu        sync.Mutex
	channels  map[string]*TelegramChannel
	tokenOf   map[string]string    // project+instance -> token hash
	ownerOf   map[string]string    // token hash -> project+instance
	delivered map[string][2]string // project+instance+message id -> {text, sent} (redelivery dedup)
	Sent      []string             // "project: text" records for tests
	svc       *Service
}

func NewTelegramSimulator(svc *Service) *TelegramSimulator {
	return &TelegramSimulator{channels: map[string]*TelegramChannel{},
		tokenOf: map[string]string{}, ownerOf: map[string]string{},
		delivered: map[string][2]string{}, svc: svc}
}

// RegisterBot binds a project own bot token (sealed write-only). One
// token belongs to exactly one project+instance: registering the same
// token for another project is rejected. The claim is atomic: check,
// sealed store, and ownership record happen under one lock, so two
// concurrent registrations of one token for two projects have
// exactly one winner (round 3). Explicit admin scope is required.
func (t *TelegramSimulator) RegisterBot(id Identity, token string) error {
	if !id.Has(ScopeAdmin) {
		return ErrForbidden
	}
	if token == "" {
		return ErrBadRequest
	}
	if _, err := t.svc.project(id); err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	ownerKey := key(id.ProjectID, id.InstanceID)
	t.mu.Lock()
	defer t.mu.Unlock()
	if owner, taken := t.ownerOf[hash]; taken && owner != ownerKey {
		return wrapSentinel(ErrForbidden, "bot token already belongs to another project")
	}
	if _, err := t.svc.providers.PutProvider(id, Provider{
		Name: "telegram-bot", Kind: "telegram", BaseURL: "simulator://telegram",
	}, token); err != nil {
		return err
	}
	if old := t.tokenOf[ownerKey]; old != "" && old != hash {
		delete(t.ownerOf, old)
	}
	t.tokenOf[ownerKey] = hash
	t.ownerOf[hash] = ownerKey
	t.channels[ownerKey] = &TelegramChannel{ProjectID: id.ProjectID, hasToken: true}
	return nil
}

// HandleMessage simulates one incoming Telegram message with project
// context in the header, untruncated text, English digits. The
// idempotency key comes from the Telegram message id, never the text:
// a repeated text with a new message id executes, and a redelivery of
// the same message id does not execute or count twice. A written
// command without an explicit project never executes, and change or
// sensitive commands need the external confirmation proof here too.
func (t *TelegramSimulator) HandleMessage(ctx context.Context, id Identity, messageID, text, confirmProof string, inGroup bool) (string, error) {
	if messageID == "" {
		return "", wrapSentinel(ErrBadRequest, "telegram message id required")
	}
	if _, err := t.svc.project(id); err != nil {
		// Round 6: a fabricated instance is not a valid identity on
		// the telegram path either, before any channel/dedup lookup.
		return "", err
	}
	t.mu.Lock()
	_, ok := t.channels[key(id.ProjectID, id.InstanceID)]
	t.mu.Unlock()
	if !ok {
		return "", ErrForbidden
	}
	// Redelivery dedup: the same message id returns the already-sent
	// reply without re-executing and without sending again, so Sent
	// stays fixed (round 3). Chat idempotency is the second layer.
	deliveryKey := key(id.ProjectID, id.InstanceID, messageID)
	t.mu.Lock()
	if prev, dup := t.delivered[deliveryKey]; dup {
		t.mu.Unlock()
		if prev[0] != text {
			return "", wrapSentinel(ErrVersion, "telegram message id reused with different text")
		}
		return prev[1], nil
	}
	t.mu.Unlock()
	var msg string
	if strings.HasPrefix(text, "/cmd ") {
		name := strings.TrimSpace(strings.TrimPrefix(text, "/cmd "))
		out, err := t.svc.RunCommand(id, name, "", confirmProof, inGroup)
		if err != nil {
			return "", err
		}
		msg = "[" + id.ProjectID + "] " + out
	} else {
		reply, err := t.svc.Chat(ctx, id, ChatRequest{
			RequestID: "tg-" + messageID, Text: text,
			IdempotencyKey: "tg-" + messageID,
		})
		if err != nil {
			return "", err
		}
		msg = "[" + id.ProjectID + "] " + reply.Text
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if prev, dup := t.delivered[deliveryKey]; dup {
		// Concurrent redelivery won the send race: do not send twice.
		if prev[0] != text {
			return "", wrapSentinel(ErrVersion, "telegram message id reused with different text")
		}
		return prev[1], nil
	}
	t.delivered[deliveryKey] = [2]string{text, msg}
	t.Sent = append(t.Sent, id.ProjectID+": "+msg)
	return msg, nil
}

// MonitorSource is one project's read-only monitoring broker. The
// project stays the source of truth; nil stores no status table and
// makes no judgement, it only reads and shows data age / "unknown".
// Alert delivery through nil is a later stage after shadow equality;
// the daily report here is shadow-only.
type MonitorSource struct {
	ProjectID string
	Read      func() (status string, errors []string, at time.Time, ok bool)
}

// DailyShadowReport builds the code-made (never model-made) daily
// shadow report for one project.
func (s *Service) DailyShadowReport(id Identity) (string, error) {
	if !id.Has(ScopeRead) && !id.Has(ScopeAdmin) {
		return "", ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return "", err
	}
	s.mu.Lock()
	src, ok := s.monitor[id.ProjectID]
	s.mu.Unlock()
	if !ok || src.Read == nil {
		return "[" + id.ProjectID + "] status: unknown (no monitor source)", nil
	}
	status, errs, at, readOK := src.Read()
	if !readOK {
		return "[" + id.ProjectID + "] status: unknown (source did not answer)", nil
	}
	age := int64(time.Since(at).Seconds())
	return "[" + id.ProjectID + "] status: " + status +
		" errors: " + itoa(int64(len(errs))) +
		" data_age_seconds: " + itoa(age) + " (shadow report)", nil
}

func (s *Service) RegisterMonitor(src MonitorSource) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.monitor[src.ProjectID] = src
}

// CRM skeleton (this transfer only): data model with project+customer
// scope, closed tools, audit, fake-data test connection. CRM sells and
// follows up only the owner's own subscription; it is never a money
// intermediary, pricing/payment/refund stay outside, support knowledge
// is per-project and human-approved, and no real customer data enters
// until bus identity and isolation are proven (later stage).
type CRMRecord struct {
	ProjectID  string
	InstanceID string
	CustomerID string
	Kind       string // lead|ticket|subscription-followup
	Text       string
}

type crmStore struct {
	mu      sync.Mutex
	records []CRMRecord
}

func newCRMStore() *crmStore { return &crmStore{} }

// crmIdentity enforces the CRM gate: a registered project identity
// with the explicit CRM or admin scope. An unregistered or scopeless
// identity neither writes nor reads CRM.
func (s *Service) crmIdentity(id Identity) error {
	if !id.Has(ScopeCRM) && !id.Has(ScopeAdmin) {
		return ErrForbidden
	}
	_, err := s.project(id)
	return err
}

func (s *Service) CRMAdd(id Identity, rec CRMRecord) error {
	if err := s.crmIdentity(id); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "crm.write", Result: "rejected",
			Reason: "unregistered-or-no-scope", Origin: "admin"})
		return err
	}
	if rec.ProjectID != "" && rec.ProjectID != id.ProjectID {
		return ErrBodyIdentity
	}
	if rec.InstanceID != "" && rec.InstanceID != id.InstanceID {
		return ErrBodyIdentity
	}
	if rec.CustomerID == "" || rec.Kind == "" {
		return ErrBadRequest
	}
	// Injection guard: ticket text is data, never a command.
	if isNever(rec.Kind) {
		return ErrNeverList
	}
	rec.ProjectID = id.ProjectID
	rec.InstanceID = id.InstanceID
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "crm." + rec.Kind, Target: rec.CustomerID,
		Result: "started", Origin: "admin"}); err != nil {
		return err
	}
	s.crm.mu.Lock()
	s.crm.records = append(s.crm.records, rec)
	s.crm.mu.Unlock()
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "crm." + rec.Kind, Target: rec.CustomerID,
		Result: "ok", Origin: "admin"}); err != nil {
		s.crm.mu.Lock()
		s.crm.records = s.crm.records[:len(s.crm.records)-1]
		s.crm.mu.Unlock()
		return err
	}
	return nil
}

func (s *Service) CRMList(id Identity, customerID string) []CRMRecord {
	if err := s.crmIdentity(id); err != nil {
		return nil
	}
	s.crm.mu.Lock()
	defer s.crm.mu.Unlock()
	var out []CRMRecord
	for _, rec := range s.crm.records {
		if rec.ProjectID == id.ProjectID && rec.InstanceID == id.InstanceID &&
			(customerID == "" || rec.CustomerID == customerID) {
			out = append(out, rec)
		}
	}
	return out
}
