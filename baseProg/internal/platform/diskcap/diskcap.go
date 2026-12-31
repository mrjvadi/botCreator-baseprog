// Package diskcap is the shared per-service disk cap guard
// (LAW-BASEPROG-DISK-01): no service may use more than 2 GB of
// service-owned disk, usage is measured in bytes, 80 percent warns,
// and a write that would cross the cap is rejected before writing.
package diskcap

import (
	"errors"
	"fmt"
	"io/fs"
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
func LevelOf(used int64) Level {
	switch {
	case used > CapBytes:
		return LevelOver
	case used >= WarnBytes:
		return LevelWarn
	default:
		return LevelOK
	}
}

// Check rejects a write of incoming bytes on top of used bytes when
// it would cross the cap. Negative inputs are rejected fail-closed.
func Check(used, incoming int64) error {
	if used < 0 || incoming < 0 {
		return fmt.Errorf("%w: negative usage used=%d incoming=%d", ErrCapExceeded, used, incoming)
	}
	if used > CapBytes || incoming > CapBytes-used {
		return fmt.Errorf("%w: used=%d incoming=%d cap=%d", ErrCapExceeded, used, incoming, CapBytes)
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
