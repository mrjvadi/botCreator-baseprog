// Package traffic measures real payload bytes per leg, attributes them to
// the credential owner (never to a body claim), persists every usage
// report in a durable outbox BEFORE sending, and delivers it to the
// requesting project's balance owner (CreatorBot) under a unique
// report_id so a retry can never deduct twice.
//
// LAW-BASEPROG-TRAFFIC-01..15. Direction is from baseprog's point of
// view: download = bytes into baseprog, upload = bytes out of baseprog.
// Protocol overhead (headers, TLS, TCP/IP, NATS framing, multipart
// framing) is never counted — only payload bytes actually moved,
// including partial transfers. External download (source -> baseprog)
// and delivery (baseprog -> project) are separate legs; a cache hit has
// only the delivery leg. baseprog keeps no balance of its own and
// deducts nothing: the single deduction happens in CreatorBot's shared
// account balance, keyed by report_id (source=baseprog).
//
// Reservation/report binding (LAW-BASEPROG-TRAFFIC-15, A2-P0-02): one
// operation_id is minted BEFORE the first reservation and is also the
// report_id of the operation's single report. Every reserve, settle and
// release carries that binding plus the credential owner; the report
// carries the binding and every reservation_id it settles. Deduction
// happens ONLY on the report (deduped by report_id at the receiver);
// settle/release only reconcile the hold and can never deduct, so the
// two paths can never charge twice. Repeating any of reserve-settle,
// release or report delivery has no second effect. In enforce mode a
// project report without reservation_ids is rejected before it is
// recorded or sent, and a reservation that never gets a report is
// freed by settle/release (or receiver-side expiry) with no deduction.
// Shadow mode (enforce off) records and queues only: nothing is sent
// for deduction and no customer balance is touched until the
// CreatorBot receiver is built and proven (laws/PROPAGATION.md).
package traffic

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/apikeys"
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
	ReportID string `json:"report_id"`
	// OperationID is the reservation/report binding minted before the
	// first reservation; it always equals ReportID (TRAFFIC-15).
	OperationID string `json:"operation_id"`
	// ReservationIDs lists every reservation chunk this report
	// settles. Empty only for platform traffic and shadow reports
	// recorded before enforcement; an enforce-mode project report
	// without it is rejected (report without reservation).
	ReservationIDs []string   `json:"reservation_ids,omitempty"`
	Source         string     `json:"source"` // always "baseprog"
	Owner          string     `json:"owner"`  // project/account from credential
	KeyID          string     `json:"key_id,omitempty"`
	Service        string     `json:"service"`
	Endpoint       string     `json:"endpoint"`
	Legs           []LegBytes `json:"legs"`
	DownloadBytes  int64      `json:"download_bytes"`
	UploadBytes    int64      `json:"upload_bytes"`
	RequestCount   int64      `json:"request_count"`
	Result         string     `json:"result"` // complete|partial|rejected
	OccurredAt     time.Time  `json:"occurred_at"`
	// Outbox state (baseprog side only; still sent so a receiver can log it).
	Status      string    `json:"status"` // pending|acked|dead
	Attempts    int       `json:"attempts"`
	NextRetryAt time.Time `json:"next_retry_at,omitempty"` // poison-queue backoff (A2-P1-16)
	LastError   string    `json:"last_error,omitempty"`
	AckStatus   string    `json:"ack_status,omitempty"`   // applied|duplicate
	SettleError string    `json:"settle_error,omitempty"` // settle/release failure, recorded never ignored
	UpdatedAt   time.Time `json:"updated_at"`
}

// TotalBytes is download+upload, the amount one deduction covers.
func (r Report) TotalBytes() int64 { return r.DownloadBytes + r.UploadBytes }

// Ack is the receiver's reply. Status "applied" means this delivery
// deducted; "duplicate" means the same report_id was already applied and
// nothing was deducted again. Both are success for the outbox.
type Ack struct {
	ReportID string `json:"report_id"`
	// OperationID must echo the report's binding exactly; an ack with
	// an empty or foreign report_id/operation_id is never accepted.
	OperationID   string `json:"operation_id"`
	Owner         string `json:"owner,omitempty"`
	Status        string `json:"status"` // applied|duplicate
	DeductedBytes int64  `json:"deducted_bytes"`
	BalanceBytes  int64  `json:"balance_bytes,omitempty"`
	Insufficient  bool   `json:"insufficient,omitempty"`
}

