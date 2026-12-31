package nilagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// NIL-P1-01: change/sensitive tools never run from Chat without a
// one-time signed external proof; with the proof they run once.
func TestRound2ChatToolConfirmationGate(t *testing.T) {
	svc, a, _ := setup(t)
	ran := 0
	tool := Tool{Name: "proj_sensitive", Description: "fake", Schema: map[string]string{}, ImplID: "proj.sensitive", ImplVersion: "1",
		CostClass: CostFree, Risk: RiskSensitive, Timeout: time.Second, MaxOutput: 100,
		Run: func(context.Context, map[string]string) (string, error) { ran++; return "ok", nil }}
	if err := svc.RegisterToolImplementation(tool); err != nil {
		t.Fatal(err)
	}
	un, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi", ToolName: "proj_sensitive"}); !errors.Is(err, ErrConfirm) {
		t.Fatalf("sensitive manifest tool from Chat without proof: %v", err)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi", ToolName: "reminder_create",
		ToolArgs: map[string]string{"text": "x", "at": "1"}}); !errors.Is(err, ErrConfirm) {
		t.Fatalf("general change tool from Chat without proof: %v", err)
	}
	if ran != 0 {
		t.Fatalf("tool ran %d times without proof", ran)
	}
	proof := testConfirmer.Mint(a, "tool:proj_sensitive", ToolConfirmArgs(tool, nil, un.Hash))
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi",
		ToolName: "proj_sensitive", ConfirmProof: proof}); err != nil {
		t.Fatal(err)
	}
	if ran != 1 {
		t.Fatalf("tool ran %d times with proof, want 1", ran)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r2", Text: "hi",
		ToolName: "proj_sensitive", ConfirmProof: proof}); !errors.Is(err, ErrConfirm) {
		t.Fatalf("proof replay from Chat: %v", err)
	}
	// Bus contract path carries confirm_token the same way.
	out, err := svc.HandleBus(context.Background(), a, SubjectChat,
		[]byte(`{"request_id":"r3","text":"hi","tool":"reminder_create","tool_args":{"text":"x","at":"1"}}`))
	if !errors.Is(err, ErrConfirm) || out != nil {
		t.Fatalf("bus change tool without confirm_token: %v %s", err, out)
	}
}

// NIL-P1-02: never-list normalization across spellings and concepts.
func TestRound2NeverListNormalization(t *testing.T) {
	svc, a, _ := setup(t)
	names := []string{"api_key", "apiKey", "apikey", "api.key", "delete_all", "deleteAll",
		"grant_scope", "grantScope", "refund_money", "refundMoney", "withdraw_funds",
		"change_policy", "telegram_account", "add_owner", "access_grant", "shell_exec",
		"token_rotate", "admin_panel", "pricing_set", "deploy_now", "wallet_send"}
	for _, name := range names {
		if !isNever(name) {
			t.Fatalf("never concept not detected: %s", name)
		}
		if _, err := svc.PutManifest(a, Manifest{Tools: []Tool{
			{Name: name, CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 10},
		}}, ""); !errors.Is(err, ErrNeverList) {
			t.Fatalf("manifest never %s: %v", name, err)
		}
		if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", ToolName: name}); !errors.Is(err, ErrNeverList) {
			t.Fatalf("chat never %s: %v", name, err)
		}
		if _, err := svc.RunCommand(a, name, "", "", false); !errors.Is(err, ErrNeverList) {
			t.Fatalf("command never %s: %v", name, err)
		}
	}
	for _, okName := range []string{"fake_echo", "reminder_create", "memory_search", "web_search", "calculator"} {
		if isNever(okName) {
			t.Fatalf("general tool wrongly never-listed: %s", okName)
		}
	}
}

type slowModel struct {
	mu    sync.Mutex
	calls int
}

func (m *slowModel) Chat(_ context.Context, _, userText string, _ []string) (ModelReply, error) {
	m.mu.Lock()
	m.calls++
	m.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	return ModelReply{Text: "slow", InputTokens: 10, OutputTokens: 5}, nil
}

