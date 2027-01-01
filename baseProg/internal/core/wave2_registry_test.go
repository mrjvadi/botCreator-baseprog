package core

import (
	"context"
	"testing"
	"time"
)

type registryAgent struct{ name string }

func (a registryAgent) Name() string              { return a.name }
func (a registryAgent) Interval() time.Duration   { return time.Hour }
func (a registryAgent) Run(context.Context) error { return nil }

type registrySvc struct{}

func (registrySvc) Name() string          { return "news" }
func (registrySvc) Version() string       { return "v1" }
func (registrySvc) Endpoints() []Endpoint { return nil }
func (registrySvc) Agents() []Agent {
	return []Agent{registryAgent{"a-fetcher"}, registryAgent{"b-fetcher"}}
}

func TestWave2SchedulerSnapshotPaused(t *testing.T) {
	reg := NewRegistry()
	reg.Register(registrySvc{})
	sched := NewScheduler(reg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched.Start(ctx)
	if !sched.Pause("news", "a-fetcher") {
		t.Fatal("pause failed")
	}
	snap := sched.Snapshot()
	if len(snap) != 2 || snap[0].Agent != "a-fetcher" || !snap[0].Paused || snap[1].Paused {
		t.Fatalf("snapshot = %+v", snap)
	}
	if paused, ok := sched.Paused("news", "a-fetcher"); !ok || !paused {
		t.Fatal("Paused() wrong")
	}
	if _, ok := sched.Paused("news", "nope"); ok {
		t.Fatal("unknown agent reported scheduled")
	}
}