// Operation is one measured traffic-bearing operation at a real call site.
type Operation struct {
	ReportID string // optional; generated when empty. Same ID = same report.
	// OperationID is the binding minted before reserving; when set it
	// must equal ReportID (set both from Credit.Binding/ReserveBefore).
	OperationID string
	// ReservationIDs are the reservation chunks bound to this report.
	ReservationIDs []string
	Owner          string // from credential identity only
	KeyID          string
	Service        string
	Endpoint       string
	Legs           []LegBytes
	RequestCount   int64
	Result         string
	OccurredAt     time.Time
}

var (
	ErrNoOwner            = errors.New("traffic: owner identity required")
	ErrInsufficient       = errors.New("traffic: insufficient balance")
	ErrReserveUnavailable = errors.New("traffic: reserve unavailable")
	ErrReportConflict     = errors.New("traffic: report_id already exists with different content")
	// ErrBindingMismatch: operation_id/report_id/owner do not match
	// the binding a reservation or ack claims to settle.
	ErrBindingMismatch = errors.New("traffic: reservation/report binding mismatch")
	// ErrReportWithoutReservation: enforce-mode project report with
	// no reservation_ids — rejected, never recorded or sent.
	ErrReportWithoutReservation = errors.New("traffic: enforce report without reservation")
	// ErrReservationWithoutReport: settle/release of a project
	// reservation with no binding to reconcile it against.
	ErrReservationWithoutReport = errors.New("traffic: reservation without report binding")
	ErrReservedOwner            = errors.New("traffic: reserved owner bucket")
	ErrCreditOverflow           = errors.New("traffic: marked bytes exceed reserved credit")
	ErrInvalidReserveSize       = errors.New("traffic: invalid reserve size")
)

// Binding ties one operation's reservations, settle/release and its
// single report together (TRAFFIC-15). OperationID == ReportID by
// construction: the ID is minted before the first reservation, so a
// reservation can never exist without knowing its report, and the
// report can never be a second, unrelated charge. Owner always comes
// from the credential identity, never from a request body.
type Binding struct {
	OperationID string
	ReportID    string
	Owner       string
}

// NewBinding mints a fresh binding for owner.
func NewBinding(owner string) Binding {
	id := NewReportID()
	return Binding{OperationID: id, ReportID: id, Owner: strings.TrimSpace(owner)}
}

// Validate checks the binding is complete and self-consistent.
func (b Binding) Validate() error {
	if b.OperationID == "" || b.ReportID == "" || b.OperationID != b.ReportID {
		return fmt.Errorf("%w: operation_id=%q report_id=%q", ErrBindingMismatch, b.OperationID, b.ReportID)
	}
	if strings.TrimSpace(b.Owner) == "" {
		return ErrNoOwner
	}
	if b.Owner != PlatformOwner {
		if _, err := apikeys.ValidateOwner(b.Owner); err != nil {
			return fmt.Errorf("%w: %v", ErrReservedOwner, err)
		}
	}
	return nil
}

// IsReservedOwner reports whether owner is an internal bucket name a
// customer credential may never claim (platform, legacy, ...).
func IsReservedOwner(owner string) bool { return apikeys.IsReservedOwner(owner) }

