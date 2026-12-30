package fortune

import (
	"testing"
	"time"
)

func TestLoadTehranLocationFallback(t *testing.T) {
	loc := loadTehranLocation("Not/AZone")
	if loc == nil {
		t.Fatalf("expected a non-nil fallback location")
	}
	if _, offset := time.Date(2026, 8, 25, 12, 0, 0, 0, loc).Zone(); offset != 3*3600+30*60 {
		t.Fatalf("expected fallback offset +03:30, got %d seconds", offset)
	}
}

func TestTehranDateRollover(t *testing.T) {
	loc := loadTehranLocation("Asia/Tehran")
	// Tehran is UTC+03:30. 20:29 UTC on 2026-08-25 is 23:59 Tehran, still
	// the same calendar day; 20:30 UTC crosses into the next Tehran day.
	before := time.Date(2026, 8, 25, 20, 29, 0, 0, time.UTC)
	after := time.Date(2026, 8, 25, 20, 30, 0, 0, time.UTC)

	gotBefore := tehranDate(before, loc)
	gotAfter := tehranDate(after, loc)

	if gotBefore != "2026-08-25" {
		t.Fatalf("tehranDate(before) = %q, want 2026-08-25", gotBefore)
	}
	if gotAfter != "2026-08-26" {
		t.Fatalf("tehranDate(after) = %q, want 2026-08-26 (rollover)", gotAfter)
	}
}

func TestTehranDateFixedZoneFallback(t *testing.T) {
	loc := loadTehranLocation("Not/AZone")
	before := time.Date(2026, 8, 25, 20, 29, 0, 0, time.UTC)
	after := time.Date(2026, 8, 25, 20, 30, 0, 0, time.UTC)
	if got := tehranDate(before, loc); got != "2026-08-25" {
		t.Fatalf("tehranDate(before, fallback) = %q, want 2026-08-25", got)
	}
	if got := tehranDate(after, loc); got != "2026-08-26" {
		t.Fatalf("tehranDate(after, fallback) = %q, want 2026-08-26", got)
	}
}
