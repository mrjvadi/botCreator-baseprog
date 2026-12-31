package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"baseprog/internal/platform/apikeys"
)

func TestScopedAuthAndImmediateRevoke(t *testing.T) {
	rdb := newTestRedis(t)
	store := apikeys.NewStore(rdb, nil)
	rec, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Key: "http-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u", Owner: "o", Plan: "free", Scopes: []string{"currency/symbol"}})
	if err != nil {
		t.Fatal(err)
	}
	h := AuthMiddlewareScoped(store, "currency", "symbol")(okHandler())
	other := AuthMiddlewareScoped(store, "news", "latest")(okHandler())
	do := func(handler http.Handler, key string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/x/y", nil)
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w.Code
	}
	if code := do(h, "http-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"); code != 200 {
		t.Fatalf("in-scope = %d, want 200", code)
	}
	if code := do(other, "http-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"); code != 403 {
		t.Fatalf("out-of-scope = %d, want 403", code)
	}
	if code := do(h, "invalid"); code != 401 {
		t.Fatalf("invalid = %d, want 401", code)
	}
	if _, err := store.RevokeByID(context.Background(), rec.KeyID); err != nil {
		t.Fatal(err)
	}
	if code := do(h, "http-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7u"); code != 401 {
		t.Fatalf("revoked = %d, want immediate 401", code)
	}
}