// CredentialOwner maps a credential identity to its traffic owner: a
// validated project owner, or the platform bucket for legacy keys and
// any reserved/malformed owner claim. Identity comes from the
// credential only; a body claim never reaches here.
func CredentialOwner(owner string, legacy bool) string {
	if legacy {
		return PlatformOwner
	}
	if v, err := apikeys.ValidateOwner(owner); err == nil {
		return v
	}
	return PlatformOwner
}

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
	if owner != PlatformOwner {
		if _, err := apikeys.ValidateOwner(owner); err != nil {
			return Report{}, fmt.Errorf("%w: %v", ErrReservedOwner, err)
		}
	}
	// Binding: operation_id and report_id are the same ID, minted
	// before reserving. A mismatched pair is a foreign binding and
	// is rejected, never silently re-keyed (TRAFFIC-15).
	reportID := strings.TrimSpace(op.ReportID)
	operationID := strings.TrimSpace(op.OperationID)
	if reportID != "" && operationID != "" && reportID != operationID {
		return Report{}, fmt.Errorf("%w: operation_id=%q report_id=%q",
			ErrBindingMismatch, operationID, reportID)
	}
	if reportID == "" {
		reportID = operationID
	}
	if reportID == "" {
		reportID = NewReportID()
	}
	var reservationIDs []string
	seen := map[string]bool{}
	for _, id := range op.ReservationIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return Report{}, fmt.Errorf("%w: empty reservation_id", ErrBindingMismatch)
		}
		if !seen[id] {
			seen[id] = true
			reservationIDs = append(reservationIDs, id)
		}
	}
	rep := Report{
		ReportID:       reportID,
		OperationID:    reportID,
		ReservationIDs: reservationIDs,
		Source:         "baseprog",
		Owner:          owner,
		KeyID:          op.KeyID,
		Service:        op.Service,
		Endpoint:       op.Endpoint,
		RequestCount:   op.RequestCount,
		Result:         op.Result,
		OccurredAt:     op.OccurredAt,
		Status:         "pending",
		UpdatedAt:      now,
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
		a.RequestCount != b.RequestCount || len(a.Legs) != len(b.Legs) ||
		len(a.ReservationIDs) != len(b.ReservationIDs) {
		return false
	}
	// OperationID may be empty on reports stored before TRAFFIC-15;
	// when both sides carry it, it must match.
	if a.OperationID != "" && b.OperationID != "" && a.OperationID != b.OperationID {
		return false
	}
	for i := range a.Legs {
		if a.Legs[i] != b.Legs[i] {
			return false
		}
	}
	for i := range a.ReservationIDs {
		if a.ReservationIDs[i] != b.ReservationIDs[i] {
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

// Reserver is the CreatorBot-side reservation contract (TRAFFIC-12/15):
// reserve before consuming under the operation binding, settle actual
// bytes, release the unused part. Settle/release only reconcile the
// hold — they never deduct; deduction happens only on the report.
// Insufficient balance or an unavailable reserver fails closed.
type Reserver interface {
	Reserve(ctx context.Context, b Binding, bytes int64) (reservationID string, err error)
	Settle(ctx context.Context, b Binding, reservationID string, actualBytes int64) error
	Release(ctx context.Context, b Binding, reservationID string) error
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

// WithEnforce turns on the fail-closed reservation gate AND report
// delivery for deduction. Until the CreatorBot receiver (reserve,
// report dedup on report_id, traffic_ledger) is built and proven,
// enforcement stays off: shadow mode records and queues reports only,
// sends nothing for deduction, and touches no customer balance
// (TRAFFIC-12/15, laws/PROPAGATION.md pending).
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

// Record persists the report in the outbox first, then (enforce mode
// only) attempts one delivery. Platform traffic is recorded for audit
// but never sent for deduction; shadow traffic is queued, never sent.
// In enforce mode a project report without reservation_ids is
// rejected before recording (report without reservation, TRAFFIC-15).
// Re-recording the same report_id returns the stored report: if
// already acked, nothing is resent or re-deducted; if pending,
// delivery is retried with the same ID and binding. A delivery
// failure is not an error of Record — the report stays queued.
func (r *Recorder) Record(ctx context.Context, op Operation) (Report, error) {
	if r == nil || r.store == nil {
		return Report{}, errors.New("traffic: recorder not configured")
	}
	rep, err := op.toReport(r.now().UTC())
	if err != nil {
		return Report{}, err
	}
	if r.enforce && rep.Owner != PlatformOwner && len(rep.ReservationIDs) == 0 {
		return Report{}, fmt.Errorf("%w: report_id=%s owner=%s",
			ErrReportWithoutReservation, rep.ReportID, rep.Owner)
	}
	stored, created, err := r.store.Create(ctx, rep)
	if err != nil {
		return Report{}, err
	}
	if !created && !sameContent(stored, rep) {
		return stored, ErrReportConflict
	}
	if stored.Status == "acked" || stored.Owner == PlatformOwner || !r.enforce {
		return stored, nil
	}
	return r.deliver(ctx, stored), nil
}

// deliver attempts one send and persists the outcome. It never loses the
// report: failure only updates attempts/last_error, status stays pending.
// Only called in enforce mode for project reports.
// MaxDeliveryAttempts bounds retries before a report dead-letters:
// it stays stored and visible with status dead, never silently
// dropped, and never blocks the queue behind it (A2-P1-16).
const MaxDeliveryAttempts = 20

func (r *Recorder) persist(ctx context.Context, rep Report) Report {
	if err := r.store.Update(ctx, rep); err != nil {
		log.Printf("traffic: update report %s failed: %v", rep.ReportID, err)
		rep.LastError = "update failed: " + err.Error()
	}
	return rep
}

func (r *Recorder) failDelivery(ctx context.Context, rep Report) Report {
	if rep.Attempts >= MaxDeliveryAttempts {
		rep.Status = "dead"
		rep.NextRetryAt = time.Time{}
	} else if rep.Attempts >= 3 {
		// First retries are immediate; persistent failures back off
		// so a poison report cannot block the queue (A2-P1-16).
		delay := time.Duration(1<<min(rep.Attempts-3, 7)) * 30 * time.Second
		if delay > time.Hour {
			delay = time.Hour
		}
		rep.NextRetryAt = r.now().UTC().Add(delay)
	}
	return r.persist(ctx, rep)
}

func (r *Recorder) deliver(ctx context.Context, rep Report) Report {
	if r.sender == nil || !r.enforce {
		return rep
	}
	if rep.Status == "dead" || rep.Status == "acked" {
		return rep // terminal: attempts never grow past the cap
	}
	if len(rep.ReservationIDs) == 0 {
		// A queued shadow report from before enforcement has no
		// reservation to reconcile against: it is never sent as a
		// bare deduction. The attempt still counts (checkpoint 92
		// A-3): the same backoff and dead-letter cap as a failed
		// send applies, so 100 such reports cannot block the queue
		// forever; the dead record stays stored, never dropped.
		rep.Attempts++
		rep.UpdatedAt = r.now().UTC()
		rep.LastError = ErrReportWithoutReservation.Error()
		return r.failDelivery(ctx, rep)
	}
	rep.Attempts++
	ack, err := r.sender.Send(ctx, rep)
	rep.UpdatedAt = r.now().UTC()
	if err != nil {
		rep.LastError = err.Error()
		return r.failDelivery(ctx, rep)
	}
	// The ack must echo the exact binding: empty or foreign
	// report_id/operation_id/owner is never accepted (A2-P0-02).
	if ack.ReportID != rep.ReportID || ack.OperationID != rep.OperationID ||
		(ack.Owner != "" && ack.Owner != rep.Owner) {
		rep.LastError = fmt.Sprintf("ack binding mismatch: report_id=%q operation_id=%q owner=%q",
			ack.ReportID, ack.OperationID, ack.Owner)
		return r.failDelivery(ctx, rep)
	}
	// An ack is only success when it deducted exactly this report's
	// total (duplicate carries the original deducted_bytes). Applied
	// with insufficient=true or a short deduction must stay pending
	// for retry, never acked forever (TRAFFIC-14).
	if ack.Insufficient || ack.DeductedBytes != rep.TotalBytes() ||
		(ack.Status != "applied" && ack.Status != "duplicate") {
		rep.LastError = fmt.Sprintf("ack mismatch: status=%q deducted=%d want=%d insufficient=%v",
			ack.Status, ack.DeductedBytes, rep.TotalBytes(), ack.Insufficient)
		return r.failDelivery(ctx, rep)
	}
	rep.Status = "acked"
	rep.AckStatus = ack.Status
	rep.LastError = ""
	rep.NextRetryAt = time.Time{}
	return r.persist(ctx, rep)
}

// FlushPending retries queued reports (same report_ids and bindings)
// after a disconnect or restart. Shadow mode sends nothing. Returns
// how many were acked in this pass.
func (r *Recorder) FlushPending(ctx context.Context, limit int) (int, error) {
	if r == nil || r.store == nil {
		return 0, errors.New("traffic: recorder not configured")
	}
	if !r.enforce {
		return 0, nil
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
// Reserved bucket owners (platform, legacy, ...) are refused here too,
// so a forged credential owner can never read platform usage.
func (r *Recorder) Usage(ctx context.Context, owner string, limit int) ([]Report, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, ErrNoOwner
	}
	if _, err := apikeys.ValidateOwner(owner); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReservedOwner, err)
	}
	return r.store.ListByOwner(ctx, owner, limit)
}

// UsagePage is Usage with pagination and an occurred-at range
// (A2-P2-12): page totals are labelled as page totals by the caller,
// never presented as grand totals.
func (r *Recorder) UsagePage(ctx context.Context, owner string, offset, limit int, from, to time.Time) ([]Report, bool, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, false, ErrNoOwner
	}
	if _, err := apikeys.ValidateOwner(owner); err != nil {
		return nil, false, fmt.Errorf("%w: %v", ErrReservedOwner, err)
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	type ranger interface {
		ListByOwnerRange(ctx context.Context, owner string, from, to time.Time, offset, limit int) ([]Report, error)
	}
	if rs, ok := r.store.(ranger); ok {
		reps, err := rs.ListByOwnerRange(ctx, owner, from, to, offset, limit+1)
		if err != nil {
			return nil, false, err
		}
		hasMore := len(reps) > limit
		if hasMore {
			reps = reps[:limit]
		}
		return reps, hasMore, nil
	}
	reps, err := r.store.ListByOwner(ctx, owner, offset+limit+1)
	if err != nil {
		return nil, false, err
	}
	var filtered []Report
	for _, rep := range reps {
		if (!from.IsZero() && rep.OccurredAt.Before(from)) || (!to.IsZero() && rep.OccurredAt.After(to)) {
			continue
		}
		filtered = append(filtered, rep)
	}
	if offset >= len(filtered) {
		return nil, false, nil
	}
	filtered = filtered[offset:]
	hasMore := len(filtered) > limit
	if hasMore {
		filtered = filtered[:limit]
	}
	return filtered, hasMore, nil
}

// MaxReserveBytes caps one reservation chunk (A2-P1-17).
const MaxReserveBytes = 1 << 40

func validReserveSize(bytes int64) error {
	if bytes <= 0 || bytes > MaxReserveBytes {
		return fmt.Errorf("%w: %d", ErrInvalidReserveSize, bytes)
	}
	return nil
}

// ReserveBefore is the fail-closed gate for a traffic-bearing operation
// of known size (TRAFFIC-12). It mints the operation binding BEFORE
// reserving and returns it with the reservation_id, so the caller
// records the report under the same binding (TRAFFIC-15). In shadow
// mode and for the platform bucket it reserves nothing and returns
// the binding with an empty reservation_id. When enforcing, a
// missing/unavailable reserver or insufficient balance rejects the
// operation before any download or upload starts.
func (r *Recorder) ReserveBefore(ctx context.Context, owner string, bytes int64) (Binding, string, error) {
	if strings.TrimSpace(owner) == "" {
		return Binding{}, "", ErrNoOwner
	}
	b := NewBinding(CredentialOwner(owner, false))
	if owner == PlatformOwner {
		b.Owner = PlatformOwner
	}
	if r == nil || !r.enforce || b.Owner == PlatformOwner {
		// Platform/background/legacy traffic is never charged and
		// never blocked by the gate (TRAFFIC-04/14): it runs in
		// enforce mode too, it is just not sent for deduction.
		return b, "", nil
	}
	if err := b.Validate(); err != nil {
		return b, "", err
	}
	if err := validReserveSize(bytes); err != nil {
		return b, "", err
	}
	if r.reserver == nil {
		return b, "", ErrReserveUnavailable
	}
	id, err := r.reserver.Reserve(ctx, b, bytes)
	if err != nil {
		if errors.Is(err, ErrInsufficient) {
			return b, "", ErrInsufficient
		}
		return b, "", fmt.Errorf("%w: %v", ErrReserveUnavailable, err)
	}
	if strings.TrimSpace(id) == "" {
		return b, "", fmt.Errorf("%w: empty reservation_id", ErrReserveUnavailable)
	}
	return b, id, nil
}

// reserveChunk reserves one more chunk under an existing binding.
func (r *Recorder) reserveChunk(ctx context.Context, b Binding, bytes int64) (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	if err := validReserveSize(bytes); err != nil {
		return "", err
	}
	if r.reserver == nil {
		return "", ErrReserveUnavailable
	}
	id, err := r.reserver.Reserve(ctx, b, bytes)
	if err != nil {
		if errors.Is(err, ErrInsufficient) {
			return "", ErrInsufficient
		}
		return "", fmt.Errorf("%w: %v", ErrReserveUnavailable, err)
	}
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("%w: empty reservation_id", ErrReserveUnavailable)
	}
	return id, nil
}

// SettleReservation reconciles a reservation hold with actual bytes
// and releases the unused part. It never deducts: the single
// deduction is the bound report (TRAFFIC-15). Shadow/platform is a
// no-op; an enforce project settle without binding or reservation_id
// is rejected (reservation without report).
func (r *Recorder) SettleReservation(ctx context.Context, b Binding, reservationID string, actualBytes int64) error {
	if r == nil || !r.enforce || b.Owner == PlatformOwner {
		return nil
	}
	if err := b.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrReservationWithoutReport, err)
	}
	if strings.TrimSpace(reservationID) == "" {
		return ErrReservationWithoutReport
	}
	if actualBytes < 0 {
		return fmt.Errorf("%w: actual=%d", ErrInvalidReserveSize, actualBytes)
	}
	if r.reserver == nil {
		return ErrReserveUnavailable
	}
	return r.reserver.Settle(ctx, b, reservationID, actualBytes)
}

