package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Checkpoint 92 B-2: latest carries total/has_more and pages from
// the ordered index; items mode pages too.
func TestWave2Round2LatestPagination(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestServiceWithRedis(t)
	quotes := map[string]Quote{}
	for i := 0; i < 25; i++ {
		k := fmt.Sprintf("key_%02d", i)
		quotes[k] = Quote{Key: k, Price: float64(100 + i), Currency: "IRT"}
	}
	if _, err := svc.store.UpsertAll(ctx, quotes); err != nil {
		t.Fatal(err)
	}
	type resp struct {
		Count   int              `json:"count"`
		Total   int              `json:"total"`
		HasMore bool             `json:"has_more"`
		Quotes  map[string]Quote `json:"quotes"`
	}
	raw, err := svc.latest(ctx, []byte(`{"limit":10,"offset":0}`))
	if err != nil {
		t.Fatal(err)
	}
	var r resp
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Count != 10 || r.Total != 25 || !r.HasMore {
		t.Fatalf("page1 count=%d total=%d has_more=%v, want 10/25/true", r.Count, r.Total, r.HasMore)
	}
	if _, ok := r.Quotes["key_00"]; !ok {
		t.Fatalf("page1 must start at key_00, have %v", r.Quotes)
	}
	raw, err = svc.latest(ctx, []byte(`{"limit":10,"offset":20}`))
	if err != nil {
		t.Fatal(err)
	}
	r = resp{}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Count != 5 || r.Total != 25 || r.HasMore {
		t.Fatalf("page3 count=%d total=%d has_more=%v, want 5/25/false", r.Count, r.Total, r.HasMore)
	}
	// Items mode: total is the requested set, page honoured.
	raw, err = svc.latest(ctx, []byte(`{"items":["key_01","key_02","key_03"],"limit":2,"offset":2}`))
	if err != nil {
		t.Fatal(err)
	}
	r = resp{}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Count != 1 || r.Total != 3 || r.HasMore {
		t.Fatalf("items page count=%d total=%d has_more=%v, want 1/3/false", r.Count, r.Total, r.HasMore)
	}
	// Legacy keys set without ordered index backfills once.
	svc2, rdb2 := newTestServiceWithRedis(t)
	if _, err := svc2.store.UpsertAll(ctx, map[string]Quote{
		"a_key": {Key: "a_key", Price: 1, Currency: "IRT"},
		"b_key": {Key: "b_key", Price: 2, Currency: "IRT"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := rdb2.Del(ctx, keysZSetKey).Err(); err != nil {
		t.Fatal(err)
	}
	page, total, hasMore, err := svc2.store.KeysPage(ctx, 0, 1)
	if err != nil || total != 2 || !hasMore || len(page) != 1 || page[0] != "a_key" {
		t.Fatalf("legacy backfill page=%v total=%d hasMore=%v err=%v", page, total, hasMore, err)
	}
	// Ghost member is pruned and page refills past it.
	if err := rdb2.SAdd(ctx, keysSetKey, "aa_ghost").Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb2.ZAdd(ctx, keysZSetKey, redis.Z{Score: 0, Member: "aa_ghost"}).Err(); err != nil {
		t.Fatal(err)
	}
	page, total, _, err = svc2.store.KeysPage(ctx, 0, 2)
	if err != nil || len(page) != 2 || total != 2 {
		t.Fatalf("ghost refill page=%v total=%d err=%v, want 2 live keys total 2", page, total, err)
	}
}

// Checkpoint 92 B-3: durable cap survives a new budget instance
// (restart), breaker is durable, invalid env is explicit.
func TestWave2Round2DurableCreditCap(t *testing.T) {
	rdb := newTestRedis(t)
	b1, err := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 40, 20)
	if err != nil {
		t.Fatal(err)
	}
	b1 = b1.withRedis(rdb, "coinmarketcap")
	if err := b1.reserve(); err != nil {
		t.Fatal(err)
	}
	if err := b1.reserve(); err != nil {
		t.Fatal(err)
	}
	// Restart: a fresh in-memory budget over the same Redis must
	// still see the month spent, not zero.
	b2, err := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 40, 20)
	if err != nil {
		t.Fatal(err)
	}
	b2 = b2.withRedis(rdb, "coinmarketcap")
	if got := b2.spentCredits(); got != 40 {
		t.Fatalf("spent after restart=%d, want 40", got)
	}
	if err := b2.reserve(); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("reserve past durable cap must refuse, err=%v", err)
	}
	// Durable breaker: trip on one instance, refused on the next.
	b3, _ := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 100000, 20)
	b3 = b3.withRedis(rdb, "coinmarketcap")
	b3.trip(time.Hour)
	b4, _ := newProviderBudget("CURRENCY_TEST_CAP_UNSET", 100000, 20)
	b4 = b4.withRedis(rdb, "coinmarketcap")
	if err := b4.reserve(); err == nil || !strings.Contains(err.Error(), "circuit") {
		t.Fatalf("durable breaker must refuse after restart, err=%v", err)
	}
}

func TestWave2Round2InvalidCapEnvExplicit(t *testing.T) {
	for _, v := range []string{"abc", "0", "-5", "12.5"} {
		t.Setenv("CURRENCY_CMC_MONTHLY_CREDIT_CAP", v)
		if _, err := newProviderBudget("CURRENCY_CMC_MONTHLY_CREDIT_CAP", 12000, 20); err == nil {
			t.Fatalf("cap env %q must be explicit error, not silent default", v)
		} else if strings.Contains(err.Error(), v) && v != "0" {
			t.Fatalf("error must name variable only, not value: %v", err)
		}
	}
	t.Setenv("CURRENCY_CMC_MONTHLY_CREDIT_CAP", "500")
	b, err := newProviderBudget("CURRENCY_CMC_MONTHLY_CREDIT_CAP", 12000, 20)
	if err != nil || b.monthlyCap != 500 {
		t.Fatalf("valid cap: budget=%+v err=%v", b, err)
	}
}
