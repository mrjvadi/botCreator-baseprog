package traffic

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"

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

func (s *RedisStore) Create(ctx context.Context, rep Report) (Report, bool, error) {
	raw, err := json.Marshal(rep)
	if err != nil {
		return Report{}, false, err
	}
	// SET NX makes creation idempotent by report_id even across processes:
	// a duplicate create can never overwrite the first report.
	ok, err := s.rdb.SetNX(ctx, reportKey(rep.ReportID), raw, 0).Result()
	if err != nil {
		return Report{}, false, err
	}
	if !ok {
		stored, found, err := s.Get(ctx, rep.ReportID)
		if err != nil || !found {
			return Report{}, false, err
		}
		return stored, false, nil
	}
	score := float64(rep.OccurredAt.UnixNano())
	pipe := s.rdb.TxPipeline()
	pipe.ZAdd(ctx, ownerKey(rep.Owner), redis.Z{Score: score, Member: rep.ReportID})
	if rep.Status != "acked" && rep.Owner != PlatformOwner {
		pipe.ZAdd(ctx, pendingKey, redis.Z{Score: score, Member: rep.ReportID})
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return Report{}, false, err
	}
	return rep, true, nil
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
	if rep.Status == "acked" {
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
	ids, err := s.rdb.ZRange(ctx, pendingKey, 0, int64(limit-1)).Result()
	if err != nil {
		return nil, err
	}
	return s.load(ctx, ids)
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
	var out []Report
	for _, rep := range s.reports {
		if rep.Status != "acked" && rep.Owner != PlatformOwner {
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
