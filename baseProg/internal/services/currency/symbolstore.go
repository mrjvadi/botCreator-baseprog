package currency

import (
	"context"
	"encoding/json"
	"errors"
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
)

// catalogIndexKey is a distinct namespace ("currency:catalog:*") from
// the live-quote hashes redisLocation (store.go) writes to
// ("currency:{category}:{symbol}") — they can never collide.
const catalogIndexKey = "currency:catalog:index"

func catalogKey(id string) string { return "currency:catalog:" + id }

// createScript is atomic create-if-absent: the existence check and the
// write are one Lua step, so two concurrent creates cannot both win
// (B2-P1-05).
var createScript = redis.NewScript(`
if redis.call('SISMEMBER', KEYS[2], ARGV[2]) == 1 then return 0 end
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('SADD', KEYS[2], ARGV[2])
return 1
`)

// updateScript is compare-and-swap on the record version: it writes
// only if the stored version still equals ARGV[3] (legacy records
// without a version count as 0). A concurrent edit bumps the version
// and this update conflicts instead of overwriting it (B2-P1-05).
var updateScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return -1 end
local ok, decoded = pcall(cjson.decode, cur)
local version = 0
if ok and decoded and decoded.version then version = decoded.version end
if version ~= tonumber(ARGV[3]) then return 0 end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('SADD', KEYS[2], ARGV[2])
return 1
`)

// deleteScript removes a record and its index entry together. Hard
// delete, unlike apikeys' soft-delete Revoke — there's no fallback map
// here a delete could accidentally let something "fall through" into,
// so apikeys' reason to avoid DEL doesn't apply.
var deleteScript = redis.NewScript(`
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
	res, err := createScript.Run(ctx, s.rdb, []string{catalogKey(rec.Symbol), catalogIndexKey}, data, rec.Symbol).Int64()
	if err != nil {
		return err
	}
	if res == 0 {
		return ErrSymbolAlreadyExists
	}
	return nil
}

// Update replaces an existing record wholesale, version-checked:
// rec.Version is the version the caller based its edit on (0 means a
// legacy caller with no version, based on the record as read here).
// If the stored version moved since, ErrSymbolConflict is returned
// and nothing is overwritten. Preserves CreatedAt; increments Version.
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
	expected := rec.Version
	if expected == 0 && existing.Version != 0 {
		// Legacy caller without a version: base the CAS on the record
		// just read, so a race after this read still conflicts. A
		// caller that did carry a version (admin panel, sync agents)
		// is checked against exactly that version.
		expected = existing.Version
	}
	rec.CreatedAt = existing.CreatedAt
	rec.UpdatedAt = time.Now().UTC()
	rec.Version = expected + 1
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	res, err := updateScript.Run(ctx, s.rdb, []string{catalogKey(rec.Symbol), catalogIndexKey}, data, rec.Symbol, expected).Int64()
	if err != nil {
		return err
	}
	switch res {
	case 1:
		return nil
	case -1:
		return ErrSymbolNotFound
	default:
		return ErrSymbolConflict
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
