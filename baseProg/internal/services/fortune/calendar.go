package fortune

import (
	"log"
	"strings"
	"time"
)

// loadTehranLocation resolves FORTUNE_TIMEZONE (default "Asia/Tehran").
// If the system has no tzdata for it (a minimal container image, say),
// this falls back to a fixed +03:30 offset — Iran hasn't observed DST
// since 2022, so a fixed offset is a safe approximation, just one that
// won't self-correct if that ever changes again.
func loadTehranLocation(name string) *time.Location {
	loc, _ := loadTimezone(name)
	return loc
}

// loadTimezone reports validity: an empty or invalid configured
// timezone is invalid (loud degraded daily, E2-P2-13), never a silent
// fallback. Only missing tzdata for Asia/Tehran itself is valid with
// the fixed +03:30 offset.
func loadTimezone(name string) (*time.Location, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		log.Printf("fortune: DEGRADED timezone is empty; daily unavailable until FORTUNE_TIMEZONE is set")
		return time.UTC, false
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc, true
	}
	if name == "Asia/Tehran" {
		return time.FixedZone("+0330", int((3*time.Hour + 30*time.Minute).Seconds())), true
	}
	log.Printf("fortune: DEGRADED invalid timezone %q; daily unavailable until it is fixed", name)
	return time.UTC, false
}

// tehranDate formats t as a calendar date (YYYY-MM-DD) in loc — the
// "daily" endpoint's rollover boundary. Deliberately a plain calendar
// date string, not a timestamp: DailyIndex hashes it directly, so the
// selected ghazal changes exactly once per Tehran calendar day.
func tehranDate(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}