// ReleaseReservation frees a reservation whose operation never ran or
// never produced a report. It never deducts. Same binding rules as
// SettleReservation.
func (r *Recorder) ReleaseReservation(ctx context.Context, b Binding, reservationID string) error {
	if r == nil || !r.enforce || b.Owner == PlatformOwner {
		return nil
	}
	if err := b.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrReservationWithoutReport, err)
	}
	if strings.TrimSpace(reservationID) == "" {
		return ErrReservationWithoutReport
	}
	if r.reserver == nil {
		return ErrReserveUnavailable
	}
	return r.reserver.Release(ctx, b, reservationID)
}

// NoteSettleError records a settle/release failure on the stored report
// (and returns it) so a failed settle is reported and persisted, never
// silently ignored with `_ =`.
func (r *Recorder) NoteSettleError(ctx context.Context, reportID string, err error) error {
	if err == nil {
		return nil
	}
	if r != nil && r.store != nil && reportID != "" {
		if rep, ok, gerr := r.store.Get(ctx, reportID); gerr == nil && ok {
			rep.SettleError = err.Error()
			rep.UpdatedAt = r.now().UTC()
			_ = r.store.Update(ctx, rep)
		}
	}
	return err
}

// ChunkBytes is the pre-taken credit chunk for small/unknown-size
// operations (TRAFFIC-12): JSON request/response legs spend from a
// chunk reserved before the handler runs; when a leg outgrows the
// chunk a fresh chunk is reserved before more bytes move, and if that
// fails delivery stops there (fail-closed, partial bytes settled).
const ChunkBytes = 16 << 10

