package currency

import (
	"context"
	"testing"
	"time"
)

func testQualityConfig() qualityConfig {
	return qualityConfig{futureSkew: 5 * time.Minute, jumpPct: 20}
}

// TestApplyQualityHandlesTgjuTehranTimestampCorrectlyOnAUTCHost is a
// regression test for a real, confirmed-live production bug: tgju's raw
// "ts" field is always Tehran wall-clock time (fixed UTC+3:30, no DST),
// independent of what zone this process runs in. Parsing it against the
// process's own location (UTC in production, per the Dockerfile/no TZ
// set) used to make every actively-updating tgju quote look ~3.5h in the
// future, incorrectly flagging it quality="invalid"/future_timestamp.
func TestApplyQualityHandlesTgjuTehranTimestampCorrectlyOnAUTCHost(t *testing.T) {
	store := newTestStore(t)
	utc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatalf("LoadLocation(UTC): %v", err)
	}
	nowUTC := time.Now().In(utc)
	// A "ts" that's genuinely recent in Tehran's own clock (UTC+3:30) —
	// e.g. 10 minutes ago, Tehran time.
	tehranNow := nowUTC.In(tehranLocation)
	recentTehranTS := tehranNow.Add(-10 * time.Minute).Format("2006-01-02 15:04:05")

	out := applyQuality(context.Background(), store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 1, UpdatedAt: recentTehranTS},
	}, testQualityConfig())
	if out["k"].Quality != "" {
		t.Errorf("expected a genuinely recent tgju (Tehran-time) timestamp to pass, got Quality=%q Reason=%q", out["k"].Quality, out["k"].QualityReason)
	}
}

// A non-tgju source (wallex/tabdeal) stamps UpdatedAt via
// time.Now().Format(...) in the process's OWN location — parsing that
// against a hardcoded Tehran zone instead would introduce the identical
// bug in reverse, so only "tgju" gets the fixed zone (see assessTimestamp).
func TestApplyQualityNonTgjuSourceUsesProcessLocationNotTehran(t *testing.T) {
	store := newTestStore(t)
	now := time.Now().Format("2006-01-02 15:04:05")
	out := applyQuality(context.Background(), store, "wallex", map[string]Quote{
		"k": {Key: "k", Price: 1, UpdatedAt: now},
	}, testQualityConfig())
	if out["k"].Quality != "" {
		t.Errorf("expected a wallex quote's own just-stamped local timestamp to pass, got Quality=%q Reason=%q", out["k"].Quality, out["k"].QualityReason)
	}
}

func TestApplyQualityDropsZeroAndNegativePrices(t *testing.T) {
	store := newTestStore(t)
	quotes := map[string]Quote{
		"zero": {Key: "zero", Price: 0, UpdatedAt: "2026-01-01 00:00:00"},
		"neg":  {Key: "neg", Price: -5, UpdatedAt: "2026-01-01 00:00:00"},
		"ok":   {Key: "ok", Price: 100, UpdatedAt: "2026-01-01 00:00:00"},
	}
	out := applyQuality(context.Background(), store, "tgju", quotes, testQualityConfig())
	if _, ok := out["zero"]; ok {
		t.Error("expected a zero-price quote to be dropped")
	}
	if _, ok := out["neg"]; ok {
		t.Error("expected a negative-price quote to be dropped")
	}
	if _, ok := out["ok"]; !ok {
		t.Error("expected a valid quote to survive")
	}
}

func TestApplyQualityStampsSource(t *testing.T) {
	store := newTestStore(t)
	out := applyQuality(context.Background(), store, "wallex", map[string]Quote{
		"a": {Key: "a", Price: 1, UpdatedAt: "2026-01-01 00:00:00"},
	}, testQualityConfig())
	if out["a"].Source != "wallex" {
		t.Errorf("Source = %q, want \"wallex\"", out["a"].Source)
	}
}

