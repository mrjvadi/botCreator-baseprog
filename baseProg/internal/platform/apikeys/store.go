// Package apikeys is the Redis-backed store for customer API keys.
//
// LAW-BASEPROG-AUTH-02/03/06/07: a migrated (version 2) key lives only as
// apikeys:<sha256-hex> with owner, explicit scopes, a validated plan and
// quota, status and timestamps. The raw key is never stored, listed,
// logged, or returned by admin. Legacy keys have two origins: a version 1
// Redis record (plan/enabled/created_at only) and the static API_KEYS
// fallback (key:plan in env/process memory). Migration issues a separate
// version 2 key, lets the legacy key work until an explicit deadline, and
// CloseLegacy then permanently rejects every legacy record and the static
// fallback. Lookup reads Redis on every request — no cache or session can
// keep a revoked key alive.
package apikeys

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/busid"
)

var (
	ErrRedisUnavailable = errors.New("apikeys: redis unavailable")
	ErrUnknownPlan      = errors.New("apikeys: unknown plan")
	ErrInvalidScope     = errors.New("apikeys: invalid scope")
	ErrKeyExists        = errors.New("apikeys: key already exists")
	ErrKeyNotFound      = errors.New("apikeys: key not found")
	ErrLegacyClosed     = errors.New("apikeys: legacy key path is closed")
	ErrQuotaExceeded    = errors.New("apikeys: rate limit exceeded")
	ErrSameKey          = errors.New("apikeys: new key must differ from the legacy key")
)

// planQuotas is the only plan catalogue, read-only outside this
// package (A2-P2-05). An unknown plan is rejected everywhere; there
// is no unlimited plan (LAW-BASEPROG-QUOTA-02).
var planQuotas = map[string]int{"free": 30, "pro": 600}

func ValidPlan(plan string) (int, bool) { q, ok := planQuotas[plan]; return q, ok }

// PlanLimits returns a copy of the plan catalogue for transports.
func PlanLimits() map[string]int {
	out := make(map[string]int, len(planQuotas))
	for k, v := range planQuotas {
		out[k] = v
	}
	return out
}

