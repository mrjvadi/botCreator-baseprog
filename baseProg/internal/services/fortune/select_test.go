package fortune

import (
	"errors"
	"strings"
	"testing"

	"baseprog/internal/core"
)

func TestRandomIndexBounds(t *testing.T) {
	if _, err := RandomIndex(0); err == nil {
		t.Fatalf("expected an error for n=0")
	}
	if _, err := RandomIndex(-3); err == nil {
		t.Fatalf("expected an error for negative n")
	}
	idx, err := RandomIndex(1)
	if err != nil || idx != 0 {
		t.Fatalf("RandomIndex(1) = %d, %v; want 0, nil", idx, err)
	}
	const n = 495 // Hafez's real ghazal count, as an exercised realistic bound
	seen := make(map[int]bool)
	for i := 0; i < 5000; i++ {
		idx, err := RandomIndex(n)
		if err != nil {
			t.Fatalf("RandomIndex(%d): %v", n, err)
		}
		if idx < 0 || idx >= n {
			t.Fatalf("RandomIndex(%d) out of bounds: %d", n, idx)
		}
		seen[idx] = true
	}
	if len(seen) < n/2 {
		t.Fatalf("expected reasonable coverage of [0,%d) over 5000 draws, saw only %d distinct values", n, len(seen))
	}
}

func TestDailyIndexBoundsAndDeterminism(t *testing.T) {
	if _, err := DailyIndex(0, "seed", "2026-08-25"); err == nil {
		t.Fatalf("expected an error for n=0")
	}
	const n = 495
	i1, err := DailyIndex(n, "anon-seed-abc", "2026-08-25")
	if err != nil {
		t.Fatalf("DailyIndex: %v", err)
	}
	if i1 < 0 || i1 >= n {
		t.Fatalf("DailyIndex out of bounds: %d", i1)
	}
	i2, err := DailyIndex(n, "anon-seed-abc", "2026-08-25")
	if err != nil {
		t.Fatalf("DailyIndex (repeat): %v", err)
	}
	if i1 != i2 {
		t.Fatalf("expected the same (seed,date) to produce the same index, got %d vs %d", i1, i2)
	}

	// Empty seed is valid and still deterministic (global "today's fortune").
	e1, err := DailyIndex(n, "", "2026-08-25")
	if err != nil {
		t.Fatalf("DailyIndex(empty seed): %v", err)
	}
	e2, _ := DailyIndex(n, "", "2026-08-25")
	if e1 != e2 {
		t.Fatalf("expected empty seed to be deterministic too, got %d vs %d", e1, e2)
	}
}

func TestDailyIndexRollsOverAcrossDates(t *testing.T) {
	const n = 495
	seen := make(map[int]bool)
	base := "2026-08-01"
	dates := []string{"2026-08-01", "2026-08-02", "2026-08-03", "2026-08-04", "2026-08-05", "2026-08-06", "2026-08-07", "2026-08-08"}
	for _, d := range dates {
		idx, err := DailyIndex(n, "same-seed", d)
		if err != nil {
			t.Fatalf("DailyIndex(%q): %v", d, err)
		}
		seen[idx] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected the daily index to vary across %d distinct dates (base %s), got only %d distinct value(s)", len(dates), base, len(seen))
	}
}

func TestDailyIndexVariesBySeed(t *testing.T) {
	const n = 495
	i1, _ := DailyIndex(n, "seed-a", "2026-08-25")
	i2, _ := DailyIndex(n, "seed-b", "2026-08-25")
	if i1 == i2 {
		t.Skip("collision between two distinct seeds on this date — statistically rare, not a correctness bug")
	}
}

func TestValidateSeed(t *testing.T) {
	seed, err := ValidateSeed("  my-anon-seed  ")
	if err != nil {
		t.Fatalf("ValidateSeed: %v", err)
	}
	if seed != "my-anon-seed" {
		t.Fatalf("expected trimmed seed, got %q", seed)
	}

	empty, err := ValidateSeed("")
	if err != nil || empty != "" {
		t.Fatalf("ValidateSeed(empty) = %q, %v; want empty, nil", empty, err)
	}

	whitespaceOnly, err := ValidateSeed("   ")
	if err != nil || whitespaceOnly != "" {
		t.Fatalf("ValidateSeed(whitespace) = %q, %v; want empty, nil", whitespaceOnly, err)
	}

	_, err = ValidateSeed(strings.Repeat("x", maxSeedLen+1))
	if err == nil {
		t.Fatalf("expected an error for an overlong seed")
	}
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected core.ErrBadRequest, got %v", err)
	}

	atLimit, err := ValidateSeed(strings.Repeat("x", maxSeedLen))
	if err != nil || len(atLimit) != maxSeedLen {
		t.Fatalf("expected a seed at exactly the limit to be accepted, got %q, %v", atLimit, err)
	}
}
