package nilagent

import (
	"fmt"
	"sync"
	"time"
)

// Usage is the three separate, never-mixed accounts per project:
// model token quota, model cost cap, and traffic bytes per leg.
type Usage struct {
	ProjectID       string           `json:"project_id"`
	Plan            string           `json:"plan"`
	TokensUsed      int64            `json:"tokens_used"`
	CostMicroUSD    int64            `json:"cost_micro_usd"`
	TrafficByLeg    map[string]int64 `json:"traffic_by_leg"`
	TrafficTotal    int64            `json:"traffic_total_bytes"`
	Shadow          bool             `json:"shadow"` // deduction OFF until wallet receiver proven
	Reports         int              `json:"reports"`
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
}

type reservation struct {
	id        string
	projectID string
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
			rTokens += r.tokens
			rCost += r.cost
			rTraffic += r.traffic
		}
	}
	if u.TokensUsed+rTokens+estTokens > plan.TokenQuota ||
		u.CostMicroUSD+rCost+estCost > plan.CostCapMicroUSD ||
		u.TrafficTotal+rTraffic+estTraffic > plan.TrafficBytes {
		return "", ErrQuota
	}
	q.seq++
	id := fmt.Sprintf("res-%d", q.seq)
	q.reserved[id] = &reservation{id: id, projectID: project.ProjectID,
		tokens: estTokens, cost: estCost, traffic: estTraffic}
	return id, nil
}

// Settle records actuals, releases the unused remainder, counts each
// traffic leg once, and appends one shadow outbox report. Settling the
// same reservation twice is a no-op (no double counting).
func (q *quotaLedger) Settle(resID string, actualTokens, actualCost int64, legs map[string]int64) (OutboxReport, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.reserved[resID]
	if !ok {
		return OutboxReport{}, ErrNotFound
	}
	if r.settled {
		return OutboxReport{}, nil
	}
	r.settled = true
	u := q.usageFor(r.projectID, "")
	u.TokensUsed += actualTokens
	u.CostMicroUSD += actualCost
	var traffic int64
	for leg, n := range legs {
		if n < 0 {
			continue
		}
		u.TrafficByLeg[leg] += n
		u.TrafficTotal += n
		traffic += n
	}
	q.seq++
	rep := OutboxReport{
		ReportID: fmt.Sprintf("nil-usage-%d", q.seq), Source: "baseprog",
		ProjectID: r.projectID, Tokens: actualTokens,
		CostMicroUSD: actualCost, TrafficBytes: traffic, CreatedAt: time.Now().UTC(),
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
