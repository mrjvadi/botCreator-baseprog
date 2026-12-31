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
	"time"

	"github.com/redis/go-redis/v9"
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

// PlanQuotas is the only plan catalogue. An unknown plan is rejected
// everywhere; there is no unlimited plan (LAW-BASEPROG-QUOTA-02).
var PlanQuotas = map[string]int{"free": 30, "pro": 600}

func ValidPlan(plan string) (int, bool) { q, ok := PlanQuotas[plan]; return q, ok }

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

// Allows reports whether the identity may call service/endpoint. "*" only
// ever comes from a legacy key inside its migration window.
func (id Identity) Allows(service, endpoint string) bool {
	for _, s := range id.Scopes {
		if s == "*" || s == service || s == service+"/"+endpoint {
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
	// Legacy version 1 record: works only inside its migration window.
	if until := parseUnix(f["legacy_until"]); !until.IsZero() && !s.now().Before(until) {
		return Identity{}, false
	}
	if f["status"] == "legacy_closed" {
		return Identity{}, false
	}
	return Identity{KeyID: keyID, Owner: "legacy", Scopes: []string{"*"},
		Plan: f["plan"], Quota: quota, Legacy: true}, true
}

var quotaScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('EXPIRE', KEYS[1], 60) end
return n
`)

// ConsumeQuota charges one request against the identity's plan budget in
// the single shared fixed-window counter ratelimit:<hash>:<unix/60>.
// Every customer transport (HTTP JSON, public NATS, cdn upload) charges
// the same counter, so switching transport cannot reset or bypass the
// free 30/min or pro 600/min cap (LAW-BASEPROG-QUOTA-01/02). The limit
// always comes from PlanQuotas, never from the caller. A Redis error
// mid-request fails closed; a nil Redis (unreachable at startup) is the
// one explicit fail-open QUOTA-02 records, identical on all transports.
func (s *Store) ConsumeQuota(ctx context.Context, id Identity) error {
	limit, ok := ValidPlan(id.Plan)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownPlan, id.Plan)
	}
	if s.rdb == nil {
		return nil
	}
	return ConsumeQuotaWithLimit(ctx, s.rdb, id.KeyID, limit, s.now())
}

// ConsumeQuotaWithLimit is the shared counter primitive behind
// ConsumeQuota and the HTTP rate-limit middleware (which may carry its
// own limit table in tests). keyID is the hashed key id, never raw.
func ConsumeQuotaWithLimit(ctx context.Context, rdb *redis.Client, keyID string, limit int, now time.Time) error {
	if limit <= 0 {
		return fmt.Errorf("%w: non-positive limit", ErrUnknownPlan)
	}
	windowKey := fmt.Sprintf("ratelimit:%s:%d", keyID, now.Unix()/60)
	count, err := quotaScript.Run(ctx, rdb, []string{windowKey}).Int64()
	if err != nil {
		return err
	}
	if count > int64(limit) {
		return ErrQuotaExceeded
	}
	return nil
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

// CreateInput is a new version 2 key. Key is supplied by the operator and
// is never echoed back; only its hash is stored.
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

func (s *Store) CreateV2(ctx context.Context, in CreateInput) (Record, error) {
	if s.rdb == nil {
		return Record{}, ErrRedisUnavailable
	}
	if in.Key == "" {
		return Record{}, errors.New("apikeys: key is required")
	}
	// Reserved bucket owners (platform, legacy, ...) can never be
	// claimed by a customer credential (A2-P1-01, TRAFFIC-15).
	owner, err := ValidateOwner(in.Owner)
	if err != nil {
		return Record{}, err
	}
	in.Owner = owner
	quota, ok := ValidPlan(in.Plan)
	if !ok {
		return Record{}, fmt.Errorf("%w: %q", ErrUnknownPlan, in.Plan)
	}
	scopes, err := ValidateScopes(in.Scopes)
	if err != nil {
		return Record{}, err
	}
	now := s.now().UTC()
	// Atomic create-if-absent: a concurrent create of the same key can
	// never overwrite owner/scopes of the first.
	created, err := createV2Script.Run(ctx, s.rdb,
		[]string{recordKey(in.Key), indexSetKey},
		strings.TrimSpace(in.Owner), strings.Join(scopes, ","), in.Plan,
		quota, now.Unix(), HashID(in.Key)).Int()
	if err != nil {
		return Record{}, err
	}
	if created == 0 {
		return Record{}, ErrKeyExists
	}
	return s.getByID(ctx, HashID(in.Key))
}

// Create is the legacy-shaped entry kept for old callers; it now refuses
// unknown plans and requires explicit owner/scope via CreateV2, so it
// only succeeds as a validated free/pro key with owner "legacy" is NOT
// allowed — callers must migrate to CreateV2. Kept returning an error
// instead of silently minting an unscoped key.
func (s *Store) Create(ctx context.Context, key, plan string) error {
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

// Rotate issues a new version 2 key with the old key's owner/scopes/plan
// (or the supplied overrides) and revokes the old key in the same call.
func (s *Store) Rotate(ctx context.Context, oldKeyID string, in CreateInput) (Record, error) {
	old, err := s.getByID(ctx, oldKeyID)
	if err != nil {
		return Record{}, err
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
	rec, err := s.CreateV2(ctx, in)
	if err != nil {
		return Record{}, err
	}
	if _, err := s.RevokeByID(ctx, oldKeyID); err != nil {
		return Record{}, err
	}
	_ = s.rdb.HSet(ctx, recordKeyByID(rec.KeyID), "migrated_from", oldKeyID).Err()
	rec.MigratedFrom = oldKeyID
	return rec, nil
}

// MigrateLegacy issues the version 2 destination key and stamps the legacy
// key with legacy_until=deadline. The legacy key (Redis v1 record or
// static fallback) keeps working until the deadline; the new key works
// immediately. After the deadline, or after CloseLegacy, the legacy key
// is rejected everywhere.
func (s *Store) MigrateLegacy(ctx context.Context, legacyKey string, in CreateInput, deadline time.Time) (Record, error) {
	if s.rdb == nil {
		return Record{}, ErrRedisUnavailable
	}
	if legacyKey == "" || deadline.IsZero() || !deadline.After(s.now()) {
		return Record{}, errors.New("apikeys: legacy key and a future migration deadline are required")
	}
	// The destination must be a separate value (LAW-BASEPROG-AUTH-06):
	// reusing the legacy value would mint a version 2 record for the
	// same secret, which would then survive the deadline and
	// close-legacy — the old value must die with the legacy path.
	if in.Key == legacyKey {
		return Record{}, ErrSameKey
	}
	if closed, err := s.rdb.Exists(ctx, legacyClosedKey).Result(); err != nil {
		return Record{}, err
	} else if closed > 0 {
		return Record{}, ErrLegacyClosed
	}
	// The legacy key must currently resolve (v1 record or static fallback).
	legacyIDn, ok := s.LookupIdentity(legacyKey)
	if !ok {
		return Record{}, ErrKeyNotFound
	}
	rec, err := s.CreateV2(ctx, in)
	if err != nil {
		return Record{}, err
	}
	legacyID := HashID(legacyKey)
	pipe := s.rdb.TxPipeline()
	// Stamp (or create, for a static-only key) the legacy record so the
	// deadline is enforced from Redis and the fallback cannot outlive it.
	pipe.HSet(ctx, recordKeyByID(legacyID),
		"enabled", "1", "status", "migrated", "plan", legacyIDn.Plan,
		"legacy_until", deadline.UTC().Unix(), "migrated_to", rec.KeyID)
	pipe.SAdd(ctx, indexSetKey, legacyID)
	pipe.HSet(ctx, recordKeyByID(rec.KeyID), "migrated_from", legacyID)
	if _, err := pipe.Exec(ctx); err != nil {
		return Record{}, err
	}
	rec.MigratedFrom = legacyID
	return rec, nil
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
	members, err := s.rdb.SMembers(ctx, indexSetKey).Result()
	if err != nil {
		return 0, err
	}
	for _, id := range members {
		add(id)
	}
	iter := s.rdb.Scan(ctx, 0, "apikeys:*", 0).Iterator()
	for iter.Next(ctx) {
		k := iter.Val()
		if k == indexSetKey || k == legacyClosedKey {
			continue
		}
		add(strings.TrimPrefix(k, "apikeys:"))
	}
	if err := iter.Err(); err != nil {
		return 0, err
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
	quota, _ := ValidPlan(f["plan"])
	if q, err := strconv.Atoi(f["quota_per_minute"]); err == nil && q > 0 {
		quota = q
	}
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

// List returns the admin-safe view of every Redis-known key.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	if s.rdb == nil {
		return nil, ErrRedisUnavailable
	}
	ids, err := s.rdb.SMembers(ctx, indexSetKey).Result()
	if err != nil {
		return nil, err
	}
	sort.Strings(ids)
	out := make([]Record, 0, len(ids))
	for _, id := range ids {
		f, err := s.rdb.HGetAll(ctx, recordKeyByID(id)).Result()
		if err != nil || len(f) == 0 {
			continue
		}
		out = append(out, recordFromFields(id, f, s.now()))
	}
	return out, nil
}

// Audit appends one durable admin audit entry (LAW-BASEPROG-ADMIN-14).
// Target must already be a hash id or a non-secret name; raw keys are
// never accepted here by construction of the callers.
func (s *Store) Audit(ctx context.Context, operator, action, target, result string) error {
	if s.rdb == nil {
		return ErrRedisUnavailable
	}
	if strings.TrimSpace(operator) == "" {
		return errors.New("apikeys: audit operator identity is required")
	}
	return s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: auditStreamKey,
		Values: map[string]any{
			"ts": s.now().UTC().Unix(), "operator": operator,
			"action": action, "target": target, "result": result,
		},
	}).Err()
}

// AuditEntries reads recent audit entries for tests/inspection.
func (s *Store) AuditEntries(ctx context.Context, count int64) ([]map[string]any, error) {
	if s.rdb == nil {
		return nil, ErrRedisUnavailable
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
