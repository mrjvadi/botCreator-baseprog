package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/env"
	"baseprog/internal/platform/traffic"
)

var errMissingAPIKey = errors.New("missing or invalid API key")

// KeyStore resolves an API key to its identity (owner, scopes, plan).
type KeyStore interface {
	Lookup(key string) (plan string, ok bool)
	LookupIdentity(key string) (apikeys.Identity, bool)
}

// StaticKeyStore is a fixed key->plan map, loaded once from API_KEYS.
type StaticKeyStore map[string]string

func (s StaticKeyStore) Lookup(key string) (string, bool) {
	plan, ok := s[key]
	if !ok {
		return "", false
	}
	if _, valid := apikeys.ValidPlan(plan); !valid {
		return "", false
	}
	return plan, true
}

// LookupIdentity treats a static key as legacy (all public scopes) until
// migration/close-legacy; unknown plans are rejected.
func (s StaticKeyStore) LookupIdentity(key string) (apikeys.Identity, bool) {
	plan, ok := s.Lookup(key)
	if !ok {
		return apikeys.Identity{}, false
	}
	quota, _ := apikeys.ValidPlan(plan)
	return apikeys.Identity{KeyID: apikeys.HashID(key), Owner: "legacy",
		Scopes: []string{"*"}, Plan: plan, Quota: quota, Legacy: true}, true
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

// AuthMiddleware rejects missing/unknown/revoked keys (401). Identity is
// resolved on every request, so revocation is immediate.
func AuthMiddleware(store KeyStore) func(http.Handler) http.Handler {
	return authMiddleware(store, "", "")
}

// AuthMiddlewareScoped additionally enforces the key's scopes for one
// service/endpoint (403 when the key is valid but out of scope).
func AuthMiddlewareScoped(store KeyStore, service, endpoint string) func(http.Handler) http.Handler {
	return authMiddleware(store, service, endpoint)
}

func authMiddleware(store KeyStore, service, endpoint string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("X-API-Key")
			id, ok := store.LookupIdentity(key)
			if key == "" || !ok {
				writeError(w, http.StatusUnauthorized, errMissingAPIKey)
				return
			}
			if service != "" && !id.Allows(service, endpoint) {
				writeError(w, http.StatusForbidden, errors.New("api key scope does not allow this endpoint"))
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyPlan{}, id.Plan)
			ctx = context.WithValue(ctx, ctxKeyIdentity{}, id)
			// Traffic attribution comes from the credential only
			// (LAW-BASEPROG-TRAFFIC-04); legacy keys have no project
			// owner and fall into the platform bucket.
			if !id.Legacy && id.Owner != "" {
				ctx = traffic.WithOwner(ctx, id.Owner, id.KeyID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type ctxKeyIdentity struct{}

func identityFromContext(ctx context.Context) (apikeys.Identity, bool) {
	id, ok := ctx.Value(ctxKeyIdentity{}).(apikeys.Identity)
	return id, ok
}

// IdentityFromContext exposes the auth-resolved identity to sibling
// listeners (cdn raw upload) so they attribute traffic identically.
func IdentityFromContext(ctx context.Context) (apikeys.Identity, bool) {
	return identityFromContext(ctx)
}
