package natsapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/busid"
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

func gateKeys(t *testing.T) *apikeys.Store {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	keys := apikeys.NewStore(rdb, nil)
	if _, err := keys.CreateV2(context.Background(), apikeys.CreateInput{
		Key: "proj-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", Owner: "proj-a", Plan: "pro", Scopes: []string{"news"}}); err != nil {
		t.Fatal(err)
	}
	return keys
}

// P1 (checkpoint 17): public NATS is gated in enforce mode —
// insufficient balance rejects 402 before the handler runs; the
// delivery leg must fit credit before it is delivered.
func TestNATSGateInsufficientAndSettle(t *testing.T) {
	keys := gateKeys(t)
	signers, verifier := testBus(t)
	calls := 0
	ep := core.Endpoint{Name: "latest", Handler: func(ctx context.Context, req []byte) ([]byte, error) {
		calls++
		return []byte(strings.Repeat("z", 321)), nil
	}}
	fr := &gateReserver{balance: 0}
	rec := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr))
	if _, code, err := executeTraffic(consumerMsg(t, signers, "svc.v1.news.latest", "proj-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", strings.Repeat("q", 64)), "news", ep, keys, verifier, rec); err == nil || code != "402" || calls != 0 {
		t.Fatalf("insufficient nats: code=%s err=%v calls=%d, want 402/no call", code, err, calls)
	}
	// Happy path settles request+delivery, no holds left.
	fr.balance = 1 << 20
	res, code, err := executeTraffic(consumerMsg(t, signers, "svc.v1.news.latest", "proj-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7", strings.Repeat("q", 64)), "news", ep, keys, verifier, rec)
	if err != nil || code != "" || len(res) != 321 || calls != 1 {
		t.Fatalf("nats ok: code=%s err=%v len=%d calls=%d", code, err, len(res), calls)
	}
	if fr.settled != 64+321 || len(fr.holds) != 0 {
		t.Fatalf("settled=%d holds=%v, want 385/none", fr.settled, fr.holds)
	}
	// Signed panel probe chain (platform bucket) is not blocked in enforce.
	fr2 := &gateReserver{balance: 0}
	rec2 := traffic.NewRecorder(traffic.NewMemoryStore(),
		traffic.WithEnforce(true), traffic.WithReserver(fr2))
	probe := signedMsg(t, signers["admin-panel"], "svc.v1.news.latest",
		busid.Claims{Operator: "system:panel-probe", Role: "readonly", Scope: "svc.v1.news.latest"}, `{}`)
	if _, code, err := executeTraffic(probe, "news", ep, keys, verifier, rec2); err != nil || code != "" {
		t.Fatalf("platform nats blocked: code=%s err=%v", code, err)
	}
	if fr2.reserves != 0 {
		t.Fatalf("platform nats reserved %d times", fr2.reserves)
	}
}
