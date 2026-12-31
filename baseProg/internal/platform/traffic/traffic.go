// Package traffic measures real payload bytes per leg, attributes them to
// the credential owner (never to a body claim), persists every usage
// report in a durable outbox BEFORE sending, and delivers it to the
// requesting project's balance owner (CreatorBot) under a unique
// report_id so a retry can never deduct twice.
//
// LAW-BASEPROG-TRAFFIC-01..14. Direction is from baseprog's point of
// view: download = bytes into baseprog, upload = bytes out of baseprog.
// Protocol overhead (headers, TLS, TCP/IP, NATS framing, multipart
// framing) is never counted — only payload bytes actually moved,
// including partial transfers. External download (source -> baseprog)
// and delivery (baseprog -> project) are separate legs; a cache hit has
// only the delivery leg. baseprog keeps no balance of its own and
// deducts nothing: the single deduction happens in CreatorBot's shared
// account balance, keyed by report_id (source=baseprog).
package traffic

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Leg names one measured transfer leg. Each leg is counted exactly once,
// by baseprog only; the consuming project must not re-report these legs.
type Leg string

const (
	// LegRequest: project -> baseprog request payload (download bucket).
	LegRequest Leg = "request"
	// LegDelivery: baseprog -> project response/file payload (upload bucket).
	LegDelivery Leg = "delivery"
	// LegExternalDownload: external source -> baseprog (download bucket).
	LegExternalDownload Leg = "external_download"
	// LegExternalUpload: baseprog -> external destination (upload bucket).
	LegExternalUpload Leg = "external_upload"
)

// Direction returns "download" or "upload" for a leg.
func (l Leg) Direction() string {
	switch l {
	case LegRequest, LegExternalDownload:
		return "download"
	case LegDelivery, LegExternalUpload:
		return "upload"
	default:
		return ""
	}
}

// LegBytes is the measured payload of one leg of one operation.
type LegBytes struct {
	Leg   Leg   `json:"leg"`
	Bytes int64 `json:"bytes"`
}

// PlatformOwner is the bucket for platform/background traffic (agents,
// internal chains with no initiating project, legacy keys). It is never
// charged to a project and never sent for deduction.
const PlatformOwner = "platform"

// Report is one usage report: the unit CreatorBot deducts exactly once.
// ReportID is globally unique; resending the same report (same ID, same
// bytes) must return the previous result with no second deduction.
type Report struct {
	ReportID      string     `json:"report_id"`
	Source        string     `json:"source"` // always "baseprog"
	Owner         string     `json:"owner"`  // project/account from credential
	KeyID         string     `json:"key_id,omitempty"`
	Service       string     `json:"service"`
	Endpoint      string     `json:"endpoint"`
	Legs          []LegBytes `json:"legs"`
	DownloadBytes int64      `json:"download_bytes"`
	UploadBytes   int64      `json:"upload_bytes"`
	RequestCount  int64      `json:"request_count"`
	Result        string     `json:"result"` // complete|partial|rejected
	OccurredAt    time.Time  `json:"occurred_at"`
	// Outbox state (baseprog side only; still sent so a receiver can log it).
	Status    string    `json:"status"` // pending|acked
	Attempts  int       `json:"attempts"`
	LastError string    `json:"last_error,omitempty"`
	AckStatus string    `json:"ack_status,omitempty"` // applied|duplicate
	UpdatedAt time.Time `json:"updated_at"`
}

// TotalBytes is download+upload, the amount one deduction covers.
func (r Report) TotalBytes() int64 { return r.DownloadBytes + r.UploadBytes }

// Ack is the receiver's reply. Status "applied" means this delivery
// deducted; "duplicate" means the same report_id was already applied and
// nothing was deducted again. Both are success for the outbox.
type Ack struct {
	ReportID      string `json:"report_id"`
	Status        string `json:"status"` // applied|duplicate
	DeductedBytes int64  `json:"deducted_bytes"`
	BalanceBytes  int64  `json:"balance_bytes,omitempty"`
	Insufficient  bool   `json:"insufficient,omitempty"`
}

// Operation is one measured traffic-bearing operation at a real call site.
type Operation struct {
	ReportID     string // optional; generated when empty. Same ID = same report.
	Owner        string // from credential identity only
	KeyID        string
	Service      string
	Endpoint     string
	Legs         []LegBytes
	RequestCount int64
	Result       string
	OccurredAt   time.Time
}

var (
	ErrNoOwner            = errors.New("traffic: owner identity required")
	ErrInsufficient       = errors.New("traffic: insufficient balance")
	ErrReserveUnavailable = errors.New("traffic: reserve unavailable")
	ErrReportConflict     = errors.New("traffic: report_id already exists with different content")
)

// NewReportID mints a unique report id.
func NewReportID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is effectively impossible; fall back to time
		// so reporting never silently drops, uniqueness still holds via ns.
		return fmt.Sprintf("bptr_%d", time.Now().UnixNano())
	}
	return "bptr_" + hex.EncodeToString(b)
}

