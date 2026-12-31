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
	InstanceID string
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

// List returns only the caller project+instance audit entries
// (round 4): an admin of inst-2 never reads inst-1 audit of the
// same project, matching the project+instance RLS policy.
func (a *auditLog) List(projectID, instanceID string) []AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []AuditEntry
	for _, e := range a.entries {
		if e.ProjectID == projectID && e.InstanceID == instanceID {
			out = append(out, e)
		}
	}
	return out
}

// jobQueue is the durable-work queue abstraction: jobs are idempotent
// by (project, instance, job_id), so another project enqueueing the
// same job id gets its own job and never the first project payload
// (LAW-BASEPROG-NIL-04 round 2). Production backs this with the store
// (nil_jobs in the migration); the local transfer keeps it in memory
// with the same contract, an explicit local limit.
type Job struct {
	ID         string
	ProjectID  string
	InstanceID string
	Kind       string
	Payload    string
	Status     string // queued|done|failed
}

type jobQueue struct {
	mu   sync.Mutex
	jobs map[string]*Job
}

func newJobQueue() *jobQueue { return &jobQueue{jobs: map[string]*Job{}} }

func (q *jobQueue) Enqueue(job Job) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	k := key(job.ProjectID, job.InstanceID, job.ID)
	if existing, ok := q.jobs[k]; ok {
		return *existing, false
	}
	job.Status = "queued"
	cp := job
	q.jobs[k] = &cp
	return cp, true
}

// Complete finishes only the caller project+instance job.
func (q *jobQueue) Complete(id Identity, jobID string, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if job, exists := q.jobs[key(id.ProjectID, id.InstanceID, jobID)]; exists {
		if ok {
			job.Status = "done"
		} else {
			job.Status = "failed"
		}
	}
}