// NIL-P1-03: 10 concurrent same-key chats execute once, report once.
func TestRound2ConcurrentIdempotency(t *testing.T) {
	svc, a, _ := setup(t)
	slow := &slowModel{}
	svc.model = slow
	var wg sync.WaitGroup
	replies := make([]ChatReply, 10)
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			replies[i], errs[i] = svc.Chat(context.Background(), a,
				ChatRequest{RequestID: "r", IdempotencyKey: "same", Text: "hello"})
		}(i)
	}
	wg.Wait()
	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("concurrent %d: %v", i, errs[i])
		}
		if replies[i].UsageID != replies[0].UsageID {
			t.Fatalf("concurrent replies differ: %q vs %q", replies[i].UsageID, replies[0].UsageID)
		}
	}
	if slow.calls != 1 {
		t.Fatalf("model called %d times, want 1", slow.calls)
	}
	if got := len(svc.Outbox(a)); got != 1 {
		t.Fatalf("usage reports %d, want 1", got)
	}
}

// NIL-P1-04: instance isolation and project-scoped queue.
func TestRound2InstanceAndQueueIsolation(t *testing.T) {
	svc, a, b := setup(t)
	a1 := a
	a1.InstanceID = "inst-1"
	a2 := a
	a2.InstanceID = "inst-2"
	_ = svc.store.PutRecord(a1, Record{ProjectID: "proj-a", Kind: "memory", ID: "m1", Text: "inst1-secret"})
	if got := svc.store.ListRecords(a2, "memory"); len(got) != 0 {
		t.Fatalf("instance-2 saw instance-1 memory: %v", got)
	}
	if _, err := svc.store.GetRecord(a2, "memory", "m1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("instance guessed id leaked: %v", err)
	}
	if got := svc.store.ListRecords(a1, "memory"); len(got) != 1 {
		t.Fatalf("instance-1 must see own memory: %v", got)
	}
	jobA, createdA, err := svc.EnqueueJob(a, Job{ID: "job-1", Kind: "reminder", Payload: "a-secret"})
	if err != nil || !createdA {
		t.Fatalf("enqueue A: %v %v", err, createdA)
	}
	jobB, createdB, err := svc.EnqueueJob(b, Job{ID: "job-1", Kind: "reminder", Payload: "b-job"})
	if err != nil || !createdB || jobB.Payload != "b-job" || jobB.ProjectID != "proj-b" {
		t.Fatalf("project B got A job: %+v created=%v err=%v", jobB, createdB, err)
	}
	if jobA.Payload != "a-secret" {
		t.Fatalf("job A payload changed: %+v", jobA)
	}
	// Same project, other instance also gets its own job.
	_, createdA2, err := svc.EnqueueJob(a2, Job{ID: "job-1", Kind: "reminder", Payload: "a2"})
	if err != nil || !createdA2 {
		t.Fatalf("instance queue isolation: %v %v", err, createdA2)
	}
}

// NIL-P1-05: sample label is server-side only.
func TestRound2PolicySampleServerSide(t *testing.T) {
	svc, a, _ := setup(t)
	out, err := svc.HandleBus(context.Background(), a, SubjectPolicyPut,
		[]byte(`{"rules":"fake live","version":0,"sample":false}`))
	if err != nil {
		t.Fatal(err)
	}
	var pol Policy
	if err := json.Unmarshal(out, &pol); err != nil || !pol.Sample {
		t.Fatalf("customer sample=false must be forced sample: %v %+v", err, pol)
	}
	got, err := svc.HandleBus(context.Background(), a, SubjectPolicyGet, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &pol); err != nil || !pol.Sample {
		t.Fatalf("policy.get must stay sample: %+v", pol)
	}
	// Live only via gated owner export proof.
	live := Policy{Rules: "owner rules", LearningGuide: "g", ReviewGuide: "r", Version: 16}
	if _, err := svc.ApplyLivePolicyExport(a, live, ""); !errors.Is(err, ErrConfirm) {
		t.Fatalf("live export without proof: %v", err)
	}
	outPol, err := svc.ApplyLivePolicyExport(a, live, testConfirmer.Mint(a, "policy.live-export", PolicyExportConfirmArgs(live)))
	if err != nil || outPol.Sample {
		t.Fatalf("live export with proof: %v %+v", err, outPol)
	}
	if _, err := svc.store.PutPolicy(a, Policy{Rules: "overwrite", Version: outPol.Version}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("customer put must not overwrite live policy: %v", err)
	}
}

