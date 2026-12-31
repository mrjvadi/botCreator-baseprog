package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// SymbolStore is the Redis-backed, runtime-mutable source of truth for
// the currency symbol catalog — replacing config/currency-symbols.yaml
// entirely (that file stays on disk as a historical artifact, no longer
// read by the running service; see cmd/migrate-currency-symbols for the
// one-time migration). Modeled directly on
// internal/platform/apikeys.Store: one Redis key per record plus one
// enumeration Set, atomic writes via Lua instead of a mutex. Unlike
// apikeys (flat fields, HSET), a SymbolRecord has nested slices
// (Sources, Aliases) so each record is stored as one JSON-encoded
// string value (SET), not a hash.
type SymbolStore struct {
	rdb *redis.Client
}

func NewSymbolStore(rdb *redis.Client) *SymbolStore { return &SymbolStore{rdb: rdb} }

var (
	ErrCatalogRedisUnavailable = errors.New("currency: catalog redis unavailable")
	ErrSymbolNotFound          = errors.New("symbol not found")
	ErrSymbolAlreadyExists     = errors.New("symbol already exists")
	ErrSymbolConflict          = errors.New("symbol version conflict")
	ErrRawKeyConflict          = errors.New("raw source key already claimed by another symbol")
)

// catalogIndexKey is a distinct namespace ("currency:catalog:*") from
// the live-quote hashes redisLocation (store.go) writes to
// ("currency:{category}:{symbol}") — they can never collide.
const catalogIndexKey = "currency:catalog:index"

func catalogKey(id string) string { return "currency:catalog:" + id }

// rawKeyClaimPrefix is the reverse index raw source key -> owning
// symbol (B2-P1-05 round 2): one raw key, one owner symbol, claimed
// atomically in the same Lua step as the record write — a memory
// snapshot check cannot stop two concurrent creates. The Lua scripts
// below embed this prefix literally; keep them in sync.
const rawKeyClaimPrefix = "currency:catalog:rawkey:"

func rawKeyClaimKey(key string) string { return rawKeyClaimPrefix + key }

// rawKeysOf returns the record's distinct raw source keys, in order.
func rawKeysOf(rec SymbolRecord) []string {
	seen := make(map[string]bool, len(rec.Sources))
	out := make([]string, 0, len(rec.Sources))
	for _, src := range rec.Sources {
		if src.Key == "" || seen[src.Key] {
			continue
		}
		seen[src.Key] = true
		out = append(out, src.Key)
	}
	return out
}

// claimKeys builds the KEYS/ARGV tail shared by create/update:
// KEYS[3..] are the claim keys, ARGV[argBase..] the raw keys aligned
// with them.
func claimKeys(rec SymbolRecord) (keys []string, raw []string) {
	raw = rawKeysOf(rec)
	keys = make([]string, len(raw))
	for i, k := range raw {
		keys[i] = rawKeyClaimKey(k)
	}
	return keys, raw
}

// parseScriptResult reads the {code, conflictingRawKey} pair the
// create/update scripts return.
func parseScriptResult(res any) (int64, string, error) {
	parts, ok := res.([]any)
	if !ok || len(parts) != 2 {
		return 0, "", errors.New("currency: unexpected catalog script result")
	}
	code, ok := parts[0].(int64)
	if !ok {
		return 0, "", errors.New("currency: unexpected catalog script code")
	}
	key, _ := parts[1].(string)
	return code, key, nil
}

// claimLiveLua is shared by create/update: a claim is live only if
// the owner record still exists and still uses that raw key. A stale
// claim — owner deleted, or key changed away, e.g. resurrected by a
// backfill from a snapshot taken before the delete/update — never
// blocks a new claim; it is overwritten in the same atomic step. A
// corrupt owner record counts as live (conservative: block, and the
// corrupt record is counted/logged on load).
const claimLiveLua = `
local function claimLive(owner, rawKey)
  local rec = redis.call('GET', 'currency:catalog:' .. owner)
  if not rec then return false end
  local ok, decoded = pcall(cjson.decode, rec)
  if not ok or not decoded then return true end
  if decoded.sources then
    for _, src in ipairs(decoded.sources) do
      if src.key == rawKey then return true end
    end
  end
  return false
end
`

