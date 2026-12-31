package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// boundReceiver is a CreatorBot-side contract double implementing
// TRAFFIC-15 exactly: reserve creates a hold under the binding,
// settle/release only reconcile/free the hold (never deduct, and
// repeating them has no second effect), and deduction happens only
// on the report, deduped by report_id into a ledger. A report whose
// reservation_ids do not belong to its binding/owner is rejected.
type boundReceiver struct {
	mu        sync.Mutex
	balance   map[string]int64
	holds     map[string]boundHold // reservation_id -> hold
	ledger    map[string]Ack       // report_id -> ack (traffic_ledger)
	next      int
	deducts   int
	settles   int
	releases  int
	reports   int
	reserveN  int
	ackMutate func(*Ack)
}

type boundHold struct {
	binding Binding
	bytes   int64
	done    bool
}

func newBoundReceiver(balance int64) *boundReceiver {
	return &boundReceiver{
		balance: map[string]int64{"proj-a": balance},
		holds:   map[string]boundHold{},
		ledger:  map[string]Ack{},
	}
}

func (f *boundReceiver) availableLocked(owner string) int64 {
	avail := f.balance[owner]
	for _, h := range f.holds {
		if h.binding.Owner == owner && !h.done {
			avail -= h.bytes
		}
	}
	return avail
}

func (f *boundReceiver) Reserve(_ context.Context, b Binding, bytes int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserveN++
	if err := b.Validate(); err != nil {
		return "", err
	}
	if bytes > f.availableLocked(b.Owner) {
		return "", ErrInsufficient
	}
	f.next++
	id := fmt.Sprintf("rsv-%d", f.next)
	f.holds[id] = boundHold{binding: b, bytes: bytes}
	return id, nil
}

func (f *boundReceiver) settleRelease(b Binding, id string, settle bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	h, ok := f.holds[id]
	if !ok {
		return errors.New("unknown reservation")
	}
	if h.binding != b {
		return ErrBindingMismatch
	}
	if settle {
		f.settles++
	} else {
		f.releases++
	}
	h.done = true // repeat settle/release: hold already freed, no effect
	f.holds[id] = h
	return nil // hold only: balance never moves here
}

func (f *boundReceiver) Settle(_ context.Context, b Binding, id string, _ int64) error {
	return f.settleRelease(b, id, true)
}
func (f *boundReceiver) Release(_ context.Context, b Binding, id string) error {
	return f.settleRelease(b, id, false)
}

func (f *boundReceiver) Send(_ context.Context, rep Report) (Ack, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports++
	if ack, ok := f.ledger[rep.ReportID]; ok {
		ack.Status = "duplicate"
		return ack, nil
	}
	if rep.OperationID != rep.ReportID || len(rep.ReservationIDs) == 0 {
		return Ack{}, ErrReportWithoutReservation
	}
	for _, id := range rep.ReservationIDs {
		h, ok := f.holds[id]
		if !ok || h.binding.OperationID != rep.OperationID || h.binding.Owner != rep.Owner {
			return Ack{}, ErrBindingMismatch
		}
	}
	f.deducts++
	f.balance[rep.Owner] -= rep.TotalBytes()
	ack := Ack{ReportID: rep.ReportID, OperationID: rep.OperationID, Owner: rep.Owner,
		Status: "applied", DeductedBytes: rep.TotalBytes(), BalanceBytes: f.balance[rep.Owner]}
	f.ledger[rep.ReportID] = ack
	if f.ackMutate != nil {
		f.ackMutate(&ack)
	}
	return ack, nil
}

// A2-P0-02 / TRAFFIC-15: reserve (2 chunks) + settle + report + ack,
// with every step repeated, deducts exactly once.
func TestBindingReserveSettleReportDeductsExactlyOnce(t *testing.T) {
	ctx := context.Background()
	recv := newBoundReceiver(1 << 20)
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true),
		WithSender(recv), WithReserver(recv))
	credit, err := rec.NewCredit(ctx, "proj-a", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := credit.Consume(ctx, ChunkBytes+5000); err != nil {
		t.Fatal(err)
	}
	if len(credit.ReservationIDs()) != 2 {
		t.Fatalf("reservations=%v, want 2 chunks under one binding", credit.ReservationIDs())
	}
	op := Operation{
		ReportID: credit.OperationID(), OperationID: credit.OperationID(),
		ReservationIDs: credit.ReservationIDs(),
		Owner:          "proj-a", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: ChunkBytes + 5000}},
	}
	rep, err := rec.Record(ctx, op)
	if err != nil || rep.Status != "acked" || rep.OperationID != rep.ReportID {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
	if err := credit.Settle(ctx); err != nil {
		t.Fatal(err)
	}
	// Repeat everything: settle, release, report record, flush.
	if err := credit.Settle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := credit.Release(ctx); err != nil {
		t.Fatal(err)
	}
	dup, err := rec.Record(ctx, op)
	if err != nil || dup.Status != "acked" {
		t.Fatalf("dup=%+v err=%v", dup, err)
	}
	if acked, _ := rec.FlushPending(ctx, 10); acked != 0 {
		t.Fatalf("flush acked=%d", acked)
	}
	// Even a direct redelivery to the receiver dedups on report_id.
	ack, err := recv.Send(ctx, rep)
	if err != nil || ack.Status != "duplicate" {
		t.Fatalf("redelivery ack=%+v err=%v", ack, err)
	}
	want := int64(1<<20) - (ChunkBytes + 5000)
	if recv.balance["proj-a"] != want || recv.deducts != 1 {
		t.Fatalf("balance=%d want %d deducts=%d, want exactly one deduction",
			recv.balance["proj-a"], want, recv.deducts)
	}
	if recv.settles != 2 {
		t.Fatalf("settles sent=%d, want 2 (repeat settle never resent)", recv.settles)
	}
}

