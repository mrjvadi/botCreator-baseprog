package currency

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// providerBudget is the cost/quota gate for a paid provider
// (B2-P1-12): estimated credits per call are counted against a
// monthly cap and a quota/429 response opens a circuit breaker, so
// the agent stops spending instead of retrying into the bill. The
// provider key never appears in errors or logs here.
//
// The cap is durable (checkpoint 92 B-3): when Redis is wired, the
// monthly credit counter and the breaker live in Redis, reserved
// atomically by Lua, so a process restart does not reset the month
// to zero. Without Redis (unit tests) the same rules run in memory.
// An invalid cap env is an explicit error naming only the variable,
// never a silent default.
type providerBudget struct {
	mu          sync.Mutex
	month       string
	spent       int
	monthlyCap  int
	costPerCall int
	openUntil   time.Time
	now         func() time.Time
	rdb         *redis.Client
	provider    string
}

func newProviderBudget(capEnv string, defaultCap, costPerCall int) (*providerBudget, error) {
	cap := defaultCap
	if v := strings.TrimSpace(os.Getenv(capEnv)); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("config: %s must be a positive integer", capEnv)
		}
		cap = n
	}
	return &providerBudget{monthlyCap: cap, costPerCall: costPerCall, now: time.Now}, nil
}

// withRedis makes the budget durable under provider's keys.
func (b *providerBudget) withRedis(rdb *redis.Client, provider string) *providerBudget {
	b.rdb = rdb
	b.provider = provider
	return b
}

func (b *providerBudget) creditKey(month string) string {
	return "currency:provider:" + b.provider + ":credits:" + month
}

func (b *providerBudget) breakerKey() string {
	return "currency:provider:" + b.provider + ":breaker"
}

// reserveScript atomically: refuses while the breaker key exists,
// refuses when current+cost would pass the cap (without charging),
// else charges cost and bounds the month key's life (40 days: the
// month plus grace, never unbounded storage).
var reserveScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then return -2 end
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
if cur + tonumber(ARGV[1]) > tonumber(ARGV[2]) then return -1 end
local total = redis.call('INCRBY', KEYS[1], ARGV[1])
if redis.call('TTL', KEYS[1]) < 0 then redis.call('EXPIRE', KEYS[1], 3456000) end
return total
`)

// reserve charges one call against the budget or refuses it.
func (b *providerBudget) reserve() error {
	if b.rdb != nil {
		return b.reserveDurable()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now().UTC()
	if now.Before(b.openUntil) {
		return fmt.Errorf("provider quota circuit open until %s", b.openUntil.Format(time.RFC3339))
	}
	month := now.Format("2006-01")
	if b.month != month {
		b.month, b.spent = month, 0
	}
	if b.spent+b.costPerCall > b.monthlyCap {
		return fmt.Errorf("provider monthly credit cap reached (%d/%d)", b.spent, b.monthlyCap)
	}
	b.spent += b.costPerCall
	return nil
}

func (b *providerBudget) reserveDurable() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	month := b.now().UTC().Format("2006-01")
	res, err := reserveScript.Run(ctx, b.rdb,
		[]string{b.creditKey(month), b.breakerKey()},
		b.costPerCall, b.monthlyCap).Int64()
	if err != nil {
		// Fail closed: an uncountable paid call must not spend.
		return fmt.Errorf("provider credit budget unavailable: %w", err)
	}
	switch res {
	case -2:
		ttl, _ := b.rdb.TTL(ctx, b.breakerKey()).Result()
		return fmt.Errorf("provider quota circuit open for %s", ttl.Round(time.Second))
	case -1:
		spent, _ := b.rdb.Get(ctx, b.creditKey(month)).Int()
		return fmt.Errorf("provider monthly credit cap reached (%d/%d)", spent, b.monthlyCap)
	}
	b.mu.Lock()
	b.month, b.spent = month, int(res)
	b.mu.Unlock()
	return nil
}

// trip opens the circuit after a quota/rate-limit response. With
// Redis the breaker is durable too, so a restart inside the hour
// does not immediately spend again.
func (b *providerBudget) trip(d time.Duration) {
	b.mu.Lock()
	b.openUntil = b.now().UTC().Add(d)
	b.mu.Unlock()
	if b.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = b.rdb.Set(ctx, b.breakerKey(), "1", d).Err()
	}
}

func (b *providerBudget) spentCredits() int {
	if b.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if n, err := b.rdb.Get(ctx, b.creditKey(b.now().UTC().Format("2006-01"))).Int(); err == nil {
			return n
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spent
}

// sourceTimeSemantics is the per-source timestamp registry
// (B2-P1-06): what UpdatedAt means for each source. Live proof of
// each source's zone stays explicitly open (CURRENCY-14 draft);
// this registry is the code-side contract the quality gate uses.
var sourceTimeSemantics = map[string]string{
	"tgju":          "source wall clock, Asia/Tehran",
	"alanchand":     "observation time, Asia/Tehran; priceValidUntil is expiry, never price time",
	"bitpin":        "source timestamp, UTC",
	"coinmarketcap": "source last_updated, UTC",
	"nobitex":       "arrival time only; source timestamp not read",
	"biquote":       "arrival time only; source timestamp not read",
	"wallex":        "arrival time, process zone",
	"tabdeal":       "arrival time, process zone",
	"binance":       "arrival time, process zone",
	"kraken":        "arrival time, process zone",
}
