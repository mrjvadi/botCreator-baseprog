package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

type gateReserver struct {
	mu       sync.Mutex
	balance  int64
	holds    map[string]int64
	next     int
	reserves int
	settled  int64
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
	if f.holds == nil {
		f.holds = map[string]int64{}
	}
	f.holds[id] = b
	return id, nil
}
func (f *gateReserver) Settle(_ context.Context, _ traffic.Binding, id string, actual int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	return nil
}

func projectReq(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/v1/news/latest", strings.NewReader(body))
	ctx := context.WithValue(req.Context(), ctxKeyIdentity{}, apikeys.Identity{
		KeyID: "hash1", Owner: "proj-a", Plan: "pro", Quota: 600})
	return req.WithContext(ctx)
}

// P1 (checkpoint 17): public HTTP is gated in enforce mode —
// insufficient balance rejects 402 before the handler runs.
func TestMeteringInsufficientBalanceRejectsBeforeHandler(t *testing.T) {
	fr := &gateReserver{balance: 0}
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	calls := 0
	h := MeteringMiddlewareWith(rec, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte("ok"))
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, projectReq("{}"))
	if rr.Code != http.StatusPaymentRequired || calls != 0 {
		t.Fatalf("code=%d calls=%d, want 402 and handler never runs", rr.Code, calls)
	}
}

// Enforce happy path: chunk credit reserved, request+delivery settled.
func TestMeteringEnforceSettlesBothLegs(t *testing.T) {
	fr := &gateReserver{balance: 1 << 20}
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	h := MeteringMiddlewareWith(rec, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 64)
		r.Body.Read(body)
		w.Write([]byte(strings.Repeat("z", 321)))
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, projectReq(strings.Repeat("q", 64)))
	if rr.Code != http.StatusOK || rr.Body.Len() != 321 {
		t.Fatalf("code=%d len=%d", rr.Code, rr.Body.Len())
	}
	if fr.settled != 64+321 || len(fr.holds) != 0 {
		t.Fatalf("settled=%d holds=%v, want 385 and none", fr.settled, fr.holds)
	}
}

// P2: legacy/platform HTTP traffic is not blocked in enforce mode.
func TestMeteringPlatformNotBlockedInEnforce(t *testing.T) {
	fr := &gateReserver{balance: 0}
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	h := MeteringMiddlewareWith(rec, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/news/latest", nil)
	ctx := context.WithValue(req.Context(), ctxKeyIdentity{}, apikeys.Identity{
		KeyID: "legacyhash", Legacy: true, Plan: "pro"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req.WithContext(ctx))
	if rr.Code != http.StatusOK || fr.reserves != 0 {
		t.Fatalf("platform http code=%d reserves=%d", rr.Code, fr.reserves)
	}
}
