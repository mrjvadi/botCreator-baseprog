package traffic

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// fakeBalance is the CreatorBot-side contract double: deduction keyed by
// report_id, duplicate delivery returns the original result.
type fakeBalance struct {
	mu       sync.Mutex
	seen     map[string]Ack
	balance  map[string]int64
	deducts  int
	down     bool
	requests []string
}

func newFakeBalance() *fakeBalance {
	return &fakeBalance{seen: map[string]Ack{}, balance: map[string]int64{}}
}

func (f *fakeBalance) Send(_ context.Context, rep Report) (Ack, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, rep.ReportID)
	if f.down {
		return Ack{}, errors.New("connection refused")
	}
	if ack, ok := f.seen[rep.ReportID]; ok {
		ack.Status = "duplicate"
		return ack, nil
	}
	f.deducts++
	f.balance[rep.Owner] -= rep.TotalBytes()
	ack := Ack{ReportID: rep.ReportID, OperationID: rep.OperationID, Owner: rep.Owner, Status: "applied", DeductedBytes: rep.TotalBytes(), BalanceBytes: f.balance[rep.Owner]}
	f.seen[rep.ReportID] = ack
	return ack, nil
}

func TestReportSentAndAckedWithLegSeparation(t *testing.T) {
	bal := newFakeBalance()
	rec := NewRecorder(NewMemoryStore(), WithSender(bal), WithEnforce(true))
	rep, err := rec.Record(context.Background(), Operation{
		ReservationIDs: []string{"rsv-1"},
		Owner:          "proj-a", Service: "cdn", Endpoint: "fetch-external",
		Legs: []LegBytes{
			{Leg: LegExternalDownload, Bytes: 1000}, // source -> baseprog
			{Leg: LegDelivery, Bytes: 1000},         // baseprog -> project
			{Leg: LegRequest, Bytes: 50},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ReportID == "" || rep.Source != "baseprog" || rep.Status != "acked" || rep.AckStatus != "applied" {
		t.Fatalf("bad report: %+v", rep)
	}
	if rep.DownloadBytes != 1050 || rep.UploadBytes != 1000 {
		t.Fatalf("download/upload = %d/%d, want 1050/1000", rep.DownloadBytes, rep.UploadBytes)
	}
	if bal.balance["proj-a"] != -2050 || bal.deducts != 1 {
		t.Fatalf("balance=%d deducts=%d", bal.balance["proj-a"], bal.deducts)
	}
}

func TestDuplicateReportDeductsOnceAndReturnsPrevious(t *testing.T) {
	bal := newFakeBalance()
	rec := NewRecorder(NewMemoryStore(), WithSender(bal), WithEnforce(true))
	op := Operation{
		ReportID: "bptr_fixed1", ReservationIDs: []string{"rsv-1"},
		Owner: "proj-a", Service: "news", Endpoint: "latest",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
	}
	first, err := rec.Record(context.Background(), op)
	if err != nil {
		t.Fatal(err)
	}
	second, err := rec.Record(context.Background(), op)
	if err != nil {
		t.Fatal(err)
	}
	if first.ReportID != second.ReportID || second.Status != "acked" {
		t.Fatalf("duplicate not idempotent: %+v vs %+v", first, second)
	}
	if bal.deducts != 1 || len(bal.requests) != 1 {
		t.Fatalf("deducts=%d requests=%d, want 1/1 (acked report never resent)", bal.deducts, len(bal.requests))
	}
	// Same ID, different bytes is a conflict, never a silent second charge.
	op.Legs[0].Bytes = 999
	if _, err := rec.Record(context.Background(), op); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("conflict err = %v", err)
	}
	if bal.deducts != 1 {
		t.Fatalf("deducts after conflict = %d", bal.deducts)
	}
}

func TestDisconnectQueuesAndRetryUsesSameReportID(t *testing.T) {
	bal := newFakeBalance()
	bal.down = true
	store := NewMemoryStore()
	rec := NewRecorder(store, WithSender(bal), WithEnforce(true))
	rep, err := rec.Record(context.Background(), Operation{
		ReservationIDs: []string{"rsv-1"},
		Owner:          "proj-a", Service: "cdn", Endpoint: "upload",
		Legs: []LegBytes{{Leg: LegRequest, Bytes: 2048}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "pending" || rep.Attempts != 1 || rep.LastError == "" {
		t.Fatalf("report not queued after disconnect: %+v", rep)
	}
	pending, _ := store.Pending(context.Background(), 10)
	if len(pending) != 1 || pending[0].ReportID != rep.ReportID {
		t.Fatalf("pending = %+v", pending)
	}
	// Receiver back: flush retries with the SAME report_id, deducts once.
	bal.down = false
	acked, err := rec.FlushPending(context.Background(), 10)
	if err != nil || acked != 1 {
		t.Fatalf("flush acked=%d err=%v", acked, err)
	}
	if bal.deducts != 1 {
		t.Fatalf("deducts=%d", bal.deducts)
	}
	for _, id := range bal.requests {
		if id != rep.ReportID {
			t.Fatalf("retry used different report_id %q != %q", id, rep.ReportID)
		}
	}
	stored, ok, _ := store.Get(context.Background(), rep.ReportID)
	if !ok || stored.Status != "acked" || stored.Attempts != 2 {
		t.Fatalf("stored after retry: %+v", stored)
	}
	// A second flush sends nothing.
	if acked, _ := rec.FlushPending(context.Background(), 10); acked != 0 || bal.deducts != 1 {
		t.Fatalf("second flush acked=%d deducts=%d", acked, bal.deducts)
	}
}

func TestUsageOnlyOwnProject(t *testing.T) {
	rec := NewRecorder(NewMemoryStore())
	for _, owner := range []string{"proj-a", "proj-b"} {
		if _, err := rec.Record(context.Background(), Operation{
			Owner: owner, Service: "news", Endpoint: "latest",
			Legs: []LegBytes{{Leg: LegDelivery, Bytes: 10}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	mine, err := rec.Usage(context.Background(), "proj-a", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].Owner != "proj-a" {
		t.Fatalf("proj-a sees %+v", mine)
	}
	other, _ := rec.Usage(context.Background(), "proj-b", 100)
	if len(other) != 1 || other[0].ReportID == mine[0].ReportID {
		t.Fatalf("proj-b sees %+v", other)
	}
	if _, err := rec.Usage(context.Background(), "", 100); !errors.Is(err, ErrNoOwner) {
		t.Fatalf("empty owner err = %v", err)
	}
}

func TestPlatformTrafficNeverSentForDeduction(t *testing.T) {
	bal := newFakeBalance()
	rec := NewRecorder(NewMemoryStore(), WithSender(bal))
	rep, err := rec.Record(context.Background(), Operation{
		Owner: PlatformOwner, Service: "news", Endpoint: "agent",
		Legs: []LegBytes{{Leg: LegExternalDownload, Bytes: 777}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "pending" || len(bal.requests) != 0 || bal.deducts != 0 {
		t.Fatalf("platform report sent for deduction: %+v requests=%v", rep, bal.requests)
	}
	if acked, _ := rec.FlushPending(context.Background(), 10); acked != 0 || len(bal.requests) != 0 {
		t.Fatalf("flush sent platform report")
	}
}

type fakeReserver struct {
	insufficient bool
	down         bool
	settled      int64
	released     bool
}

func (f *fakeReserver) Reserve(_ context.Context, _ Binding, _ int64) (string, error) {
	if f.down {
		return "", errors.New("no route")
	}
	if f.insufficient {
		return "", ErrInsufficient
	}
	return "rsv-1", nil
}
func (f *fakeReserver) Settle(_ context.Context, _ Binding, _ string, actual int64) error {
	f.settled = actual
	return nil
}
func (f *fakeReserver) Release(_ context.Context, _ Binding, _ string) error {
	f.released = true
	return nil
}

func TestReserveFailClosed(t *testing.T) {
	ctx := context.Background()
	// Shadow mode: no gate (deduction not turned on yet, TRAFFIC-12).
	shadow := NewRecorder(NewMemoryStore())
	if _, id, err := shadow.ReserveBefore(ctx, "proj-a", 100); err != nil || id != "" {
		t.Fatalf("shadow reserve = %q %v", id, err)
	}
	// Enforcing without a reserver: fail closed.
	enforced := NewRecorder(NewMemoryStore(), WithEnforce(true))
	if _, _, err := enforced.ReserveBefore(ctx, "proj-a", 100); !errors.Is(err, ErrReserveUnavailable) {
		t.Fatalf("no-reserver err = %v", err)
	}
	// Insufficient balance: rejected before consuming.
	fr := &fakeReserver{insufficient: true}
	enforced = NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	if _, _, err := enforced.ReserveBefore(ctx, "proj-a", 100); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("insufficient err = %v", err)
	}
	// Reserver down: fail closed, not unlimited.
	fr = &fakeReserver{down: true}
	enforced = NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	if _, _, err := enforced.ReserveBefore(ctx, "proj-a", 100); !errors.Is(err, ErrReserveUnavailable) {
		t.Fatalf("down err = %v", err)
	}
	// Happy path: reserve, settle actual.
	fr = &fakeReserver{}
	enforced = NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	binding, id, err := enforced.ReserveBefore(ctx, "proj-a", 1000)
	if err != nil || id != "rsv-1" || binding.OperationID == "" || binding.OperationID != binding.ReportID {
		t.Fatalf("reserve = %+v %q %v", binding, id, err)
	}
	if err := enforced.SettleReservation(ctx, binding, id, 640); err != nil || fr.settled != 640 {
		t.Fatalf("settle err=%v settled=%d", err, fr.settled)
	}
}

func TestRedisOutboxDurableAndIdempotent(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := NewRedisStore(rdb)
	bal := newFakeBalance()
	bal.down = true
	rec := NewRecorder(store, WithSender(bal), WithEnforce(true))
	op := Operation{
		ReportID: "bptr_redis1", ReservationIDs: []string{"rsv-1"},
		Owner: "proj-a", Service: "cdn", Endpoint: "serve",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 4096}},
	}
	rep, err := rec.Record(context.Background(), op)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "pending" {
		t.Fatalf("status=%s", rep.Status)
	}
	// New recorder over the same Redis (restart): report still queued,
	// duplicate create returns stored, flush acks with same ID.
	bal.down = false
	rec2 := NewRecorder(NewRedisStore(rdb), WithSender(bal), WithEnforce(true))
	dup, err := rec2.Record(context.Background(), op)
	if err != nil {
		t.Fatal(err)
	}
	if dup.Status != "acked" || bal.deducts != 1 {
		t.Fatalf("after restart dup=%+v deducts=%d", dup, bal.deducts)
	}
	mine, err := rec2.Usage(context.Background(), "proj-a", 10)
	if err != nil || len(mine) != 1 {
		t.Fatalf("usage=%v err=%v", mine, err)
	}
	none, _ := rec2.Usage(context.Background(), "proj-b", 10)
	if len(none) != 0 {
		t.Fatalf("proj-b sees proj-a reports: %+v", none)
	}
}
