package currency

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
)

// providerBudget is the cost/quota gate for a paid provider
// (B2-P1-12): estimated credits per call are counted against a
// monthly cap and a quota/429 response opens a circuit breaker, so
// the agent stops spending instead of retrying into the bill. The
// provider key never appears in errors or logs here.
type providerBudget struct {
	mu          sync.Mutex
	month       string
	spent       int
	monthlyCap  int
	costPerCall int
	openUntil   time.Time
	now         func() time.Time
}

func newProviderBudget(capEnv string, defaultCap, costPerCall int) *providerBudget {
	cap := defaultCap
	if v := os.Getenv(capEnv); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cap = n
		}
	}
	return &providerBudget{monthlyCap: cap, costPerCall: costPerCall, now: time.Now}
}

// reserve charges one call against the budget or refuses it.
func (b *providerBudget) reserve() error {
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

// trip opens the circuit after a quota/rate-limit response.
func (b *providerBudget) trip(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.openUntil = b.now().UTC().Add(d)
}

func (b *providerBudget) spentCredits() int {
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
