package stt

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Quota is the per-instance transcription seconds balance
// (LAW-BASEPROG-STT-06/10): a separate account from byte traffic
// and from cost. Reserve atomically debits before queueing and
// transcription so two concurrent requests cannot spend one balance
// twice; Settle refunds the unused part; Release refunds in full on
// service error, timeout, or a full queue. A settled request_id can
// never be charged again. Records hold metadata only: no audio, no
// transcript.
type Quota interface {
	Reserve(ctx context.Context, instance, requestID string, ms int64) error
	Settle(ctx context.Context, instance, requestID string, reservedMS, chargedMS int64) error
	Release(ctx context.Context, instance, requestID string, reservedMS int64) error
	Balance(ctx context.Context, instance string) (int64, error)
	Grant(ctx context.Context, instance string, ms int64) (int64, error)
}

var (
	ErrQuotaExceeded    = errors.New("stt: quota exceeded")
	ErrDuplicateRequest = errors.New("stt: duplicate request_id")
	ErrQuotaUnavailable = errors.New("stt: quota store unavailable")
)

// redisQuota is the production Quota over the shared Redis/Dragonfly.
// A nil client fails closed: no quota store, no transcription.
type redisQuota struct {
	rdb *redis.Client
}

func newRedisQuota(rdb *redis.Client) Quota { return &redisQuota{rdb: rdb} }

func balanceKey(instance string) string { return "stt:quota:" + instance }
func requestKey(instance, requestID string) string {
	return "stt:req:" + instance + ":" + requestID
}

// reserveScript: duplicate check, balance check, debit, and the
// request record are one atomic step. Returns 1 ok, 0 insufficient,
// -1 duplicate.
var reserveScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then return -1 end
local bal = tonumber(redis.call('GET', KEYS[1]) or '0')
local ms = tonumber(ARGV[1])
if bal < ms then return 0 end
redis.call('DECRBY', KEYS[1], ms)
redis.call('HSET', KEYS[2], 'state', 'reserved', 'reserved_ms', ms)
redis.call('EXPIRE', KEYS[2], ARGV[2])
return 1
`)

// settleScript refunds the unused part once and marks the request
// settled; a repeat settle is a no-op. Returns 1 settled, 0 repeat
// or unknown.
var settleScript = redis.NewScript(`
local state = redis.call('HGET', KEYS[2], 'state')
if state ~= 'reserved' then return 0 end
local reserved = tonumber(redis.call('HGET', KEYS[2], 'reserved_ms') or '0')
local charged = tonumber(ARGV[1])
if charged < 0 then charged = 0 end
if charged > reserved then charged = reserved end
local refund = reserved - charged
if refund > 0 then redis.call('INCRBY', KEYS[1], refund) end
redis.call('HSET', KEYS[2], 'state', 'settled', 'charged_ms', charged)
redis.call('EXPIRE', KEYS[2], ARGV[2])
return 1
`)

// releaseScript refunds the full reservation once and deletes the
// request record so the caller may retry the same request_id after
// a service-side failure.
var releaseScript = redis.NewScript(`
local state = redis.call('HGET', KEYS[2], 'state')
if state ~= 'reserved' then return 0 end
local reserved = tonumber(redis.call('HGET', KEYS[2], 'reserved_ms') or '0')
if reserved > 0 then redis.call('INCRBY', KEYS[1], reserved) end
redis.call('DEL', KEYS[2])
return 1
`)

const requestRecordTTL = 24 * time.Hour

func (q *redisQuota) Reserve(ctx context.Context, instance, requestID string, ms int64) error {
	if q.rdb == nil || ms <= 0 {
		return ErrQuotaUnavailable
	}
	res, err := reserveScript.Run(ctx, q.rdb,
		[]string{balanceKey(instance), requestKey(instance, requestID)},
		ms, int(requestRecordTTL/time.Second)).Int64()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrQuotaUnavailable, err)
	}
	switch res {
	case 1:
		return nil
	case 0:
		return ErrQuotaExceeded
	default:
		return ErrDuplicateRequest
	}
}

func (q *redisQuota) Settle(ctx context.Context, instance, requestID string, reservedMS, chargedMS int64) error {
	if q.rdb == nil {
		return ErrQuotaUnavailable
	}
	_, err := settleScript.Run(ctx, q.rdb,
		[]string{balanceKey(instance), requestKey(instance, requestID)},
		chargedMS, int(requestRecordTTL/time.Second)).Int64()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrQuotaUnavailable, err)
	}
	return nil
}

func (q *redisQuota) Release(ctx context.Context, instance, requestID string, reservedMS int64) error {
	if q.rdb == nil {
		return ErrQuotaUnavailable
	}
	_, err := releaseScript.Run(ctx, q.rdb,
		[]string{balanceKey(instance), requestKey(instance, requestID)}).Int64()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrQuotaUnavailable, err)
	}
	return nil
}

func (q *redisQuota) Balance(ctx context.Context, instance string) (int64, error) {
	if q.rdb == nil {
		return 0, ErrQuotaUnavailable
	}
	v, err := q.rdb.Get(ctx, balanceKey(instance)).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrQuotaUnavailable, err)
	}
	return v, nil
}

// Grant tops up one instance balance. It is the operator/CreatorBot
// seam only: no endpoint exposes it, the amount is an owner pricing
// decision, and the default balance stays zero until granted.
func (q *redisQuota) Grant(ctx context.Context, instance string, ms int64) (int64, error) {
	if q.rdb == nil || ms <= 0 {
		return 0, ErrQuotaUnavailable
	}
	v, err := q.rdb.IncrBy(ctx, balanceKey(instance), ms).Result()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrQuotaUnavailable, err)
	}
	return v, nil
}
