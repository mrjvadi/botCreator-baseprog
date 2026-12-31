package traffic

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// balanceReserver is a CreatorBot-side reserve double with a real
// balance: reserve holds bytes, settle charges actual, release frees.
type balanceReserver struct {
	mu        sync.Mutex
	balance   int64
	holds     map[string]int64
	next      int
	reserves  int
	settled   int64
	released  int
	settleErr error
}

func newBalanceReserver(balance int64) *balanceReserver {
	return &balanceReserver{balance: balance, holds: map[string]int64{}}
}

func (f *balanceReserver) Reserve(_ context.Context, _ Binding, bytes int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserves++
	if bytes > f.balance {
		return "", ErrInsufficient
	}
	f.balance -= bytes
	f.next++
	id := fmt.Sprintf("rsv-%d", f.next)
	f.holds[id] = bytes
	return id, nil
}

func (f *balanceReserver) Settle(_ context.Context, _ Binding, id string, actual int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.settleErr != nil {
		return f.settleErr
	}
	hold, ok := f.holds[id]
	if !ok {
		return errors.New("unknown reservation")
	}
	delete(f.holds, id)
	f.balance += hold - actual
	f.settled += actual
	return nil
}

func (f *balanceReserver) Release(_ context.Context, _ Binding, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	hold, ok := f.holds[id]
	if !ok {
		return errors.New("unknown reservation")
	}
	delete(f.holds, id)
	f.balance += hold
	f.released++
	return nil
}

