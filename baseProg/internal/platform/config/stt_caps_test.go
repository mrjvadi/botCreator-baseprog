package config

import (
	"runtime"
	"testing"
)

// LAW-BASEPROG-STT-05/08 round 2: config above the hard caps
// (workers above real cores, queue above 64, per-instance above 4)
// is rejected by validation; the checkpoint 100 probe values
// 100/10000/1000 must not validate.
func TestSTTCapsValidation(t *testing.T) {
	if err := validateSTTCaps(STTConfig{Workers: 100, QueueSize: 10_000, PerInstanceConcurrency: 1000}); err == nil {
		t.Fatal("probe config 100/10000/1000 validated above hard caps")
	}
	for name, cfg := range map[string]STTConfig{
		"workers above cores":  {Workers: runtime.GOMAXPROCS(0) + 1},
		"queue above 64":       {QueueSize: 65},
		"per-instance above 4": {PerInstanceConcurrency: 5},
		"negative":             {Workers: -1},
	} {
		if err := validateSTTCaps(cfg); err == nil {
			t.Fatalf("%s validated", name)
		}
	}
	for name, cfg := range map[string]STTConfig{
		"defaults": {},
		"at caps":  {Workers: runtime.GOMAXPROCS(0), QueueSize: 64, PerInstanceConcurrency: 4},
		"smaller":  {Workers: 1, QueueSize: 4, PerInstanceConcurrency: 2},
	} {
		if err := validateSTTCaps(cfg); err != nil {
			t.Fatalf("%s rejected: %v", name, err)
		}
	}
}