// Record is the admin-safe view of one key. It never carries the raw key:
// Masked is derived from the hash, KeyID is the hash itself.
type Record struct {
	KeyID          string    `json:"key_id"`
	Masked         string    `json:"masked"`
	Owner          string    `json:"owner"`
	Scopes         []string  `json:"scopes"`
	Plan           string    `json:"plan"`
	QuotaPerMinute int       `json:"quota_per_minute"`
	Enabled        bool      `json:"enabled"`
	Status         string    `json:"status"` // active|revoked|legacy|legacy_closed|migrated
	Version        int       `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	LastUsedAt     time.Time `json:"last_used_at,omitempty"`
	LegacyUntil    time.Time `json:"legacy_until,omitempty"`
	MigratedFrom   string    `json:"migrated_from,omitempty"`
	MigratedTo     string    `json:"migrated_to,omitempty"`
}

// Identity is what a transport needs after resolving a raw key.
type Identity struct {
	KeyID  string
	Owner  string
	Scopes []string
	Plan   string
	Quota  int
	Legacy bool
}

// exactScopeEndpoints require the exact service/endpoint scope: a
// service-level scope (or legacy "*") never grants them. Voice
// search carries the user's voice and per-instance quota, so its
// scope music/voice-search is separate and exact
// (LAW-BASEPROG-STT-06/07).
var exactScopeEndpoints = map[string]bool{
	"music/voice-search": true,
	// Wave-1 API sensitive surfaces (LAW-BASEPROG-API-06/08/16):
	// registration-risk PII, public link creation/disable and
	// telegram bot-token registration/sending each need their exact
	// scope; a service-level or legacy scope never grants them.
	"validation/risk":       true,
	"links/create":          true,
	"links/disable":         true,
	"telegram/bot-register": true,
	"telegram/send":         true,
}

// Allows reports whether the identity may call service/endpoint. "*" only
// ever comes from a legacy key inside its migration window, and it
// never grants an exact-scope endpoint.
func (id Identity) Allows(service, endpoint string) bool {
	exact := service + "/" + endpoint
	for _, s := range id.Scopes {
		if s == exact {
			return true
		}
		if exactScopeEndpoints[exact] {
			continue
		}
		if s == "*" || s == service {
			return true
		}
	}
	return false
}

const (
	indexSetKey     = "apikeys:index"
	legacyClosedKey = "apikeys:legacy_closed"
	auditStreamKey  = "admin:audit"
)

// HashID is the only form in which a customer key may appear in Redis key
// names, indexes, counters, lists, audit, or logs.
func HashID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func Masked(keyID string) string {
	if len(keyID) > 8 {
		keyID = keyID[:8]
	}
	return "bp_••••" + keyID
}

func recordKey(key string) string    { return "apikeys:" + HashID(key) }
func recordKeyByID(id string) string { return "apikeys:" + id }

// ValidateScopes enforces explicit least-privilege scopes for new keys.
func ValidateScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("%w: at least one scope is required", ErrInvalidScope)
	}
	seen := map[string]bool{}
	out := []string{}
	for _, s := range scopes {
		s = strings.TrimSpace(strings.ToLower(s))
		if s == "" || s == "*" || s == "internal" || s == "admin" ||
			strings.HasPrefix(s, "internal/") || strings.HasPrefix(s, "admin/") {
			return nil, fmt.Errorf("%w: %q", ErrInvalidScope, s)
		}
		parts := strings.Split(s, "/")
		if len(parts) > 2 {
			return nil, fmt.Errorf("%w: %q", ErrInvalidScope, s)
		}
		for _, p := range parts {
			if p == "" {
				return nil, fmt.Errorf("%w: %q", ErrInvalidScope, s)
			}
			for _, r := range p {
				if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
					return nil, fmt.Errorf("%w: %q", ErrInvalidScope, s)
				}
			}
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Store resolves keys against Redis first, falling back to the static
// legacy map only while the legacy path is open and Redis has no record.
type Store struct {
	rdb      *redis.Client
	fallback map[string]string
	now      func() time.Time

	brakeOnce sync.Once
	brake     *AuthBrake
}

func NewStore(rdb *redis.Client, fallback map[string]string) *Store {
	return &Store{rdb: rdb, fallback: fallback, now: time.Now}
}

// Lookup keeps the old (plan, ok) shape for existing callers.
func (s *Store) Lookup(key string) (string, bool) {
	id, ok := s.LookupIdentity(key)
	return id.Plan, ok
}

func (s *Store) legacyClosedEnv() bool {
	return os.Getenv("BASEPROG_LEGACY_KEYS_CLOSED") == "1"
}

// LookupIdentity resolves a raw key on every call (no caching, so revoke
// is immediate) and stamps last_used_at at most once a minute.
func (s *Store) LookupIdentity(key string) (Identity, bool) {
	if key == "" {
		return Identity{}, false
	}
	if s.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		fields, err := s.rdb.HGetAll(ctx, recordKey(key)).Result()
		if err != nil {
			return Identity{}, false // fail-closed: outage never revives fallback
		}
		if len(fields) > 0 {
			// A non-version-2 record is legacy wherever it lives: the
			// durable close flag rejects it even if it is outside
			// apikeys:index (lost index, hand-written record, or a
			// migration stamp racing CloseLegacy). LAW-BASEPROG-AUTH-06.
			if fields["version"] != "2" {
				if s.legacyClosedEnv() {
					return Identity{}, false
				}
				closed, err := s.rdb.Exists(ctx, legacyClosedKey).Result()
				if err != nil || closed > 0 {
					return Identity{}, false // fail-closed on flag read error
				}
			}
			id, ok := s.identityFromFields(HashID(key), fields)
			if !ok {
				return Identity{}, false
			}
			s.touchLastUsed(ctx, HashID(key), fields)
			return id, true
		}
		closed, err := s.rdb.Exists(ctx, legacyClosedKey).Result()
		if err != nil || closed > 0 {
			return Identity{}, false
		}
	} else if s.legacyClosedEnv() {
		return Identity{}, false
	}
	plan, ok := s.fallback[key]
	if !ok {
		return Identity{}, false
	}
	quota, valid := ValidPlan(plan)
	if !valid {
		return Identity{}, false
	}
	return Identity{KeyID: HashID(key), Owner: "legacy", Scopes: []string{"*"},
		Plan: plan, Quota: quota, Legacy: true}, true
}

func (s *Store) identityFromFields(keyID string, f map[string]string) (Identity, bool) {
	if f["enabled"] == "0" {
		return Identity{}, false
	}
	quota, valid := ValidPlan(f["plan"])
	if !valid {
		return Identity{}, false
	}
	if f["version"] == "2" {
		// A hand-written record gets the same validation as CreateV2:
		// a reserved/malformed owner (e.g. the platform traffic
		// bucket), a revoked status, or a wildcard/internal scope
		// never resolves to an identity (A2-P1-01, A2-P1-11).
		owner, err := ValidateOwner(f["owner"])
		if err != nil || f["enabled"] != "1" || f["status"] != "active" {
			return Identity{}, false
		}
		scopes, err := ValidateScopes(splitScopes(f["scopes"]))
		if err != nil {
			return Identity{}, false
		}
		return Identity{KeyID: keyID, Owner: owner, Scopes: scopes,
			Plan: f["plan"], Quota: quota}, true
	}
	// Legacy version 1 record: works only inside its migration
	// window, with the same enabled/status consistency as v2
	// (A2-P1-11): a revoked or missing-enabled record never resolves.
	if f["enabled"] != "1" {
		return Identity{}, false
	}
	switch f["status"] {
	case "", "legacy", "migrated":
	default:
		return Identity{}, false
	}
	if until := parseUnix(f["legacy_until"]); !until.IsZero() && !s.now().Before(until) {
		return Identity{}, false
	}
	return Identity{KeyID: keyID, Owner: "legacy", Scopes: []string{"*"},
		Plan: f["plan"], Quota: quota, Legacy: true}, true
}

// quotaScript is a sliding-window counter (A2-P2-03 round 2): the
// estimate is the current minute count plus the previous minute
// count weighted by the fraction of the previous window still
// inside the last 60 seconds, so the minute boundary cannot admit
// twice the limit. KEYS[1]=current, KEYS[2]=previous,
// ARGV[1]=limit, ARGV[2]=seconds into the current minute.
// Returns {allowed 0/1, retry_after_seconds}.
var quotaScript = redis.NewScript(`
local limit = tonumber(ARGV[1])
local into = tonumber(ARGV[2])
local curr = tonumber(redis.call('GET', KEYS[1]) or '0')
local prev = tonumber(redis.call('GET', KEYS[2]) or '0')
local estimate = prev * (60 - into) / 60 + curr
if estimate + 1 > limit then
  local retry = 60 - into
  if curr < limit and prev > 0 then
    retry = math.ceil(60 - 60 * (limit - curr) / prev) - into
    if retry < 1 then retry = 1 end
  end
  return {0, retry}
end
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('EXPIRE', KEYS[1], 120) end
return {1, 0}
`)

// ConsumeQuota charges one request against the identity's plan budget in
// the single shared sliding-window counter. Every customer transport
// (HTTP JSON, public NATS, cdn upload) charges the same counter, so
// switching transport cannot reset or bypass the free 30/min or pro
// 600/min cap (LAW-BASEPROG-QUOTA-01/02). The limit always comes from
// PlanQuotas, never from the caller. A Redis error mid-request fails
// closed; a nil Redis client also fails closed (QUOTA-02).
func (s *Store) ConsumeQuota(ctx context.Context, id Identity) error {
	limit, ok := ValidPlan(id.Plan)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownPlan, id.Plan)
	}
	if s.rdb == nil {
		return ErrRedisUnavailable
	}
	return ConsumeQuotaWithLimit(ctx, s.rdb, id.KeyID, limit, s.now())
}

// ConsumeQuotaWithLimit is the shared sliding-window primitive behind
// ConsumeQuota and the HTTP rate-limit middleware. keyID is the
// hashed key id, never raw.
func ConsumeQuotaWithLimit(ctx context.Context, rdb *redis.Client, keyID string, limit int, now time.Time) error {
	_, err := ConsumeQuotaRetryAfter(ctx, rdb, keyID, limit, now)
	return err
}

// ConsumeQuotaRetryAfter also returns the real seconds until the
// sliding window admits another request (for Retry-After).
func ConsumeQuotaRetryAfter(ctx context.Context, rdb *redis.Client, keyID string, limit int, now time.Time) (int, error) {
	if limit <= 0 {
		return 0, fmt.Errorf("%w: non-positive limit", ErrUnknownPlan)
	}
	window := now.Unix() / 60
	currKey := fmt.Sprintf("ratelimit:%s:%d", keyID, window)
	prevKey := fmt.Sprintf("ratelimit:%s:%d", keyID, window-1)
	res, err := quotaScript.Run(ctx, rdb, []string{currKey, prevKey},
		limit, now.Unix()%60).Int64Slice()
	if err != nil {
		return 0, err
	}
	if len(res) == 2 && res[0] == 0 {
		retry := int(res[1])
		if retry < 1 {
			retry = 1
		}
		return retry, ErrQuotaExceeded
	}
	return 0, nil
}

func (s *Store) touchLastUsed(ctx context.Context, keyID string, f map[string]string) {
	last := parseUnix(f["last_used_at"])
	if !last.IsZero() && s.now().Sub(last) < time.Minute {
		return
	}
	_ = s.rdb.HSet(ctx, recordKeyByID(keyID), "last_used_at", s.now().Unix()).Err()
}

func splitScopes(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return strings.Split(v, ",")
}
func parseUnix(v string) time.Time {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// CreateInput is a new version 2 key. Key must be empty: a manually
// supplied customer key is forbidden on every path and the server
// always generates the key itself (AUTH-05 round 5, A2-P1-02). The
// field stays only so a manual value arriving from any caller is
// rejected explicitly instead of silently ignored.
type CreateInput struct {
	Key    string
	Owner  string
	Plan   string
	Scopes []string
}

var createV2Script = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end
redis.call('HSET', KEYS[1], 'version', '2', 'owner', ARGV[1], 'scopes', ARGV[2],
  'plan', ARGV[3], 'quota_per_minute', ARGV[4], 'enabled', '1',
  'status', 'active', 'created_at', ARGV[5])
redis.call('SADD', KEYS[2], ARGV[6])
return 1
`)