// createScript is atomic create-if-absent plus raw-key claim: the
// existence check, every raw-key claim check, the record write and
// the claims are one Lua step, so two concurrent creates — same
// symbol or different symbols sharing one raw key — yield exactly
// one winner and the loser writes nothing and claims nothing
// (B2-P1-05). KEYS[1]=record, KEYS[2]=index, KEYS[3..]=claim keys;
// ARGV[1]=data, ARGV[2]=symbol, ARGV[3..]=raw keys aligned with
// KEYS[3..]. Returns {1,""} created, {0,""} symbol exists,
// {-2,rawKey} raw key claimed by another symbol.
var createScript = redis.NewScript(claimLiveLua + `
if redis.call('SISMEMBER', KEYS[2], ARGV[2]) == 1 then return {0, ''} end
if redis.call('EXISTS', KEYS[1]) == 1 then return {0, ''} end
for i = 3, #KEYS do
  local owner = redis.call('GET', KEYS[i])
  if owner and owner ~= ARGV[2] and claimLive(owner, ARGV[i]) then return {-2, ARGV[i]} end
end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('SADD', KEYS[2], ARGV[2])
for i = 3, #KEYS do redis.call('SET', KEYS[i], ARGV[2]) end
return {1, ''}
`)

// updateScript is compare-and-swap on the record version plus raw-key
// claim maintenance, all in one Lua step: it writes only if the
// stored version still equals ARGV[3] (legacy records without a
// version count as 0), claims every new raw key not already claimed
// by another symbol, and releases this symbol's claims for keys the
// record no longer uses. A key the record already had (carry-over)
// may stay even if the backfill claimed it for another legacy
// sharer — existing sharing is preserved, new sharing is refused.
// KEYS[1]=record, KEYS[2]=index, KEYS[3..]=claim keys for the new
// sources; ARGV[1]=data, ARGV[2]=symbol, ARGV[3]=expected version,
// ARGV[4..]=new raw keys aligned with KEYS[3..]. Returns {1,""}
// updated, {-1,""} not found, {0,""} version conflict,
// {-2,rawKey} raw key claimed by another symbol.
var updateScript = redis.NewScript(claimLiveLua + `
local cur = redis.call('GET', KEYS[1])
if not cur then return {-1, ''} end
local ok, decoded = pcall(cjson.decode, cur)
local version = 0
local oldKeys = {}
if ok and decoded then
  if decoded.version then version = decoded.version end
  if decoded.sources then
    for _, src in ipairs(decoded.sources) do
      if src.key then oldKeys[src.key] = true end
    end
  end
end
if version ~= tonumber(ARGV[3]) then return {0, ''} end
local newKeys = {}
for i = 3, #KEYS do newKeys[ARGV[i + 1]] = true end
for i = 3, #KEYS do
  local owner = redis.call('GET', KEYS[i])
  if owner and owner ~= ARGV[2] and not oldKeys[ARGV[i + 1]] and claimLive(owner, ARGV[i + 1]) then
    return {-2, ARGV[i + 1]}
  end
end
for k in pairs(oldKeys) do
  if not newKeys[k] then
    local claim = 'currency:catalog:rawkey:' .. k
    if redis.call('GET', claim) == ARGV[2] then redis.call('DEL', claim) end
  end
end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('SADD', KEYS[2], ARGV[2])
for i = 3, #KEYS do
  local owner = redis.call('GET', KEYS[i])
  if not owner or owner == ARGV[2] or not claimLive(owner, ARGV[i + 1]) then redis.call('SET', KEYS[i], ARGV[2]) end
end
return {1, ''}
`)

// deleteScript removes a record, its index entry and every raw-key
// claim it owns, together. Hard delete, unlike apikeys' soft-delete
// Revoke — there's no fallback map here a delete could accidentally
// let something "fall through" into, so apikeys' reason to avoid DEL
// doesn't apply. A claim owned by another symbol (legacy sharing) is
// left alone.
var deleteScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur then
  local ok, decoded = pcall(cjson.decode, cur)
  if ok and decoded and decoded.sources then
    for _, src in ipairs(decoded.sources) do
      if src.key then
        local claim = 'currency:catalog:rawkey:' .. src.key
        if redis.call('GET', claim) == ARGV[1] then redis.call('DEL', claim) end
      end
    end
  end
