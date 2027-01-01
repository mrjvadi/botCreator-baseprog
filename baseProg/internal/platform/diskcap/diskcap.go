// Package diskcap is the shared per-service disk cap guard
// (LAW-BASEPROG-DISK-01): no service may use more than 2 GB of
// service-owned disk, usage is measured in bytes, 80 percent warns,
// and a write that would cross the cap is rejected before writing.
package diskcap

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
)

// CapBytes is the owner disk cap per service: 2 GB.
const CapBytes int64 = 2_000_000_000

// WarnBytes is the warning threshold: 80 percent of the cap.
const WarnBytes int64 = CapBytes * 80 / 100

// ErrCapExceeded is returned when a write would cross the cap.
var ErrCapExceeded = errors.New("diskcap: service disk cap exceeded")

// Level is the usage level against the cap.
type Level int

const (
	LevelOK Level = iota
	LevelWarn
	LevelOver
)

func (l Level) String() string {
	switch l {
	case LevelWarn:
		return "warn"
	case LevelOver:
		return "over"
	default:
		return "ok"
	}
}

// LevelOf classifies used bytes against the cap.
func LevelOf(used int64) Level { return LevelOfCap(CapBytes, used) }

// LevelOfCap classifies used bytes against an explicit cap (80
// percent of that cap warns).
func LevelOfCap(capBytes, used int64) Level {
	switch {
	case used > capBytes:
		return LevelOver
	case used >= capBytes*80/100:
		return LevelWarn
	default:
		return LevelOK
	}
}

// Report is one service's measured disk use against the cap. The
// periodic reporter in cmd/server and every guarded write path build
// it from the same measurement the guard checks, so the reported
// number and the enforced number never drift apart.
type Report struct {
	Service   string
	UsedBytes int64
	CapBytes  int64
	WarnBytes int64
	Level     Level
}

// Percent is used as a percentage of the cap (one decimal is enough
// for a log line; the byte counts are the exact numbers).
func (r Report) Percent() float64 {
	if r.CapBytes <= 0 {
		return 0
	}
	return float64(r.UsedBytes) * 100 / float64(r.CapBytes)
}

// ReportFor builds the usage report for one service.
func ReportFor(service string, used int64) Report {
	return Report{Service: service, UsedBytes: used, CapBytes: CapBytes,
		WarnBytes: WarnBytes, Level: LevelOf(used)}
}

// Log writes the usage report as one explicit log line; at or above
// the 80 percent warning threshold the line is a WARNING, so a
// service sitting at 97 percent of the cap warns in the system log,
// not only in a human report.
func (r Report) Log() {
	if r.Level == LevelOK {
		log.Printf("diskcap: usage service=%s used=%d cap=%d percent=%.1f level=%s",
			r.Service, r.UsedBytes, r.CapBytes, r.Percent(), r.Level)
		return
	}
	log.Printf("diskcap: WARNING service=%s used=%d cap=%d warn=%d percent=%.1f level=%s: disk use at or above 80 percent of the 2 GB cap",
		r.Service, r.UsedBytes, r.CapBytes, r.WarnBytes, r.Percent(), r.Level)
}

// WarnIfNeeded logs a WARNING when used is at or above WarnBytes
// (80 percent) and returns the level. Every production write path
// and the periodic reporter call it with the real measured usage.
func WarnIfNeeded(service string, used int64) Level {
	r := ReportFor(service, used)
	if r.Level != LevelOK {
		r.Log()
	}
	return r.Level
}

// Check rejects a write of incoming bytes on top of used bytes when
// it would cross the cap. Negative inputs are rejected fail-closed.
func Check(used, incoming int64) error { return CheckCap(CapBytes, used, incoming) }

// CheckCap is Check against an explicit cap.
func CheckCap(capBytes, used, incoming int64) error {
	if used < 0 || incoming < 0 {
		return fmt.Errorf("%w: negative usage used=%d incoming=%d", ErrCapExceeded, used, incoming)
	}
	if used > capBytes || incoming > capBytes-used {
		return fmt.Errorf("%w: used=%d incoming=%d cap=%d", ErrCapExceeded, used, incoming, capBytes)
	}
	return nil
}

// DirUsage measures the bytes of regular files under root. A missing
// root measures 0; any other error is returned fail-closed.
func DirUsage(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

// CheckDir measures root and rejects a write that would cross the cap.
func CheckDir(root string, incoming int64) error {
	used, err := DirUsage(root)
	if err != nil {
		return fmt.Errorf("%w: measure %s: %v", ErrCapExceeded, root, err)
	}
	return Check(used, incoming)
}