// NIL-P1-06: negative rejection and settle cap at plan cap with audit.
func TestRound2QuotaNegativeAndSettleCap(t *testing.T) {
	svc, _, b := setup(t)
	if _, err := svc.Chat(context.Background(), b, ChatRequest{RequestID: "r", Text: "hi", DownloadBytes: -5}); err == nil {
		t.Fatal("negative download_bytes must be rejected")
	}
	p := Project{ProjectID: "proj-b", Plan: "free"}
	if _, err := svc.quota.Reserve(p, -1, 0, 0); err == nil {
		t.Fatal("negative reserve must be rejected")
	}
	res, err := svc.quota.Reserve(p, 1000, costMicroUSD(1000), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.quota.Settle(res, 10, 10, map[string]int64{"download": -1}); err == nil {
		t.Fatal("negative traffic leg must be rejected")
	}
	rep, err := svc.quota.Settle(res, 50000, costMicroUSD(50000), map[string]int64{"download": 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Capped || rep.Tokens != 10000 || rep.CostMicroUSD > 100000 || rep.TrafficBytes > 10<<20 {
		t.Fatalf("settle must cap at plan cap: %+v", rep)
	}
	u := svc.quota.Usage(p)
	if u.TokensUsed != 10000 || u.CostMicroUSD > 100000 || u.TrafficTotal > 10<<20 {
		t.Fatalf("usage above cap: %+v", u)
	}
}

// NIL-P1-07: no default seal key; has_key only from sealed record.
func TestRound2SealKeyAndHasKey(t *testing.T) {
	svc, a, _ := setup(t)
	noSeal := New(&FakeModel{}, nil)
	if _, err := noSeal.RegisterProject("proj-a", "o", "pro"); err != nil {
		t.Fatal(err)
	}
	if err := noSeal.RegisterProjectInstance("proj-a", "inst-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := noSeal.providers.PutProvider(a, Provider{Name: "p", Kind: "chat"}, "fake-key"); !errors.Is(err, ErrSealKey) {
		t.Fatalf("sealing without env seal key must fail: %v", err)
	}
	out, err := svc.providers.PutProvider(a, Provider{Name: "p2", Kind: "chat", HasKey: true}, "")
	if err != nil || out.HasKey {
		t.Fatalf("client has_key=true must be ignored: %v %+v", err, out)
	}
	out, err = svc.providers.PutProvider(a, Provider{Name: "p2", Kind: "chat"}, "fake-key-9")
	if err != nil || !out.HasKey {
		t.Fatalf("has_key from sealed record: %v %+v", err, out)
	}
	raw, _ := os.ReadFile("provider.go")
	if strings.Contains(string(raw), "local-fake-seal") {
		t.Fatal("default seal key still in source")
	}
}

// NIL-P1-08: sensitive command needs scope + signed proof; CRM needs
// registered identity with scope; chat audit after with cost/traffic.
func TestRound2SensitiveScopeCRMAndAudit(t *testing.T) {
	svc, a, _ := setup(t)
	noScope := Identity{ProjectID: "proj-a", Scopes: map[string]bool{}}
	proof := testConfirmer.Mint(noScope, "project.suspend", CommandConfirmArgs("project.suspend", ""))
	if _, err := svc.RunCommand(noScope, "project.suspend", "", proof, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("sensitive without scope: %v", err)
	}
	// Forged proof (other confirmer) rejected even with scope.
	other, _, err := NewExternalConfirmer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunCommand(a, "project.suspend", "", other.Mint(a, "project.suspend", CommandConfirmArgs("project.suspend", "")), false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("forged confirmation: %v", err)
	}
	if p, _ := svc.project(a); p.Suspended {
		t.Fatal("project suspended by forged/no-scope confirmation")
	}
	ghost := Identity{ProjectID: "ghost", Scopes: map[string]bool{ScopeCRM: true, ScopeAdmin: true}}
	if err := svc.CRMAdd(ghost, CRMRecord{CustomerID: "c1", Kind: "ticket"}); err == nil {
		t.Fatal("CRM write by unregistered identity must fail")
	}
	noCRMScope := Identity{ProjectID: "proj-a", Scopes: map[string]bool{ScopeChat: true}}
	if err := svc.CRMAdd(noCRMScope, CRMRecord{CustomerID: "c1", Kind: "ticket"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("CRM write without scope: %v", err)
	}
	// Manifest approval bool no longer exists: empty proof = unapproved.
	projTool := Tool{Name: "proj_tool", CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 10, ImplID: "proj.tool", ImplVersion: "1"}
	if err := svc.RegisterToolImplementation(projTool); err != nil {
		t.Fatal(err)
	}
	m, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{projTool}}, "true")
	if !errors.Is(err, ErrConfirm) || m.Approved {
		t.Fatalf("manifest bool-like proof must fail: %v %+v", err, m)
	}
	// Chat audit after execution carries cost and traffic; failed chat
	// has no ok entry.
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hello audit"}); err != nil {
		t.Fatal(err)
	}
	foundOK := false
	for _, e := range svc.AuditList(a) {
		if e.Action == "chat" && e.Result == "ok" && e.CostTokens > 0 && e.Traffic > 0 {
			foundOK = true
		}
	}
	if !foundOK {
		t.Fatal("chat ok audit with cost+traffic missing")
	}
	svc2, a2, _ := setup(t)
	svc2.model = &failModel{}
	if _, err := svc2.Chat(context.Background(), a2, ChatRequest{RequestID: "r", Text: "boom"}); err == nil {
		t.Fatal("failing model must error")
	}
	for _, e := range svc2.AuditList(a2) {
		if e.Action == "chat" && e.Result == "ok" {
			t.Fatalf("failed chat audited ok: %+v", e)
		}
	}
}

type failModel struct{}

func (failModel) Chat(context.Context, string, string, []string) (ModelReply, error) {
	return ModelReply{}, errors.New("model down")
}

// NIL-P1-09: shared promotion gate.
func TestRound2SharedPromotionGate(t *testing.T) {
	svc, a, b := setup(t)
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k1", Text: "public note", Shared: true})
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 0 {
		t.Fatalf("write flag alone shared knowledge: %v", got)
	}
	if err := svc.PromoteShared(a, "k1", "", ""); !errors.Is(err, ErrConfirm) {
		t.Fatalf("promotion without confirmation/consent: %v", err)
	}
	k1rec, _ := svc.store.GetRecord(a, "knowledge", "k1")
	if err := svc.PromoteShared(a, "k1", testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(k1rec)), ""); !errors.Is(err, ErrConfirm) {
		t.Fatalf("promotion without origin consent: %v", err)
	}
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 0 {
		t.Fatalf("knowledge shared before gate passed: %v", got)
	}
	if err := svc.PromoteShared(a, "k1",
		testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(k1rec)),
		testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(k1rec))); err != nil {
		t.Fatal(err)
	}
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 1 {
		t.Fatalf("promoted knowledge must be shared: %v", got)
	}
	audited := false
	for _, e := range svc.AuditList(a) {
		if e.Action == "knowledge.share" && e.Result == "ok" {
			audited = true
		}
	}
	if !audited {
		t.Fatal("shared promotion audit missing")
	}
	// Personal data gate.
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k2", Text: "mail me at x@example.com"})
	k2rec, _ := svc.store.GetRecord(a, "knowledge", "k2")
	if err := svc.PromoteShared(a, "k2",
		testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(k2rec)),
		testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(k2rec))); err == nil {
		t.Fatal("personal data promotion must be rejected")
	}
	if got := svc.store.ListRecords(b, "knowledge"); len(got) != 1 {
		t.Fatalf("personal knowledge leaked: %v", got)
	}
}

