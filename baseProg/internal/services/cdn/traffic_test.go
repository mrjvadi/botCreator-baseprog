package cdn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/traffic"
)

// External download and delivery are separate legs; a cache hit has no
// external leg (LAW-BASEPROG-TRAFFIC-03).
func TestFetchExternalTrafficLegsAndCacheHit(t *testing.T) {
	payload := strings.Repeat("x", 1234)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(payload))
	}))
	defer srv.Close()

	s := testService(t)
	store := traffic.NewMemoryStore()
	s.traffic = traffic.NewRecorder(store)
	ctx := traffic.WithOwner(context.Background(), "proj-a", "keyhash")

	if _, err := s.fetchExternal(ctx, []byte(`{"url":"`+srv.URL+`/pic.png","owner":"proj-evil"}`)); err != nil {
		t.Fatalf("fetchExternal: %v", err)
	}
	reports, err := s.traffic.Usage(ctx, "proj-a", 10)
	if err != nil || len(reports) != 1 {
		t.Fatalf("reports=%v err=%v", reports, err)
	}
	rep := reports[0]
	if rep.DownloadBytes != 1234 || rep.UploadBytes != 0 ||
		len(rep.Legs) != 1 || rep.Legs[0].Leg != traffic.LegExternalDownload {
		t.Fatalf("external leg report wrong (body owner must be ignored): %+v", rep)
	}
	// Cache hit: no new external-download report.
	if _, err := s.fetchExternal(ctx, []byte(`{"url":"`+srv.URL+`/pic.png"}`)); err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	reports, _ = s.traffic.Usage(ctx, "proj-a", 10)
	if len(reports) != 1 {
		t.Fatalf("cache hit created another external report: %+v", reports)
	}
	// Another project sees nothing.
	other, _ := s.traffic.Usage(ctx, "proj-b", 10)
	if len(other) != 0 {
		t.Fatalf("proj-b sees proj-a usage: %+v", other)
	}
}

// Upload counts file payload (not multipart framing); serve counts actual
// delivered bytes attributed to the file owner.
func TestRawUploadServeTraffic(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tstore := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(tstore)
	// Static key = legacy identity -> platform bucket, never charged.
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	srv := NewRawServer("", store, 10<<20, rdb, map[string]string{"test-key": "pro"}, rec)
	mux := srv.httpServer.Handler

	content := strings.Repeat("y", 500)
	req := uploadRequest(t, "a.txt", content)
	req.Header.Set("X-API-Key", "test-key")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", rr.Code, rr.Body.String())
	}
	var up uploadResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	// Platform bucket is not readable through customer Usage
	// (TRAFFIC-15); read the store directly.
	reports, _ := tstore.ListByOwner(context.Background(), traffic.PlatformOwner, 10)
	if len(reports) != 1 || reports[0].DownloadBytes != 500 {
		t.Fatalf("upload report (payload only, no multipart framing): %+v", reports)
	}
	if reports[0].UploadBytes != int64(rr.Body.Len()) {
		t.Fatalf("delivery leg = %d, want response %d", reports[0].UploadBytes, rr.Body.Len())
	}

	// Serve the file back (Range partial): only delivered bytes count.
	sreq := httptest.NewRequest(http.MethodGet, "/f/"+up.ID+"/a.txt", nil)
	sreq.Header.Set("Range", "bytes=0-99")
	srr := httptest.NewRecorder()
	mux.ServeHTTP(srr, sreq)
	if srr.Body.Len() != 100 {
		t.Fatalf("range body=%d", srr.Body.Len())
	}
	reports, _ = tstore.ListByOwner(context.Background(), traffic.PlatformOwner, 10)
	found := false
	for _, rep := range reports {
		if rep.Endpoint == "serve" {
			found = true
			if rep.UploadBytes != 100 || rep.DownloadBytes != 0 {
				t.Fatalf("serve report: %+v", rep)
			}
		}
	}
	if !found {
		t.Fatalf("no serve report in %+v", reports)
	}
}