func TestApplyQualityFlagsMissingAndUnparseableAndFutureTimestamps(t *testing.T) {
	store := newTestStore(t)
	cfg := testQualityConfig()
	future := time.Now().In(tehranLocation).Add(time.Hour).Format("2006-01-02 15:04:05") // tgju timestamps are Tehran wall clock

	tests := []struct {
		name       string
		updatedAt  string
		wantReason string
	}{
		{"missing", "", "missing_timestamp"},
		{"unparseable", "not-a-date", "unparseable_timestamp"},
		{"future", future, "future_timestamp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := applyQuality(context.Background(), store, "tgju", map[string]Quote{
				"k": {Key: "k", Price: 1, UpdatedAt: tt.updatedAt},
			}, cfg)
			q := out["k"]
			if q.Quality != "invalid" || q.QualityReason != tt.wantReason {
				t.Errorf("got Quality=%q QualityReason=%q, want invalid/%q", q.Quality, q.QualityReason, tt.wantReason)
			}
		})
	}
}

func TestApplyQualityAcceptsAWellFormedRecentTimestamp(t *testing.T) {
	store := newTestStore(t)
	now := time.Now().In(tehranLocation).Format("2006-01-02 15:04:05")
	out := applyQuality(context.Background(), store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 1, UpdatedAt: now},
	}, testQualityConfig())
	if out["k"].Quality != "" {
		t.Errorf("expected no quality flag for a well-formed recent timestamp, got %q/%q", out["k"].Quality, out["k"].QualityReason)
	}
}

func TestApplyQualityFlagsAJumpAgainstThePreviousStoredPrice(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	now := time.Now().Format("2006-01-02 15:04:05")

	// Seed a previous price.
	if _, err := store.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 100, UpdatedAt: now}}); err != nil {
		t.Fatalf("seed UpsertAll: %v", err)
	}

	// A 50% jump exceeds the 20% test threshold.
	out := applyQuality(ctx, store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 150, UpdatedAt: now},
	}, testQualityConfig())
	q := out["k"]
	if q.Quality != "warning" || q.QualityReason != "jump_threshold_exceeded" {
		t.Errorf("got Quality=%q QualityReason=%q, want warning/jump_threshold_exceeded", q.Quality, q.QualityReason)
	}
}

func TestApplyQualityDoesNotFlagAJumpWithinThreshold(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	now := time.Now().Format("2006-01-02 15:04:05")

	if _, err := store.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 100, UpdatedAt: now}}); err != nil {
		t.Fatalf("seed UpsertAll: %v", err)
	}

	// A 5% move stays under the 20% test threshold.
	out := applyQuality(ctx, store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 105, UpdatedAt: now},
	}, testQualityConfig())
	if out["k"].Quality != "" {
		t.Errorf("expected no quality flag for a within-threshold move, got %q", out["k"].Quality)
	}
}

func TestApplyQualityJumpDoesNotOverrideAnExistingInvalidTimestampFlag(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	now := time.Now().Format("2006-01-02 15:04:05")

	if _, err := store.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 100, UpdatedAt: now}}); err != nil {
		t.Fatalf("seed UpsertAll: %v", err)
	}

	out := applyQuality(ctx, store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 999, UpdatedAt: ""}, // both a jump AND a missing timestamp
	}, testQualityConfig())
	q := out["k"]
	if q.Quality != "invalid" || q.QualityReason != "missing_timestamp" {
		t.Errorf("expected the stronger \"invalid\" signal to win, got Quality=%q QualityReason=%q", q.Quality, q.QualityReason)
	}
}

func TestApplyQualityNoPreviousPriceDoesNotFlagAJump(t *testing.T) {
	store := newTestStore(t)
	now := time.Now().Format("2006-01-02 15:04:05")
	// First-ever observation of this key: nothing to compare against.
	out := applyQuality(context.Background(), store, "tgju", map[string]Quote{
		"k": {Key: "k", Price: 1_000_000, UpdatedAt: now},
	}, testQualityConfig())
	if out["k"].Quality != "" {
		t.Errorf("expected no quality flag with no prior price to compare against, got %q", out["k"].Quality)
	}
}
