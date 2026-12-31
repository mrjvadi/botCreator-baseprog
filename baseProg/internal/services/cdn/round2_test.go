package cdn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Delete audit is fail-closed: a broken audit.log refuses the
// delete with an explicit error and the file survives.
func TestRound2DeleteAuditFailClosed(t *testing.T) {
	s := testService(t)
	meta, err := s.store.SaveWithOwner([]byte("data"), "a.txt", "text/plain", "", "proj-a")
	if err != nil {
		t.Fatal(err)
	}
	// Break the audit log: a directory where the file belongs.
	auditPath := filepath.Join(s.store.dir, "audit.log")
	os.Remove(auditPath)
	if err := os.Mkdir(auditPath, 0o700); err != nil {
		t.Fatal(err)
	}
	deleted, err := s.store.DeleteForOwner(meta.ID, "proj-a")
	if err == nil || deleted {
		t.Fatalf("delete with broken audit = %v %v, want explicit refusal", deleted, err)
	}
	if _, err := s.store.GetMeta(meta.ID); err != nil {
		t.Fatalf("file must survive refused delete: %v", err)
	}
	// Repair: delete now succeeds and is audited.
	os.Remove(auditPath)
	deleted, err = s.store.DeleteForOwner(meta.ID, "proj-a")
	if err != nil || !deleted {
		t.Fatalf("delete after audit repair = %v %v", deleted, err)
	}
	audit, err := os.ReadFile(auditPath)
	if err != nil || len(audit) == 0 {
		t.Fatalf("audit line missing: %v", err)
	}
}

// gatedReader blocks mid-stream until released.
type gatedReader struct {
	first   []byte
	release chan struct{}
	done    bool
}

func (g *gatedReader) Read(p []byte) (int, error) {
	if !g.done {
		g.done = true
		return copy(p, g.first), nil
	}
	<-g.release
	return 0, errors.New("stream ended")
}

// A slow streaming upload holds no store lock: list, get, delete
// and another save all complete while the copy is blocked.
func TestRound2SlowUploadDoesNotBlockStore(t *testing.T) {
	s := testService(t)
	existing, err := s.store.SaveWithOwner([]byte("old"), "old.txt", "text/plain", "", "proj-a")
	if err != nil {
		t.Fatal(err)
	}
	gate := &gatedReader{first: []byte("chunk"), release: make(chan struct{})}
	uploadDone := make(chan error, 1)
	go func() {
		_, err := s.store.SaveReaderWithOwner(gate, "big.bin", "application/octet-stream", "", "proj-b")
		uploadDone <- err
	}()
	// Give the upload time to reach the blocked read.
	time.Sleep(100 * time.Millisecond)

	opsDone := make(chan error, 1)
	go func() {
		if _, err := s.store.ListForOwner("proj-a"); err != nil {
			opsDone <- err
			return
		}
		if _, err := s.store.GetMetaForOwner(existing.ID, "proj-a"); err != nil {
			opsDone <- err
			return
		}
		if _, err := s.store.SaveWithOwner([]byte("chart"), "c.png", "image/png", "", PlatformOwner); err != nil {
			opsDone <- err
			return
		}
		if _, err := s.store.DeleteForOwner(existing.ID, "proj-a"); err != nil {
			opsDone <- err
			return
		}
		opsDone <- nil
	}()
	select {
	case err := <-opsDone:
		if err != nil {
			t.Fatalf("store op during slow upload: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("list/get/save/delete blocked behind slow upload copy")
	}
	close(gate.release)
	if err := <-uploadDone; err == nil {
		t.Fatal("gated stream error must surface")
	}
}

// Fetch-lock map is reference-counted (empties after use) and
// capped with explicit rejection.
func TestRound2FetchLockMapBounded(t *testing.T) {
	s := testService(t)
	for i := 0; i < 200; i++ {
		release, ok := s.acquireFetchLock(fmt.Sprintf("k%d", i))
		if !ok {
			t.Fatalf("acquire %d rejected", i)
		}
		release()
	}
	s.fetchMu.Lock()
	n := len(s.fetchLocks)
	s.fetchMu.Unlock()
	if n != 0 {
		t.Fatalf("fetch lock map retained %d entries after release", n)
	}
	var releases []func()
	for i := 0; i < maxFetchLocks; i++ {
		release, ok := s.acquireFetchLock(fmt.Sprintf("cap%d", i))
		if !ok {
			t.Fatalf("acquire cap %d rejected early", i)
		}
		releases = append(releases, release)
	}
	if _, ok := s.acquireFetchLock("one-too-many"); ok {
		t.Fatal("fetch lock cap not enforced")
	}
	// Same key still joins the existing entry at the cap.
	joined := make(chan func(), 1)
	go func() {
		release, ok := s.acquireFetchLock("cap0")
		if !ok {
			joined <- nil
			return
		}
		joined <- release
	}()
	releases[0]()
	releases = releases[1:]
	select {
	case release := <-joined:
		if release == nil {
			t.Fatal("joining existing key at cap rejected")
		}
		release()
	case <-time.After(2 * time.Second):
		t.Fatal("joining existing key deadlocked")
	}
	for _, release := range releases {
		release()
	}
	s.fetchMu.Lock()
	n = len(s.fetchLocks)
	s.fetchMu.Unlock()
	if n != 0 {
		t.Fatalf("fetch lock map retained %d entries after cap test", n)
	}
}

// Concurrent saves cannot jointly overshoot the owner quota.
func TestRound2ConcurrentQuota(t *testing.T) {
	s := testService(t)
	s.store.SetQuota(100)
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.store.SaveWithOwner(make([]byte, 30), "f.bin", "application/octet-stream", "", "proj-a"); err == nil {
				mu.Lock()
				succeeded++
				mu.Unlock()
			} else if !errors.Is(err, ErrQuotaExceeded) {
				t.Errorf("unexpected save error: %v", err)
			}
		}()
	}
	wg.Wait()
	if succeeded != 3 {
		t.Fatalf("concurrent quota successes = %d, want 3", succeeded)
	}
	used, err := s.store.OwnerUsage("proj-a")
	if err != nil || used != 90 {
		t.Fatalf("usage = %d %v, want 90", used, err)
	}
}