// CreateV2 creates a version 2 key whose value is generated by the
// server (crypto/rand, at least 32 bytes, bp_ format) and returned
// exactly once as the second result; only its hash is stored. A
// manually supplied key is rejected with ErrManualKeyForbidden and
// no record is created.
func (s *Store) CreateV2(ctx context.Context, in CreateInput) (Record, string, error) {
	if err := RejectManualCustomerKey(in.Key); err != nil {
		return Record{}, "", err
	}
	if s.rdb == nil {
		return Record{}, "", ErrRedisUnavailable
	}
	// Reserved bucket owners (platform, legacy, ...) can never be
	// claimed by a customer credential (A2-P1-01, TRAFFIC-15).
	owner, err := ValidateOwner(in.Owner)
	if err != nil {
		return Record{}, "", err
	}
	in.Owner = owner
	quota, ok := ValidPlan(in.Plan)
	if !ok {
		return Record{}, "", fmt.Errorf("%w: %q", ErrUnknownPlan, in.Plan)
	}
	scopes, err := ValidateScopes(in.Scopes)
	if err != nil {
		return Record{}, "", err
	}
	now := s.now().UTC()
	for attempt := 0; attempt < 3; attempt++ {
		generated, err := GenerateKey()
		if err != nil {
			return Record{}, "", err
		}
		// Atomic create-if-absent: a concurrent create of the same key
		// can never overwrite owner/scopes of the first.
		created, err := createV2Script.Run(ctx, s.rdb,
			[]string{recordKey(generated), indexSetKey},
			strings.TrimSpace(in.Owner), strings.Join(scopes, ","), in.Plan,
			quota, now.Unix(), HashID(generated)).Int()
		if err != nil {
			return Record{}, "", err
		}
		if created == 0 {
			continue // generated collision: mint another, never reuse
		}
		rec, err := s.getByID(ctx, HashID(generated))
		if err != nil {
			return Record{}, "", err
		}
		return rec, generated, nil
	}
	return Record{}, "", ErrKeyExists
}

