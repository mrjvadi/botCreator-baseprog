package nilagent

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// addChecked adds two non-negative amounts, reporting overflow
// instead of wrapping. Every quota sum (reserve, settle, legs,
// usage totals) goes through it: a wrapped negative usage is never
// recorded (LAW-BASEPROG-NIL-07 round 3).
func addChecked(a, b int64) (int64, bool) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, false
	}
	return a + b, true
}

// sumChecked sums non-negative amounts with overflow detection.
func sumChecked(values ...int64) (int64, bool) {
	var total int64
	for _, v := range values {
		var ok bool
		total, ok = addChecked(total, v)
		if !ok {
			return 0, false
		}
	}
	return total, true
}

// Usage is the three separate, never-mixed accounts per project:
// model token quota, model cost cap, and traffic bytes per leg.
type Usage struct {
	ProjectID    string           `json:"project_id"`
	Plan         string           `json:"plan"`
	TokensUsed   int64            `json:"tokens_used"`
	CostMicroUSD int64            `json:"cost_micro_usd"`
	TrafficByLeg map[string]int64 `json:"traffic_by_leg"`
	TrafficTotal int64            `json:"traffic_total_bytes"`
	Shadow       bool             `json:"shadow"` // deduction OFF until wallet receiver proven
	Reports      int              `json:"reports"`
}

// OutboxReport is one durable shadow usage report to the shared
// balance owner (CreatorBot wallet). Deduction happens only there,
// once, deduped by ReportID; until that receiver is proven metering is
// shadow and nothing is deducted from any customer.
type OutboxReport struct {
	ReportID     string
	Source       string // always "baseprog"
	ProjectID    string
	Tokens       int64
	CostMicroUSD int64
	TrafficBytes int64
	CreatedAt    time.Time
	// Capped is the explicit cap record: actuals exceeded the plan cap
	// headroom and were settled at the cap, never above it. Requested
	// keeps the uncapped actuals for audit.
	Capped          bool
	RequestedTokens int64
	RequestedCost   int64
	RequestedBytes  int64
}

type reservation struct {
	id        string
	projectID string
	plan      string
	tokens    int64
	cost      int64
	traffic   int64
	settled   bool
}

type quotaLedger struct {
	mu       sync.Mutex
	used     map[string]*Usage
	reserved map[string]*reservation
	outbox   []OutboxReport
	seq      int64
}

func newQuotaLedger() *quotaLedger {
	return &quotaLedger{used: map[string]*Usage{}, reserved: map[string]*reservation{}}
}

func (q *quotaLedger) usageFor(projectID, plan string) *Usage {
	u, ok := q.used[projectID]
	if !ok {
		u = &Usage{ProjectID: projectID, Plan: plan, TrafficByLeg: map[string]int64{}, Shadow: true}
		q.used[projectID] = u
	}
	return u
}