func (op Operation) toReport(now time.Time) (Report, error) {
	owner := strings.TrimSpace(op.Owner)
	if owner == "" {
		return Report{}, ErrNoOwner
	}
	rep := Report{
		ReportID:     op.ReportID,
		Source:       "baseprog",
		Owner:        owner,
		KeyID:        op.KeyID,
		Service:      op.Service,
		Endpoint:     op.Endpoint,
		RequestCount: op.RequestCount,
		Result:       op.Result,
		OccurredAt:   op.OccurredAt,
		Status:       "pending",
		UpdatedAt:    now,
	}
	if rep.ReportID == "" {
		rep.ReportID = NewReportID()
	}
	if rep.Result == "" {
		rep.Result = "complete"
	}
	if rep.OccurredAt.IsZero() {
		rep.OccurredAt = now
	}
	if rep.RequestCount == 0 {
		rep.RequestCount = 1
	}
	for _, lb := range op.Legs {
		if lb.Bytes < 0 {
			return Report{}, fmt.Errorf("traffic: negative bytes for leg %s", lb.Leg)
		}
		if lb.Bytes == 0 {
			continue
		}
		switch lb.Leg.Direction() {
		case "download":
			rep.DownloadBytes += lb.Bytes
		case "upload":
			rep.UploadBytes += lb.Bytes
		default:
			return Report{}, fmt.Errorf("traffic: unknown leg %q", lb.Leg)
		}
		rep.Legs = append(rep.Legs, lb)
	}
	return rep, nil
}

// sameContent reports whether two reports with the same ID carry the same
// chargeable content (outbox state excluded).
func sameContent(a, b Report) bool {
	if a.Owner != b.Owner || a.Service != b.Service || a.Endpoint != b.Endpoint ||
		a.DownloadBytes != b.DownloadBytes || a.UploadBytes != b.UploadBytes ||
		a.RequestCount != b.RequestCount || len(a.Legs) != len(b.Legs) {
		return false
	}
	for i := range a.Legs {
		if a.Legs[i] != b.Legs[i] {
			return false
		}
	}
	return true
}

// Store is the durable outbox. Create must be idempotent by report_id:
// creating an existing ID returns the stored report unchanged.
type Store interface {
	Create(ctx context.Context, rep Report) (stored Report, created bool, err error)
	Get(ctx context.Context, reportID string) (Report, bool, error)
	Update(ctx context.Context, rep Report) error
	Pending(ctx context.Context, limit int) ([]Report, error)
	// ListByOwner returns only that owner's reports, newest first.
	ListByOwner(ctx context.Context, owner string, limit int) ([]Report, error)
}

// Sender delivers one report to the balance owner and returns its ack.
// A transport error (disconnect, timeout, no subscriber) leaves the
// report pending in the outbox for retry with the same report_id.
type Sender interface {
	Send(ctx context.Context, rep Report) (Ack, error)
}

// SenderFunc adapts a function to Sender.
type SenderFunc func(ctx context.Context, rep Report) (Ack, error)

func (f SenderFunc) Send(ctx context.Context, rep Report) (Ack, error) { return f(ctx, rep) }

// Reserver is the CreatorBot-side reservation contract (TRAFFIC-12):
// reserve before consuming, settle actual bytes, release the unused part.
// Insufficient balance or an unavailable reserver fails closed.
type Reserver interface {
	Reserve(ctx context.Context, owner string, bytes int64) (reservationID string, err error)
	Settle(ctx context.Context, reservationID string, actualBytes int64) error
	Release(ctx context.Context, reservationID string) error
}

// Recorder records operations into the outbox and delivers them.
type Recorder struct {
	store    Store
	sender   Sender   // nil = queue only (shadow / receiver not wired yet)
	reserver Reserver // nil + enforce = fail closed
	enforce  bool     // false = shadow measurement, no deduction gate
	now      func() time.Time
}

type Option func(*Recorder)

func WithSender(s Sender) Option      { return func(r *Recorder) { r.sender = s } }
func WithReserver(rv Reserver) Option { return func(r *Recorder) { r.reserver = rv } }

// WithEnforce turns on the fail-closed reservation gate. Until CreatorBot
// implements reserve/settle, enforcement stays off and measurement is
// shadow-only: reports are recorded and queued, nothing is deducted from
// a customer account (TRAFFIC-12).
func WithEnforce(on bool) Option { return func(r *Recorder) { r.enforce = on } }

func NewRecorder(store Store, opts ...Option) *Recorder {
	r := &Recorder{store: store, now: time.Now}
	for _, o := range opts {
		o(r)
	}
	return r
}

// Enforcing reports whether the reservation gate is on.
func (r *Recorder) Enforcing() bool { return r != nil && r.enforce }

