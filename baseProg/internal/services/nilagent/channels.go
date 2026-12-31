package nilagent

import (
	"context"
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
	mu       sync.Mutex
	channels map[string]*TelegramChannel
	Sent     []string // "project: text" records for tests
	svc      *Service
}

func NewTelegramSimulator(svc *Service) *TelegramSimulator {
	return &TelegramSimulator{channels: map[string]*TelegramChannel{}, svc: svc}
}

// RegisterBot binds a project's own bot token (sealed write-only).
func (t *TelegramSimulator) RegisterBot(id Identity, token string) error {
	if token == "" {
		return ErrBadRequest
	}
	if _, err := t.svc.providers.PutProvider(id, Provider{
		Name: "telegram-bot", Kind: "telegram", BaseURL: "simulator://telegram",
	}, token); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.channels[id.ProjectID] = &TelegramChannel{ProjectID: id.ProjectID, hasToken: true}
	return nil
}

// HandleMessage simulates one incoming Telegram message with project
// context in the header, untruncated text, English digits. A written
// command without an explicit project never executes.
func (t *TelegramSimulator) HandleMessage(ctx context.Context, id Identity, text string, inGroup bool) (string, error) {
	t.mu.Lock()
	_, ok := t.channels[id.ProjectID]
	t.mu.Unlock()
	if !ok {
		return "", ErrForbidden
	}
	if strings.HasPrefix(text, "/cmd ") {
		name := strings.TrimSpace(strings.TrimPrefix(text, "/cmd "))
		out, err := t.svc.RunCommand(id, name, "", "", false, inGroup)
		if err != nil {
			return "", err
		}
		return "[" + id.ProjectID + "] " + out, nil
	}
	reply, err := t.svc.Chat(ctx, id, ChatRequest{
		RequestID: "tg-sim", Text: text,
		IdempotencyKey: "tg-" + id.ProjectID + "-" + text,
	})
	if err != nil {
		return "", err
	}
	msg := "[" + id.ProjectID + "] " + reply.Text
	t.mu.Lock()
	t.Sent = append(t.Sent, id.ProjectID+": "+msg)
	t.mu.Unlock()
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
	CustomerID string
	Kind       string // lead|ticket|subscription-followup
	Text       string
}

type crmStore struct {
	mu      sync.Mutex
	records []CRMRecord
}

func newCRMStore() *crmStore { return &crmStore{} }

func (s *Service) CRMAdd(id Identity, rec CRMRecord) error {
	if rec.ProjectID != "" && rec.ProjectID != id.ProjectID {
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
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, Actor: actorOf(id),
		Action: "crm." + rec.Kind, Target: rec.CustomerID, Result: "ok", Origin: "admin"}); err != nil {
		return err
	}
	s.crm.mu.Lock()
	defer s.crm.mu.Unlock()
	s.crm.records = append(s.crm.records, rec)
	return nil
}

func (s *Service) CRMList(id Identity, customerID string) []CRMRecord {
	s.crm.mu.Lock()
	defer s.crm.mu.Unlock()
	var out []CRMRecord
	for _, rec := range s.crm.records {
		if rec.ProjectID == id.ProjectID && (customerID == "" || rec.CustomerID == customerID) {
			out = append(out, rec)
		}
	}
	return out
}
