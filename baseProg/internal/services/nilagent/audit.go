package nilagent

import (
	"sync"
	"time"
)

// AuditEntry is one append-only record of a command, a rejection, or a
// sensitive read. No free text, secret, or confirmation token is stored.
// What is not recorded does not happen: a failed pre-execution audit
// write refuses the action.
type AuditEntry struct {
	Seq        int64
	At         time.Time
	ProjectID  string
	Actor      string // from credential/delegation only
	Action     string
	Target     string
	Result     string // ok|rejected|failed
	Reason     string
	CostTokens int64
	Traffic    int64
	Origin     string // chat|telegram|admin|bus
	CatalogVer int64
}

type auditLog struct {
	mu      sync.Mutex
	entries []AuditEntry
	fail    bool // test hook: simulate unavailable audit (fail-closed)
}

func (a *auditLog) Append(e AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail {
		return ErrAudit
	}
	e.Seq = int64(len(a.entries)) + 1
	e.At = time.Now().UTC()
	a.entries = append(a.entries, e)
	return nil
}

func (a *auditLog) List(projectID string) []AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []AuditEntry
	for _, e := range a.entries {
		if e.ProjectID == projectID {
			out = append(out, e)
		}
	}
	return out
}

// jobQueue is the durable-work queue abstraction: jobs are idempotent
// by job_id (a duplicate enqueue returns the existing job, never a
// second execution). Production backs this with the store; the local
// transfer keeps it in memory with the same contract.
type Job struct {
	ID        string
	ProjectID string
	Kind      string
	Payload   string
	Status    string // queued|done|failed
}

type jobQueue struct {
	mu   sync.Mutex
	jobs map[string]*Job
}

func newJobQueue() *jobQueue { return &jobQueue{jobs: map[string]*Job{}} }

func (q *jobQueue) Enqueue(job Job) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if existing, ok := q.jobs[job.ID]; ok {
		return *existing, false
	}
	job.Status = "queued"
	cp := job
	q.jobs[job.ID] = &cp
	return cp, true
}

func (q *jobQueue) Complete(id string, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if job, exists := q.jobs[id]; exists {
		if ok {
			job.Status = "done"
		} else {
			job.Status = "failed"
		}
	}
}