end
redis.call('DEL', KEYS[1])
redis.call('SREM', KEYS[2], ARGV[1])
return 1
`)

// Create adds a new record atomically. Fails if one with this id
// already exists — callers wanting an upsert should use Update.
func (s *SymbolStore) Create(ctx context.Context, rec SymbolRecord) error {
	if s.rdb == nil {
		return ErrCatalogRedisUnavailable
	}
	now := time.Now().UTC()
	rec.CreatedAt, rec.UpdatedAt = now, now
	rec.Version = 1
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	claimRedisKeys, raw := claimKeys(rec)
	keys := append([]string{catalogKey(rec.Symbol), catalogIndexKey}, claimRedisKeys...)
	argv := make([]any, 0, 2+len(raw))
	argv = append(argv, data, rec.Symbol)
	for _, k := range raw {
		argv = append(argv, k)
	}
	res, err := createScript.Run(ctx, s.rdb, keys, argv...).Result()
	if err != nil {
		return err
	}
	code, conflictKey, err := parseScriptResult(res)
	if err != nil {
		return err
	}
	switch code {
	case 1:
		return nil
	case -2:
		return fmt.Errorf("%w: %q", ErrRawKeyConflict, conflictKey)
	default:
		return ErrSymbolAlreadyExists
	}
}

// Update replaces an existing record wholesale, version-checked:
// rec.Version is the version the caller based its edit on and is
// mandatory for a versioned record — an update carrying no version
// (0) or a stale version against a stored record with version above
// 0 is an explicit ErrSymbolConflict and the stored record is
// untouched, so a concurrent edit is never silently overwritten
// (B2-P1-05 round 2). Only a legacy stored record with version 0 may
// be updated without a version; it becomes version 1. The admin
// panel carries the version it read; internal sync paths carry the
// version of the record they read. Preserves CreatedAt; increments
// Version; claims/releases raw keys atomically with the write.
func (s *SymbolStore) Update(ctx context.Context, rec SymbolRecord) error {
	if s.rdb == nil {
		return ErrCatalogRedisUnavailable
	}
	existing, ok, err := s.Get(ctx, rec.Symbol)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSymbolNotFound
	}
	if rec.Version < 0 || (rec.Version == 0 && existing.Version != 0) {
		return ErrSymbolConflict
	}
	expected := rec.Version
	rec.CreatedAt = existing.CreatedAt
	rec.UpdatedAt = time.Now().UTC()
	rec.Version = expected + 1
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	claimRedisKeys, raw := claimKeys(rec)
	keys := append([]string{catalogKey(rec.Symbol), catalogIndexKey}, claimRedisKeys...)
	argv := make([]any, 0, 3+len(raw))
	argv = append(argv, data, rec.Symbol, expected)
	for _, k := range raw {
		argv = append(argv, k)
	}
	res, err := updateScript.Run(ctx, s.rdb, keys, argv...).Result()
	if err != nil {
		return err
	}
	code, conflictKey, err := parseScriptResult(res)
	if err != nil {
		return err
	}
	switch code {
	case 1:
		return nil
	case -1:
		return ErrSymbolNotFound
	case -2:
		return fmt.Errorf("%w: %q", ErrRawKeyConflict, conflictKey)
	default:
		return ErrSymbolConflict
	}
}

// backfillRawKeyClaims enters pre-existing (carry-over) records into
// the raw-key claim index with SET NX: a key already claimed — by
// this symbol, another symbol, or a legacy sharer that won the
// backfill first — is never stolen. Called at startup and on every
// catalog refresh so records written before the claim index existed
// (or by direct Redis edit) are claimed before the next catalog
// write races them. Conflicts are counted and logged, not silent.
func (s *SymbolStore) backfillRawKeyClaims(ctx context.Context, records []SymbolRecord) {
	if s.rdb == nil || len(records) == 0 {
		return
	}
	pipe := s.rdb.Pipeline()
	type pending struct{ raw, symbol string }
	var cmds []*redis.BoolCmd
	var pend []pending
	for _, rec := range records {
		for _, raw := range rawKeysOf(rec) {
			cmds = append(cmds, pipe.SetNX(ctx, rawKeyClaimKey(raw), rec.Symbol, 0))
			pend = append(pend, pending{raw, rec.Symbol})
		}
	}
	if len(cmds) == 0 {
		return
	}
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("currency: raw-key claim backfill failed: %v", err)
		return
	}
	claimed, already := 0, 0
	for _, cmd := range cmds {
		if cmd.Val() {
			claimed++
		} else {
			already++
		}
	}
	if claimed > 0 {
		log.Printf("currency: raw-key claim backfill claimed %d key(s), %d already claimed", claimed, already)
	}
}

// Delete removes a record entirely.
func (s *SymbolStore) Delete(ctx context.Context, id string) error {
	if s.rdb == nil {
		return ErrCatalogRedisUnavailable
	}
	return deleteScript.Run(ctx, s.rdb, []string{catalogKey(id), catalogIndexKey}, id).Err()
}

// Get reads one full record.
func (s *SymbolStore) Get(ctx context.Context, id string) (SymbolRecord, bool, error) {
	if s.rdb == nil {
		return SymbolRecord{}, false, ErrCatalogRedisUnavailable
	}
	data, err := s.rdb.Get(ctx, catalogKey(id)).Result()
	if errors.Is(err, redis.Nil) {
		return SymbolRecord{}, false, nil
	}
	if err != nil {
		return SymbolRecord{}, false, err
	}
	var rec SymbolRecord
	if err := json.Unmarshal([]byte(data), &rec); err != nil {
		return SymbolRecord{}, false, err
	}
	return rec, true, nil
}

// LoadAll returns every full record — used to rebuild the in-memory
// read-hot cache (Service.symbolIdx, Store.indexes; see
// catalog_refresh_agent.go), not exposed over NATS directly (that's
// List's lean shape, below). One SMEMBERS + one batched MGET, not one
// round trip per id — at ~800 entries the per-id-loop pattern
// apikeys.Store's List uses (fine at apikeys' "tens of keys" scale)
// would be needlessly slow.
func (s *SymbolStore) LoadAll(ctx context.Context) ([]SymbolRecord, error) {
	if s.rdb == nil {
		return nil, ErrCatalogRedisUnavailable
	}
	ids, err := s.rdb.SMembers(ctx, catalogIndexKey).Result()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = catalogKey(id)
	}
	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make([]SymbolRecord, 0, len(vals))
	corrupt := 0
	for i, v := range vals {
		str, ok := v.(string)
		if !ok {
			corrupt++ // index/record disagreement, counted not silent
			log.Printf("currency: catalog record %q missing behind its index entry", ids[i])
			continue
		}
		var rec SymbolRecord
		if err := json.Unmarshal([]byte(str), &rec); err != nil {
			corrupt++
			log.Printf("currency: catalog record %q is corrupt and was skipped: %v", ids[i], err)
			continue
		}
		out = append(out, rec)
	}
	if corrupt > 0 {
		log.Printf("currency: catalog load skipped %d corrupt/missing record(s) of %d", corrupt, len(vals))
	}
	return out, nil
}

// SymbolSummary is List's lean, public-listing shape — id, primary
// label, source count — the same shape the /symbols endpoint has always
// returned, so that contract doesn't change shape, only what populates
// it (Redis instead of YAML).
type SymbolSummary struct {
	Symbol      string `json:"symbol"`
	Label       string `json:"label"`
	SourceCount int    `json:"source_count"`
}

// List returns every symbol's lean summary — an admin-panel table view
// or the public /symbols catalog listing, never all ~800 full records
// (Sources+Aliases) at once; use Get for one record's full detail.
func (s *SymbolStore) List(ctx context.Context) ([]SymbolSummary, error) {
	records, err := s.LoadAll(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SymbolSummary, 0, len(records))
	for _, r := range records {
		out = append(out, SymbolSummary{Symbol: r.Symbol, Label: r.PrimaryLabel("fa"), SourceCount: r.SourceCount()})
	}
	return out, nil
}