// Create is the legacy-shaped entry kept for old callers; it now refuses
// unknown plans and requires explicit owner/scope via CreateV2, so it
// only succeeds as a validated free/pro key with owner "legacy" is NOT
// allowed — callers must migrate to CreateV2. Kept returning an error
// instead of silently minting an unscoped key.
func (s *Store) Create(ctx context.Context, key, plan string) error {
	if err := RejectManualCustomerKey(key); err != nil {
		return err
	}
	if _, ok := ValidPlan(plan); !ok {
		return fmt.Errorf("%w: %q", ErrUnknownPlan, plan)
	}
	return errors.New("apikeys: Create requires owner and scopes; use CreateV2")
}

// RevokeByID disables a key by its hash id (what admin lists). Immediate:
// the next Lookup on any transport reads enabled=0.
func (s *Store) RevokeByID(ctx context.Context, keyID string) (Record, error) {
	if s.rdb == nil {
		return Record{}, ErrRedisUnavailable
	}
	if !isHashID(keyID) {
		return Record{}, ErrKeyNotFound
	}
	exists, err := s.rdb.Exists(ctx, recordKeyByID(keyID)).Result()
	if err != nil {
		return Record{}, err
	}
	if exists == 0 {
		return Record{}, ErrKeyNotFound
	}
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, recordKeyByID(keyID), "enabled", "0", "status", "revoked")
	pipe.SAdd(ctx, indexSetKey, keyID)
	if _, err := pipe.Exec(ctx); err != nil {
		return Record{}, err
	}
	return s.getByID(ctx, keyID)
}

// Revoke disables a raw key, writing a tombstone even for fallback-only
// keys so the static fallback cannot re-authorize it.
func (s *Store) Revoke(ctx context.Context, key string) error {
	if s.rdb == nil {
		return ErrRedisUnavailable
	}
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, recordKey(key), "enabled", "0", "status", "revoked")
	pipe.SAdd(ctx, indexSetKey, HashID(key))
	_, err := pipe.Exec(ctx)
	return err
}

var rotateScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return -1 end
if redis.call('HGET', KEYS[1], 'version') ~= '2' or redis.call('HGET', KEYS[1], 'enabled') ~= '1' or redis.call('HGET', KEYS[1], 'status') ~= 'active' then return -2 end
if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
redis.call('HSET', KEYS[2], 'version', '2', 'owner', ARGV[1], 'scopes', ARGV[2],
  'plan', ARGV[3], 'quota_per_minute', ARGV[4], 'enabled', '1',
  'status', 'active', 'created_at', ARGV[5], 'migrated_from', ARGV[7])
