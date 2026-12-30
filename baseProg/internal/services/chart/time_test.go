package chart

import (
	"strings"
	"testing"
	"time"
)

// TestToJalali pins the conversion against dates whose Jalali equivalent
// is independently known — Nowruz (always 1 Farvardin), the day before it
// (always the last of Esfand), and a leap year's 30 Esfand, which is the
// one date a wrong leap rule gets wrong.
func TestToJalali(t *testing.T) {
	cases := []struct {
		g          string
		jy, jm, jd int
	}{
		{"2026-03-21", 1405, 1, 1},   // Nowruz 1405
		{"2026-03-20", 1404, 12, 29}, // the day before
		{"2026-09-18", 1405, 6, 27},
		{"2025-03-21", 1404, 1, 1},
		{"2024-03-20", 1403, 1, 1}, // Nowruz falls on the 20th in some years
		{"2022-03-21", 1401, 1, 1},
		{"2000-01-01", 1378, 10, 11},
		{"2020-02-29", 1398, 12, 10}, // a Gregorian leap day
	}
	for _, tc := range cases {
		g, err := time.Parse("2006-01-02", tc.g)
		if err != nil {
			t.Fatal(err)
		}
		jy, jm, jd := toJalali(g.Date())
		if jy != tc.jy || jm != tc.jm || jd != tc.jd {
			t.Errorf("toJalali(%s) = %d-%02d-%02d, want %d-%02d-%02d", tc.g, jy, jm, jd, tc.jy, tc.jm, tc.jd)
		}
	}
}

// TestFormatStamp_FollowsTheLabelsLanguage: a Persian reader handed
// "2026-09-18 09:48 UTC" has to do two conversions to answer "is this
// recent?".
func TestFormatStamp_FollowsTheLabelsLanguage(t *testing.T) {
	when := time.Date(2026, 9, 18, 6, 12, 0, 0, time.UTC)

	if got, want := formatStamp(when, false), "2026-09-18 06:12 UTC"; got != want {
		t.Errorf("LTR stamp = %q, want %q", got, want)
	}

	fa := formatStamp(when, true)
	if !strings.HasPrefix(fa, rightToLeftMark) {
		t.Error("the Persian stamp must open with an RTL mark, or its leading day number lands at the far left")
	}
	if !strings.Contains(fa, "شهریور") {
		t.Errorf("Persian stamp = %q, want a Jalali month name", fa)
	}
	// 06:12 UTC is 09:42 in Tehran (+03:30) — the whole point of stamping
	// a Persian card in Tehran time.
	if !strings.Contains(fa, "09:42") {
		t.Errorf("Persian stamp = %q, want the Tehran wall clock 09:42", fa)
	}
	// Latin figures, like the price beside it: one card showing two
	// numeral systems reads as a mistake.
	if strings.ContainsAny(fa, "۰۱۲۳۴۵۶۷۸۹") {
		t.Errorf("Persian stamp = %q, want Latin digits", fa)
	}
}

func TestPersianDigits(t *testing.T) {
	if got, want := persianDigits("27 · 13:42"), "۲۷ · ۱۳:۴۲"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := persianDigits("شهریور"); got != "شهریور" {
		t.Errorf("non-digits must pass through unchanged, got %q", got)
	}
}
