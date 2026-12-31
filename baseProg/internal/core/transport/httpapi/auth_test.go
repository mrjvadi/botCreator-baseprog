package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plan, _ := planFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(plan))
	})
}

func TestAuthMiddleware(t *testing.T) {
	store := StaticKeyStore{"goodkey": "pro"}
	h := AuthMiddleware(store)(okHandler())

	t.Run("missing header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("unknown key", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
		req.Header.Set("X-API-Key", "badkey")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("known key", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
		req.Header.Set("X-API-Key", "goodkey")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if rec.Body.String() != "pro" {
			t.Fatalf("expected plan \"pro\" in context, got %q", rec.Body.String())
		}
	})
}

func TestLoadStaticKeyStore(t *testing.T) {
	strong1 := "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e"
	strong2 := "fedcba9876543210fedcba9876543210"
	t.Setenv("API_KEYS", strong1+":pro, "+strong2+":free")
	store, err := loadStaticKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	if plan, ok := store.Lookup(strong1); !ok || plan != "pro" {
		t.Fatalf("expected strong key -> pro, got %q, %v", plan, ok)
	}
	if plan, ok := store.Lookup(strong2); !ok || plan != "free" {
		t.Fatalf("expected strong key -> free, got %q, %v", plan, ok)
	}
	if _, ok := store.Lookup("nope"); ok {
		t.Fatal("unknown key should not be found")
	}
}

// LAW-BASEPROG-AUTH-08 negative: a short/sample-shaped legacy key must
// abort loading instead of becoming a full-scope key.
func TestLoadStaticKeyStoreRejectsWeakKey(t *testing.T) {
	for _, raw := range []string{"short:pro", "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc:enterprise", "no-plan-suffix"} {
		t.Setenv("API_KEYS", raw)
		if _, err := loadStaticKeyStore(); err == nil {
			t.Fatalf("API_KEYS %q must be rejected", raw)
		}
	}
}