redis.call('HSET', KEYS[1], 'enabled', '0', 'status', 'revoked', 'migrated_to', ARGV[6])
redis.call('SADD', KEYS[3], ARGV[6], ARGV[7])
return 1
`)

var ErrKeyNotActive = errors.New("apikeys: key is not active")

// Rotate issues a new server-generated version 2 key with the old
// key's owner/scopes/plan (or the supplied overrides), returns the
// generated value exactly once, and revokes the old key atomically
// in one script (A2-P1-12): a revoked/inactive key cannot be
// rotated back to life, and a failure midway never leaves both keys
// live. A manually supplied new key is rejected with
// ErrManualKeyForbidden and nothing changes.
func (s *Store) Rotate(ctx context.Context, oldKeyID string, in CreateInput) (Record, string, error) {
	if err := RejectManualCustomerKey(in.Key); err != nil {
		return Record{}, "", err
	}
	if s.rdb == nil {
		return Record{}, "", ErrRedisUnavailable
	}
	if !isHashID(oldKeyID) {
		return Record{}, "", ErrKeyNotFound
	}
	old, err := s.getByID(ctx, oldKeyID)
	if err != nil {
		return Record{}, "", err
	}
	if in.Owner == "" {
		in.Owner = old.Owner
	}
	if in.Plan == "" {
		in.Plan = old.Plan
	}
	if len(in.Scopes) == 0 {
		in.Scopes = old.Scopes
	}
	owner, err := ValidateOwner(in.Owner)
	if err != nil {
		return Record{}, "", err
	}
	quota, ok := ValidPlan(in.Plan)
	if !ok {
		return Record{}, "", fmt.Errorf("%w: %q", ErrUnknownPlan, in.Plan)
	}
	scopes, err := ValidateScopes(in.Scopes)
	if err != nil {
		return Record{}, "", err
	}
	for attempt := 0; attempt < 3; attempt++ {
		generated, err := GenerateKey()
		if err != nil {
			return Record{}, "", err
		}
		res, err := rotateScript.Run(ctx, s.rdb,
			[]string{recordKeyByID(oldKeyID), recordKey(generated), indexSetKey},
			owner, strings.Join(scopes, ","), in.Plan, quota,
			s.now().UTC().Unix(), HashID(generated), oldKeyID).Int()
		if err != nil {
			return Record{}, "", err
		}
		switch res {
		case 1:
			rec, err := s.getByID(ctx, HashID(generated))
			if err != nil {
				return Record{}, "", err
			}
			return rec, generated, nil
		case 0:
			continue // generated collision: mint another, old untouched
		case -1:
			return Record{}, "", ErrKeyNotFound
		default:
			return Record{}, "", ErrKeyNotActive
		}
	}
	return Record{}, "", ErrKeyExists
}

// MaxMigrationWindow caps how long a legacy key may keep working
// after migration (A2-P1-12).
const MaxMigrationWindow = 30 * 24 * time.Hour

var migrateScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[4]) == 1 then return -3 end
if redis.call('EXISTS', KEYS[1]) == 1 then
  local st = redis.call('HGET', KEYS[1], 'status')
  if redis.call('HGET', KEYS[1], 'enabled') ~= '1' or st == 'revoked' or st == 'legacy_closed' then return -2 end
  if redis.call('HGET', KEYS[1], 'version') == '2' then return -2 end
end
if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
redis.call('HSET', KEYS[2], 'version', '2', 'owner', ARGV[1], 'scopes', ARGV[2],
  'plan', ARGV[3], 'quota_per_minute', ARGV[4], 'enabled', '1',
  'status', 'active', 'created_at', ARGV[5], 'migrated_from', ARGV[7])
redis.call('HSET', KEYS[1], 'enabled', '1', 'status', 'migrated',
  'plan', ARGV[8], 'legacy_until', ARGV[9], 'migrated_to', ARGV[6])
redis.call('SADD', KEYS[3], ARGV[6], ARGV[7])
return 1
`)