// P2 (checkpoint 17): platform bucket is never blocked in enforce
// mode and never reserves; only deduction is skipped.
func TestPlatformBucketNotBlockedInEnforce(t *testing.T) {
	fr := newBalanceReserver(0) // no balance at all
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	if _, id, err := rec.ReserveBefore(context.Background(), PlatformOwner, 1<<20); err != nil || id != "" {
		t.Fatalf("platform reserve = %q %v, want pass", id, err)
	}
	credit, err := rec.NewCredit(context.Background(), PlatformOwner, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := credit.Consume(context.Background(), 1<<20); err != nil {
		t.Fatalf("platform credit consume: %v", err)
	}
	if err := credit.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fr.reserves != 0 {
		t.Fatalf("platform reserved %d times, want 0", fr.reserves)
	}
}

// Chunk credit: reserve before moving, fresh chunk when outgrown,
// settle actual total, unused released back to balance.
func TestChunkCreditReserveGrowSettle(t *testing.T) {
	fr := newBalanceReserver(1 << 20)
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	credit, err := rec.NewCredit(context.Background(), "proj-a", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := credit.Consume(context.Background(), ChunkBytes+5000); err != nil {
		t.Fatal(err)
	}
	if fr.reserves != 2 {
		t.Fatalf("reserves=%d, want initial chunk + growth chunk", fr.reserves)
	}
	if err := credit.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fr.settled != ChunkBytes+5000 {
		t.Fatalf("settled=%d want %d", fr.settled, ChunkBytes+5000)
	}
	if len(fr.holds) != 0 {
		t.Fatalf("holds left: %v", fr.holds)
	}
	if fr.balance != (1<<20)-(ChunkBytes+5000) {
		t.Fatalf("balance=%d, unused credit not released", fr.balance)
	}
}

// Insufficient chunk growth fails closed before more bytes move.
func TestChunkCreditInsufficientGrowth(t *testing.T) {
	fr := newBalanceReserver(ChunkBytes) // exactly one chunk
	rec := NewRecorder(NewMemoryStore(), WithEnforce(true), WithReserver(fr))
	credit, err := rec.NewCredit(context.Background(), "proj-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := credit.Consume(context.Background(), ChunkBytes+1); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("growth err=%v, want ErrInsufficient", err)
	}
	if credit.Spent() != 0 {
		t.Fatalf("spent=%d after rejected growth, want 0", credit.Spent())
	}
	if err := credit.Release(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fr.balance != ChunkBytes || len(fr.holds) != 0 {
		t.Fatalf("release did not free hold: balance=%d holds=%v", fr.balance, fr.holds)
	}
}

// P2 (checkpoint 17): ack with insufficient=true or short deduction
// never acks the report; it stays pending for retry.
func TestAckMismatchStaysPending(t *testing.T) {
	for _, ack := range []Ack{
		{Status: "applied", DeductedBytes: 500, Insufficient: true},
		{Status: "applied", DeductedBytes: 499},
		{Status: "duplicate", DeductedBytes: 0},
		{Status: "applied", DeductedBytes: 501},
	} {
		store := NewMemoryStore()
		sender := SenderFunc(func(_ context.Context, rep Report) (Ack, error) {
			a := ack
			a.ReportID = rep.ReportID
			a.OperationID = rep.OperationID
			return a, nil
		})
		rec := NewRecorder(store, WithSender(sender), WithEnforce(true))
		rep, err := rec.Record(context.Background(), Operation{
			ReservationIDs: []string{"rsv-1"},
			Owner:          "proj-a", Service: "news", Endpoint: "latest",
			Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Status != "pending" || rep.LastError == "" {
			t.Fatalf("ack %+v acked the report: %+v", ack, rep)
		}
		pending, _ := store.Pending(context.Background(), 10)
		if len(pending) != 1 {
			t.Fatalf("ack %+v: pending=%d, want retry queued", ack, len(pending))
		}
	}
	// Exact deduction acks (applied and duplicate alike).
	for _, status := range []string{"applied", "duplicate"} {
		sender := SenderFunc(func(_ context.Context, rep Report) (Ack, error) {
			return Ack{ReportID: rep.ReportID, OperationID: rep.OperationID, Status: status, DeductedBytes: rep.TotalBytes()}, nil
		})
		rec := NewRecorder(NewMemoryStore(), WithSender(sender), WithEnforce(true))
		rep, err := rec.Record(context.Background(), Operation{
			ReservationIDs: []string{"rsv-1"},
			Owner:          "proj-a", Service: "news", Endpoint: "latest",
			Legs: []LegBytes{{Leg: LegDelivery, Bytes: 500}},
		})
		if err != nil || rep.Status != "acked" {
			t.Fatalf("exact %s ack: rep=%+v err=%v", status, rep, err)
		}
	}
}

// P1 (checkpoint 17): outbox Create is atomic — a failure between
// report write and index/queue (simulated by a wrong-type owner
// index, the crash-between-steps case) leaves NO orphan report.
func TestRedisCreateAtomicNoOrphanOnIndexError(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	ctx := context.Background()
	// Corrupt the owner index so the index step would fail after a
	// naive SetNX-first create had already written the report.
	if err := rdb.Set(ctx, ownerKey("proj-a"), "not-a-zset", 0).Err(); err != nil {
		t.Fatal(err)
	}
	store := NewRedisStore(rdb)
	rep := Report{ReportID: "bptr_atomic1", Source: "baseprog", Owner: "proj-a",
		Service: "cdn", Endpoint: "serve", Status: "pending",
		Legs: []LegBytes{{Leg: LegDelivery, Bytes: 10}}, UploadBytes: 10}
	if _, _, err := store.Create(ctx, rep); err == nil {
		t.Fatal("create over corrupt index must fail")
	}
	if _, found, err := store.Get(ctx, rep.ReportID); err != nil || found {
		t.Fatalf("orphan report left behind: found=%v err=%v", found, err)
	}
	if n, err := rdb.ZCard(ctx, pendingKey).Result(); err != nil || n != 0 {
		t.Fatalf("pending=%d err=%v, want empty", n, err)
	}
	// Healthy create writes body+index+pending together, and a
	// duplicate create returns the stored report unchanged.
	if err := rdb.Del(ctx, ownerKey("proj-a")).Err(); err != nil {
		t.Fatal(err)
	}
	stored, created, err := store.Create(ctx, rep)
	if err != nil || !created || stored.ReportID != rep.ReportID {
		t.Fatalf("create: %+v created=%v err=%v", stored, created, err)
	}
	if n, _ := rdb.ZCard(ctx, pendingKey).Result(); n != 1 {
		t.Fatalf("pending=%d, want 1", n)
	}
	if n, _ := rdb.ZCard(ctx, ownerKey("proj-a")).Result(); n != 1 {
		t.Fatalf("owner index=%d, want 1", n)
	}
	dup, created, err := store.Create(ctx, rep)
	if err != nil || created || dup.ReportID != rep.ReportID {
		t.Fatalf("duplicate create: %+v created=%v err=%v", dup, created, err)
	}
	if n, _ := rdb.ZCard(ctx, pendingKey).Result(); n != 1 {
		t.Fatalf("pending after duplicate=%d, want 1", n)
	}
}

// Settle failure is recorded on the report, never ignored.
func TestNoteSettleErrorRecorded(t *testing.T) {
	store := NewMemoryStore()
	rec := NewRecorder(store)
	rep, err := rec.Record(context.Background(), Operation{
		Owner: "proj-a", Service: "cdn", Endpoint: "upload",
		Legs: []LegBytes{{Leg: LegRequest, Bytes: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	serr := errors.New("settle route down")
	if err := rec.NoteSettleError(context.Background(), rep.ReportID, serr); !errors.Is(err, serr) {
		t.Fatalf("NoteSettleError returned %v", err)
	}
	stored, ok, _ := store.Get(context.Background(), rep.ReportID)
	if !ok || stored.SettleError != serr.Error() {
		t.Fatalf("settle error not recorded: %+v", stored)
	}
}
