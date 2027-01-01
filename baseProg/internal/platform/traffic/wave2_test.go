package traffic

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A2-P1-16: 100 poison reports in backoff must not block the 101st;
// A2-P2-12: usage pagination beyond 100 with range and owner isolation.
func TestWave2PoisonQueueAndUsagePage(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	now := time.Now().UTC()
	for i := 0; i < 100; i++ {
		_, _, err := store.Create(ctx, Report{
			ReportID: fmt.Sprintf("poison-%03d", i), Owner: "proj-a",
			Status: "pending", OccurredAt: now.Add(time.Duration(i) * time.Second),
			NextRetryAt: now.Add(time.Hour), Attempts: 3,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := store.Create(ctx, Report{
		ReportID: "good-101", Owner: "proj-a", Status: "pending",
		OccurredAt: now.Add(200 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	pending, err := store.Pending(ctx, 100)
	if err != nil || len(pending) != 1 || pending[0].ReportID != "good-101" {
		t.Fatalf("pending=%v err=%v, want only good-101", pending, err)
	}

	rec := NewRecorder(store)
	for i := 0; i < 150; i++ {
		_, _, _ = store.Create(ctx, Report{
			ReportID: fmt.Sprintf("usage-%03d", i), Owner: "proj-b",
			Status: "acked", OccurredAt: now.Add(time.Duration(i) * time.Minute),
			DownloadBytes: 10,
		})
	}
	page, hasMore, err := rec.UsagePage(ctx, "proj-b", 100, 100, time.Time{}, time.Time{})
	if err != nil || len(page) != 50 || hasMore {
		t.Fatalf("page len=%d hasMore=%v err=%v, want 50/false", len(page), hasMore, err)
	}
	ranged, _, err := rec.UsagePage(ctx, "proj-b", 0, 500, now, now.Add(9*time.Minute))
	if err != nil || len(ranged) != 10 {
		t.Fatalf("ranged len=%d err=%v, want 10", len(ranged), err)
	}
	other, _, err := rec.UsagePage(ctx, "proj-c", 0, 100, time.Time{}, time.Time{})
	if err != nil || len(other) != 0 {
		t.Fatalf("other owner saw %d reports", len(other))
	}
}
