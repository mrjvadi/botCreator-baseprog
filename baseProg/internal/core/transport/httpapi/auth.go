package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"baseprog/internal/platform/env"
)

var errMissingAPIKey = errors.New("missing or invalid API key")

// KeyStore resolves an API key to the plan it's on.
type KeyStore interface {
	Lookup(key string) (plan string, ok bool)
}

// StaticKeyStore is a fixed key->plan map, loaded once from API_KEYS.
type StaticKeyStore map[string]string

func (s StaticKeyStore) Lookup(key string) (string, bool) {
	plan, ok := s[key]
	return plan, ok
}

// loadStaticKeyStore parses API_KEYS="key1:plan1,key2:plan2" from the
// environment. A key with no ":plan" suffix or an empty API_KEYS yields
// an empty store — every request then gets 401, which is the safe default
// (no configured keys means no one is authorized yet, not "let everyone in").
func loadStaticKeyStore() StaticKeyStore {
	store := make(StaticKeyStore)
	raw := env.String("API_KEYS", "")
	for pair := range strings.SplitSeq(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		k, v, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		store[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return store
}

type ctxKeyPlan struct{}

func planFromContext(ctx context.Context) (string, bool) {
	p, ok := ctx.Value(ctxKeyPlan{}).(string)
	return p, ok
}

// AuthMiddleware rejects requests with a missing/unknown X-API-Key and
// otherwise stores the resolved plan in the request context for
// RateLimitMiddleware/MeteringMiddleware to read. This runs regardless of
// whether Redis is reachable — access control must not degrade just
// because the rate limiter's backing store is down.
func AuthMiddleware(store KeyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("X-API-Key")
			plan, ok := store.Lookup(key)
			if key == "" || !ok {
				writeError(w, http.StatusUnauthorized, errMissingAPIKey)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyPlan{}, plan)))
		})
	}
}