// Reservation without report: settle/release frees the hold and
// deducts nothing, however often repeated.
func TestBindingReservationWithoutReportDeductsNothing(t *testing.T) {
	ctx := context.Background()
	recv := newBoundReceiver(100000)
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true),
		WithSender(recv), WithReserver(recv))
	binding, id, err := rec.ReserveBefore(ctx, "proj-a", 40000)
	if err != nil {
		t.Fatal(err)
	}
	if recv.availableLocked("proj-a") != 60000 {
		t.Fatalf("available after reserve=%d", recv.availableLocked("proj-a"))
	}
	for i := 0; i < 3; i++ {
		if err := rec.SettleReservation(ctx, binding, id, 40000); err != nil {
			t.Fatal(err)
		}
		if err := rec.ReleaseReservation(ctx, binding, id); err != nil {
			t.Fatal(err)
		}
	}
	if recv.balance["proj-a"] != 100000 || recv.deducts != 0 || recv.reports != 0 {
		t.Fatalf("balance=%d deducts=%d reports=%d, want untouched",
			recv.balance["proj-a"], recv.deducts, recv.reports)
	}
	if recv.availableLocked("proj-a") != 100000 {
		t.Fatalf("hold not freed: available=%d", recv.availableLocked("proj-a"))
	}
	// Foreign binding cannot settle someone else's reservation.
	_, id2, err := rec.ReserveBefore(ctx, "proj-a", 1000)
	if err != nil {
		t.Fatal(err)
	}
	foreign := NewBinding("proj-a")
	if err := rec.SettleReservation(ctx, foreign, id2, 1000); !errors.Is(err, ErrBindingMismatch) {
		t.Fatalf("foreign settle err=%v, want binding mismatch", err)
	}
	// Enforce settle/release without binding/reservation is rejected.
	if err := rec.SettleReservation(ctx, Binding{}, id2, 1); !errors.Is(err, ErrReservationWithoutReport) {
		t.Fatalf("unbound settle err=%v", err)
	}
	if err := rec.ReleaseReservation(ctx, binding, ""); !errors.Is(err, ErrReservationWithoutReport) {
		t.Fatalf("empty reservation release err=%v", err)
	}
}

// Report without reservation in enforce mode is rejected before
// recording/sending; in shadow mode it is queued and never sent.
func TestBindingReportWithoutReservationRejectedInEnforce(t *testing.T) {
	ctx := context.Background()
	recv := newBoundReceiver(100000)
	store := NewMemoryStore()
	rec := NewRecorder(store, WithEnforce(true), WithSender(recv), WithReserver(recv))
	_, err := rec.Record(ctx, Operation{
		Owner: "proj-a", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
	})
	if !errors.Is(err, ErrReportWithoutReservation) {
		t.Fatalf("err=%v, want ErrReportWithoutReservation", err)
	}
	if recv.reports != 0 || recv.deducts != 0 {
		t.Fatalf("bare report reached receiver: reports=%d deducts=%d", recv.reports, recv.deducts)
	}
	if pending, _ := store.Pending(ctx, 10); len(pending) != 0 {
		t.Fatalf("bare report recorded: %+v", pending)
	}
	// Mismatched operation/report pair is a foreign binding.
	_, err = rec.Record(ctx, Operation{
		ReportID: "bptr_a", OperationID: "bptr_b", ReservationIDs: []string{"rsv-1"},
		Owner: "proj-a", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
	})
	if !errors.Is(err, ErrBindingMismatch) {
		t.Fatalf("mismatched binding err=%v", err)
	}
}

