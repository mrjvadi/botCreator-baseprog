package currency

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

func testProviderIndex(interval time.Duration) providerIndex {
	return newProviderIndex([]Provider{{ID: "p", Kind: "poll", Enabled: true, PollInterval: interval}})
}

func TestDeriveStatusThresholds(t *testing.T) {
	h := newHealthTracker(nil, testProviderIndex(100*time.Millisecond), nil)
	now := time.Now()

	tests := []struct {
		name string
		snap healthSnapshot
		want string
	}{
		{"never seen", healthSnapshot{}, "offline"},
		{"just succeeded", healthSnapshot{LastActivity: now}, "healthy"},
		{"succeeded, older failure", healthSnapshot{LastActivity: now, LastFailure: now.Add(-time.Hour)}, "healthy"},
		{"succeeded, then failed", healthSnapshot{LastActivity: now.Add(-10 * time.Millisecond), LastFailure: now}, "degraded"},
		{"stale (past stale threshold, within offline)", healthSnapshot{LastActivity: now.Add(-500 * time.Millisecond)}, "stale"},
		{"offline (past offline threshold)", healthSnapshot{LastActivity: now.Add(-2 * time.Second)}, "offline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := h.deriveStatus("p", tt.snap); got != tt.want {
				t.Errorf("deriveStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDeriveStatusFallsBackToDefaultIntervalForUnknownProvider(t *testing.T) {
	h := newHealthTracker(nil, newProviderIndex(nil), nil)
	// "unknown" has no registry entry, so this must not panic or produce a
	// degenerate always-offline result from a zero interval.
	got := h.deriveStatus("unknown", healthSnapshot{LastActivity: time.Now()})
	if got != "healthy" {
		t.Errorf("deriveStatus() for an unregistered provider = %q, want \"healthy\" (falls back to CURRENCY_HEALTH_DEFAULT_INTERVAL)", got)
	}
}

func TestRecordIncrementsCountersAndUpdatesFields(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	h := newHealthTracker(rdb, testProviderIndex(time.Minute), nil)

	h.record(ctx, "p", true, 42*time.Millisecond, "")
	h.record(ctx, "p", true, 10*time.Millisecond, "")
	h.record(ctx, "p", false, 0, "dial: connection refused")

	snap, err := h.Snapshot(ctx, "p")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.SuccessCount != 2 {
		t.Errorf("SuccessCount = %d, want 2", snap.SuccessCount)
	}
	if snap.ErrorCount != 1 {
		t.Errorf("ErrorCount = %d, want 1", snap.ErrorCount)
	}
	if snap.LastError != "dial: connection refused" {
		t.Errorf("LastError = %q, want the last failure's message", snap.LastError)
	}
	if snap.LatencyMS != 10 {
		t.Errorf("LatencyMS = %d, want 10 (from the last success, not overwritten by the failure)", snap.LatencyMS)
	}
	if snap.LastActivity.IsZero() {
		t.Error("expected LastActivity to be set from the successful calls")
	}
	if snap.LastFailure.IsZero() {
		t.Error("expected LastFailure to be set from the failed call")
	}
}

func TestRecordPublishesOnlyOnStatusTransition(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	var published []string
	h := newHealthTracker(rdb, testProviderIndex(time.Minute), func(subject string, data []byte) error {
		published = append(published, subject)
		return nil
	})

	// First observation: no previous status seen, must not publish
	// (there's nothing to transition from).
	h.record(ctx, "p", true, 0, "")
	if len(published) != 0 {
		t.Fatalf("expected no publish on the first-ever observation, got %v", published)
	}

	// Still healthy: no transition, no publish.
	h.record(ctx, "p", true, 0, "")
	if len(published) != 0 {
		t.Fatalf("expected no publish while status stays healthy, got %v", published)
	}

	// Force a transition by seeding a different last-known status
	// directly in Redis (record() reads/writes "prev_status" on the same
	// hash it already reads/writes everything else on — not an
	// in-process map, see health.go's doc comment on why) and recording
	// again.
	if err := rdb.HSet(ctx, healthKey("p"), "prev_status", "offline").Err(); err != nil {
		t.Fatalf("seed prev_status: %v", err)
	}
	h.record(ctx, "p", true, 0, "")
	if len(published) != 1 || published[0] != "currency.provider.status_changed.v1" {
		t.Fatalf("expected exactly one status_changed publish, got %v", published)
	}
}

// Regression test: a per-message success record (websocket agents call
// this once per price message, with no meaningful per-message latency)
// must not clobber the real connect-time latency recorded earlier.
func TestRecordWithNoLatencyDoesNotClobberPreviouslyRecordedLatency(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	h := newHealthTracker(rdb, testProviderIndex(time.Minute), nil)

	h.record(ctx, "p", true, 42*time.Millisecond, "") // connect-time latency
	h.record(ctx, "p", true, noLatency, "")           // per-message success, no latency to report
	h.record(ctx, "p", true, noLatency, "")

	snap, err := h.Snapshot(ctx, "p")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.LatencyMS != 42 {
		t.Errorf("LatencyMS = %d, want 42 (the real connect-time value, not clobbered by later no-latency calls)", snap.LatencyMS)
	}
	if snap.SuccessCount != 3 {
		t.Errorf("SuccessCount = %d, want 3", snap.SuccessCount)
	}
}

func TestRecordIsSafeWithNilTracker(t *testing.T) {
	var h *healthTracker
	// Must not panic — agents/tests that don't wire a tracker (e.g.
	// existing store/handler tests predating this feature) still work.
	h.record(context.Background(), "p", true, 0, "")
}

func TestSnapshotOfUnknownProviderIsZeroValue(t *testing.T) {
	h := newHealthTracker(newTestRedis(t), testProviderIndex(time.Minute), nil)
	snap, err := h.Snapshot(context.Background(), "never-seen")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if !snap.LastActivity.IsZero() || snap.SuccessCount != 0 {
		t.Errorf("expected a zero-value snapshot for an unknown provider, got %+v", snap)
	}
}