// MigrateLegacy issues the server-generated version 2 destination
// key, returns its value exactly once, and stamps the legacy key
// with legacy_until=deadline, atomically in one script (A2-P1-12):
// a concurrent revoke or close-legacy can never be undone by the
// stamp, and a failure midway leaves no half-migrated state. The
// legacy source key keeps working until the deadline (at most
// MaxMigrationWindow); the new key works immediately. A manually
// supplied destination key is rejected with ErrManualKeyForbidden
// and nothing changes; the legacy source itself is an existing key
// and is not gated by format or strength.
func (s *Store) MigrateLegacy(ctx context.Context, legacyKey string, in CreateInput, deadline time.Time) (Record, string, error) {
	if err := RejectManualCustomerKey(in.Key); err != nil {
		return Record{}, "", err
	}
	if s.rdb == nil {
		return Record{}, "", ErrRedisUnavailable
	}
	if legacyKey == "" || deadline.IsZero() || !deadline.After(s.now()) {
		return Record{}, "", errors.New("apikeys: legacy key and a future migration deadline are required")
	}
	if deadline.After(s.now().Add(MaxMigrationWindow)) {
		return Record{}, "", fmt.Errorf("apikeys: migration deadline exceeds %s", MaxMigrationWindow)
	}
	owner, err := ValidateOwner(in.Owner)
	if err != nil {
		return Record{}, "", err
	}
	quota, ok := ValidPlan(in.Plan)
	if !ok {
		return Record{}, "", fmt.Errorf("%w: %q", ErrUnknownPlan, in.Plan)
	}
	scopes, err := ValidateScopes(in.Scopes)
	if err != nil {
		return Record{}, "", err
	}
	legacyIDn, ok := s.LookupIdentity(legacyKey)
	if !ok || !legacyIDn.Legacy {
		return Record{}, "", ErrKeyNotFound
	}
	legacyID := HashID(legacyKey)
	for attempt := 0; attempt < 3; attempt++ {
		generated, err := GenerateKey()
		if err != nil {
			return Record{}, "", err
		}
		if generated == legacyKey {
			continue
		}
		res, err := migrateScript.Run(ctx, s.rdb,
			[]string{recordKeyByID(legacyID), recordKey(generated), indexSetKey, legacyClosedKey},
			owner, strings.Join(scopes, ","), in.Plan, quota,
			s.now().UTC().Unix(), HashID(generated), legacyID, legacyIDn.Plan,
			deadline.UTC().Unix()).Int()
		if err != nil {
			return Record{}, "", err
		}
		switch res {
		case 1:
			rec, err := s.getByID(ctx, HashID(generated))
			if err != nil {
				return Record{}, "", err
			}
			return rec, generated, nil
		case 0:
			continue // generated collision: mint another, legacy untouched
		case -3:
			return Record{}, "", ErrLegacyClosed
		default:
			return Record{}, "", ErrKeyNotActive
		}
	}
	return Record{}, "", ErrKeyExists
}