// NIL-P1-10 (service side): project registry config + admin scope.
func TestRound2ProjectRegistryConfigAndAdminScope(t *testing.T) {
	cfgs, err := ParseProjectConfigs([]byte(`[
		{"project_id":"creatorbot","owner":"o1","plan":"pro","scopes":["nil.chat","nil.read"],"instances":["main"]},
		{"project_id":"proj-b","owner":"o2","plan":"free","scopes":["nil.chat","nil.read","nil.crm"],"instances":["inst-1","inst-2"]}
	]`))
	if err != nil || len(cfgs) != 2 {
		t.Fatalf("registry config: %v %+v", err, cfgs)
	}
	if _, err := ParseProjectConfigs([]byte(`[{"project_id":"x","owner":"o","plan":"free","scopes":["nil.admin"],"instances":["main"]}]`)); err == nil {
		t.Fatal("admin scope in consumer registration must be rejected")
	}
	svc := New(&FakeModel{}, nil)
	for _, c := range cfgs {
		if err := svc.RegisterProjectConfig(c); err != nil {
			t.Fatal(err)
		}
	}
	bID := Identity{ProjectID: "proj-b", InstanceID: "inst-1", Scopes: map[string]bool{ScopeChat: true, ScopeRead: true}}
	if _, err := svc.HandleBus(context.Background(), bID, SubjectChat,
		[]byte(`{"request_id":"r","text":"hi from b"}`)); err != nil {
		t.Fatalf("second project contract chat: %v", err)
	}
	// Admin target only from signed nil.admin:<project> scope.
	if _, err := AdminProjectFromScopes(map[string]bool{}, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin without project scope: %v", err)
	}
	got, err := AdminProjectFromScopes(map[string]bool{"nil.admin:proj-b": true}, "")
	if err != nil || got != "proj-b" {
		t.Fatalf("admin project scope: %q %v", got, err)
	}
	if _, err := AdminProjectFromScopes(map[string]bool{"nil.admin:proj-b": true}, "creatorbot"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin scope for b must not target creatorbot: %v", err)
	}
}

