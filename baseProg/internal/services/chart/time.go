package chart

import (
	"fmt"
	"strings"
	"time"
)

// tehran is the zone Persian cards are stamped in. Loaded once, with a
// fixed +03:30 fallback so a container without tzdata still prints a
// Tehran wall clock rather than silently falling back to UTC under a
// Persian label — the one outcome that would be actively misleading.
var tehran = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return loc
	}
	return time.FixedZone("+0330", 3*3600+30*60)
}()

// rightToLeftMark opens the Persian stamp. It is not decoration: the
// string starts with a number ("۲۷ شهریور…"), and without an explicit
// mark the rasterizer lays that leading digit run out as though the line
// began left-to-right, which puts the day at the far LEFT — the date then
// reads ۱۳:۴۲ · ۱۴۰۵ شهریور ۲۷ from right to left, with the day where the
// time belongs. Verified against resvg rather than assumed; the same
// string renders correctly with this one character in front of it.
const rightToLeftMark = "\u200F"

var persianMonths = [...]string{
	"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
	"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
}

// formatStamp writes when the card was priced, in the reader's own
// calendar: a Persian card gets a Jalali date in Tehran time, everything
// else an ISO date in UTC. A Persian reader being handed "2026-09-18 09:48
// UTC" is being asked to do two conversions to answer "is this recent?".
func formatStamp(t time.Time, rtl bool) string {
	if !rtl {
		return t.UTC().Format("2006-01-02 15:04") + " UTC"
	}
	local := t.In(tehran)
	jy, jm, jd := toJalali(local.Date())
	// Latin figures, like every other number on the card. Persian
	// numerals were tried and dropped: the price beside this date is read
	// as a figure, and one card showing two different numeral systems
	// reads as a mistake.
	return rightToLeftMark + fmt.Sprintf("%d %s %d · %02d:%02d",
		jd, persianMonths[jm-1], jy, local.Hour(), local.Minute())
}

// persianDigits swaps ASCII digits for their Persian forms. Applied only
// to the Persian stamp — the price itself stays in Latin figures, which is
// how prices are written in Persian financial media.
func persianDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune('۰' + (r - '0'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// toJalali converts a Gregorian date to the Solar Hijri (Jalali) calendar.
//
// The standard day-count algorithm: convert to a day number, then walk the
// 33-year Jalali leap cycle. Written out rather than pulled in as a
// dependency — it is thirty lines, it has no configuration, and its
// correctness is pinned by tests against known dates (Nowruz, leap years,
// year boundaries).
func toJalali(gy int, gmonth time.Month, gd int) (jy, jm, jd int) {
	gm := int(gmonth)
	gDaysInMonth := [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 + gd
	for i := 0; i < gm-1; i++ {
		days += gDaysInMonth[i]
	}

	jy = -1595 + 33*(days/12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	if days < 186 {
		return jy, 1 + days/31, 1 + days%31
	}
	return jy, 7 + (days-186)/30, 1 + (days-186)%30
}
