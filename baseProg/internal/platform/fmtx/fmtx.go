// Package fmtx holds the one Tehran location and thousands
// formatter shared by currency, chart and telegram (C-P2-16).
package fmtx

import (
	"strconv"
	"strings"
	"time"
)

// Tehran is Asia/Tehran with a fixed +03:30 fallback so a container
// without tzdata never silently prints UTC under a Tehran label.
var Tehran = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return loc
	}
	return time.FixedZone("+0330", 3*3600+30*60)
}()

// GroupThousands groups the integer part of a decimal string.
func GroupThousands(s string) string {
	intPart, frac, hasFrac := strings.Cut(s, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i := 0; i < len(intPart); i++ {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(intPart[i])
	}
	out := b.String()
	if hasFrac {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// Thousands renders a price with comma separators, trimming
// fractional trailing zeros.
func Thousands(v float64) string {
	return GroupThousands(strconv.FormatFloat(v, 'f', -1, 64))
}
