package telegram

import (
	"strings"
	"testing"
	"time"
)

func TestFormatThousandsIntegersAndFractions(t *testing.T) {
	tests := map[float64]string{
		0:           "0",
		5:           "5",
		999:         "999",
		1000:        "1,000",
		1879950:     "1,879,950",
		12140588045: "12,140,588,045",
		-1000:       "-1,000",
		1234.5:      "1,234.5",
	}
	for in, want := range tests {
		if got := formatThousands(in); got != want {
			t.Errorf("formatThousands(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestCurrencyLabel(t *testing.T) {
	tests := map[string]string{
		"IRR": "ریال",
		"IRT": "تومان",
		"USD": "دلار آمریکا",
		"":    "",
		"XYZ": "XYZ", // unknown code falls back to itself, never guessed
	}
	for code, want := range tests {
		if got := currencyLabel(code); got != want {
			t.Errorf("currencyLabel(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestFormatMessageIncludesLabelPriceUnitAndTimestamp(t *testing.T) {
	// 12:00:00 UTC is 15:30:00 in Tehran (UTC+3:30, no DST) — the message
	// must show the Tehran wall-clock time, not the raw UTC instant.
	occurredAt := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	msg := formatMessage(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 187995, Currency: "IRT", Direction: "up", OccurredAt: occurredAt})
	for _, want := range []string{"دلار", "187,995", "تومان", "2026-09-09 15:30:00", "📈"} {
		if !strings.Contains(msg, want) {
			t.Errorf("formatMessage() = %q, missing %q", msg, want)
		}
	}
}

func TestFormatMessageOmitsMissingTimestamp(t *testing.T) {
	msg := formatMessage(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 100, Currency: "IRT", Direction: "up"})
	if strings.Contains(msg, "🕒") {
		t.Errorf("formatMessage() with no OccurredAt should omit the timestamp line: %q", msg)
	}
}

func TestFormatMessageIncludesDailyRangeWhenPresent(t *testing.T) {
	msg := formatMessage(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 236278, Currency: "IRT", Direction: "up", DailyMin: 235942, DailyMax: 236610})
	for _, want := range []string{"📊", "235,942", "236,610"} {
		if !strings.Contains(msg, want) {
			t.Errorf("formatMessage() = %q, missing %q", msg, want)
		}
	}
}

func TestFormatMessageOmitsDailyRangeWhenAbsent(t *testing.T) {
	msg := formatMessage(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 100, Currency: "IRT", Direction: "up"})
	if strings.Contains(msg, "📊") {
		t.Errorf("formatMessage() with no daily range should omit that line: %q", msg)
	}
}

func TestFormatMessageShowsDownArrowForADecrease(t *testing.T) {
	msg := formatMessage(symbolPriceChangedEvent{Symbol: "usd", Label: "دلار", Price: 100, Currency: "IRT", Direction: "down"})
	if !strings.Contains(msg, "📉") {
		t.Errorf("formatMessage() with direction=down should include 📉: %q", msg)
	}
	if strings.Contains(msg, "📈") {
		t.Errorf("formatMessage() with direction=down should not include 📈: %q", msg)
	}
}