// P2 telegram: token uniqueness + message-id idempotency.
func TestRound2TelegramTokenAndMessageID(t *testing.T) {
	svc, a, b := setup(t)
	sim := NewTelegramSimulator(svc)
	if err := sim.RegisterBot(a, "fake-token-1"); err != nil {
		t.Fatal(err)
	}
	if err := sim.RegisterBot(b, "fake-token-1"); err == nil {
		t.Fatal("same bot token for two projects must be rejected")
	}
	if err := sim.RegisterBot(b, "fake-token-2"); err != nil {
		t.Fatal(err)
	}
	model := svc.model.(*FakeModel)
	before := model.Calls
	if _, err := sim.HandleMessage(context.Background(), a, "100", "salam", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := sim.HandleMessage(context.Background(), a, "101", "salam", "", false); err != nil {
		t.Fatal(err)
	}
	if model.Calls != before+2 {
		t.Fatalf("repeated text with new message id lost: calls %d want %d", model.Calls, before+2)
	}
	if _, err := sim.HandleMessage(context.Background(), a, "101", "salam", "", false); err != nil {
		t.Fatal(err)
	}
	if model.Calls != before+2 {
		t.Fatalf("same message id redelivery re-executed: calls %d", model.Calls)
	}
	if _, err := sim.HandleMessage(context.Background(), a, "", "salam", "", false); err == nil {
		t.Fatal("message without id must be rejected")
	}
}

// P2 migration: every table exists with forced RLS.
func TestRound2MigrationCompleteRLS(t *testing.T) {
	var all strings.Builder
	for _, f := range []string{"migrations/0001_nil.sql", "migrations/0002_nil_round2.sql", "migrations/0003_nil_round3.sql"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	sql := all.String()
	tables := []string{"nil_projects", "nil_records", "nil_settings", "nil_policy",
		"nil_usage_outbox", "nil_audit", "nil_providers", "nil_manifests", "nil_crm",
		"nil_jobs", "nil_idempotency", "nil_usage", "nil_telegram_bots", "nil_confirmations_used"}
	for _, table := range tables {
		if !strings.Contains(sql, "CREATE TABLE "+table) {
			t.Fatalf("migration missing table %s", table)
		}
		if !strings.Contains(sql, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY") {
			t.Fatalf("migration missing forced RLS on %s", table)
		}
	}
}

// Unregistered identity reaches no contract subject, even reads/writes
// that only checked scope before round 2.
func TestRound2GhostIdentityContractRejected(t *testing.T) {
	svc, _, _ := setup(t)
	ghost := Identity{ProjectID: "ghost", Scopes: map[string]bool{
		ScopeChat: true, ScopeRead: true, ScopePolicy: true, ScopeSettings: true}}
	for _, subj := range ContractSubjects {
		if _, err := svc.HandleBus(context.Background(), ghost, subj,
			[]byte(`{"request_id":"r","text":"hi","version":0}`)); err == nil {
			t.Fatalf("ghost identity accepted on %s", subj)
		}
	}
}
