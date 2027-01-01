package core

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type wave2Agent struct {
	name     string
	interval time.Duration
	runs     *atomic.Int32
	panicIt  bool
}

func (a wave2Agent) Name() string            { return a.name }
func (a wave2Agent) Interval() time.Duration { return a.interval }
func (a wave2Agent) Run(context.Context) error {
	a.runs.Add(1)
	if a.panicIt {
		panic("boom")
	}
	return nil
}

type wave2Service struct{ agents []Agent }

func (s wave2Service) Name() string          { return "wave2svc" }
func (s wave2Service) Version() string       { return "v1" }
func (s wave2Service) Endpoints() []Endpoint { return nil }
func (s wave2Service) Agents() []Agent       { return s.agents }

// A2-P1-08: zero/negative interval and a panicking agent must not
// kill the process or the other agents.
func TestWave2AgentPanicAndBadInterval(t *testing.T) {
	var good, bad, zero atomic.Int32
	reg := NewRegistry()
	reg.Register(wave2Service{agents: []Agent{
		wave2Agent{name: "good", interval: 50 * time.Millisecond, runs: &good},
		wave2Agent{name: "panicky", interval: 50 * time.Millisecond, runs: &bad, panicIt: true},
		wave2Agent{name: "zero", interval: 0, runs: &zero},
		wave2Agent{name: "negative", interval: -time.Second, runs: &zero},
	}})
	ctx, cancel := context.WithCancel(context.Background())
	sched := NewScheduler(reg)
	sched.Start(ctx)
	time.Sleep(400 * time.Millisecond)
	cancel()
	sched.Wait()
	if good.Load() < 2 {
		t.Fatalf("good agent runs=%d, want >=2 (panic must not stop others)", good.Load())
	}
	if bad.Load() < 1 {
		t.Fatalf("panicky agent never ran")
	}
	if zero.Load() != 0 {
		t.Fatalf("non-positive interval agent ran %d times", zero.Load())
	}
}
