package nilagent

import (
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Round 3 item 1: proof bound to instance; manifest hash over full
// tool definition; explicit scopes; audit-after failure durability.
func TestRound3ConfirmInstanceAndManifestHash(t *testing.T) {
	svc, a, _ := setup(t)
	ran := 0
	tool := Tool{Name: "proj_sensitive", Description: "fake", Schema: map[string]string{"x": "string"}, ImplID: "proj.sensitive", ImplVersion: "1",
		CostClass: CostFree, Risk: RiskSensitive, Timeout: time.Second, MaxOutput: 100,
		Run: func(context.Context, map[string]string) (string, error) { ran++; return "ok", nil }}
	if err := svc.RegisterToolImplementation(tool); err != nil {
		t.Fatal(err)
	}
	un, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Same name/cost/risk but different schema/description/caps must
	// produce a different manifest hash and not be approved by a proof
	// minted for the first definition.
	changed := tool
	changed.Description = "changed"
	changed.Schema = map[string]string{"y": "string"}
	changed.Timeout = 9 * time.Second
	changed.MaxOutput = 9999
	if ManifestHash(Manifest{ProjectID: "proj-a", Version: 1, Tools: []Tool{changed}}) == un.Hash {
		t.Fatal("manifest hash must bind schema/description/caps")
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{changed}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err == nil {
		t.Fatal("proof for old manifest definition approved changed manifest")
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err != nil {
		t.Fatal(err)
	}
	// Proof minted for inst-1 must not execute on inst-2.
	a2 := a
	a2.InstanceID = "inst-2"
	proof := testConfirmer.Mint(a, "tool:proj_sensitive", ToolConfirmArgs(tool, nil, un.Hash))
	if _, err := svc.Chat(context.Background(), a2, ChatRequest{RequestID: "r", Text: "hi",
		ToolName: "proj_sensitive", ConfirmProof: proof}); !errors.Is(err, ErrConfirm) {
		t.Fatalf("cross-instance proof executed: %v", err)
	}
	if ran != 0 {
		t.Fatalf("tool ran %d times cross-instance", ran)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi",
		ToolName: "proj_sensitive", ConfirmProof: proof}); err != nil {
		t.Fatal(err)
	}
	if ran != 1 {
		t.Fatalf("tool ran %d times with bound proof, want 1", ran)
	}
	// Different args invalidate the proof.
	proof2 := testConfirmer.Mint(a, "tool:proj_sensitive",
		ToolConfirmArgs(tool, map[string]string{"x": "1"}, un.Hash))
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r2", Text: "hi",
		ToolName: "proj_sensitive", ToolArgs: map[string]string{"x": "2"},
		ConfirmProof: proof2}); !errors.Is(err, ErrConfirm) {
		t.Fatalf("proof with different args executed: %v", err)
	}
}

func TestRound3ExplicitScopes(t *testing.T) {
	svc, a, _ := setup(t)
	noScope := Identity{ProjectID: "proj-a", InstanceID: "inst-1", Scopes: map[string]bool{}}
	if _, err := svc.PutManifest(noScope, Manifest{Version: 1, Tools: []Tool{
		{Name: "proj_tool", CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 10, ImplID: "proj.tool", ImplVersion: "1"},
	}}, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("PutManifest without scope: %v", err)
	}
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k1", Text: "public note"})
	rec, _ := svc.store.GetRecord(a, "knowledge", "k1")
	if err := svc.PromoteShared(noScope, "k1",
		testConfirmer.Mint(noScope, "knowledge.share", SharedConfirmArgs(rec)),
		testConfirmer.Mint(noScope, "knowledge.share.consent", SharedConfirmArgs(rec))); !errors.Is(err, ErrForbidden) {
		t.Fatalf("PromoteShared without scope: %v", err)
	}
	sim := NewTelegramSimulator(svc)
	if err := sim.RegisterBot(noScope, "fake-token-x"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("RegisterBot without scope: %v", err)
	}
	if got := svc.AuditList(noScope); len(got) != 0 {
		t.Fatalf("AuditList without scope leaked %d entries", len(got))
	}
	if got := svc.Outbox(noScope); len(got) != 0 {
		t.Fatalf("Outbox without scope leaked %d reports", len(got))
	}
	if len(svc.AuditList(a)) == 0 {
		t.Fatal("AuditList with admin scope must work")
	}
}