type creditPart struct {
	id       string
	reserved int64
	used     int64
	done     bool // settled or released successfully; never resent
}

// Credit is chunked reservation credit for one operation whose exact
// size is not known up front (public HTTP/NATS legs, file serve).
// The operation binding is minted before the first chunk, every chunk
// reserves under it, and the caller records the single report under
// the same binding with ReservationIDs() (TRAFFIC-15). Shadow mode
// and the platform bucket are unlimited and reserve nothing; enforce
// mode reserves before any byte moves.
type Credit struct {
	rec       *Recorder
	binding   Binding
	unlimited bool
	mu        sync.Mutex
	parts     []creditPart
	spent     int64
	overflow  int64 // marked beyond reserved credit (Ensure bypassed)
	closed    bool  // settle/release started: no new chunks
}

// Binding returns the operation binding minted before reserving.
func (c *Credit) Binding() Binding {
	if c == nil {
		return Binding{}
	}
	return c.binding
}

// OperationID is the binding ID; record the report with it as both
// report_id and operation_id.
func (c *Credit) OperationID() string {
	if c == nil {
		return ""
	}
	return c.binding.OperationID
}

// ReservationIDs lists every chunk reservation bound to the report.
func (c *Credit) ReservationIDs() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var ids []string
	for _, p := range c.parts {
		if p.id != "" {
			ids = append(ids, p.id)
		}
	}
	return ids
}

