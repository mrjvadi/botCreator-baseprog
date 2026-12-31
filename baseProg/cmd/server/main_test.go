package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// LAW-TOKEN-01: admin.config.get snapshot redacts secret values but
// keeps *_Env references visible.
func TestFriendlyConfigJSONRedactsSecrets(t *testing.T) {
	cfg := struct {
		CoinMarketCapAPIKey string
		TMDBTokenEnv        string
		BotToken            string
		Plain               string
	}{CoinMarketCapAPIKey: "fake-secret-value", TMDBTokenEnv: "TMDB_TOKEN", BotToken: "fake-bot-token", Plain: "visible"}
	out, err := friendlyConfigJSON(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "fake-secret-value") || strings.Contains(s, "fake-bot-token") {
		t.Fatalf("secret leaked in config snapshot: %s", s)
	}
	if !strings.Contains(s, "[redacted]") || !strings.Contains(s, "TMDB_TOKEN") || !strings.Contains(s, "visible") {
		t.Fatalf("snapshot wrong: %s", s)
	}
}

type fakeAuditor struct {
	calls    []string
	failAt   int // 1-based call number to fail; 0 = never
	results  []string
	recorded map[string]bool // key_ids with an indexed record
}

func (f *fakeAuditor) HasIndexedRecord(_ context.Context, id string) bool {
	return f.recorded[id]
}

func (f *fakeAuditor) Audit(_ context.Context, operator, action, target, result string) error {
	f.calls = append(f.calls, operator+" "+action+" "+target)
	f.results = append(f.results, result)
	if f.failAt == len(f.calls) {
		return errors.New("audit down")
	}
	return nil
}

// Checkpoint 13 P2: config read needs operator identity and durable
// audit before AND after; a failed audit-after returns no config and
// is never reported as success. Same contract for admin writes.
func TestAdminConfigGetAuditBeforeAndAfter(t *testing.T) {
	cfgs := map[string]any{"currency": struct{ Plain string }{"x"}}

	// No operator identity: no config, no audit attempt.
	a := &fakeAuditor{}
	if _, err := adminConfigGet(a, "", "currency", cfgs); err == nil {
		t.Fatal("config without operator identity must be rejected")
	}
	// Audit-before failure: operation never runs, no config.
	a = &fakeAuditor{failAt: 1}
	if data, err := adminConfigGet(a, "op-1", "currency", cfgs); err == nil || data != nil {
		t.Fatalf("config with failed audit-before: data=%s err=%v", data, err)
	}
	// Audit-after failure: error, no config returned as success.
	a = &fakeAuditor{failAt: 2}
	if data, err := adminConfigGet(a, "op-1", "currency", cfgs); err == nil || data != nil {
		t.Fatalf("config with failed audit-after: data=%s err=%v", data, err)
	}
	if len(a.results) != 2 || a.results[0] != "requested" || a.results[1] != "applied" {
		t.Fatalf("audit results = %v, want requested then applied", a.results)
	}
	// Happy path: config returned, both audits recorded.
	a = &fakeAuditor{}
	data, err := adminConfigGet(a, "op-1", "currency", cfgs)
	if err != nil || !strings.Contains(string(data), `"service":"currency"`) {
		t.Fatalf("config happy path: data=%s err=%v", data, err)
	}
	if len(a.calls) != 2 {
		t.Fatalf("audit calls = %d, want before+after", len(a.calls))
	}
	// Unknown service is audited as an error result, not applied.
	a = &fakeAuditor{}
	if _, err := adminConfigGet(a, "op-1", "nope", cfgs); err == nil {
		t.Fatal("unknown service must error")
	}
	if len(a.results) != 2 || !strings.HasPrefix(a.results[1], "error:") {
		t.Fatalf("audit results = %v, want requested then error", a.results)
	}
	// Admin write op: audit-before failure means op never runs;
	// audit-after failure is an error, not success.
	ran := false
	a = &fakeAuditor{failAt: 1}
	if _, err := runAudited(a, "op-1", "admin.keys.create", "hash", func() (any, error) {
		ran = true
		return nil, nil
	}); err == nil || ran {
		t.Fatalf("write with failed audit-before: err=%v ran=%v", err, ran)
	}
	a = &fakeAuditor{failAt: 2}
	if _, err := runAudited(a, "op-1", "admin.keys.create", "hash", func() (any, error) {
		return "done", nil
	}); err == nil {
		t.Fatal("write with failed audit-after must not report success")
	}
}