// Shadow mode: reports are recorded and queued, nothing is sent for
// deduction and no balance is touched, even with a sender wired.
func TestShadowModeNeverSendsForDeduction(t *testing.T) {
	ctx := context.Background()
	recv := newBoundReceiver(100000)
	rec := NewRecorder(NewMemoryStore(), WithSender(recv), WithReserver(recv)) // enforce off
	credit, err := rec.NewCredit(ctx, "proj-a", 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := credit.Consume(ctx, 500); err != nil {
		t.Fatal(err)
	}
	rep, err := rec.Record(ctx, Operation{
		ReportID: credit.OperationID(), OperationID: credit.OperationID(),
		ReservationIDs: credit.ReservationIDs(),
		Owner:          "proj-a", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
	})
	if err != nil || rep.Status != "pending" {
		t.Fatalf("shadow rep=%+v err=%v", rep, err)
	}
	if acked, _ := rec.FlushPending(ctx, 10); acked != 0 {
		t.Fatalf("shadow flush acked=%d", acked)
	}
	if err := credit.Settle(ctx); err != nil {
		t.Fatal(err)
	}
	if recv.reports != 0 || recv.reserveN != 0 || recv.deducts != 0 || recv.balance["proj-a"] != 100000 {
		t.Fatalf("shadow touched receiver: reports=%d reserves=%d deducts=%d balance=%d",
			recv.reports, recv.reserveN, recv.deducts, recv.balance["proj-a"])
	}
}

// Ack with empty or foreign report_id/operation_id never acks.
func TestBindingAckEmptyOrForeignStaysPending(t *testing.T) {
	ctx := context.Background()
	for name, mutate := range map[string]func(*Ack){
		"empty report_id":    func(a *Ack) { a.ReportID = "" },
		"foreign report_id":  func(a *Ack) { a.ReportID = "bptr_foreign" },
		"empty operation_id": func(a *Ack) { a.OperationID = "" },
		"foreign operation":  func(a *Ack) { a.OperationID = "bptr_foreign" },
		"foreign owner":      func(a *Ack) { a.Owner = "proj-b" },
	} {
		recv := newBoundReceiver(100000)
		recv.ackMutate = mutate
		rec := NewRecorder(NewMemoryStore(), WithEnforce(true),
			WithSender(recv), WithReserver(recv))
		credit, err := rec.NewCredit(ctx, "proj-a", 100)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := rec.Record(ctx, Operation{
			ReportID: credit.OperationID(), OperationID: credit.OperationID(),
			ReservationIDs: credit.ReservationIDs(),
			Owner:          "proj-a", Service: "news", Endpoint: "latest",
			Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Status != "pending" || rep.LastError == "" {
			t.Fatalf("%s: rep acked on bad ack: %+v", name, rep)
		}
	}
}

// Wire contract: reserve/settle/release/report all carry the same
// binding, settle/release are hold_only, and replies echoing a
// foreign/empty binding are rejected.
func TestWireContractCarriesBindingAndRejectsForeignReply(t *testing.T) {
	ctx := context.Background()
	b := NewBinding("proj-a")
	var subjects []string
	var reserveReq ReserveRequest
	var settleReq SettleRequest
	foreign := false
	req := func(_ context.Context, subject string, data []byte) ([]byte, error) {
		subjects = append(subjects, subject)
		switch subject {
		case SubjectReserve:
			_ = json.Unmarshal(data, &reserveReq)
			reply := ReserveReply{Owner: b.Owner, OperationID: b.OperationID,
				ReportID: b.ReportID, ReservationID: "rsv-9", OK: true}
			if foreign {
				reply.OperationID = "bptr_foreign"
			}
			return json.Marshal(reply)
		case SubjectSettle, SubjectRelease:
			_ = json.Unmarshal(data, &settleReq)
			return json.Marshal(ReserveReply{Owner: b.Owner, OperationID: b.OperationID,
				ReportID: b.ReportID, ReservationID: settleReq.ReservationID, OK: true})
		case SubjectReport:
			var rep Report
			_ = json.Unmarshal(data, &rep)
			if rep.OperationID != b.OperationID || len(rep.ReservationIDs) != 1 {
				return nil, fmt.Errorf("report lost binding: %+v", rep)
			}
			return json.Marshal(Ack{ReportID: rep.ReportID, OperationID: rep.OperationID,
				Owner: rep.Owner, Status: "applied", DeductedBytes: rep.TotalBytes()})
		}
		return nil, fmt.Errorf("unexpected subject %s", subject)
	}
	reserver := NATSReserver{Request: req}
	id, err := reserver.Reserve(ctx, b, 1000)
	if err != nil || id != "rsv-9" {
		t.Fatalf("reserve id=%q err=%v", id, err)
	}
	if reserveReq.OperationID != b.OperationID || reserveReq.ReportID != b.ReportID || reserveReq.Owner != "proj-a" {
		t.Fatalf("reserve request lost binding: %+v", reserveReq)
	}
	if err := reserver.Settle(ctx, b, id, 640); err != nil {
		t.Fatal(err)
	}
	if !settleReq.HoldOnly || settleReq.OperationID != b.OperationID ||
		settleReq.ReportID != b.ReportID || settleReq.ReservationID != id || settleReq.Owner != "proj-a" {
		t.Fatalf("settle request lost binding/hold_only: %+v", settleReq)
	}
	sender := NATSSender{Request: req}
	rep := Report{ReportID: b.ReportID, OperationID: b.OperationID,
		ReservationIDs: []string{id}, Owner: "proj-a", UploadBytes: 640}
	if _, err := sender.Send(ctx, rep); err != nil {
		t.Fatal(err)
	}
	// Unbound report is never sent.
	rep.ReservationIDs = nil
	if _, err := sender.Send(ctx, rep); !errors.Is(err, ErrReportWithoutReservation) {
		t.Fatalf("unbound send err=%v", err)
	}
	// Foreign reserve reply is rejected.
	foreign = true
	if _, err := reserver.Reserve(ctx, b, 1000); !errors.Is(err, ErrBindingMismatch) {
		t.Fatalf("foreign reply err=%v", err)
	}
	if len(subjects) == 0 {
		t.Fatal("no wire traffic")
	}
}

// Reserved owners cannot be claimed as a project, read usage, or be
// recorded as chargeable traffic; identity maps them to platform.
func TestReservedOwnerCannotBeForged(t *testing.T) {
	ctx := context.Background()
	for _, owner := range []string{"platform", "Platform", " legacy ", "baseprog", "creatorbot", "a:b", "a/b", "a b", ""} {
		if CredentialOwner(owner, false) != PlatformOwner {
			t.Fatalf("CredentialOwner(%q) != platform bucket", owner)
		}
	}
	if CredentialOwner("proj-a", false) != "proj-a" || CredentialOwner("proj-a", true) != PlatformOwner {
		t.Fatal("credential owner mapping wrong")
	}
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true))
	for _, owner := range []string{"platform", "legacy", "Platform"} {
		if _, err := rec.Usage(ctx, owner, 10); !errors.Is(err, ErrReservedOwner) {
			t.Fatalf("Usage(%q) err=%v, want reserved-owner refusal", owner, err)
		}
	}
	if _, err := rec.Record(ctx, Operation{
		Owner: "legacy", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 1}},
	}); !errors.Is(err, ErrReservedOwner) {
		t.Fatalf("record legacy owner err=%v", err)
	}
	// Internal chain: context owner is the initiating project, once;
	// a reserved claim in context falls back to platform.
	chain := WithOwner(ctx, "proj-a", "key1")
	if owner, _ := OwnerFromContext(chain); owner != "proj-a" {
		t.Fatalf("chain owner=%q", owner)
	}
	forged := WithOwner(ctx, "platform", "key1")
	if owner, _ := OwnerFromContext(forged); owner != PlatformOwner {
		t.Fatalf("forged chain owner=%q", owner)
	}
	if owner, _ := OwnerFromContext(ctx); owner != PlatformOwner {
		t.Fatalf("background owner=%q", owner)
	}
}

