package traffic

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Checkpoint 92 A-3 probe, permanent: an enforce report without
// reservation_ids counts attempts, backs off and dead-letters at
// the cap without being dropped, and 100 such reports do not block
// the 101st healthy report.
func TestWave2Round2UnreservedReportDeadLetters(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	sent := 0
	rec := NewRecorder(store, WithEnforce(true), WithSender(SenderFunc(
		func(_ context.Context, rep Report) (Ack, error) {
			sent++
			return Ack{ReportID: rep.ReportID, OperationID: rep.OperationID,
				Owner: rep.Owner, Status: "applied", DeductedBytes: rep.TotalBytes()}, nil
		})))
	rep := Report{ReportID: "unreserved-1", OperationID: "unreserved-1",
		Owner: "proj-a", Status: "pending", OccurredAt: time.Now().UTC(),
		DownloadBytes: 10}
	if _, _, err := store.Create(ctx, rep); err != nil {
		t.Fatal(err)
	}
	out := rep
	for i := 0; i < 25; i++ {
		out = rec.deliver(ctx, out)
	}
	if out.Status != "dead" || out.Attempts != MaxDeliveryAttempts {
		t.Fatalf("after 25 deliveries status=%q attempts=%d, want dead/%d",
			out.Status, out.Attempts, MaxDeliveryAttempts)
	}
	if sent != 0 {
		t.Fatalf("unreserved report was sent %d times, want 0", sent)
	}
	stored, ok, err := store.Get(ctx, rep.ReportID)
	if err != nil || !ok || stored.Status != "dead" {
		t.Fatalf("dead record must stay stored: ok=%v status=%q err=%v", ok, stored.Status, err)
	}
	// Backoff was set on the way (attempt 3), not only at death.
	rep2 := Report{ReportID: "unreserved-2", OperationID: "unreserved-2",
		Owner: "proj-a", Status: "pending", OccurredAt: time.Now().UTC()}
	_, _, _ = store.Create(ctx, rep2)
	out2 := rep2
	for i := 0; i < 3; i++ {
		out2 = rec.deliver(ctx, out2)
	}
	if out2.Attempts != 3 || out2.NextRetryAt.IsZero() {
		t.Fatalf("attempt 3 must back off: attempts=%d next=%v", out2.Attempts, out2.NextRetryAt)
	}
}

func TestWave2Round2UnreservedQueueDoesNotBlock101st(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	now := time.Now().UTC()
	for i := 0; i < 100; i++ {
		id := fmt.Sprintf("poison-%03d", i)
		if _, _, err := store.Create(ctx, Report{
			ReportID: id, OperationID: id, Owner: "proj-a", Status: "pending",
			OccurredAt: now.Add(time.Duration(i) * time.Second), DownloadBytes: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := store.Create(ctx, Report{
		ReportID: "good-101", OperationID: "good-101", Owner: "proj-a",
		Status: "pending", OccurredAt: now.Add(200 * time.Second),
		DownloadBytes: 5, ReservationIDs: []string{"res-1"},
	}); err != nil {
		t.Fatal(err)
	}
	rec := NewRecorder(store, WithEnforce(true), WithSender(SenderFunc(
		func(_ context.Context, rep Report) (Ack, error) {
			return Ack{ReportID: rep.ReportID, OperationID: rep.OperationID,
				Owner: rep.Owner, Status: "applied", DeductedBytes: rep.TotalBytes()}, nil
		})))
	acked := 0
	for pass := 0; pass < 10 && acked == 0; pass++ {
		n, err := rec.FlushPending(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		acked += n
	}
	if acked != 1 {
		t.Fatalf("good-101 acked=%d after flushes, want 1 (poison must not block)", acked)
	}
	good, ok, _ := store.Get(ctx, "good-101")
	if !ok || good.Status != "acked" {
		t.Fatalf("good-101 status=%q ok=%v, want acked", good.Status, ok)
	}
}
