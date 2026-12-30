// Package admin is baseProg's operations panel — status monitoring, live
// event feed, and control (agent trigger/pause, provider enable/disable,
// API key management) for a fleet of services it has no other connection
// to: it talks to them ONLY over NATS (request-reply for status/data and
// control calls that need a real reply, pub/sub for the live event feed
// and fire-and-forget control calls like trigger/pause). No direct
// import of baseProg's Go code, no direct Redis/Mongo connection of its
// own — this is a genuinely separate module/repo/deployment, not merely
// structured to become one later.
package admin

import (
	"net/http"
	"os"
	"strings"
)

// KeyStore holds this panel's OWN operator credentials — who may open the
// dashboard — a deliberately separate concern from the customer-facing
// gateway's API keys (which this panel can create/revoke via NATS, see
// keys.go, but does not itself use to authenticate its own operators).
// Loaded from ADMIN_API_KEYS, not API_KEYS, specifically so the two
// keyspaces are never accidentally shared or confused.
type KeyStore map[string]string

// LoadKeyStore parses ADMIN_API_KEYS="key1:plan1,key2:plan2" — same
// key:plan format as the gateway's API_KEYS, but its own env var and its
// own keyspace (see the KeyStore doc comment).
func LoadKeyStore() KeyStore {
	store := make(KeyStore)
	for pair := range strings.SplitSeq(os.Getenv("ADMIN_API_KEYS"), ",") {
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

// RequireAPIKey rejects requests with a missing/unknown X-API-Key.
// Unlike the main gateway, there's no rate limiting/metering here —
// this panel is for operators, not customers, and has no Redis of its
// own to back that with anyway.
func (ks KeyStore) RequireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			if q := r.URL.Query().Get("key"); q != "" {
				key = q // lets the dashboard's own EventSource (can't set headers) authenticate too
			}
		}
		if _, ok := ks[key]; key == "" || !ok {
			http.Error(w, `{"error":"missing or invalid API key"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