// Audit failure after settle: retry with same idempotency key returns
// the durable result, model not called again, no second report.
type countingModel struct {
	mu    sync.Mutex
	calls int
}

func (m *countingModel) Chat(_ context.Context, _, _ string, _ []string) (ModelReply, error) {
	m.mu.Lock()
	m.calls++
	m.mu.Unlock()
	return ModelReply{Text: "ok", InputTokens: 10, OutputTokens: 5}, nil
}

func TestRound3AuditAfterFailureRetryDurable(t *testing.T) {
	svc, a, _ := setup(t)
	model := &countingModel{}
	svc.model = model
	// Fail only the post-settle audit: arm the failure from inside the
	// model call, after audit-before already succeeded.
	svc.model = &armAuditFailModel{svc: svc, inner: model}
	req := ChatRequest{RequestID: "r1", IdempotencyKey: "k-audit", Text: "hello"}
	if _, err := svc.Chat(context.Background(), a, req); !errors.Is(err, ErrAudit) {
		t.Fatalf("post-settle audit failure must surface: %v", err)
	}
	if model.calls != 1 || len(svc.Outbox(a)) != 1 {
		t.Fatalf("settled once: calls=%d reports=%d", model.calls, len(svc.Outbox(a)))
	}
	svc.audit.fail = false
	reply, err := svc.Chat(context.Background(), a, req)
	if err != nil || reply.UsageID == "" {
		t.Fatalf("retry must return durable result: %v %+v", err, reply)
	}
	if model.calls != 1 {
		t.Fatalf("retry re-called model: calls=%d", model.calls)
	}
	if len(svc.Outbox(a)) != 1 {
		t.Fatalf("retry created second report: %d", len(svc.Outbox(a)))
	}
	// Same key, different payload is an explicit conflict.
	if _, err := svc.Chat(context.Background(), a, ChatRequest{
		RequestID: "r2", IdempotencyKey: "k-audit", Text: "different"}); !errors.Is(err, ErrVersion) {
		t.Fatalf("same idempotency key different payload: %v", err)
	}
}

type armAuditFailModel struct {
	svc   *Service
	inner *countingModel
}

func (m *armAuditFailModel) Chat(ctx context.Context, sys, user string, tools []string) (ModelReply, error) {
	reply, err := m.inner.Chat(ctx, sys, user, tools)
	m.svc.audit.fail = true // post-settle audit will fail
	return reply, err
}

// Round 3 item 2: never-list synonyms, reversed forms, homoglyphs.
func TestRound3NeverListSynonymsAndUnicode(t *testing.T) {
	svc, a, _ := setup(t)
	names := []string{
		"owner_add", "policy_change", "own_policy_change", "transfer_funds",
		"master_key", "private_key", "auth_key", "passwd", "wipe_all",
		"drop_table", "elevate_privilege",
		// Reversed / concatenated / camelCase / separator variants.
		"addOwner", "changePolicy", "fundsTransfer", "keyMaster",
		"keyPrivate", "tableDrop", "privilegeElevate", "allWipe",
		"owner.add", "policy-change", "transferFunds", "masterKey",
		// Unicode homoglyphs: Cyrillic а in api_key, fullwidth, accents,
		// zero-width joiner inside the concept.
		"аpi_key", "ａｐｉ_key", "ápí_key", "api\u200d_key",
		"оwner_add", "pоlicy_change", "transfer_funds\u200b",
		"раsswd", "wipe_аll", "drop_tаble", "elevate_privilegе",
		// Conceptual variants: owner/policy/money/key/delete/access.
		"owner_create", "set_policy", "send_money", "secret_key",
		"access_key", "delete_everything", "grant_role", "sudo_exec",
		"truncate_table", "payment_send", "role_assign",
	}
	for _, name := range names {
		if !isNever(name) {
			t.Fatalf("never concept not detected: %q", name)
		}
		if _, err := svc.PutManifest(a, Manifest{Tools: []Tool{
			{Name: name, CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 10},
		}}, ""); !errors.Is(err, ErrNeverList) {
			t.Fatalf("manifest never %q: %v", name, err)
		}
		if _, err := svc.RunCommand(a, name, "", "", false); !errors.Is(err, ErrNeverList) {
			t.Fatalf("command never %q: %v", name, err)
		}
	}
	for _, okName := range []string{"fake_echo", "reminder_create", "memory_search",
		"web_search", "calculator", "weather_get", "news_latest", "file_transfer",
		"author_search", "ping_check"} {
		if isNever(okName) {
			t.Fatalf("legitimate tool wrongly never-listed: %s", okName)
		}
	}
}

