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
	"context"
	"crypto/subtle"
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

// LoadKeyStore parses ADMIN_API_KEYS="key1:operator1,key2:operator2".
// The value is the operator identity used for audit (LAW-BASEPROG-ADMIN-14),
// not a plan. Its own env var and keyspace (see KeyStore doc comment).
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

type ctxKeyOperator struct{}

func operatorFromContext(ctx context.Context) string {
	op, _ := ctx.Value(ctxKeyOperator{}).(string)
	return op
}

// RequireAPIKey rejects missing/unknown operator keys (constant-time
// compare) and puts the operator identity in context. The ?key= form is
// accepted only for the SSE events route (EventSource cannot set headers);
// every other route needs the header so keys stay out of URLs/logs.
func (ks KeyStore) RequireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" && r.URL.Path == "/api/events" {
			key = r.URL.Query().Get("key")
		}
		operator := ""
		for k, v := range ks {
			if subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 && key != "" {
				operator = v
			}
		}
		if operator == "" {
			writeJSONError(w, http.StatusUnauthorized, "missing or invalid API key")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyOperator{}, operator)))
	})
}
