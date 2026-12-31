// Package apikeys is a Redis-backed, runtime-mutable store for the
// customer-facing gateway's API keys — create/list/revoke, instead of the
// previous "edit API_KEYS and restart the process" (see
// internal/core/transport/httpapi/auth.go's StaticKeyStore, still used
// here as a fallback). Keys live in Redis so any process (a multi-replica
// httpapi, or cmd/server's own admin.keys.* NATS subscription) sees the
// same, current set — the same reasoning currency's healthTracker gives
// for keeping provider health in Redis rather than in-memory.
package apikeys

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var errRedisUnavailable = errors.New("apikeys: redis unavailable")

// Record is one API key's state, as returned by List. KeyID is the
// SHA-256 hash of the key (LAW-TOKEN-01): the raw key is shown once at
// creation and never stored, listed, or logged again.
type Record struct {
	KeyID     string    `json:"key_id"`
	Plan      string    `json:"plan"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
}

const indexSetKey = "apikeys:index"

// HashID is the only form in which a customer key may appear in Redis
// key names, indexes, usage/ratelimit counters, lists, or logs.
func HashID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func recordKey(key string) string { return "apikeys:" + HashID(key) }

// Store resolves keys against Redis first, falling back to a static
// key:plan map (today: the operator's existing API_KEYS env var) only
// when Redis has no record for that key at all — never when Redis is
// simply unreachable and never for a key Redis explicitly marks disabled,
// since either of those falling through to the fallback would silently
// re-authorize a key that was just revoked. This is why Revoke (below)
// marks a record disabled rather than deleting it: deleting it would make
// Redis "have no record," which is exactly the condition that allows the
// fallback to kick in.
type Store struct {
	rdb      *redis.Client
	fallback map[string]string // key -> plan; nil/empty is fine, just means no fallback
}

// NewStore builds a Store. rdb may be nil (Redis unreachable at startup,
// same non-fatal convention as every other Redis client in this repo) —
// Lookup then always falls back to the static map, Create/List/Revoke
// become no-ops (logged by the caller, not here, same as healthTracker's
// nil-rdb guard).
func NewStore(rdb *redis.Client, fallback map[string]string) *Store {
	return &Store{rdb: rdb, fallback: fallback}
}

// Lookup implements the same (plan string, ok bool) shape as
// httpapi.KeyStore.Lookup — Store satisfies that interface structurally,
// no import needed in either direction.
func (s *Store) Lookup(key string) (string, bool) {
	if s.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		fields, err := s.rdb.HGetAll(ctx, recordKey(key)).Result()
		if err != nil {
			// LAW-TOKEN-01 fail-closed: a Redis outage must never revive
			// a revoked key through the static fallback.
			return "", false
		}
		if len(fields) > 0 {
			if fields["enabled"] == "0" {
				return "", false // explicitly revoked — never fall through to the static fallback
			}
			return fields["plan"], true
		}
		// len(fields) == 0 (no such record in Redis) falls through to the
		// static fallback below; a Redis error never does.
	}
	plan, ok := s.fallback[key]
	return plan, ok
}

// createScript writes a new/updated key record and indexes it in one
// round trip — HSET the record's fields and SADD its id into the
// enumeration set (mirrors currency store.go's upsertScript: bundle a
// record write with its index-set membership update into one atomic Lua
// call instead of two separate round trips that could be observed
// half-applied).
var createScript = redis.NewScript(`
local key = KEYS[1]
local indexSet = KEYS[2]
redis.call('HSET', key, 'plan', ARGV[1], 'enabled', '1', 'created_at', ARGV[2])
redis.call('SADD', indexSet, ARGV[3])
return 1
`)

// Create adds a new key (or resets an existing one back to enabled, on
// the same plan) — always enabled on creation.
func (s *Store) Create(ctx context.Context, key, plan string) error {
	if s.rdb == nil {
		return errRedisUnavailable
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	return createScript.Run(ctx, s.rdb, []string{recordKey(key), indexSetKey}, plan, now, HashID(key)).Err()
}

// revokeScript marks a record disabled without deleting it — see the
// Store doc comment for why deleting it would be wrong (it would let the
// static fallback silently re-authorize the same key).
var revokeScript = redis.NewScript(`
redis.call('HSET', KEYS[1], 'enabled', '0')
redis.call('SADD', KEYS[2], ARGV[1])
return 1
`)

// Revoke disables key. It stays enumerable via List (shown as disabled)
// rather than vanishing, so an operator can see what they revoked.
func (s *Store) Revoke(ctx context.Context, key string) error {
	if s.rdb == nil {
		return errRedisUnavailable
	}
	return revokeScript.Run(ctx, s.rdb, []string{recordKey(key), indexSetKey}, HashID(key)).Err()
}

// List returns every key Redis knows about (enabled or not). A plain
// SMEMBERS + one HGETALL per key, not a Lua batch: List is an
// admin-dashboard-only, low-frequency, small-cardinality read (tens of
// keys, not thousands) where the Lua convention's payoff — atomicity, or
// saving round trips at real scale — doesn't apply the way it does for
// Create/Revoke's compound writes; a straightforward loop is easier to
// get right here than decoding a nested Lua table return would be.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	if s.rdb == nil {
		return nil, errRedisUnavailable
	}
	ids, err := s.rdb.SMembers(ctx, indexSetKey).Result()
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(ids))
	for _, id := range ids {
		fields, err := s.rdb.HGetAll(ctx, "apikeys:"+id).Result() // id is already a HashID
		if err != nil || len(fields) == 0 {
			continue // index and record disagree (e.g. a stale index entry) — skip rather than fail the whole list
		}
		rec := Record{KeyID: id, Plan: fields["plan"], Enabled: fields["enabled"] != "0"}
		if n, err := strconv.ParseInt(fields["created_at"], 10, 64); err == nil {
			rec.CreatedAt = time.Unix(n, 0).UTC()
		}
		out = append(out, rec)
	}
	return out, nil
}
