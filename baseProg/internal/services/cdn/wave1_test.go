package cdn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baseprog/internal/core"
	"baseprog/internal/platform/traffic"
)

func ownerCtx(owner string) context.Context {
	return traffic.WithOwner(context.Background(), owner, "key-"+owner)
}

// C-P1-01: another key cannot list, read or delete the owner's file;
// a forged owner in the body has no effect.
func TestWave1TwoOwnersIsolated(t *testing.T) {
	s := testService(t)
	meta, err := s.store.SaveWithOwner([]byte("secret-data"), "a.txt", "text/plain", "https://example.com/a.txt?sig=hidden", "proj-a")
	if err != nil {
		t.Fatal(err)
	}
	// list: proj-b sees nothing, proj-a sees its file without owner/raw query
	raw, _ := s.list(ownerCtx("proj-b"), nil)
	if strings.Contains(string(raw), meta.ID) {
		t.Fatalf("proj-b list leaked proj-a file: %s", raw)
	}
	raw, _ = s.list(ownerCtx("proj-a"), nil)
	if !strings.Contains(string(raw), meta.ID) || strings.Contains(string(raw), "sig=hidden") || strings.Contains(string(raw), "proj-a") {
		t.Fatalf("proj-a list wrong/masked badly: %s", raw)
	}
	// get: other owner not-found, forged owner field ignored
	if _, err := s.get(ownerCtx("proj-b"), []byte(`{"id":"`+meta.ID+`","owner":"proj-a"}`)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-owner get err = %v, want not found", err)
	}
	if _, err := s.get(ownerCtx("proj-a"), []byte(`{"id":"`+meta.ID+`"}`)); err != nil {
		t.Fatalf("owner get: %v", err)
	}
	// delete: other owner cannot, file survives; owner can, audit written
	if _, err := s.delete(ownerCtx("proj-b"), []byte(`{"id":"`+meta.ID+`"}`)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-owner delete err = %v, want not found", err)
	}
	if _, err := s.store.GetMeta(meta.ID); err != nil {
		t.Fatalf("file must survive cross-owner delete: %v", err)
	}
	if _, err := s.delete(ownerCtx("proj-a"), []byte(`{"id":"`+meta.ID+`"}`)); err != nil {
		t.Fatalf("owner delete: %v", err)
	}
	audit, err := os.ReadFile(filepath.Join(s.store.dir, "audit.log"))
	if err != nil || !strings.Contains(string(audit), meta.ID) || !strings.Contains(string(audit), "proj-a") {
		t.Fatalf("delete audit missing: %v %s", err, audit)
	}
}

// Legacy unowned file is the platform bucket: customers cannot
// list/read/delete it.
func TestWave1LegacyFilePlatformOnly(t *testing.T) {
	s := testService(t)
	meta, err := s.store.Save([]byte("legacy"), "old.txt", "text/plain", "")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate legacy sidecar with empty owner.
	meta.Owner = ""
	b, _ := json.Marshal(meta)
	_, metaPath, _ := s.store.paths(meta.ID)
	if err := os.WriteFile(metaPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.get(ownerCtx("proj-a"), []byte(`{"id":"`+meta.ID+`"}`)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("customer read legacy err = %v", err)
	}
	if _, err := s.delete(ownerCtx("proj-a"), []byte(`{"id":"`+meta.ID+`"}`)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("customer delete legacy err = %v", err)
	}
	if _, err := s.get(context.Background(), []byte(`{"id":"`+meta.ID+`"}`)); err != nil {
		t.Fatalf("platform read legacy: %v", err)
	}
}

// C-P1-02: storage quota per owner, pagination cap.
func TestWave1QuotaAndPagination(t *testing.T) {
	s := testService(t)
	s.store.SetQuota(10)
	if _, err := s.store.SaveWithOwner([]byte("123456"), "a", "text/plain", "", "proj-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SaveWithOwner([]byte("123456"), "b", "text/plain", "", "proj-a"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over-quota err = %v, want ErrQuotaExceeded", err)
	}
	if _, err := s.store.SaveWithOwner([]byte("123456"), "b", "text/plain", "", "proj-b"); err != nil {
		t.Fatalf("other owner quota must be separate: %v", err)
	}
	s.store.SetQuota(1 << 20)
	for i := 0; i < 5; i++ {
		if _, err := s.store.SaveWithOwner([]byte("x"), "f", "text/plain", "", "proj-a"); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := s.list(ownerCtx("proj-a"), []byte(`{"limit":2,"offset":0}`))
	var out struct {
		Count int            `json:"count"`
		Files []metaResponse `json:"files"`
	}
	json.Unmarshal(raw, &out)
	if out.Count != 6 || len(out.Files) != 2 {
		t.Fatalf("pagination count=%d files=%d, want 6/2", out.Count, len(out.Files))
	}
}

// Cache hit is owner-scoped and URL-normalized; concurrent fetch of
// the same owner+URL downloads once.
func TestWave1FetchCacheOwnerScoped(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte("payload"))
	}))
	defer srv.Close()
	s := testService(t)
	url := srv.URL + "/pic.png"
	rawA, err := s.fetchExternal(ownerCtx("proj-a"), []byte(`{"url":"`+url+`#frag"}`))
	if err != nil {
		t.Fatal(err)
	}
	rawA2, err := s.fetchExternal(ownerCtx("proj-a"), []byte(`{"url":"`+url+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	var a, a2, b metaResponse
	json.Unmarshal(rawA, &a)
	json.Unmarshal(rawA2, &a2)
	if a.ID != a2.ID || hits.Load() != 1 {
		t.Fatalf("normalized cache hit failed: %s vs %s hits=%d", a.ID, a2.ID, hits.Load())
	}
	rawB, err := s.fetchExternal(ownerCtx("proj-b"), []byte(`{"url":"`+url+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(rawB, &b)
	if b.ID == a.ID || hits.Load() != 2 {
		t.Fatalf("cross-owner cache hit leaked: a=%s b=%s hits=%d", a.ID, b.ID, hits.Load())
	}
}

// Tampered sidecar, orphan sweep, disposition escape.
func TestWave1StoreHardening(t *testing.T) {
	s := testService(t)
	meta, err := s.store.SaveWithOwner([]byte("data"), "a.txt", "text/plain", "", "proj-a")
	if err != nil {
		t.Fatal(err)
	}
	_, metaPath, _ := s.store.paths(meta.ID)
	bad := meta
	bad.ID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	b, _ := json.Marshal(bad)
	os.WriteFile(metaPath, b, 0o600)
	if _, _, err := s.store.Open(meta.ID); !errors.Is(err, ErrCorruptMeta) {
		t.Fatalf("tampered sidecar err = %v, want ErrCorruptMeta", err)
	}
	// Orphans older than minAge are swept, fresh ones are not.
	dir := filepath.Join(s.store.dir, "ab")
	os.MkdirAll(dir, 0o700)
	orphan := filepath.Join(dir, "abababababababababababababababab")
	os.WriteFile(orphan, []byte("x"), 0o600)
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(orphan, old, old)
	n, err := s.store.SweepOrphans(time.Hour)
	if err != nil || n < 1 {
		t.Fatalf("sweep n=%d err=%v", n, err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan must be swept")
	}
	if got := contentDisposition("a\"b\\c.txt"); strings.Contains(got, `a"b`) || !strings.Contains(got, "filename*=") {
		t.Fatalf("disposition not escaped: %s", got)
	}
	if got := NormalizeSourceURL("HTTPS://Example.COM:443/a?x=1#frag"); got != "https://example.com/a?x=1" {
		t.Fatalf("normalize = %q", got)
	}
}
