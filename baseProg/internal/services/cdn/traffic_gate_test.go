package cdn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// gateReserver: balance-based reserve double (CreatorBot contract).
type gateReserver struct {
	mu        sync.Mutex
	balance   int64
	holds     map[string]int64
	next      int
	reserves  int
	settled   int64
	released  int
	settleErr error
}

func newGateReserver(balance int64) *gateReserver {
	return &gateReserver{balance: balance, holds: map[string]int64{}}
}
func (f *gateReserver) Reserve(_ context.Context, _ traffic.Binding, b int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserves++
	if b > f.balance {
		return "", traffic.ErrInsufficient
	}
	f.balance -= b
	f.next++
	id := fmt.Sprintf("rsv-%d", f.next)
	f.holds[id] = b
	return id, nil
}
func (f *gateReserver) Settle(_ context.Context, _ traffic.Binding, id string, actual int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.settleErr != nil {
		return f.settleErr
	}
	hold, ok := f.holds[id]
	if !ok {
		return errors.New("unknown reservation")
	}
	delete(f.holds, id)
	f.balance += hold - actual
	f.settled += actual
	return nil
}
func (f *gateReserver) Release(_ context.Context, _ traffic.Binding, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	hold, ok := f.holds[id]
	if !ok {
		return errors.New("unknown reservation")
	}
	delete(f.holds, id)
	f.balance += hold
	f.released++
	return nil
}

func projectMux(t *testing.T, rec *traffic.Recorder) (http.Handler, *Store, string) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	keys := apikeys.NewStore(rdb, nil)
	const key = "proj-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"
	if _, err := keys.CreateV2(context.Background(), apikeys.CreateInput{
		Key: key, Owner: "proj-a", Plan: "pro", Scopes: []string{"cdn"}}); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return NewRawServer("", store, 10<<20, rdb, nil, rec).httpServer.Handler, store, key
}

// P1 (checkpoint 17): serve is gated in enforce mode — insufficient
// balance rejects with 402 and delivers nothing.
func TestServeInsufficientBalanceRejected(t *testing.T) {
	fr := newGateReserver(0)
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	mux, store, _ := projectMux(t, rec)
	meta, err := store.SaveWithOwner([]byte(strings.Repeat("y", 500)), "a.txt", "text/plain", "", "proj-a")
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/f/"+meta.ID+"/a.txt", nil))
	if rr.Code != http.StatusPaymentRequired {
		t.Fatalf("serve status=%d, want 402", rr.Code)
	}
	if strings.Contains(rr.Body.String(), strings.Repeat("y", 50)) {
		t.Fatal("file bytes delivered despite insufficient balance")
	}
	// Range within balance serves and settles only delivered bytes.
	fr.balance = traffic.ChunkBytes
	req := httptest.NewRequest(http.MethodGet, "/f/"+meta.ID+"/a.txt", nil)
	req.Header.Set("Range", "bytes=0-99")
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusPartialContent || rr.Body.Len() != 100 {
		t.Fatalf("range serve code=%d len=%d", rr.Code, rr.Body.Len())
	}
	if fr.settled != 100 || len(fr.holds) != 0 {
		t.Fatalf("settled=%d holds=%v, want 100 and none", fr.settled, fr.holds)
	}
}

// P2 (checkpoint 17): platform-owned file serves in enforce mode
// even with zero balance — never blocked, never reserved.
func TestServePlatformFileNotBlockedInEnforce(t *testing.T) {
	fr := newGateReserver(0)
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	mux, store, _ := projectMux(t, rec)
	meta, err := store.SaveWithOwner([]byte("hello platform"), "a.txt", "text/plain", "", traffic.PlatformOwner)
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/f/"+meta.ID+"/a.txt", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "hello platform" {
		t.Fatalf("platform serve code=%d body=%q", rr.Code, rr.Body.String())
	}
	if fr.reserves != 0 {
		t.Fatalf("platform serve reserved %d times", fr.reserves)
	}
}

