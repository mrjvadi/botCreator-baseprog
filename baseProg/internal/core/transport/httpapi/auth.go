package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http"

	"baseprog/internal/core"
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
// environment. An empty API_KEYS yields an empty store — every legacy
// request then gets 401, which is the safe default. A sample, placeholder,
// short, or malformed entry is an error (LAW-BASEPROG-AUTH-08): startup
// aborts instead of letting a copied example mint a full-scope key.
func loadStaticKeyStore() (StaticKeyStore, error) {
	parsed, err := apikeys.ParseStaticKeys(env.String("API_KEYS", ""))
	if err != nil {
		return nil, err
	}
	return StaticKeyStore(parsed), nil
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

// brakeOf returns the shared failed-auth brake when the store
// provides one (apikeys.Store does, backed by the shared Redis).
func brakeOf(store KeyStore) *apikeys.AuthBrake {
	if bs, ok := store.(interface{ Brake() *apikeys.AuthBrake }); ok {
		return bs.Brake()
	}
	return nil
}

func authSource(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func authMiddleware(store KeyStore, service, endpoint string) func(http.Handler) http.Handler {
	brake := brakeOf(store)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("X-API-Key")
			source := authSource(r)
			if !brake.Allowed(r.Context(), source, key) {
				w.Header().Set("Retry-After", "300")
				writeError(w, http.StatusTooManyRequests, errors.New("too many failed authentication attempts"))
				return
			}
			id, ok := store.LookupIdentity(key)
			if key == "" || !ok {
				brake.Fail(r.Context(), source, key)
				writeError(w, http.StatusUnauthorized, errMissingAPIKey)
				return
			}
			brake.Success(r.Context(), source, key)
			if service != "" && !id.Allows(service, endpoint) {
				writeError(w, http.StatusForbidden, errors.New("api key scope does not allow this endpoint"))
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyPlan{}, id.Plan)
			// Stamp the credential identity for handlers that own
			// records or charge per-service unit quota (wave-1 API):
			// owner and hashed key id only, never the raw key and
			// never a body claim.
			ctx = core.WithCaller(ctx, core.Caller{
				Owner: id.Owner, KeyID: id.KeyID, Plan: id.Plan, Legacy: id.Legacy,
			})
			ctx = context.WithValue(ctx, ctxKeyIdentity{}, id)
			// Traffic attribution comes from the credential only
			// (LAW-BASEPROG-TRAFFIC-04); legacy keys have no project
			// owner and fall into the platform bucket.
			if !id.Legacy {
				if owner := traffic.CredentialOwner(id.Owner, false); owner != traffic.PlatformOwner {
					ctx = traffic.WithOwner(ctx, owner, id.KeyID)
				}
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