// Reserve atomically reserves estimated tokens/cost/traffic before any
// model call, so two concurrent runs cannot spend one balance twice.
// Fail-closed: unknown plan, 0 cap, or insufficient headroom refuses.
func (q *quotaLedger) Reserve(project Project, estTokens, estCost, estTraffic int64) (string, error) {
	if estTokens < 0 || estCost < 0 || estTraffic < 0 {
		return "", wrapSentinel(ErrBadRequest, "negative token/cost/traffic estimate")
	}
	plan, ok := Plans[project.Plan]
	if !ok {
		return "", ErrUnknownPlan
	}
	if project.Suspended {
		return "", ErrForbidden
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	u := q.usageFor(project.ProjectID, project.Plan)
	var rTokens, rCost, rTraffic int64
	for _, r := range q.reserved {
		if r.projectID == project.ProjectID && !r.settled {
			var ok bool
			if rTokens, ok = addChecked(rTokens, r.tokens); !ok {
				return "", ErrQuota
			}
			if rCost, ok = addChecked(rCost, r.cost); !ok {
				return "", ErrQuota
			}
			if rTraffic, ok = addChecked(rTraffic, r.traffic); !ok {
				return "", ErrQuota
			}
		}
	}
	// Overflow-safe headroom check: any sum that would wrap is over
	// every cap and is refused, never recorded as negative usage.
	tokTotal, okT := sumChecked(u.TokensUsed, rTokens, estTokens)
	costTotal, okC := sumChecked(u.CostMicroUSD, rCost, estCost)
	trafTotal, okB := sumChecked(u.TrafficTotal, rTraffic, estTraffic)
	if !okT || !okC || !okB ||
		tokTotal > plan.TokenQuota ||
		costTotal > plan.CostCapMicroUSD ||
		trafTotal > plan.TrafficBytes {
		return "", ErrQuota
	}
	q.seq++
	id := fmt.Sprintf("res-%d", q.seq)
	q.reserved[id] = &reservation{id: id, projectID: project.ProjectID, plan: project.Plan,
		tokens: estTokens, cost: estCost, traffic: estTraffic}
	return id, nil
}

// Settle records actuals, releases the unused remainder, counts each
// traffic leg once, and appends one shadow outbox report. Settling the
// same reservation twice is a no-op (no double counting). Negative
// actuals are rejected. Actuals above the plan cap headroom (cap minus
// settled usage minus other open reservations) are settled at the cap
// with an explicit Capped record for audit: recorded usage never
// exceeds the token, cost, or traffic cap after execution.
func (q *quotaLedger) Settle(resID string, actualTokens, actualCost int64, legs map[string]int64) (OutboxReport, error) {
	if actualTokens < 0 || actualCost < 0 {
		return OutboxReport{}, wrapSentinel(ErrBadRequest, "negative token/cost actual")
	}
	var requestedBytes int64
	legsOverflow := false
	for _, n := range legs {
		if n < 0 {
			return OutboxReport{}, wrapSentinel(ErrBadRequest, "negative traffic leg")
		}
		if !legsOverflow {
			var ok bool
			requestedBytes, ok = addChecked(requestedBytes, n)
			if !ok {
				// Two MaxInt64 legs must not wrap to a negative
				// requested total: settle at the cap instead.
				legsOverflow = true
				requestedBytes = math.MaxInt64
			}
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.reserved[resID]
	if !ok {
		return OutboxReport{}, ErrNotFound
	}
	if r.settled {
		return OutboxReport{}, nil
	}
	plan, known := Plans[r.plan]
	if !known {
		return OutboxReport{}, ErrUnknownPlan
	}
	r.settled = true
	u := q.usageFor(r.projectID, r.plan)
	var otherTokens, otherCost, otherTraffic int64
	for _, o := range q.reserved {
		if o.projectID == r.projectID && !o.settled {
			// Saturate on overflow: headroom computation then caps
			// at zero instead of wrapping negative.
			if v, ok := addChecked(otherTokens, o.tokens); ok {
				otherTokens = v
			} else {
				otherTokens = math.MaxInt64
			}
			if v, ok := addChecked(otherCost, o.cost); ok {
				otherCost = v
			} else {
				otherCost = math.MaxInt64
			}
			if v, ok := addChecked(otherTraffic, o.traffic); ok {
				otherTraffic = v
			} else {
				otherTraffic = math.MaxInt64
			}
		}
	}
	capAt := func(actual, cap, used, other int64) int64 {
		// Overflow-safe headroom: used+other saturating past the cap
		// means zero headroom, never a wrapped positive allowance.
		headroom := cap
		if used >= headroom {
			return 0
		}
		headroom -= used
		if other >= headroom {
			return 0
		}
		headroom -= other
		if actual > headroom {
			return headroom
		}
		return actual
	}
	tokens := capAt(actualTokens, plan.TokenQuota, u.TokensUsed, otherTokens)
	cost := capAt(actualCost, plan.CostCapMicroUSD, u.CostMicroUSD, otherCost)
	bytesCap := capAt(requestedBytes, plan.TrafficBytes, u.TrafficTotal, otherTraffic)
	capped := legsOverflow || tokens != actualTokens || cost != actualCost || bytesCap != requestedBytes
	// Usage totals only ever grow by capped, in-headroom amounts, so
	// they cannot overflow; addChecked is the belt-and-braces guard
	// and a failed add records nothing negative.
	if v, ok := addChecked(u.TokensUsed, tokens); ok {
		u.TokensUsed = v
	}
	if v, ok := addChecked(u.CostMicroUSD, cost); ok {
		u.CostMicroUSD = v
	}
	// Traffic legs are capped deterministically in leg-name order.
	legNames := make([]string, 0, len(legs))
	for leg := range legs {
		legNames = append(legNames, leg)
	}
	sort.Strings(legNames)
	remaining := bytesCap
	var traffic int64
	for _, leg := range legNames {
		n := legs[leg]
		if n > remaining {
			n = remaining
		}
		remaining -= n
		if v, ok := addChecked(u.TrafficByLeg[leg], n); ok {
			u.TrafficByLeg[leg] = v
		}
		if v, ok := addChecked(u.TrafficTotal, n); ok {
			u.TrafficTotal = v
		}
		if v, ok := addChecked(traffic, n); ok {
			traffic = v
		}
	}
	q.seq++
	rep := OutboxReport{
		ReportID: fmt.Sprintf("nil-usage-%d", q.seq), Source: "baseprog",
		ProjectID: r.projectID, Tokens: tokens,
		CostMicroUSD: cost, TrafficBytes: traffic, CreatedAt: time.Now().UTC(),
		Capped: capped, RequestedTokens: actualTokens,
		RequestedCost: actualCost, RequestedBytes: requestedBytes,
	}
	q.outbox = append(q.outbox, rep)
	u.Reports = len(q.outboxFor(r.projectID))
	return rep, nil
}

// Release returns a reservation on service-side failure (no charge).
func (q *quotaLedger) Release(resID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if r, ok := q.reserved[resID]; ok {
		r.settled = true
	}
}

func (q *quotaLedger) outboxFor(projectID string) []OutboxReport {
	var out []OutboxReport
	for _, rep := range q.outbox {
		if rep.ProjectID == projectID {
			out = append(out, rep)
		}
	}
	return out
}

func (q *quotaLedger) Usage(project Project) Usage {
	q.mu.Lock()
	defer q.mu.Unlock()
	u := q.usageFor(project.ProjectID, project.Plan)
	cp := *u
	cp.TrafficByLeg = map[string]int64{}
	for k, v := range u.TrafficByLeg {
		cp.TrafficByLeg[k] = v
	}
	return cp
}