// P1 (checkpoint 17): every upload error path releases the
// reservation; success settles file payload + delivery reply.
func TestUploadErrorPathsReleaseReservation(t *testing.T) {
	cases := map[string]func(t *testing.T) *http.Request{
		"malformed multipart": func(t *testing.T) *http.Request {
			req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("not multipart"))
			req.Header.Set("Content-Type", "multipart/form-data; boundary=zzz")
			return req
		},
		"missing file field": func(t *testing.T) *http.Request {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			w.WriteField("other", "x")
			w.Close()
			req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
			req.Header.Set("Content-Type", w.FormDataContentType())
			return req
		},
		"empty file": func(t *testing.T) *http.Request {
			return uploadRequest(t, "empty.txt", "")
		},
	}
	for name, makeReq := range cases {
		t.Run(name, func(t *testing.T) {
			fr := newGateReserver(1 << 22)
			rec := traffic.NewRecorder(traffic.NewMemoryStore(),
				traffic.WithEnforce(true), traffic.WithReserver(fr))
			mux, _, key := projectMux(t, rec)
			req := makeReq(t)
			req.Header.Set("X-API-Key", key)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			if rr.Code == http.StatusOK {
				t.Fatalf("status=200, want error")
			}
			if fr.released != 1 || len(fr.holds) != 0 {
				t.Fatalf("released=%d holds=%v, reservation leaked", fr.released, fr.holds)
			}
			if fr.balance != 1<<22 {
				t.Fatalf("balance=%d, hold not freed", fr.balance)
			}
		})
	}
	// Success: settle = file payload + JSON delivery reply, no hold left.
	fr := newGateReserver(1 << 22)
	tstore := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(tstore, traffic.WithEnforce(true), traffic.WithReserver(fr))
	mux, _, key := projectMux(t, rec)
	req := uploadRequest(t, "a.txt", strings.Repeat("y", 500))
	req.Header.Set("X-API-Key", key)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", rr.Code, rr.Body.String())
	}
	want := int64(500 + rr.Body.Len())
	if fr.settled != want {
		t.Fatalf("settled=%d, want payload+delivery=%d", fr.settled, want)
	}
	if len(fr.holds) != 0 || fr.released != 0 {
		t.Fatalf("holds=%v released=%d", fr.holds, fr.released)
	}
}

// Settle failure on upload is recorded on the report, not ignored.
func TestUploadSettleErrorRecorded(t *testing.T) {
	fr := newGateReserver(1 << 22)
	fr.settleErr = errors.New("settle route down")
	tstore := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(tstore, traffic.WithEnforce(true), traffic.WithReserver(fr))
	mux, _, key := projectMux(t, rec)
	req := uploadRequest(t, "a.txt", "hello")
	req.Header.Set("X-API-Key", key)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload status=%d", rr.Code)
	}
	reports, _ := rec.Usage(context.Background(), "proj-a", 10)
	if len(reports) != 1 || reports[0].SettleError != "settle route down" {
		t.Fatalf("settle error not recorded: %+v", reports)
	}
}

// P1/P2 (checkpoint 17): fetch-external error paths release; empty
// body and record failure included. Platform fetch is not blocked.
func TestFetchExternalErrorPathsRelease(t *testing.T) {
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
	}))
	defer empty.Close()
	fr := newGateReserver(1 << 30)
	s := testService(t)
	s.traffic = traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	ctx := traffic.WithOwner(context.Background(), "proj-a", "keyhash")
	if _, err := s.fetchExternal(ctx, []byte(`{"url":"`+empty.URL+`/pic.png"}`)); err == nil {
		t.Fatal("empty body must error")
	}
	if fr.released != 1 || len(fr.holds) != 0 {
		t.Fatalf("empty-body fetch leaked reservation: released=%d holds=%v", fr.released, fr.holds)
	}
	// Platform/background fetch in enforce mode: not blocked, no reserve.
	payload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("platform-bytes"))
	}))
	defer payload.Close()
	fr2 := newGateReserver(0)
	s2 := testService(t)
	s2.traffic = traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr2))
	if _, err := s2.fetchExternal(context.Background(), []byte(`{"url":"`+payload.URL+`/pic.png"}`)); err != nil {
		t.Fatalf("platform fetch blocked in enforce mode: %v", err)
	}
	if fr2.reserves != 0 {
		t.Fatalf("platform fetch reserved %d times", fr2.reserves)
	}
	// Project fetch with insufficient balance: rejected before download.
	fr3 := newGateReserver(0)
	s3 := testService(t)
	s3.traffic = traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr3))
	if _, err := s3.fetchExternal(ctx, []byte(`{"url":"`+payload.URL+`/other.png"}`)); err == nil {
		t.Fatal("insufficient fetch must be rejected")
	}
}

type failTrafficStore struct{ traffic.Store }

func (failTrafficStore) Create(context.Context, traffic.Report) (traffic.Report, bool, error) {
	return traffic.Report{}, false, errors.New("outbox down")
}

// Record failure after a successful fetch also releases the reservation.
func TestFetchExternalRecordErrorReleases(t *testing.T) {
	payload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("some-bytes"))
	}))
	defer payload.Close()
	fr := newGateReserver(1 << 30)
	s := testService(t)
	s.traffic = traffic.NewRecorder(failTrafficStore{traffic.NewMemoryStore()},
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	ctx := traffic.WithOwner(context.Background(), "proj-a", "keyhash")
	if _, err := s.fetchExternal(ctx, []byte(`{"url":"`+payload.URL+`/pic.png"}`)); err == nil {
		t.Fatal("record failure must surface")
	}
	if fr.released != 1 || len(fr.holds) != 0 {
		t.Fatalf("record-error fetch leaked reservation: released=%d holds=%v", fr.released, fr.holds)
	}
}
