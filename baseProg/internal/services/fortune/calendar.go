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
	name = strings.TrimSpace(name)
	if name == "" {
		log.Printf("fortune: timezone is empty; daily uses Asia/Tehran fallback")
		name = "Asia/Tehran"
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	if name != "Asia/Tehran" {
		log.Printf("fortune: invalid timezone %q; daily uses Asia/Tehran fallback", name)
		if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
			return loc
		}
	}
	// Only missing tzdata for Asia/Tehran gets the fixed offset.
	return time.FixedZone("+0330", int((3*time.Hour + 30*time.Minute).Seconds()))
}

// tehranDate formats t as a calendar date (YYYY-MM-DD) in loc — the
// "daily" endpoint's rollover boundary. Deliberately a plain calendar
// date string, not a timestamp: DailyIndex hashes it directly, so the
// selected ghazal changes exactly once per Tehran calendar day.
func tehranDate(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}