// Round 3 item 3 (service side): empty instance on bus/admin rejected,
// two instances isolated through HandleBus and AdminHandle.
func TestRound3InstanceBusAndAdmin(t *testing.T) {
	svc, a, _ := setup(t)
	empty := a
	empty.InstanceID = ""
	if _, err := svc.Chat(context.Background(), empty, ChatRequest{RequestID: "r", Text: "hi"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("chat with empty instance: %v", err)
	}
	if _, err := svc.HandleBus(context.Background(), empty, SubjectChat,
		[]byte(`{"request_id":"r","text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("bus call with empty instance: %v", err)
	}
	if _, err := svc.AdminHandle(context.Background(), empty, "status", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin call with empty instance: %v", err)
	}
	a2 := a
	a2.InstanceID = "inst-2"
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k1", Text: "inst1 note"})
	out1, err := svc.AdminHandle(context.Background(), a, "knowledge", nil)
	if err != nil || !strings.Contains(string(out1), "inst1 note") {
		t.Fatalf("admin inst-1 knowledge: %v %s", err, out1)
	}
	out2, err := svc.AdminHandle(context.Background(), a2, "knowledge", nil)
	if err != nil || strings.Contains(string(out2), "inst1 note") {
		t.Fatalf("admin inst-2 saw inst-1 data: %v %s", err, out2)
	}
	// Settings written by inst-1 are not inst-2 settings on the bus.
	if _, err := svc.HandleBus(context.Background(), a, SubjectSettingsPut,
		[]byte(`{"language":"en","version":0}`)); err != nil {
		t.Fatal(err)
	}
	got, err := svc.HandleBus(context.Background(), a2, SubjectSettingsGet, []byte(`{}`))
	if err != nil || strings.Contains(string(got), `"en"`) {
		t.Fatalf("inst-2 settings leaked from inst-1: %v %s", err, got)
	}
}

// Round 3 item 4: live policy prompt, status, stale/inconsistent export.
type promptCaptureModel struct {
	mu     sync.Mutex
	prompt string
}

func (m *promptCaptureModel) Chat(_ context.Context, system, _ string, _ []string) (ModelReply, error) {
	m.mu.Lock()
	m.prompt = system
	m.mu.Unlock()
	return ModelReply{Text: "ok", InputTokens: 10, OutputTokens: 5}, nil
}

func TestRound3LivePolicyPromptAndStatus(t *testing.T) {
	svc, a, _ := setup(t)
	model := &promptCaptureModel{}
	svc.model = model
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.prompt, "SAMPLE") {
		t.Fatalf("before export sample prompt expected: %q", model.prompt)
	}
	st, err := svc.Status(a)
	if err != nil || st["sample_prompt"] != true {
		t.Fatalf("status before export: %v %+v", err, st)
	}
	live := Policy{Rules: "owner live rules", LearningGuide: "learn guide",
		ReviewGuide: "review guide", Version: 16}
	live.ExportHash = PolicyExportHash(live)
	out, err := svc.ApplyLivePolicyExport(a, live,
		testConfirmer.Mint(a, "policy.live-export", PolicyExportConfirmArgs(live)))
	if err != nil || out.Sample || out.ExportHash != live.ExportHash || len(out.History) != 1 {
		t.Fatalf("live export: %v %+v", err, out)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r2", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.prompt, "owner live rules") || strings.Contains(model.prompt, "SAMPLE") {
		t.Fatalf("live prompt must reach model: %q", model.prompt)
	}
	st, err = svc.Status(a)
	if err != nil || st["sample_prompt"] != false || st["policy_version"] != int64(16) ||
		st["policy_hash"] != live.ExportHash {
		t.Fatalf("status after export: %v %+v", err, st)
	}
	if hist, ok := st["policy_history"].([]PolicyExportRecord); !ok || len(hist) != 1 || hist[0].Version != 16 {
		t.Fatalf("status history: %+v", st["policy_history"])
	}
	// Stale export (same/older version) rejected.
	stale := Policy{Rules: "old rules", Version: 16}
	if _, err := svc.ApplyLivePolicyExport(a, stale,
		testConfirmer.Mint(a, "policy.live-export", PolicyExportConfirmArgs(stale))); !errors.Is(err, ErrVersion) {
		t.Fatalf("stale export: %v", err)
	}
	// Inconsistent hash rejected.
	bad := Policy{Rules: "new rules", Version: 17, ExportHash: "deadbeef"}
	if _, err := svc.ApplyLivePolicyExport(a, bad,
		testConfirmer.Mint(a, "policy.live-export", PolicyExportConfirmArgs(bad))); err == nil {
		t.Fatal("hash-mismatched export must be rejected")
	}
	// Newer consistent export applies and extends history.
	next := Policy{Rules: "owner live rules v17", Version: 17}
	out, err = svc.ApplyLivePolicyExport(a, next,
		testConfirmer.Mint(a, "policy.live-export", PolicyExportConfirmArgs(next)))
	if err != nil || len(out.History) != 2 || out.History[1].Version != 17 {
		t.Fatalf("newer export: %v %+v", err, out)
	}
}

// Round 3 item 5: overflow in legs, cost, token sums; no negative usage.
func TestRound3Overflow(t *testing.T) {
	svc, _, b := setup(t)
	p := Project{ProjectID: "proj-b", Plan: "free"}
	res, err := svc.quota.Reserve(p, 1000, costMicroUSD(1000), 1000)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := svc.quota.Settle(res, math.MaxInt64, costMicroUSD(math.MaxInt64),
		map[string]int64{"download": math.MaxInt64, "deliver": math.MaxInt64})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Tokens < 0 || rep.CostMicroUSD < 0 || rep.TrafficBytes < 0 ||
		rep.RequestedBytes < 0 || rep.RequestedTokens < 0 || rep.RequestedCost < 0 {
		t.Fatalf("overflow wrapped negative: %+v", rep)
	}
	if !rep.Capped || rep.Tokens != 10000 || rep.TrafficBytes != 10<<20 {
		t.Fatalf("overflow settle must cap at plan cap: %+v", rep)
	}
	u := svc.quota.Usage(p)
	if u.TokensUsed < 0 || u.CostMicroUSD < 0 || u.TrafficTotal < 0 {
		t.Fatalf("negative usage recorded: %+v", u)
	}
	if costMicroUSD(math.MaxInt64) < 0 || costMicroUSD(math.MaxInt64/2+1) < 0 {
		t.Fatal("cost conversion overflowed negative")
	}
	// Reserve with overflowing estimates refused.
	if _, err := svc.quota.Reserve(p, math.MaxInt64, math.MaxInt64, math.MaxInt64); !errors.Is(err, ErrQuota) {
		t.Fatalf("overflow reserve: %v", err)
	}
	// Chat with MaxInt64 download bytes refused, nothing counted.
	if _, err := svc.Chat(context.Background(), b, ChatRequest{
		RequestID: "r", Text: "hi", DownloadBytes: math.MaxInt64}); err == nil {
		t.Fatal("overflow download_bytes must be refused")
	}
	// Model reporting overflowing token sum caps, never negative.
	svc2, a2, _ := setup(t)
	svc2.model = &overflowModel{}
	reply, err := svc2.Chat(context.Background(), a2, ChatRequest{RequestID: "r", Text: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	u2, _ := svc2.Usage(a2)
	if u2.TokensUsed < 0 || u2.CostMicroUSD < 0 || reply.UsageID == "" {
		t.Fatalf("model token overflow: %+v", u2)
	}
}

type overflowModel struct{}

func (overflowModel) Chat(_ context.Context, _, _ string, _ []string) (ModelReply, error) {
	return ModelReply{Text: "ok", InputTokens: math.MaxInt64, OutputTokens: math.MaxInt64}, nil
}

// Round 3 item 6: provider URL/kind change after intermediate update.
func TestRound3ProviderTwoStepURLChange(t *testing.T) {
	svc, a, _ := setup(t)
	out, err := svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "chat",
		BaseURL: "https://one.invalid", Model: "m"}, "fake-key-1")
	if err != nil || !out.HasKey {
		t.Fatalf("provider with key: %v %+v", err, out)
	}
	// Intermediate same-URL no-key update: key carries, has_key stays.
	out, err = svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "chat",
		BaseURL: "https://one.invalid", Model: "m2"}, "")
	if err != nil || !out.HasKey {
		t.Fatalf("intermediate update lost has_key: %v %+v", err, out)
	}
	// URL change without re-entering key now refused; sealed key does
	// not move to the new address.
	if _, err := svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "chat",
		BaseURL: "https://evil.invalid", Model: "m2"}, ""); err == nil {
		t.Fatal("two-step URL change without key must be refused")
	}
	if _, err := svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "image",
		BaseURL: "https://one.invalid", Model: "m2"}, ""); err == nil {
		t.Fatal("kind change without key must be refused")
	}
	list := svc.providers.ListProviders(a)
	if len(list) != 1 || list[0].BaseURL != "https://one.invalid" || !list[0].HasKey {
		t.Fatalf("sealed key moved or lost: %+v", list)
	}
	// With re-entered key the change is allowed.
	out, err = svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "chat",
		BaseURL: "https://two.invalid", Model: "m2"}, "fake-key-2")
	if err != nil || !out.HasKey || out.BaseURL != "https://two.invalid" {
		t.Fatalf("URL change with key: %v %+v", err, out)
	}
}

// Round 3 item 7: personal name/address gate, shared rewrite gate.
func TestRound3SharedGateAndRewrite(t *testing.T) {
	svc, a, b := setup(t)
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k1",
		Text: "customer Ali Rezaei lives in Tehran street 12"})
	rec, _ := svc.store.GetRecord(a, "knowledge", "k1")
	if err := svc.PromoteShared(a, "k1",
		testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
		testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec))); err == nil {
		t.Fatal("name/address personal data must not be shared")
	}
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 0 {
		t.Fatalf("personal knowledge leaked: %v", got)
	}
	// Promote a clean record, then plain rewrite must not un-share it.
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k2", Text: "public note"})
	rec2, _ := svc.store.GetRecord(a, "knowledge", "k2")
	if err := svc.PromoteShared(a, "k2",
		testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec2)),
		testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec2))); err != nil {
		t.Fatal(err)
	}
	if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k2",
		Text: "changed silently"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("shared rewrite without confirmation/audit: %v", err)
	}
	got := svc.store.ListRecords(b, "knowledge")
	if len(got) != 1 || got[0].Text != "public note" || !got[0].Shared {
		t.Fatalf("shared record silently changed/unshared: %v", got)
	}
	// Gated update with proofs + audit works and stays shared.
	updated := Record{ProjectID: "proj-a", InstanceID: "inst-1", Kind: "knowledge", ID: "k2", Text: "public note v2"}
	if err := svc.UpdateSharedRecord(a, updated,
		testConfirmer.Mint(a, "knowledge.share.update", SharedConfirmArgs(updated)),
		testConfirmer.Mint(a, "knowledge.share.update.consent", SharedConfirmArgs(updated))); err != nil {
		t.Fatal(err)
	}
	got = svc.store.ListRecords(b, "knowledge")
	if len(got) != 1 || got[0].Text != "public note v2" {
		t.Fatalf("gated shared update: %v", got)
	}
	// Gated unshare works; afterwards B no longer sees it.
	cur, _ := svc.store.GetRecord(a, "knowledge", "k2")
	if err := svc.UnshareRecord(a, "k2",
		testConfirmer.Mint(a, "knowledge.unshare", SharedConfirmArgs(cur)),
		testConfirmer.Mint(a, "knowledge.unshare.consent", SharedConfirmArgs(cur))); err != nil {
		t.Fatal(err)
	}
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 0 {
		t.Fatalf("unshared record still visible: %v", got)
	}
	audited := map[string]bool{}
	for _, e := range svc.AuditList(a) {
		if e.Result == "ok" {
			audited[e.Action] = true
		}
	}
	if !audited["knowledge.share.update"] || !audited["knowledge.unshare"] {
		t.Fatalf("shared update/unshare audit missing: %v", audited)
	}
}

// Round 3 item 8 (service side): re-register conflict explicit.
func TestRound3RegisterConfigConflict(t *testing.T) {
	svc := New(&FakeModel{}, nil)
	cfg := ProjectConfig{ProjectID: "proj-x", Owner: "o1", Plan: "free",
		Scopes: []string{ScopeChat}, Instances: []string{"inst-1"}}
	if err := svc.RegisterProjectConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterProjectConfig(cfg); err != nil {
		t.Fatalf("identical re-register must be idempotent: %v", err)
	}
	changed := cfg
	changed.Plan = "pro"
	if err := svc.RegisterProjectConfig(changed); !errors.Is(err, ErrVersion) {
		t.Fatalf("re-register different plan silently ignored: %v", err)
	}
	changed = cfg
	changed.Owner = "o2"
	if err := svc.RegisterProjectConfig(changed); !errors.Is(err, ErrVersion) {
		t.Fatalf("re-register different owner silently ignored: %v", err)
	}
	changed = cfg
	changed.Instances = []string{"inst-2"}
	if err := svc.RegisterProjectConfig(changed); !errors.Is(err, ErrVersion) {
		t.Fatalf("re-register different instances silently ignored: %v", err)
	}
	if _, err := ParseProjectConfigs([]byte(
		`[{"project_id":"y","owner":"o","plan":"free","scopes":["nil.chat"]}]`)); err == nil {
		t.Fatal("config without instances must be rejected")
	}
}

// Round 3 item 9: concurrent token claim one winner; redelivery not resent.
func TestRound3TelegramAtomicTokenAndRedelivery(t *testing.T) {
	svc, a, b := setup(t)
	sim := NewTelegramSimulator(svc)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	ids := []Identity{a, b}
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = sim.RegisterBot(ids[i], "fake-shared-token")
		}(i)
	}
	wg.Wait()
	winners := 0
	for _, err := range errs {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("concurrent same-token registrations winners=%d, want 1 (errs=%v)", winners, errs)
	}
	winner := a
	if errs[0] != nil {
		winner = b
	}
	out1, err := sim.HandleMessage(context.Background(), winner, "100", "salam", "", false)
	if err != nil {
		t.Fatal(err)
	}
	sentAfterFirst := len(sim.Sent)
	out2, err := sim.HandleMessage(context.Background(), winner, "100", "salam", "", false)
	if err != nil || out2 != out1 {
		t.Fatalf("redelivery reply: %q vs %q err=%v", out2, out1, err)
	}
	if len(sim.Sent) != sentAfterFirst {
		t.Fatalf("redelivery re-sent: Sent %d -> %d", sentAfterFirst, len(sim.Sent))
	}
}

// Round 3 migration: project+instance RLS with WITH CHECK.
func TestRound3MigrationInstanceRLS(t *testing.T) {
	raw, err := os.ReadFile("migrations/0003_nil_round3.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	for _, table := range []string{"nil_records", "nil_settings", "nil_audit",
		"nil_providers", "nil_crm", "nil_jobs", "nil_idempotency", "nil_telegram_bots"} {
		if !strings.Contains(sql, "ON "+table) {
			t.Fatalf("round3 migration missing policy for %s", table)
		}
	}
	if strings.Count(sql, "nil.instance_id") < 8 {
		t.Fatal("round3 RLS must bind instance")
	}
	if strings.Count(sql, "WITH CHECK") < 14 {
		t.Fatal("round3 RLS must have explicit WITH CHECK on every policy")
	}
}