// Mark beyond reserved credit is reported at settle, and reserve
// size is validated (A2-P1-17).
func TestCreditOverflowAndReserveSizeValidation(t *testing.T) {
	ctx := context.Background()
	recv := newBoundReceiver(1 << 20)
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(recv))
	credit, err := rec.NewCredit(ctx, "proj-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	credit.Mark(ChunkBytes + 7) // Ensure bypassed
	if credit.Overflow() != 7 {
		t.Fatalf("overflow=%d want 7", credit.Overflow())
	}
	if err := credit.Settle(ctx); !errors.Is(err, ErrCreditOverflow) {
		t.Fatalf("settle err=%v, want overflow", err)
	}
	// Repeat settle does not resend the chunk.
	settles := recv.settles
	if err := credit.Settle(ctx); !errors.Is(err, ErrCreditOverflow) || recv.settles != settles {
		t.Fatalf("repeat settle resent chunk: settles %d -> %d err=%v", settles, recv.settles, err)
	}
	for _, size := range []int64{0, -1, MaxReserveBytes + 1} {
		if _, _, err := rec.ReserveBefore(ctx, "proj-a", size); !errors.Is(err, ErrInvalidReserveSize) {
			t.Fatalf("reserve size %d err=%v", size, err)
		}
	}
}