// Record persists the report in the outbox first, then attempts one
// delivery. Platform traffic is recorded for audit but never sent for
// deduction. Re-recording the same report_id returns the stored report:
// if already acked, the previous ack result is returned and nothing is
// resent or re-deducted; if pending, delivery is retried with the same ID.
// A delivery failure is not an error of Record — the report stays queued.
func (r *Recorder) Record(ctx context.Context, op Operation) (Report, error) {
	if r == nil || r.store == nil {
		return Report{}, errors.New("traffic: recorder not configured")
	}
	rep, err := op.toReport(r.now().UTC())
	if err != nil {
		return Report{}, err
	}
	stored, created, err := r.store.Create(ctx, rep)
	if err != nil {
		return Report{}, err
	}
	if !created && !sameContent(stored, rep) {
		return stored, ErrReportConflict
	}
	if stored.Status == "acked" || stored.Owner == PlatformOwner {
		return stored, nil
	}
	return r.deliver(ctx, stored), nil
}

// deliver attempts one send and persists the outcome. It never loses the
// report: failure only updates attempts/last_error, status stays pending.
func (r *Recorder) deliver(ctx context.Context, rep Report) Report {
	if r.sender == nil {
		return rep
	}
	rep.Attempts++
	ack, err := r.sender.Send(ctx, rep)
	rep.UpdatedAt = r.now().UTC()
	if err != nil {
		rep.LastError = err.Error()
		_ = r.store.Update(ctx, rep)
		return rep
	}
	if ack.ReportID != "" && ack.ReportID != rep.ReportID {
		rep.LastError = "ack report_id mismatch"
		_ = r.store.Update(ctx, rep)
		return rep
	}
	rep.Status = "acked"
	rep.AckStatus = ack.Status
	rep.LastError = ""
	_ = r.store.Update(ctx, rep)
	return rep
}

// FlushPending retries queued reports (same report_ids) after a
// disconnect or restart. Returns how many were acked in this pass.
func (r *Recorder) FlushPending(ctx context.Context, limit int) (int, error) {
	if r == nil || r.store == nil {
		return 0, errors.New("traffic: recorder not configured")
	}
	pending, err := r.store.Pending(ctx, limit)
	if err != nil {
		return 0, err
	}
	acked := 0
	for _, rep := range pending {
		if rep.Owner == PlatformOwner {
			continue
		}
		if out := r.deliver(ctx, rep); out.Status == "acked" {
			acked++
		}
	}
	return acked, nil
}

// Usage returns only the given owner's reports (TRAFFIC-08): a project
// can never read another project's consumption through this path, and no
// body/query filter can widen it — owner comes from the credential.
func (r *Recorder) Usage(ctx context.Context, owner string, limit int) ([]Report, error) {
	if strings.TrimSpace(owner) == "" {
		return nil, ErrNoOwner
	}
	return r.store.ListByOwner(ctx, owner, limit)
}

// ReserveBefore is the fail-closed gate for a traffic-bearing operation
// of known size (TRAFFIC-12). In shadow mode it is a no-op. When
// enforcing, a missing/unavailable reserver or insufficient balance
// rejects the operation before any download or upload starts.
func (r *Recorder) ReserveBefore(ctx context.Context, owner string, bytes int64) (string, error) {
	if r == nil || !r.enforce {
		return "", nil
	}
	if strings.TrimSpace(owner) == "" || owner == PlatformOwner {
		return "", ErrNoOwner
	}
	if r.reserver == nil {
		return "", ErrReserveUnavailable
	}
	id, err := r.reserver.Reserve(ctx, owner, bytes)
	if err != nil {
		if errors.Is(err, ErrInsufficient) {
			return "", ErrInsufficient
		}
		return "", fmt.Errorf("%w: %v", ErrReserveUnavailable, err)
	}
	return id, nil
}

// SettleReservation settles actual bytes and releases the unused part.
func (r *Recorder) SettleReservation(ctx context.Context, reservationID string, actualBytes int64) error {
	if r == nil || !r.enforce || reservationID == "" {
		return nil
	}
	if r.reserver == nil {
		return ErrReserveUnavailable
	}
	return r.reserver.Settle(ctx, reservationID, actualBytes)
}

// ReleaseReservation frees a reservation whose operation never ran.
func (r *Recorder) ReleaseReservation(ctx context.Context, reservationID string) error {
	if r == nil || !r.enforce || reservationID == "" {
		return nil
	}
	if r.reserver == nil {
		return ErrReserveUnavailable
	}
	return r.reserver.Release(ctx, reservationID)
}

// --- credential identity in context (shared by both transports) ---

type ctxKeyOwner struct{}

type ownerInfo struct {
	Owner string
	KeyID string
}

// WithOwner stamps the credential-derived owner into ctx. Transports set
// it from the resolved API key identity; handlers and internal chains
// read it from here, never from a request body, so chain consumption is
// attributed once to the initiating project (INTERNAL-05).
func WithOwner(ctx context.Context, owner, keyID string) context.Context {
	return context.WithValue(ctx, ctxKeyOwner{}, ownerInfo{Owner: owner, KeyID: keyID})
}

// OwnerFromContext returns the credential owner, or PlatformOwner when
// the chain has no initiating project (background/internal traffic).
func OwnerFromContext(ctx context.Context) (owner, keyID string) {
	if v, ok := ctx.Value(ctxKeyOwner{}).(ownerInfo); ok && v.Owner != "" {
		return v.Owner, v.KeyID
	}
	return PlatformOwner, ""
}
