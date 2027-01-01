package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisStore is the durable outbox on the platform Redis (same store the
// API keys and quota counters already live in — no parallel database).
//
//	traffic:report:<report_id>  JSON report (audit record, never rewritten
//	                            except outbox status fields)
//	traffic:pending             zset of report_ids awaiting ack
//	traffic:owner:<owner>       zset index for own-usage reads
type RedisStore struct {
	rdb *redis.Client
}

func NewRedisStore(rdb *redis.Client) *RedisStore { return &RedisStore{rdb: rdb} }

func reportKey(id string) string   { return "traffic:report:" + id }
func ownerKey(owner string) string { return "traffic:owner:" + owner }

const pendingKey = "traffic:pending"

// createScript makes outbox creation ONE atomic Redis operation
// (TRAFFIC-11/14): report body, owner index and pending queue are
// written together or not at all, so a crash or error between steps
// can never leave an orphan report that FlushPending and the owner
// index both miss. Index key types are validated BEFORE any write
// because a Lua script does not roll back earlier writes on error.
// Returns {created(0/1), storedJSON}; an existing report_id returns
// the stored report unchanged (idempotent create).
var createScript = redis.NewScript(`
local existing = redis.call('GET', KEYS[1])
if existing then return {0, existing} end
local ot = redis.call('TYPE', KEYS[2]).ok
if ot ~= 'none' and ot ~= 'zset' then return redis.error_reply('traffic: owner index wrong type') end
local pt = redis.call('TYPE', KEYS[3]).ok
if pt ~= 'none' and pt ~= 'zset' then return redis.error_reply('traffic: pending queue wrong type') end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('ZADD', KEYS[2], ARGV[2], ARGV[3])
if ARGV[4] == '1' then redis.call('ZADD', KEYS[3], ARGV[2], ARGV[3]) end
return {1, ARGV[1]}
`)

func (s *RedisStore) Create(ctx context.Context, rep Report) (Report, bool, error) {
	raw, err := json.Marshal(rep)
	if err != nil {
		return Report{}, false, err
	}
	pending := "0"
	if rep.Status != "acked" && rep.Owner != PlatformOwner {
		pending = "1"
	}
	res, err := createScript.Run(ctx, s.rdb,
		[]string{reportKey(rep.ReportID), ownerKey(rep.Owner), pendingKey},
		raw, float64(rep.OccurredAt.UnixNano()), rep.ReportID, pending).Result()
	if err != nil {
		return Report{}, false, err
	}
	parts, ok := res.([]any)
	if !ok || len(parts) != 2 {
		return Report{}, false, errors.New("traffic: bad create reply")
	}
	created, _ := parts[0].(int64)
	storedRaw, _ := parts[1].(string)
	var stored Report
	if err := json.Unmarshal([]byte(storedRaw), &stored); err != nil {
		return Report{}, false, err
	}
	return stored, created == 1, nil
}

func (s *RedisStore) Get(ctx context.Context, reportID string) (Report, bool, error) {
	raw, err := s.rdb.Get(ctx, reportKey(reportID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	var rep Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return Report{}, false, err
	}
	return rep, true, nil
}

func (s *RedisStore) Update(ctx context.Context, rep Report) error {
	raw, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, reportKey(rep.ReportID), raw, 0)
	if rep.Status == "acked" || rep.Status == "dead" {
		pipe.ZRem(ctx, pendingKey, rep.ReportID)
	} else if rep.Owner != PlatformOwner {
		pipe.ZAdd(ctx, pendingKey, redis.Z{Score: float64(rep.OccurredAt.UnixNano()), Member: rep.ReportID})
	}
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisStore) Pending(ctx context.Context, limit int) ([]Report, error) {
	if limit <= 0 {
		limit = 100
	}
	// Scan past poison reports in backoff so 100 failing reports can
	// never block the 101st forever (A2-P1-16).
	scan := limit * 20
	if scan < 1000 {
		scan = 1000
	}
	if scan > 5000 {
		scan = 5000
	}
	ids, err := s.rdb.ZRange(ctx, pendingKey, 0, int64(scan-1)).Result()
	if err != nil {
		return nil, err
	}
	reps, err := s.load(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := reps[:0]
	for _, rep := range reps {
		if rep.Status == "acked" || rep.Status == "dead" || rep.Owner == PlatformOwner {
			continue
		}
		if !rep.NextRetryAt.IsZero() && rep.NextRetryAt.After(now) {
			continue
		}
		out = append(out, rep)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ListByOwnerRange pages one owner's reports newest-first within an
// occurred-at range (A2-P2-12), owner-checked like ListByOwner.
func (s *RedisStore) ListByOwnerRange(ctx context.Context, owner string, from, to time.Time, offset, limit int) ([]Report, error) {
	if limit <= 0 {
		limit = 100
	}
	min, max := "-inf", "+inf"
	if !from.IsZero() {
		min = fmt.Sprint(from.UnixNano())
	}
	if !to.IsZero() {
		max = fmt.Sprint(to.UnixNano())
	}
	ids, err := s.rdb.ZRevRangeByScore(ctx, ownerKey(owner), &redis.ZRangeBy{
		Min: min, Max: max, Offset: int64(offset), Count: int64(limit),
	}).Result()
	if err != nil {
		return nil, err
	}
	reps, err := s.load(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := reps[:0]
	for _, rep := range reps {
		if rep.Owner == owner {
			out = append(out, rep)
		}
	}
	return out, nil
}

func (s *RedisStore) ListByOwner(ctx context.Context, owner string, limit int) ([]Report, error) {
	if limit <= 0 {
		limit = 100
	}
	ids, err := s.rdb.ZRevRange(ctx, ownerKey(owner), 0, int64(limit-1)).Result()
	if err != nil {
		return nil, err
	}
	reps, err := s.load(ctx, ids)
	if err != nil {
		return nil, err
	}
	// Defence in depth: the index is per-owner, but never return a report
	// whose stored owner differs (TRAFFIC-08).
	out := reps[:0]
	for _, rep := range reps {
		if rep.Owner == owner {
			out = append(out, rep)
		}
	}
	return out, nil
}

func (s *RedisStore) load(ctx context.Context, ids []string) ([]Report, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = reportKey(id)
	}
	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	var out []Report
	for _, v := range vals {
		raw, ok := v.(string)
		if !ok || raw == "" {
			continue
		}
		var rep Report
		if err := json.Unmarshal([]byte(raw), &rep); err == nil {
			out = append(out, rep)
		}
	}
	return out, nil
}

// MemoryStore is an in-process Store for tests and local simulation. It
// is NOT durable and must not be the production outbox.
type MemoryStore struct {
	mu      sync.Mutex
	reports map[string]Report
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{reports: map[string]Report{}} }

func (s *MemoryStore) Create(_ context.Context, rep Report) (Report, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored, ok := s.reports[rep.ReportID]; ok {
		return stored, false, nil
	}
	s.reports[rep.ReportID] = rep
	return rep, true, nil
}

func (s *MemoryStore) Get(_ context.Context, reportID string) (Report, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep, ok := s.reports[reportID]
	return rep, ok, nil
}

func (s *MemoryStore) Update(_ context.Context, rep Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[rep.ReportID] = rep
	return nil
}

func (s *MemoryStore) Pending(_ context.Context, limit int) ([]Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	var out []Report
	for _, rep := range s.reports {
		if rep.Status != "acked" && rep.Status != "dead" && rep.Owner != PlatformOwner &&
			(rep.NextRetryAt.IsZero() || !rep.NextRetryAt.After(now)) {
			out = append(out, rep)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OccurredAt.Before(out[j].OccurredAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *MemoryStore) ListByOwner(_ context.Context, owner string, limit int) ([]Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Report
	for _, rep := range s.reports {
		if rep.Owner == owner {
			out = append(out, rep)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OccurredAt.After(out[j].OccurredAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *MemoryStore) ListByOwnerRange(_ context.Context, owner string, from, to time.Time, offset, limit int) ([]Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Report
	for _, rep := range s.reports {
		if rep.Owner != owner {
			continue
		}
		if (!from.IsZero() && rep.OccurredAt.Before(from)) || (!to.IsZero() && rep.OccurredAt.After(to)) {
			continue
		}
		out = append(out, rep)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OccurredAt.After(out[j].OccurredAt) })
	if offset >= len(out) {
		return nil, nil
	}
	out = out[offset:]
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
