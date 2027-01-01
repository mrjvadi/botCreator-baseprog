package cdn

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baseprog/internal/platform/diskcap"
)

func diskcapStore(t *testing.T, capBytes int64) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.diskCap = capBytes
	s.SetQuota(1 << 30)
	return s
}

func plant(t *testing.T, s *Store, name string, size int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.dir, name), make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Round 2 defect 4a: two owners reserving at once cannot jointly
// cross the service cap; the other owner's in-flight reservation
// counts. Real disk bytes (audit.log + a file without meta) count
// too, not only meta Size.
func TestDiskCapConcurrentOwners(t *testing.T) {
	s := diskcapStore(t, 2000)
	plant(t, s, "audit.log", 500)
	plant(t, s, "orphan-no-meta", 500)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, owner := range []string{"owner-a", "owner-b"} {
		wg.Add(1)
		go func(i int, owner string) {
			defer wg.Done()
			_, errs[i] = s.SaveWithOwner(make([]byte, 600), "f.bin", "application/octet-stream", "", owner)
		}(i, owner)
	}
	wg.Wait()
	var ok, rejected int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, diskcap.ErrCapExceeded):
			rejected++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || rejected != 1 {
		t.Fatalf("ok=%d rejected=%d, want exactly one winner", ok, rejected)
	}
	rep, err := s.DiskUsageReport()
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsedBytes > 2000 {
		t.Fatalf("real disk used=%d over cap 2000", rep.UsedBytes)
	}
}

// Round 2 defect 4b: an unknown-size stream reserves a capped
// allowance before copying; a crossing stream is rejected and the
// bytes on disk never exceed the cap, and nothing becomes visible.
func TestDiskCapUnknownSizeRejectedBeforeCrossing(t *testing.T) {
	s := diskcapStore(t, 1500)
	plant(t, s, "audit.log", 1000)
	_, err := s.SaveReaderWithOwner(bytes.NewReader(make([]byte, 600)), "big.bin", "application/octet-stream", "", "owner-a")
	if err == nil {
		t.Fatal("crossing unknown-size stream accepted")
	}
	used, err := diskcap.DirUsage(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if used > 1500 {
		t.Fatalf("disk used=%d over cap 1500 after rejection", used)
	}
	files, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("rejected stream became visible: %+v", files)
	}
	// A fitting unknown-size stream still works: 300 data bytes
	// plus its sidecar fit the 500 bytes left under the cap
	// (round 3: the allowance reserves the sidecar too, so the
	// 400-byte stream that fit data-only no longer fits).
	meta, err := s.SaveReaderWithOwner(strings.NewReader(strings.Repeat("x", 300)), "ok.bin", "text/plain", "", "owner-a")
	if err != nil {
		t.Fatalf("fitting unknown-size stream rejected: %v", err)
	}
	if meta.Size != 300 {
		t.Fatalf("size=%d", meta.Size)
	}
	// Now real disk (audit 1000 + data 300 + sidecar) leaves no room
	// for another 400 even though meta sizes alone would fit.
	if _, err := s.SaveReaderWithOwner(bytes.NewReader(make([]byte, 400)), "big2.bin", "application/octet-stream", "", "owner-b"); err == nil {
		t.Fatal("second stream accepted over real disk cap")
	}
}

