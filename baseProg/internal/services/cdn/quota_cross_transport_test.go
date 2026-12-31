package cdn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/core/transport/httpapi"
	"baseprog/internal/core/transport/natsapi"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/busid"
)

// Checkpoint 13 P1 negative test: one free key, one shared 30/min
// budget across HTTP JSON, public NATS and cdn upload. Switching
// transport after the cap is reached must not bypass it anywhere.
func TestFreeQuotaSharedAcrossTransports(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	keys := apikeys.NewStore(rdb, nil)
	const key = "free-cross-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE"
	if _, err := keys.CreateV2(context.Background(), apikeys.CreateInput{
		Key: key, Owner: "o", Plan: "free", Scopes: []string{"currency", "cdn"}}); err != nil {
		t.Fatal(err)
	}
	if time.Now().Second() > 50 { // stay inside one fixed window
		time.Sleep(time.Duration(61-time.Now().Second()) * time.Second)
	}

	// 10 via HTTP JSON gateway chain (auth + rate limit).
	httpH := httpapi.AuthMiddlewareScoped(keys, "currency", "symbol")(
		httpapi.RateLimitMiddleware(rdb, httpapi.DefaultPlanLimits)(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })))
	httpCall := func() int {
		req := httptest.NewRequest(http.MethodGet, "/v1/currency/symbol", nil)
		req.Header.Set("X-API-Key", key)
		rec := httptest.NewRecorder()
		httpH.ServeHTTP(rec, req)
		return rec.Code
	}
	// 10 via public NATS authorize: signed creatorbot envelope plus
	// the same API key (LAW-BASEPROG-INTERNAL-12).
	consumerKP, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	consumerSeed, err := consumerKP.Seed()
	if err != nil {
		t.Fatal(err)
	}
	consumerSigner, err := busid.SignerFromSeed(busid.CreatorBot, consumerSeed)
	if err != nil {
		t.Fatal(err)
	}
	verifier := busid.NewVerifier(&busid.Registry{Keys: map[string]string{
		busid.CreatorBot: consumerSigner.PublicKey(),
	}})
	natsCall := func() string {
		msg := &nats.Msg{Subject: "svc.v1.currency.symbol", Data: []byte(`{}`), Header: nats.Header{}}
		if err := consumerSigner.Sign(msg, msg.Subject, busid.Claims{}, time.Minute); err != nil {
			t.Fatal(err)
		}
		msg.Header.Set("X-API-Key", key)
		_, code, _ := natsapi.Authorize(msg, "currency", core.Endpoint{Name: "symbol"}, keys, verifier)
		return code
	}
	// 10 via cdn raw upload.
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	uploadMux := NewRawServer("", store, 10<<20, rdb, nil).httpServer.Handler
	uploadCall := func() int {
		req := uploadRequest(t, "a.txt", "hello")
		req.Header.Set("X-API-Key", key)
		rec := httptest.NewRecorder()
		uploadMux.ServeHTTP(rec, req)
		return rec.Code
	}

	for i := 0; i < 10; i++ {
		if code := httpCall(); code != http.StatusOK {
			t.Fatalf("http call %d: %d", i, code)
		}
		if code := natsCall(); code != "" {
			t.Fatalf("nats call %d: code %s", i, code)
		}
		if code := uploadCall(); code != http.StatusOK {
			t.Fatalf("upload call %d: %d", i, code)
		}
	}
	// Budget (30) exhausted jointly: every transport now rejects.
	if code := httpCall(); code != http.StatusTooManyRequests {
		t.Fatalf("http after cap: %d, want 429", code)
	}
	if code := natsCall(); code != "429" {
		t.Fatalf("nats after cap (transport switch): code %s, want 429", code)
	}
	if code := uploadCall(); code != http.StatusTooManyRequests {
		t.Fatalf("upload after cap (transport switch): %d, want 429", code)
	}
}
