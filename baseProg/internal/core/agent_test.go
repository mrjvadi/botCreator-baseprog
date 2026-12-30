package core

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type countingAgent struct {
	name     string
	interval time.Duration
	runs     atomic.Int32
}

func (a *countingAgent) Name() string            { return a.name }
func (a *countingAgent) Interval() time.Duration { return a.interval }
func (a *countingAgent) Run(ctx context.Context) error {
	a.runs.Add(1)
	return nil
}

type fakeService struct {
	name   string
	agents []Agent
}

func (s *fakeService) Name() string          { return s.name }
func (s *fakeService) Version() string       { return "v1" }
func (s *fakeService) Endpoints() []Endpoint { return nil }
func (s *fakeService) Agents() []Agent       { return s.agents }

func TestSchedulerRunsEachAgentImmediatelyOnStart(t *testing.T) {
	a := &countingAgent{name: "a", interval: time.Hour} // long interval: only the immediate run should fire in this test's window
	reg := NewRegistry()
	reg.Register(&fakeService{name: "svc", agents: []Agent{a}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	NewScheduler(reg).Start(ctx)

	deadline := time.Now().Add(time.Second)
	for a.runs.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := a.runs.Load(); got != 1 {
		t.Fatalf("runs = %d, want exactly 1 (immediate run only, interval is 1h)", got)
	}
}

func TestSchedulerTriggerForcesAnImmediateRun(t *testing.T) {
	a := &countingAgent{name: "a", interval: time.Hour}
	reg := NewRegistry()
	reg.Register(&fakeService{name: "svc", agents: []Agent{a}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched := NewScheduler(reg)
	sched.Start(ctx)

	// Wait for the initial immediate run to land, then trigger a second one.
	waitForRuns(t, a, 1)
	if ok := sched.Trigger("svc", "a"); !ok {
		t.Fatal("Trigger(\"svc\", \"a\") = false, want true (agent is registered)")
	}
	waitForRuns(t, a, 2)
}

func TestSchedulerTriggerUnknownAgentReturnsFalse(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&fakeService{name: "svc", agents: nil})
	sched := NewScheduler(reg)
	sched.Start(context.Background())
	if sched.Trigger("svc", "does-not-exist") {
		t.Fatal("Trigger for an unregistered agent = true, want false")
	}
	if sched.Trigger("no-such-service", "a") {
		t.Fatal("Trigger for an unregistered service = true, want false")
	}
}

func TestSchedulerTriggerIsNonBlockingWhenAlreadyPending(t *testing.T) {
	// A trigger channel is buffered 1 — calling Trigger twice back-to-back
	// before the scheduler goroutine drains it must not block the caller.
	reg := NewRegistry()
	a := &countingAgent{name: "a", interval: time.Hour}
	reg.Register(&fakeService{name: "svc", agents: []Agent{a}})
	sched := NewScheduler(reg)
	sched.Start(context.Background())
	waitForRuns(t, a, 1)

	done := make(chan struct{})
	go func() {
		sched.Trigger("svc", "a")
		sched.Trigger("svc", "a") // must return immediately even if the first hasn't been drained yet
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Trigger blocked — expected non-blocking send on a buffered channel")
	}
}

func TestSchedulerPauseSkipsRunsUntilResumed(t *testing.T) {
	a := &countingAgent{name: "a", interval: time.Hour} // long interval: only Trigger should ever fire a run in this test
	reg := NewRegistry()
	reg.Register(&fakeService{name: "svc", agents: []Agent{a}})
	sched := NewScheduler(reg)
	sched.Start(context.Background())
	waitForRuns(t, a, 1)

	if ok := sched.Pause("svc", "a"); !ok {
		t.Fatal("Pause(\"svc\", \"a\") = false, want true (agent is registered)")
	}
	if ok := sched.Trigger("svc", "a"); !ok {
		t.Fatal("Trigger while paused = false, want true (trigger is still accepted, just a no-op)")
	}
	time.Sleep(50 * time.Millisecond) // give the scheduler goroutine a chance to (wrongly) run
	if got := a.runs.Load(); got != 1 {
		t.Fatalf("runs = %d after a trigger while paused, want still 1", got)
	}

	if ok := sched.Resume("svc", "a"); !ok {
		t.Fatal("Resume(\"svc\", \"a\") = false, want true (agent is registered)")
	}
	if ok := sched.Trigger("svc", "a"); !ok {
		t.Fatal("Trigger after resume = false, want true")
	}
	waitForRuns(t, a, 2)
}

func TestSchedulerPauseUnknownAgentReturnsFalse(t *testing.T) {
	reg := NewRegistry()
	reg.Register(&fakeService{name: "svc", agents: nil})
	sched := NewScheduler(reg)
	sched.Start(context.Background())
	if sched.Pause("svc", "does-not-exist") {
		t.Fatal("Pause for an unregistered agent = true, want false")
	}
	if sched.Resume("no-such-service", "a") {
		t.Fatal("Resume for an unregistered service = true, want false")
	}
}

func waitForRuns(t *testing.T, a *countingAgent, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for a.runs.Load() < want && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := a.runs.Load(); got < want {
		t.Fatalf("runs = %d, want at least %d", got, want)
	}
}