// NewCredit mints the binding and reserves the initial chunk (at
// least ChunkBytes, or the known size when larger) before the
// operation starts. Insufficient balance or an unavailable reserver
// rejects the operation here.
func (r *Recorder) NewCredit(ctx context.Context, owner string, initial int64) (*Credit, error) {
	if strings.TrimSpace(owner) == "" {
		return nil, ErrNoOwner
	}
	b := NewBinding(CredentialOwner(owner, false))
	if owner == PlatformOwner {
		b.Owner = PlatformOwner
	}
	c := &Credit{rec: r, binding: b}
	if r == nil || !r.enforce || b.Owner == PlatformOwner {
		c.unlimited = true
		return c, nil
	}
	if err := b.Validate(); err != nil {
		return nil, err
	}
	if initial < ChunkBytes {
		initial = ChunkBytes
	}
	id, err := r.reserveChunk(ctx, b, initial)
	if err != nil {
		return nil, err
	}
	c.parts = append(c.parts, creditPart{id: id, reserved: initial})
	return c, nil
}

func (c *Credit) remainingLocked() int64 {
	var n int64
	for _, p := range c.parts {
		n += p.reserved - p.used
	}
	return n
}

// Ensure guarantees at least n bytes of reserved credit are available
// before those bytes move, reserving a fresh chunk under the same
// binding when needed. The lock is not held across the reserve round
// trip (A2-P1-17); concurrent growers re-check after reserving.
func (c *Credit) Ensure(ctx context.Context, n int64) error {
	if c == nil || c.unlimited || n <= 0 {
		return nil
	}
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return fmt.Errorf("%w: credit already settled/released", ErrBindingMismatch)
		}
		remaining := c.remainingLocked()
		c.mu.Unlock()
		if remaining >= n {
			return nil
		}
		need := n - remaining
		if need < ChunkBytes {
			need = ChunkBytes
		}
		id, err := c.rec.reserveChunk(ctx, c.binding, need)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.parts = append(c.parts, creditPart{id: id, reserved: need})
		c.mu.Unlock()
	}
}

