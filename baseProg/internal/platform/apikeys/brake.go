package apikeys

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// AuthBrake brakes repeated failed authentication (LAW-BASEPROG-AUTH-01,
// A2-P1-02 round 2): after MaxAuthFailures failures for one presented
// key hash (or MaxAuthFailuresPerSource for one real client source,
// e.g. an HTTP client IP) inside AuthFailureWindow, further attempts
// are rejected with 429 until the window passes. A shared bus
// identity is never a source: scattered failures with different keys
// through one shared identity must not lock out another customer's
// valid key, while guessing against one presented key is braked on
// every transport. It never reveals whether a key exists: unknown,
// revoked and malformed keys all count the same. Counters live in the
// shared Redis when available (so HTTP, NATS and cdn upload share one
// brake) and fall back to bounded in-memory counters if Redis errors,
// so an outage does not remove the brake.
const (
	MaxAuthFailures          = 10
	MaxAuthFailuresPerSource = 50
	AuthFailureWindow        = 5 * time.Minute
)

type AuthBrake struct {
	rdb *redis.Client
	now func() time.Time

	mu     sync.Mutex
	counts map[string]*brakeEntry
}

type brakeEntry struct {
	n       int
	expires time.Time
}

func NewAuthBrake(rdb *redis.Client) *AuthBrake {
	return &AuthBrake{rdb: rdb, now: time.Now, counts: map[string]*brakeEntry{}}
}

// Brake returns the store's shared brake, created on first use.
func (s *Store) Brake() *AuthBrake {
	s.brakeOnce.Do(func() { s.brake = NewAuthBrake(s.rdb) })
	return s.brake
}

// sharedIdentitySources are bus identity names shared by many
// customers; they must never become a brake source (cross-tenant
// lockout). Callers on such transports pass an empty source, and
// this guard keeps a regressed caller from reintroducing the lock.
var sharedIdentitySources = map[string]bool{
	"creatorbot": true, "admin-panel": true, "platform": true,
	"traffic": true, "unknown": true,
}

func brakeKeys(source, key string) (pair, src string) {
	pair = "authfail:" + HashID(key)
	if source == "" || sharedIdentitySources[source] {
		return pair, ""
	}
	return pair, "authfail-src:" + HashID(source)
}

var brakeIncrScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('EXPIRE', KEYS[1], ARGV[1]) end
return n
`)

// Allowed reports whether another attempt from source presenting key
// may proceed. Empty keys are not braked here (they fail as 401 and
// are counted by Fail under the source counter).
func (b *AuthBrake) Allowed(ctx context.Context, source, key string) bool {
	if b == nil {
		return true
	}
	pair, src := brakeKeys(source, key)
	if b.rdb != nil {
		keys := []string{pair}
		if src != "" {
			keys = append(keys, src)
		}
		vals, err := b.rdb.MGet(ctx, keys...).Result()
		if err == nil {
			return !brakeTripped(vals)
		}
		// Redis error: fall through to the in-memory counters.
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.memCount(pair) < MaxAuthFailures && (src == "" || b.memCount(src) < MaxAuthFailuresPerSource)
}

func brakeKeyList(pair, src string) []string {
	if src == "" {
		return []string{pair}
	}
	return []string{pair, src}
}

func brakeTripped(vals []any) bool {
	for i, v := range vals {
		n, _ := v.(string)
		var count int
		for _, r := range n {
			if r >= '0' && r <= '9' {
				count = count*10 + int(r-'0')
			}
		}
		limit := MaxAuthFailures
		if i == 1 {
			limit = MaxAuthFailuresPerSource
		}
		if count >= limit {
			return true
		}
	}
	return false
}

func (b *AuthBrake) memCount(k string) int {
	e, ok := b.counts[k]
	if !ok || b.now().After(e.expires) {
		return 0
	}
	return e.n
}

// Fail records one failed attempt.
func (b *AuthBrake) Fail(ctx context.Context, source, key string) {
	if b == nil {
		return
	}
	pair, src := brakeKeys(source, key)
	if b.rdb != nil {
		ok := true
		for _, k := range brakeKeyList(pair, src) {
			if err := brakeIncrScript.Run(ctx, b.rdb, []string{k},
				int(AuthFailureWindow.Seconds())).Err(); err != nil {
				ok = false
			}
		}
		if ok {
			return
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.counts) > 10000 {
		// Bound memory under a spray of distinct sources/keys:
		// drop expired entries, then refuse to grow further (the
		// source counter of a known source still applies).
		now := b.now()
		for k, e := range b.counts {
			if now.After(e.expires) {
				delete(b.counts, k)
			}
		}
	}
	for _, k := range brakeKeyList(pair, src) {
		e, exists := b.counts[k]
		if !exists {
			if len(b.counts) > 10000 {
				continue
			}
			e = &brakeEntry{expires: b.now().Add(AuthFailureWindow)}
			b.counts[k] = e
		}
		if b.now().After(e.expires) {
			e.n = 0
			e.expires = b.now().Add(AuthFailureWindow)
		}
		e.n++
	}
}

// Success clears the pair counter after a good authentication so a
// legitimate client that mistyped is not braked; the source counter
// stays, so spraying many keys from one source still trips it.
func (b *AuthBrake) Success(ctx context.Context, source, key string) {
	if b == nil {
		return
	}
	pair, _ := brakeKeys(source, key)
	if b.rdb != nil {
		_ = b.rdb.Del(ctx, pair).Err()
	}
	b.mu.Lock()
	delete(b.counts, pair)
	b.mu.Unlock()
}
