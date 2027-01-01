package main

import (
	"context"
	"testing"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/services/currency/chart"
)

type stubSvc struct{ name string }

func (s stubSvc) Name() string               { return s.name }
func (s stubSvc) Version() string            { return "v1" }
func (s stubSvc) Endpoints() []core.Endpoint { return nil }
func (s stubSvc) Agents() []core.Agent       { return nil }

// Checkpoint 92 A-2: a disabled service's constructor never runs.
func TestWave2Round2DisabledConstructorNeverRuns(t *testing.T) {
	reg := core.NewRegistry()
	built := 0
	registerIf(reg, false, "currency", func() core.Service {
		built++
		return stubSvc{name: "currency"}
	})
	if built != 0 || len(reg.Services()) != 0 {
		t.Fatalf("disabled: built=%d registered=%d, want 0/0", built, len(reg.Services()))
	}
	registerIf(reg, true, "currency", func() core.Service {
		built++
		return stubSvc{name: "currency"}
	})
	if built != 1 || len(reg.Services()) != 1 {
		t.Fatalf("enabled: built=%d registered=%d, want 1/1", built, len(reg.Services()))
	}
}

// Checkpoint 92 A-1: chart alone exposes only chart endpoints under
// currency's name; nil file storage errors, never panics.
func TestWave2Round2ChartOnlyAndNilStore(t *testing.T) {
	var cfg platformconfig.ChartConfig
	cfg.Enabled = true
	cfg.HotSetSize = 0
	svc := chart.New(chart.Config{ChartConfig: cfg})
	defer svc.Close()
	only := chartOnlyService{chart: svc}
	if only.Name() != "currency" || only.Version() != "v1" {
		t.Fatalf("chart-only identity %s/%s, want currency/v1", only.Name(), only.Version())
	}
	names := map[string]bool{}
	for _, ep := range only.Endpoints() {
		names[ep.Name] = true
	}
	for _, want := range []string{"chart", "chart-stats", "chart-invalidate"} {
		if !names[want] {
			t.Fatalf("chart-only missing endpoint %q (have %v)", want, names)
		}
	}
	if len(names) != 3 {
		t.Fatalf("chart-only must expose exactly chart endpoints, have %v", names)
	}
	if len(only.Agents()) != 0 {
		t.Fatalf("hot set disabled: agents=%d, want 0", len(only.Agents()))
	}
	save, del := chartFileFuncs(nil, "https://cdn.example")
	if _, _, err := save([]byte("x"), "a.png", "image/png", "chart"); err == nil {
		t.Fatal("save with nil store must error, not panic or succeed")
	}
	if err := del("id", "chart"); err == nil {
		t.Fatal("delete with nil store must error, not panic or succeed")
	}
	_ = context.Background()
}