// CloseLegacy permanently closes the legacy path: sets the durable flag
// (static API_KEYS fallback and every non-version-2 record rejected from
// then on, in or out of the index — LookupIdentity checks the flag) and
// disables every non-version-2 record it can find, scanning apikeys:* so
// records outside apikeys:index are disabled and indexed too, not just
// index members. Version 2 keys are untouched.
func (s *Store) CloseLegacy(ctx context.Context) (int, error) {
	if s.rdb == nil {
		return 0, ErrRedisUnavailable
	}
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if isHashID(id) && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	// Bounded SSCAN/SCAN (A2-P2-14): batches of scanBatch, hard cap
	// maxKeyScan; beyond the cap the operation fails explicitly
	// instead of scanning unbounded.
	if err := s.scanIndex(ctx, add); err != nil {
		return 0, err
	}
	var cursor uint64
	for {
		keys, next, err := s.rdb.Scan(ctx, cursor, "apikeys:*", scanBatch).Result()
		if err != nil {
			return 0, err
		}
		for _, k := range keys {
			if k == indexSetKey || k == legacyClosedKey {
				continue
			}
			add(strings.TrimPrefix(k, "apikeys:"))
			if len(ids) > maxKeyScan {
				return 0, fmt.Errorf("apikeys: key scan exceeds cap %d", maxKeyScan)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	closed := 0
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, legacyClosedKey, s.now().UTC().Unix(), 0)
	for _, id := range ids {
		ver, err := s.rdb.HGet(ctx, recordKeyByID(id), "version").Result()
		if err != nil && err != redis.Nil {
			return 0, err
		}
		if ver != "2" {
			pipe.HSet(ctx, recordKeyByID(id), "enabled", "0", "status", "legacy_closed")
			pipe.SAdd(ctx, indexSetKey, id)
			closed++
		}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return closed, nil
}

// LegacyClosed reports whether the legacy path has been closed.
func (s *Store) LegacyClosed(ctx context.Context) bool {
	if s.rdb == nil {
		return s.legacyClosedEnv()
	}
	n, err := s.rdb.Exists(ctx, legacyClosedKey).Result()
	return err == nil && n > 0
}

func isHashID(id string) bool {
	if len(id) != 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (s *Store) getByID(ctx context.Context, keyID string) (Record, error) {
	if s.rdb == nil {
		return Record{}, ErrRedisUnavailable
	}
	f, err := s.rdb.HGetAll(ctx, recordKeyByID(keyID)).Result()
	if err != nil {
		return Record{}, err
	}
	if len(f) == 0 {
		return Record{}, ErrKeyNotFound
	}
	return recordFromFields(keyID, f, s.now()), nil
}

func recordFromFields(keyID string, f map[string]string, now time.Time) Record {
	// Displayed quota is always the enforced plan quota; a stored
	// quota_per_minute that disagrees is never shown or enforced
	// (A2-P2-13).
	quota, _ := ValidPlan(f["plan"])
	version := 1
	if f["version"] == "2" {
		version = 2
	}
	status := f["status"]
	enabled := f["enabled"] != "0"
	if status == "" {
		switch {
		case !enabled:
			status = "revoked"
		case version == 2:
			status = "active"
		default:
			status = "legacy"
		}
	}
	if version == 1 && enabled {
		if until := parseUnix(f["legacy_until"]); !until.IsZero() && !now.Before(until) {
			status = "legacy_closed"
			enabled = false
		}
	}
	owner := f["owner"]
	scopes := splitScopes(f["scopes"])
	if version == 1 {
		if owner == "" {
			owner = "legacy"
		}
		if len(scopes) == 0 {
			scopes = []string{"*"}
		}
	}
	if scopes == nil {
		scopes = []string{}
	}
	return Record{
		KeyID: keyID, Masked: Masked(keyID), Owner: owner, Scopes: scopes,
		Plan: f["plan"], QuotaPerMinute: quota, Enabled: enabled,
		Status: status, Version: version,
		CreatedAt: parseUnix(f["created_at"]), LastUsedAt: parseUnix(f["last_used_at"]),
		LegacyUntil:  parseUnix(f["legacy_until"]),
		MigratedFrom: f["migrated_from"], MigratedTo: f["migrated_to"],
	}
}

const (
	// MaxKeyListPage caps one admin list page (A2-P2-14).
	MaxKeyListPage = 200
	// maxKeyScan caps ids collected by list/close-legacy scans.
	maxKeyScan = 5000
	scanBatch  = 200
)

// scanIndex collects index ids via bounded SSCAN batches.
func (s *Store) scanIndex(ctx context.Context, add func(string)) error {
	var cursor uint64
	count := 0
	for {
		members, next, err := s.rdb.SScan(ctx, indexSetKey, cursor, "", scanBatch).Result()
		if err != nil {
			return err
		}
		for _, id := range members {
			add(id)
			count++
			if count > maxKeyScan {
				return fmt.Errorf("apikeys: key index exceeds scan cap %d", maxKeyScan)
			}
		}
		cursor = next
		if cursor == 0 {
			return nil
		}
	}
}

// List returns the first page of the admin-safe key view.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	recs, _, err := s.ListPage(ctx, 0, MaxKeyListPage)
	return recs, err
}

// ListPage returns one capped page plus the total. Ids are collected
// with bounded SSCAN (hard cap maxKeyScan, explicit error beyond),
// sorted for stable paging, and only the page's records are read.
func (s *Store) ListPage(ctx context.Context, offset, limit int) ([]Record, int, error) {
	if s.rdb == nil {
		return nil, 0, ErrRedisUnavailable
	}
	if limit <= 0 || limit > MaxKeyListPage {
		limit = MaxKeyListPage
	}
	if offset < 0 {
		offset = 0
	}
	seen := map[string]bool{}
	var ids []string
	err := s.scanIndex(ctx, func(id string) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(ids)
	total := len(ids)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	out := make([]Record, 0, end-offset)
	for _, id := range ids[offset:end] {
		if !isHashID(id) {
			// A corrupt index entry is reported, never silently
			// read as a Redis key or dropped (A2-P2-14).
			return nil, 0, fmt.Errorf("apikeys: corrupt index entry %q", id)
		}
		f, err := s.rdb.HGetAll(ctx, recordKeyByID(id)).Result()
		if err != nil {
			return nil, 0, err
		}
		if len(f) == 0 {
			return nil, 0, fmt.Errorf("apikeys: index entry %s has no record", id)
		}
		out = append(out, recordFromFields(id, f, s.now()))
	}
	return out, total, nil
}

// HasIndexedRecord reports whether id is a real key_id: a 64-hex
// hash with a record present in the key index. A 64-hex string
// alone proves nothing — a strong raw hex key has exactly that
// shape — so audit targets keep a key_id verbatim only when this
// holds (LAW-BASEPROG-ADMIN-14, A2-P1-13 round 3). Any doubt
// (missing record, index-only entry, Redis error) is false.
func (s *Store) HasIndexedRecord(ctx context.Context, id string) bool {
	if s.rdb == nil || !isHashID(id) {
		return false
	}
	id = strings.ToLower(id)
	pipe := s.rdb.Pipeline()
	member := pipe.SIsMember(ctx, indexSetKey, id)
	exists := pipe.Exists(ctx, recordKeyByID(id))
	if _, err := pipe.Exec(ctx); err != nil {
		return false
	}
	return member.Val() && exists.Val() > 0
}

// FixedAuditTarget reports whether name is a fixed internal audit
// target defined by the platform itself — never user-controlled
// input: the key-list/legacy/generated markers, a registered
// service name (config read), a registered service/agent pair
// (agent control), or a registered internal endpoint
// (service/endpoint). The registry in busid is the single source;
// a name that merely looks safe is not fixed.
func FixedAuditTarget(name string) bool {
	switch name {
	case "keys", "legacy", "generated", "unknown":
		return true
	}
	if service, rest, ok := strings.Cut(name, "/"); ok {
		if busid.KnownAgent(service, rest) {
			return true
		}
		for _, ep := range busid.InternalEndpoints[service] {
			if ep == rest {
				return true
			}
		}
		return false
	}
	for _, service := range busid.Services {
		if service == name {
			return true
		}
	}
	return false
}

// sanitizeAuditTarget is the store-side last line of defence: every
// target is re-checked here independently of its spacing or format
// (including the "<target> op=<id>" form, whose operation suffix is
// preserved only when it is a well-formed operation id). A key_id
// stays verbatim only with an indexed record and a fixed internal
// name stays; every other target — user-controlled at any length,
// including a short safe-looking name, and above all a raw key,
// hex or not, pasted into key_id — is hashed, so a raw secret can
// never land in the audit stream (round 4 P2).
func (s *Store) sanitizeAuditTarget(ctx context.Context, target string) string {
	core := strings.TrimSpace(target)
	suffix := ""
	if i := strings.LastIndex(core, " op="); i >= 0 {
		if op := core[i+4:]; len(op) == 32 && isHex(op) {
			suffix = " op=" + strings.ToLower(op)
			core = strings.TrimSpace(core[:i])
		}
	}
	if core == "" {
		return "unknown" + suffix
	}
	if isHashID(core) {
		if s.HasIndexedRecord(ctx, core) {
			return strings.ToLower(core) + suffix
		}
		return HashID(core) + suffix
	}
	if FixedAuditTarget(core) {
		return core + suffix
	}
	return HashID(core) + suffix
}

func isHex(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil
}

// Audit appends one durable admin audit entry (LAW-BASEPROG-ADMIN-14).
// The target is sanitized here again (see sanitizeAuditTarget), so
// even a caller that passes a raw key cannot put it in the stream.
func (s *Store) Audit(ctx context.Context, operator, action, target, result string) error {
	return s.AuditWithReason(ctx, operator, action, target, result, "")
}

// AuditWithReason is Audit plus the operator's consequence reason
// (round 2): revoke/pause/close-legacy reasons reach the durable
// audit record as their own field, sanitized (trimmed, capped,
// control characters stripped), never folded into the target where
// the target sanitizer would hash it away.
func (s *Store) AuditWithReason(ctx context.Context, operator, action, target, result, reason string) error {
	if s.rdb == nil {
		return ErrRedisUnavailable
	}
	if strings.TrimSpace(operator) == "" {
		return errors.New("apikeys: audit operator identity is required")
	}
	target = s.sanitizeAuditTarget(ctx, target)
	values := map[string]any{
		"ts": s.now().UTC().Unix(), "operator": operator,
		"action": action, "target": target, "result": result,
	}
	if r := sanitizeAuditReason(reason); r != "" {
		values["reason"] = r
	}
	// Bounded stream (A2-P1-16): the audit trail cannot grow disk
	// without limit; the retention duration itself stays an explicit
	// owner decision, this cap only prevents unbounded growth.
	return s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: auditStreamKey,
		MaxLen: 1000000,
		Approx: true,
		Values: values,
	}).Err()
}

func sanitizeAuditReason(reason string) string {
	r := strings.Map(func(c rune) rune {
		if c < 0x20 || c == 0x7f {
			return ' '
		}
		return c
	}, strings.TrimSpace(reason))
	if len(r) > 500 {
		r = r[:500]
	}
	return strings.TrimSpace(r)
}

// AuditEntries reads recent audit entries for tests/inspection.
func (s *Store) AuditEntries(ctx context.Context, count int64) ([]map[string]any, error) {
	if s.rdb == nil {
		return nil, ErrRedisUnavailable
	}
	if count <= 0 || count > 1000 {
		count = 1000
	}
	msgs, err := s.rdb.XRevRangeN(ctx, auditStreamKey, "+", "-", count).Result()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, m.Values)
	}
	return out, nil
}

// TokenMatches is a constant-time check for shared internal/admin tokens.
// An empty configured token never matches (fail-closed).
func TokenMatches(configured, presented string) bool {
	if configured == "" || presented == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(configured), []byte(presented)) == 1
}