// Round 2 defect 4c: the reported total is the real disk total:
// data + sidecar + audit.log + file without meta.
func TestDiskUsageReportCountsEverything(t *testing.T) {
	s := diskcapStore(t, diskcap.CapBytes)
	plant(t, s, "audit.log", 123)
	plant(t, s, "orphan-no-meta", 456)
	if _, err := s.SaveWithOwner(make([]byte, 100), "f.bin", "application/octet-stream", "", "owner-a"); err != nil {
		t.Fatal(err)
	}
	rep, err := s.DiskUsageReport()
	if err != nil {
		t.Fatal(err)
	}
	real, err := diskcap.DirUsage(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsedBytes != real {
		t.Fatalf("report used=%d, real disk=%d", rep.UsedBytes, real)
	}
	if rep.UsedBytes <= 123+456+100 {
		t.Fatalf("sidecar bytes not counted: used=%d", rep.UsedBytes)
	}
	if rep.Service != "cdn" || rep.CapBytes != diskcap.CapBytes {
		t.Fatalf("report=%+v", rep)
	}
}

// sidecarBytes is the exact meta sidecar size for the boundary
// probes: same fields the store publishes, with a 9-fractional-digit
// timestamp (the store normalizes to that fixed length).
func sidecarBytes(t *testing.T, filename, contentType, owner string, size int64) int64 {
	t.Helper()
	b, err := json.Marshal(Meta{
		ID: strings.Repeat("0", 32), Filename: filename, ContentType: contentType,
		Size: size, Owner: owner,
		UploadedAt: time.Date(2027, 1, 1, 0, 0, 0, 123456789, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	return int64(len(b))
}

func realDisk(t *testing.T, s *Store) int64 {
	t.Helper()
	used, err := diskcap.DirUsage(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	return used
}

func visibleFiles(t *testing.T, s *Store) int {
	t.Helper()
	files, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

// Round 3 defect 4 (inspector REJECT checkpoint 78), known size:
// the reservation counts the new file's sidecar, so the inspector
// probe (cap 2000, audit 1000, save 1000) is now rejected instead
// of landing at 2179; an exact-to-cap save including its sidecar
// is admitted to the byte and one byte more is rejected invisible.
func TestDiskCapKnownSizeSidecarBoundary(t *testing.T) {
	sidecar := sidecarBytes(t, "f.bin", "application/octet-stream", "owner-a", 1000)

	// Inspector probe verbatim.
	s := diskcapStore(t, 2000)
	plant(t, s, "audit.log", 1000)
	if _, err := s.SaveWithOwner(make([]byte, 1000), "f.bin", "application/octet-stream", "", "owner-a"); !errors.Is(err, diskcap.ErrCapExceeded) {
		t.Fatalf("inspector probe err=%v, want ErrCapExceeded", err)
	}
	if used := realDisk(t, s); used != 1000 {
		t.Fatalf("disk=%d after rejection, want audit only 1000", used)
	}
	if n := visibleFiles(t, s); n != 0 {
		t.Fatalf("rejected save visible: %d files", n)
	}

	// Exact to the cap including sidecar: admitted, disk == cap.
	capExact := 1000 + 1000 + sidecar
	s = diskcapStore(t, capExact)
	plant(t, s, "audit.log", 1000)
	if _, err := s.SaveWithOwner(make([]byte, 1000), "f.bin", "application/octet-stream", "", "owner-a"); err != nil {
		t.Fatalf("exact-to-cap save rejected: %v", err)
	}
	if used := realDisk(t, s); used != capExact {
		t.Fatalf("disk=%d, want exactly cap %d (sidecar %d)", used, capExact, sidecar)
	}
	if n := visibleFiles(t, s); n != 1 {
		t.Fatalf("exact save not visible: %d files", n)
	}
	// One more byte does not fit.
	if _, err := s.SaveWithOwner([]byte("x"), "g.bin", "text/plain", "", "owner-a"); !errors.Is(err, diskcap.ErrCapExceeded) {
		t.Fatalf("one byte over full cap err=%v, want ErrCapExceeded", err)
	}
	if used := realDisk(t, s); used != capExact {
		t.Fatalf("disk=%d after over-cap rejection, want %d", used, capExact)
	}

	// One byte over the exact fit: rejected before writing.
	s = diskcapStore(t, capExact-1)
	plant(t, s, "audit.log", 1000)
	if _, err := s.SaveWithOwner(make([]byte, 1000), "f.bin", "application/octet-stream", "", "owner-a"); !errors.Is(err, diskcap.ErrCapExceeded) {
		t.Fatalf("one byte over exact fit err=%v, want ErrCapExceeded", err)
	}
	if used := realDisk(t, s); used != 1000 {
		t.Fatalf("disk=%d after rejection, want audit only 1000", used)
	}
	if n := visibleFiles(t, s); n != 0 {
		t.Fatalf("rejected save visible: %d files", n)
	}
}

// Round 3 defect 4, unknown size: the allowance reserves the
// sidecar too, so the inspector probe (cap 1500, audit 1000,
// stream 500) is now rejected invisible instead of landing at
// 1677; a stream exactly filling the cap including its sidecar is
// admitted to the byte and one byte more is rejected invisible.
func TestDiskCapUnknownSizeSidecarBoundary(t *testing.T) {
	sidecar := sidecarBytes(t, "f.bin", "application/octet-stream", "owner-a", 500)

	// Inspector probe verbatim.
	s := diskcapStore(t, 1500)
	plant(t, s, "audit.log", 1000)
	if _, err := s.SaveReaderWithOwner(bytes.NewReader(make([]byte, 500)), "f.bin", "application/octet-stream", "", "owner-a"); err == nil {
		t.Fatal("inspector probe stream accepted over cap with sidecar")
	}
	if used := realDisk(t, s); used != 1000 {
		t.Fatalf("disk=%d after rejection, want audit only 1000", used)
	}
	if n := visibleFiles(t, s); n != 0 {
		t.Fatalf("rejected stream visible: %d files", n)
	}

	// Exact to the cap including sidecar: admitted, disk == cap.
	capExact := 1000 + 500 + sidecar
	s = diskcapStore(t, capExact)
	plant(t, s, "audit.log", 1000)
	meta, err := s.SaveReaderWithOwner(bytes.NewReader(make([]byte, 500)), "f.bin", "application/octet-stream", "", "owner-a")
	if err != nil {
		t.Fatalf("exact-to-cap stream rejected: %v", err)
	}
	if meta.Size != 500 {
		t.Fatalf("size=%d", meta.Size)
	}
	if used := realDisk(t, s); used != capExact {
		t.Fatalf("disk=%d, want exactly cap %d (sidecar %d)", used, capExact, sidecar)
	}
	if n := visibleFiles(t, s); n != 1 {
		t.Fatalf("exact stream not visible: %d files", n)
	}

	// One byte more than the exact fit: rejected, invisible.
	s = diskcapStore(t, capExact)
	plant(t, s, "audit.log", 1000)
	if _, err := s.SaveReaderWithOwner(bytes.NewReader(make([]byte, 501)), "f.bin", "application/octet-stream", "", "owner-a"); err == nil {
		t.Fatal("one byte over exact fit stream accepted")
	}
	if used := realDisk(t, s); used != 1000 {
		t.Fatalf("disk=%d after rejection, want audit only 1000", used)
	}
	if n := visibleFiles(t, s); n != 0 {
		t.Fatalf("rejected stream visible: %d files", n)
	}
}
