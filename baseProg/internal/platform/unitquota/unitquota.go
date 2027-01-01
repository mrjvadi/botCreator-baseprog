// Package unitquota is the separate per-service daily unit quota
// for the wave-1 API services (LAW-BASEPROG-API-06/07/08/16). It is
// distinct from the shared plan request quota (apikeys) and from
// byte traffic: one atomic Redis counter per service, credential
// owner instance and UTC day. Reservation is fail-closed: no Redis,
// no quota, no work. Identity comes only from the credential; the
// counter key carries a hash of the owner instance, never a raw key.
package unitquota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
)

var (
	ErrExceeded    = errors.New("unitquota: daily unit quota exceeded")
	ErrUnavailable = errors.New("unitquota: quota store unavailable")
	ErrNoIdentity  = errors.New("unitquota: credential identity required")
)

// reserveScript atomically adds units when the result stays within
// the cap and sets the day expiry on first use. It returns the new
// total, or -1 when the cap would be crossed (nothing is added).
var reserveScript = redis.NewScript(`
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local units = tonumber(ARGV[1])
local cap = tonumber(ARGV[2])
if cur + units > cap then return -1 end
local total = redis.call('INCRBY', KEYS[1], units)
if total == units then redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3])) end
return total
`)

// Quota reserves daily units against one shared Redis client.
type Quota struct {
	rdb *redis.Client
	now func() time.Time
}

func New(rdb *redis.Client) *Quota { return &Quota{rdb: rdb, now: time.Now} }

// OwnerInstance is the credential-derived quota/ownership identity:
// owner plus the hashed key id, so two keys of one owner and two
// owners never share a counter or a record. An operator delegation
// (admin panel probe/internal) is the platform bucket.
func OwnerInstance(c core.Caller) (string, bool) {
	if c.Operator != "" {
		return "platform-operator", true
	}
	if c.KeyID == "" {
		return "", false
	}
	owner := c.Owner
	if owner == "" {
		owner = "legacy"
	}
	return owner + "/" + c.KeyID, true
}

func hashID(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Reserve charges units for one call. Operator calls are platform
// work and are not charged to a customer counter. A non-positive cap
// means the service was misconfigured and fails closed, never
// unlimited.
func (q *Quota) Reserve(ctx context.Context, service string, caller core.Caller, units, dailyCap int64) (used int64, err error) {
	if caller.Operator != "" {
		return 0, nil
	}
	inst, ok := OwnerInstance(caller)
	if !ok {
		return 0, ErrNoIdentity
	}
	if units <= 0 || dailyCap <= 0 {
		return 0, fmt.Errorf("%w: invalid units or cap", ErrUnavailable)
	}
	if q == nil || q.rdb == nil {
		return 0, ErrUnavailable
	}
	now := q.now().UTC()
	day := now.Format("2006-01-02")
	key := "unitquota:" + service + ":" + hashID(inst) + ":" + day
	ttl := int64(time.Until(now.Truncate(24 * time.Hour).Add(48 * time.Hour)).Seconds())
	if ttl < 3600 {
		ttl = 3600
	}
	res, err := reserveScript.Run(ctx, q.rdb, []string{key}, units, dailyCap, ttl).Int64()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if res < 0 {
		return 0, ErrExceeded
	}
	return res, nil
}

var refundScript = redis.NewScript(`
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local units = tonumber(ARGV[1])
local next = cur - units
if next < 0 then next = 0 end
redis.call('SET', KEYS[1], next, 'KEEPTTL')
return next
`)

// Refund returns units charged by Reserve when the work they paid
// for did not happen (for example a lost idempotency claim or a
// failed second charge). It never drives the counter below zero.
func (q *Quota) Refund(ctx context.Context, service string, caller core.Caller, units int64) {
	if caller.Operator != "" || units <= 0 || q == nil || q.rdb == nil {
		return
	}
	inst, ok := OwnerInstance(caller)
	if !ok {
		return
	}
	if ctx.Err() != nil {
		// A cancelled request must not leak its reservation:
		// refund on a fresh bounded context (round 3).
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	day := q.now().UTC().Format("2006-01-02")
	key := "unitquota:" + service + ":" + hashID(inst) + ":" + day
	_ = refundScript.Run(ctx, q.rdb, []string{key}, units).Err()
}

// Used reads today's counter without charging (usage endpoints).
func (q *Quota) Used(ctx context.Context, service string, caller core.Caller) (int64, error) {
	inst, ok := OwnerInstance(caller)
	if !ok {
		return 0, ErrNoIdentity
	}
	if q == nil || q.rdb == nil {
		return 0, ErrUnavailable
	}
	day := q.now().UTC().Format("2006-01-02")
	key := "unitquota:" + service + ":" + hashID(inst) + ":" + day
	v, err := q.rdb.Get(ctx, key).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return v, nil
}

// Coded maps a quota failure to the stable contract error services
// return: 429 quota_exceeded, 503 quota_unavailable, 401 identity.
func Coded(err error) error {
	switch {
	case errors.Is(err, ErrExceeded):
		return &core.CodedError{Code: "quota_exceeded", Status: 429}
	case errors.Is(err, ErrNoIdentity):
		return &core.CodedError{Code: "identity_required", Status: 401}
	default:
		return &core.CodedError{Code: "quota_unavailable", Status: 503}
	}
}
