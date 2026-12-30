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
	t.Setenv("API_KEYS", "devkey123:pro, other:free")
	store := loadStaticKeyStore()
	if plan, ok := store.Lookup("devkey123"); !ok || plan != "pro" {
		t.Fatalf("expected devkey123 -> pro, got %q, %v", plan, ok)
	}
	if plan, ok := store.Lookup("other"); !ok || plan != "free" {
		t.Fatalf("expected other -> free, got %q, %v", plan, ok)
	}
	if _, ok := store.Lookup("nope"); ok {
		t.Fatal("unknown key should not be found")
	}
}