// Mark records n bytes actually moved against the reserved credit.
// Call Ensure first so delivery never exceeds reserved credit; bytes
// marked beyond the reservation are tracked as overflow and Settle
// reports them instead of silently under-settling (A2-P1-17).
func (c *Credit) Mark(n int64) {
	if c == nil || n <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.spent += n
	for i := range c.parts {
		if n == 0 {
			break
		}
		free := c.parts[i].reserved - c.parts[i].used
		if free <= 0 {
			continue
		}
		take := free
		if take > n {
			take = n
		}
		c.parts[i].used += take
		n -= take
	}
	if n > 0 && !c.unlimited {
		c.overflow += n
	}
}

// Consume is Ensure+Mark for a leg whose size is already known.
func (c *Credit) Consume(ctx context.Context, n int64) error {
	if err := c.Ensure(ctx, n); err != nil {
		return err
	}
	c.Mark(n)
	return nil
}

// Spent is the total bytes marked against this credit.
func (c *Credit) Spent() int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.spent
}

// Overflow is bytes marked beyond reserved credit.
func (c *Credit) Overflow() int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.overflow
}

// Settle reconciles every reservation chunk with its actual used
// bytes (unused parts are released by settle; untouched chunks are
// released). It never deducts — the bound report does. Idempotent:
// a chunk settled/released successfully is never resent, so repeating
// Settle (or Settle after Release) creates no second effect; only
// failed chunks are retried. Every failure is joined and returned.
func (c *Credit) Settle(ctx context.Context) error {
	return c.finish(ctx, true)
}

// Release frees every chunk (operation never ran / error path / no
// report will follow). Idempotent like Settle; never deducts.
func (c *Credit) Release(ctx context.Context) error {
	return c.finish(ctx, false)
}

func (c *Credit) finish(ctx context.Context, settle bool) error {
	if c == nil || c.unlimited {
		return nil
	}
	c.mu.Lock()
	c.closed = true
	type work struct {
		idx  int
		part creditPart
	}
	var todo []work
	for i, p := range c.parts {
		if !p.done {
			todo = append(todo, work{i, p})
		}
	}
	overflow := c.overflow
	c.mu.Unlock()
	var errs []error
	if settle && overflow > 0 {
		errs = append(errs, fmt.Errorf("%w: %d bytes", ErrCreditOverflow, overflow))
	}
	for _, w := range todo {
		var err error
		if settle && w.part.used > 0 {
			err = c.rec.SettleReservation(ctx, c.binding, w.part.id, w.part.used)
		} else {
			err = c.rec.ReleaseReservation(ctx, c.binding, w.part.id)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		c.mu.Lock()
		c.parts[w.idx].done = true
		c.mu.Unlock()
	}
	return errors.Join(errs...)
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
// A reserved/malformed owner in context is never trusted as a project:
// internal-chain consumption is attributed once to the initiating
// project from its credential, or to the platform bucket (TRAFFIC-04).
func OwnerFromContext(ctx context.Context) (owner, keyID string) {
	if v, ok := ctx.Value(ctxKeyOwner{}).(ownerInfo); ok && v.Owner != "" {
		if valid, err := apikeys.ValidateOwner(v.Owner); err == nil {
			return valid, v.KeyID
		}
	}
	return PlatformOwner, ""
}
