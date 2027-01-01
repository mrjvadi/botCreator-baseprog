package cdn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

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
	// A fitting unknown-size stream still works.
	meta, err := s.SaveReaderWithOwner(strings.NewReader(strings.Repeat("x", 400)), "ok.bin", "text/plain", "", "owner-a")
	if err != nil {
		t.Fatalf("fitting unknown-size stream rejected: %v", err)
	}
	if meta.Size != 400 {
		t.Fatalf("size=%d", meta.Size)
	}
	// Now real disk (audit 1000 + data 400 + sidecar) leaves no room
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
