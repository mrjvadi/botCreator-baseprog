package natsapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

func wave1Store(t *testing.T) (*apikeys.Store, string) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	store := apikeys.NewStore(rdb, nil)
	key := "wave1-nats-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE"
	if _, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Key: key, Owner: "proj-a", Plan: "pro", Scopes: []string{"news"}}); err != nil {
		t.Fatal(err)
	}
	return store, key
}

// A2-P1-04: raw handler error never crosses NATS; A2-P1-13 payload cap.
func TestRawErrorGenericAndPayloadCap(t *testing.T) {
	store, key := wave1Store(t)
	signers, verifier := testBus(t)
	ep := core.Endpoint{Name: "latest", Handler: func(ctx context.Context, req []byte) ([]byte, error) {
		return nil, errors.New("mongo://user:secret-password@internal failed")
	}}
	_, code, err := executeTraffic(consumerMsg(t, signers, "svc.v1.news.latest", key, `{}`),
		"news", ep, store, verifier, nil)
	if code != "500" || err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("code=%s err=%v, want generic 500", code, err)
	}
	big := strings.Repeat("x", MaxPayloadBytes+1)
	_, code, _ = executeTraffic(consumerMsg(t, signers, "svc.v1.news.latest", key, big),
		"news", ep, store, verifier, nil)
	if code != "413" {
		t.Fatalf("oversized payload code=%s, want 413", code)
	}
}

// A2-P1-15: handler panic becomes 500 and the traffic report is
// still recorded.
func TestPanicRecorded(t *testing.T) {
	store, key := wave1Store(t)
	signers, verifier := testBus(t)
	tstore := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(tstore)
	ep := core.Endpoint{Name: "latest", Handler: func(ctx context.Context, req []byte) ([]byte, error) {
		panic("boom")
	}}
	_, code, err := executeTraffic(consumerMsg(t, signers, "svc.v1.news.latest", key, `{"q":1}`),
		"news", ep, store, verifier, rec)
	if code != "500" || err == nil {
		t.Fatalf("code=%s err=%v, want 500", code, err)
	}
	reports, uerr := rec.Usage(context.Background(), "proj-a", 10)
	if uerr != nil || len(reports) != 1 {
		t.Fatalf("panic lost traffic report: reports=%v err=%v", reports, uerr)
	}
}

// A2-P1-02: repeated bad keys over NATS trip the brake.
func TestAuthBrakeOverNATS(t *testing.T) {
	store, _ := wave1Store(t)
	signers, verifier := testBus(t)
	ep := core.Endpoint{Name: "latest", Handler: func(ctx context.Context, req []byte) ([]byte, error) {
		return []byte(`{}`), nil
	}}
	var code string
	for i := 0; i < apikeys.MaxAuthFailures+2; i++ {
		_, code, _ = Authorize(consumerMsg(t, signers, "svc.v1.news.latest", "wrong-key", `{}`),
			"news", ep, store, verifier)
	}
	if code != "429" {
		t.Fatalf("after repeated 401 code=%s, want 429", code)
	}
}

// A2-P1-02 round 2: 50 scattered failures through the shared
// creatorbot bus identity must not lock out another customer's
// valid key; guessing against one key still trips 429.
func TestBrakeSharedIdentityTwoCustomers(t *testing.T) {
	store, key := wave1Store(t)
	signers, verifier := testBus(t)
	ep := core.Endpoint{Name: "latest", Handler: func(ctx context.Context, req []byte) ([]byte, error) {
		return []byte(`{}`), nil
	}}
	for i := 0; i < 50; i++ {
		_, code, _ := Authorize(consumerMsg(t, signers, "svc.v1.news.latest",
			"wrong-key-scattered-"+string(rune('a'+i%26))+string(rune('0'+i/26)), `{}`),
			"news", ep, store, verifier)
		if code == "429" {
			t.Fatalf("scattered failure %d already 429", i)
		}
	}
	if _, code, err := Authorize(consumerMsg(t, signers, "svc.v1.news.latest", key, `{}`),
		"news", ep, store, verifier); err != nil || code != "" {
		t.Fatalf("valid customer locked out: code=%s err=%v", code, err)
	}
	var code string
	for i := 0; i < apikeys.MaxAuthFailures+2; i++ {
		_, code, _ = Authorize(consumerMsg(t, signers, "svc.v1.news.latest", "guessed-key", `{}`),
			"news", ep, store, verifier)
	}
	if code != "429" {
		t.Fatalf("guessing one key code=%s, want 429", code)
	}
}
