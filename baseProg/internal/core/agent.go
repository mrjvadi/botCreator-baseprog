package core

import (
	"context"
	"hash/fnv"
	"log"
	"sync"
	"time"
)

// Agent is a background worker owned by a service (data fetchers, syncs, ...).
type Agent interface {
	Name() string
	Interval() time.Duration
	Run(ctx context.Context) error
}

// Run starts every registered service's agents (see Scheduler) and returns
// immediately — agents run in their own goroutines until ctx is cancelled.
// This is the one-line entry point main wants: register every service
// first, then a single reg.Run(ctx) finds and starts all of them, so
// nothing about *which* services exist or *what* they need to run has to
// be known outside their own package. Kept as a thin wrapper around
// NewScheduler for callers that don't need the Scheduler handle itself
// (see main.go, which now builds one directly so it can also wire
// Trigger into an admin-facing NATS subject).
func (r *Registry) Run(ctx context.Context) { NewScheduler(r).Start(ctx) }

// Scheduler runs every agent of every registered service on its interval,
// and additionally lets an external caller (see Trigger) force one to run
// immediately, out of band — this is the one thing an admin/ops tool
// needs from the scheduler that a plain interval loop doesn't offer.
type Scheduler struct {
	reg *Registry
	wg  sync.WaitGroup

	mu       sync.Mutex
	triggers map[string]chan struct{} // "service/agent" -> non-blocking nudge channel, populated by Start
	paused   map[string]bool          // "service/agent" -> paused, guarded by the same mu
}

func NewScheduler(reg *Registry) *Scheduler {
	return &Scheduler{reg: reg, triggers: make(map[string]chan struct{}), paused: make(map[string]bool)}
}

// Start launches one goroutine per agent. Each agent runs once immediately,
// then on its interval (or whenever Trigger is called for it), until ctx
// is cancelled.
func (s *Scheduler) Start(ctx context.Context) {
	for _, svc := range s.reg.Services() {
		for _, a := range svc.Agents() {
			if a.Interval() <= 0 {
				// A non-positive interval is a programming/config
				// error: refuse this agent loudly instead of
				// panicking the whole process in NewTicker (A2-P1-08).
				log.Printf("agent %s/%s: refusing to schedule non-positive interval %v", svc.Name(), a.Name(), a.Interval())
				continue
			}
			trigger := make(chan struct{}, 1) // buffered 1: a trigger that arrives mid-run is still remembered, never lost, never piles up
			s.mu.Lock()
			s.triggers[triggerKey(svc.Name(), a.Name())] = trigger
			s.mu.Unlock()
			s.wg.Add(1)
			go func() { defer s.wg.Done(); s.runLoop(ctx, svc.Name(), a, trigger) }()
		}
	}
}

func triggerKey(serviceName, agentName string) string { return serviceName + "/" + agentName }

// Trigger makes the named agent run immediately instead of waiting for its
// next tick — the mechanism an admin/ops tool uses for a manual "run now"
// (see cmd/admin), without needing any per-service knowledge: any agent of
// any registered service can be triggered by (serviceName, agentName)
// alone. Returns false if no such agent is currently scheduled (unknown
// name, or that service/agent simply isn't registered in this process —
// e.g. a ROLE=api process has no agents at all). Non-blocking: a trigger
// that arrives while the agent is already running is queued once, not
// dropped and not stacked.
func (s *Scheduler) Trigger(serviceName, agentName string) bool {
	s.mu.Lock()
	ch, ok := s.triggers[triggerKey(serviceName, agentName)]
	s.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case ch <- struct{}{}:
	default: // already has a pending trigger queued — don't block, don't pile up
	}
	return true
}

// Pause stops the named agent's scheduled/triggered runs from actually
// firing, without tearing down its goroutine or ticker — a paused agent
// still exists, it just skips run() until Resume. Returns false if no
// such agent is currently scheduled (same unknown-name semantics as
// Trigger).
func (s *Scheduler) Pause(serviceName, agentName string) bool {
	return s.setPaused(serviceName, agentName, true)
}

// Resume undoes Pause. Returns false if no such agent is currently
// scheduled.
func (s *Scheduler) Resume(serviceName, agentName string) bool {
	return s.setPaused(serviceName, agentName, false)
}

func (s *Scheduler) setPaused(serviceName, agentName string, paused bool) bool {
	key := triggerKey(serviceName, agentName)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.triggers[key]; !ok {
		return false
	}
	s.paused[key] = paused
	return true
}

// AgentState is one scheduled agent's live state for the panel
// registry (F2-P1-07/F2-P1-09).
type AgentState struct {
	Service string `json:"service"`
	Agent   string `json:"agent"`
	Paused  bool   `json:"paused"`
}

// Snapshot lists every scheduled agent with its paused state, sorted
// by service/agent for a stable panel list.
func (s *Scheduler) Snapshot() []AgentState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AgentState, 0, len(s.triggers))
	for key := range s.triggers {
		for i := 0; i < len(key); i++ {
			if key[i] == '/' {
				out = append(out, AgentState{Service: key[:i], Agent: key[i+1:], Paused: s.paused[key]})
				break
			}
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Service < out[i].Service || (out[j].Service == out[i].Service && out[j].Agent < out[i].Agent) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// Paused reports (paused, scheduled) for one agent.
func (s *Scheduler) Paused(serviceName, agentName string) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := triggerKey(serviceName, agentName)
	_, ok := s.triggers[key]
	return s.paused[key], ok
}

func (s *Scheduler) isPaused(serviceName, agentName string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused[triggerKey(serviceName, agentName)]
}

// Wait blocks until every agent loop has exited after ctx cancel
// (graceful shutdown, A2-P2-16).
func (s *Scheduler) Wait() { s.wg.Wait() }

func (s *Scheduler) runLoop(ctx context.Context, svcName string, a Agent, trigger <-chan struct{}) {
	// Stagger first runs deterministically by name so every agent
	// does not hit its external source in the same instant.
	h := fnv.New32a()
	_, _ = h.Write([]byte(svcName + "/" + a.Name()))
	jitter := time.Duration(h.Sum32()%200) * time.Millisecond
	if jitter > 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(jitter):
		}
	}
	backoff := time.Duration(0)
	run := func() bool {
		if s.isPaused(svcName, a.Name()) {
			return true
		}
		timeout := 2 * a.Interval()
		if timeout < time.Minute {
			timeout = time.Minute
		}
		if timeout > 2*time.Hour {
			timeout = 2 * time.Hour
		}
		rctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		ok := true
		func() {
			defer func() {
				if r := recover(); r != nil {
					ok = false
					log.Printf("agent %s/%s: panic recovered: %v", svcName, a.Name(), r)
				}
			}()
			if err := a.Run(rctx); err != nil {
				ok = false
				log.Printf("agent %s/%s: %v", svcName, a.Name(), err)
			}
		}()
		return ok
	}
	for {
		if run() {
			backoff = 0
		} else if backoff == 0 {
			backoff = a.Interval()
		} else if backoff < 8*a.Interval() {
			backoff *= 2
		}
		delay := a.Interval() + backoff
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-trigger:
			timer.Stop()
		}
	}
}
