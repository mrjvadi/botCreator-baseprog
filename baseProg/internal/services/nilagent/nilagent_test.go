package nilagent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var testConfirmer *ExternalConfirmer

func setup(t *testing.T) (*Service, Identity, Identity) {
	t.Helper()
	seal := make([]byte, 32)
	for i := range seal {
		seal[i] = byte(i + 1)
	}
	svc := New(&FakeModel{}, seal)
	confirmer, pub, err := NewExternalConfirmer()
	if err != nil {
		t.Fatal(err)
	}
	testConfirmer = confirmer
	svc.SetConfirmationVerifier(pub)
	if _, err := svc.RegisterProject("proj-a", "owner-a", "pro"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterProject("proj-b", "owner-b", "free"); err != nil {
		t.Fatal(err)
	}
	for _, proj := range []string{"proj-a", "proj-b"} {
		for _, inst := range []string{"inst-1", "inst-2"} {
			if err := svc.RegisterProjectInstance(proj, inst); err != nil {
				t.Fatal(err)
			}
		}
	}
	all := map[string]bool{ScopeChat: true, ScopeRead: true, ScopePolicy: true, ScopeSettings: true, ScopeAdmin: true, ScopeCRM: true}
	return svc, Identity{ProjectID: "proj-a", InstanceID: "inst-1", Role: "admin", Scopes: all}, Identity{ProjectID: "proj-b", InstanceID: "inst-1", Role: "admin", Scopes: all}
}

func TestChatAndIdempotencyNoDoubleCount(t *testing.T) {
	svc, a, _ := setup(t)
	req := ChatRequest{RequestID: "r1", IdempotencyKey: "k1", Text: "hello"}
	r1, err := svc.Chat(context.Background(), a, req)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := svc.Chat(context.Background(), a, req)
	if err != nil || r1.UsageID != r2.UsageID {
		t.Fatalf("retry must return same usage id: %v %q %q", err, r1.UsageID, r2.UsageID)
	}
	if got := len(svc.Outbox(a)); got != 1 {
		t.Fatalf("usage counted %d times, want 1", got)
	}
	if !r1.Shadow || r1.TrafficByLeg["deliver"] == 0 {
		t.Fatalf("shadow metering + traffic legs required: %+v", r1)
	}
}

func TestTwoProjectIsolationMemoryKnowledgeCRM(t *testing.T) {
	svc, a, b := setup(t)
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "memory", ID: "m1", Text: "secret-a"})
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k1", Text: "private-a"})
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k2", Text: "shared public note"})
	k2rec, _ := svc.store.GetRecord(a, "knowledge", "k2")
	if err := svc.PromoteShared(a, "k2",
		testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(k2rec)),
		testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(k2rec))); err != nil {
		t.Fatal(err)
	}
	_ = svc.store.PutRecord(a, Record{ProjectID: "proj-a", Kind: "knowledge", ID: "k3", Text: "legacy", Quarantine: true})
	if got := svc.store.ListRecords(b, "memory"); len(got) != 0 {
		t.Fatalf("project B saw A memory: %v", got)
	}
	kb := svc.store.ListRecords(b, "knowledge")
	if len(kb) != 1 || kb[0].ID != "k2" {
		t.Fatalf("B must see only shared non-quarantined knowledge: %v", kb)
	}
	if _, err := svc.store.GetRecord(b, "memory", "m1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("guessed id must not leak: %v", err)
	}
	if err := svc.store.PutRecord(b, Record{ProjectID: "proj-a", Kind: "memory", ID: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-project write must be forbidden: %v", err)
	}
	_ = svc.CRMAdd(a, CRMRecord{CustomerID: "c1", Kind: "ticket", Text: "fake"})
	if got := svc.CRMList(b, "c1"); len(got) != 0 {
		t.Fatalf("CRM leaked across projects: %v", got)
	}
	ua, _ := svc.Usage(a)
	ub, _ := svc.Usage(b)
	if ua.ProjectID == ub.ProjectID {
		t.Fatal("usage must be per project")
	}
}

func TestScopeAndBodyIdentityForgeryRejected(t *testing.T) {
	svc, a, _ := setup(t)
	noScope := Identity{ProjectID: "proj-a", Scopes: map[string]bool{}}
	if _, err := svc.HandleBus(context.Background(), noScope, SubjectChat,
		[]byte(`{"request_id":"r","text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("missing scope must be forbidden: %v", err)
	}
	for _, body := range []string{
		`{"request_id":"r","text":"hi","project_id":"proj-b"}`,
		`{"request_id":"r","text":"hi","owner":123}`,
		`{"request_id":"r","text":"hi","user_id":"x"}`,
	} {
		if _, err := svc.HandleBus(context.Background(), a, SubjectChat, []byte(body)); !errors.Is(err, ErrBodyIdentity) {
			t.Fatalf("body identity must be rejected: %s -> %v", body, err)
		}
	}
	// Settings/policy put with forged project also rejected.
	if _, err := svc.HandleBus(context.Background(), a, SubjectSettingsPut,
		[]byte(`{"project_id":"proj-b","version":0}`)); !errors.Is(err, ErrBodyIdentity) {
		t.Fatalf("settings body identity: %v", err)
	}
}

func TestBusContractSubjects(t *testing.T) {
	svc, a, _ := setup(t)
	out, err := svc.HandleBus(context.Background(), a, SubjectChat,
		[]byte(`{"request_id":"r1","idempotency_key":"k","text":"hi","tool":"fake_echo","tool_args":{"text":"yo"}}`))
	if err != nil {
		t.Fatal(err)
	}
	var reply ChatReply
	if err := json.Unmarshal(out, &reply); err != nil || len(reply.ToolsUsed) != 1 {
		t.Fatalf("contract chat reply: %v %+v", err, reply)
	}
	for _, subj := range []string{SubjectStatus, SubjectUsage, SubjectPolicyGet, SubjectSettingsGet} {
		if _, err := svc.HandleBus(context.Background(), a, subj, []byte(`{}`)); err != nil {
			t.Fatalf("%s: %v", subj, err)
		}
	}
	if _, err := svc.HandleBus(context.Background(), a, "svc.v1.nil.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unknown subject must be rejected")
	}
	// Policy sample label until live export.
	pol := svc.store.GetPolicy(a)
	if !pol.Sample {
		t.Fatal("policy must stay sample-labelled until versioned live export")
	}
}

func TestQuotaZeroClosedUnknownPlanAndReserve(t *testing.T) {
	svc, _, _ := setup(t)
	if _, err := svc.RegisterProject("proj-x", "o", "no-such-plan"); !errors.Is(err, ErrUnknownPlan) {
		t.Fatalf("unknown plan: %v", err)
	}
	if _, err := svc.RegisterProject("proj-closed", "o", "closed"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterProjectInstance("proj-closed", "inst-1"); err != nil {
		t.Fatal(err)
	}
	closed := Identity{ProjectID: "proj-closed", InstanceID: "inst-1", Scopes: map[string]bool{ScopeChat: true}}
	if _, err := svc.Chat(context.Background(), closed, ChatRequest{RequestID: "r", Text: "hi"}); !errors.Is(err, ErrQuota) {
		t.Fatalf("0 quota means closed, not unlimited: %v", err)
	}
	// Atomic reserve: second concurrent reservation over cap fails.
	p := Project{ProjectID: "proj-b", Plan: "free"}
	r1, err := svc.quota.Reserve(p, 9000, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.quota.Reserve(p, 9000, 0, 0); !errors.Is(err, ErrQuota) {
		t.Fatalf("double-spend of one balance must fail: %v", err)
	}
	rep, err := svc.quota.Settle(r1, 100, costMicroUSD(100), map[string]int64{"download": 10, "deliver": 5})
	if err != nil || rep.Source != "baseprog" || rep.ReportID == "" || rep.TrafficBytes != 15 {
		t.Fatalf("settle + shadow report: %v %+v", err, rep)
	}
	rep2, _ := svc.quota.Settle(r1, 100, 0, nil)
	if rep2.ReportID != "" {
		t.Fatal("double settle must be a no-op")
	}
}

func TestSealedProviderKeyWriteOnly(t *testing.T) {
	svc, a, b := setup(t)
	out, err := svc.AdminHandle(context.Background(), a, "providers.put",
		[]byte(`{"provider":{"name":"p1","kind":"chat","base_url":"https://example.invalid","model":"m"},"api_key":"fake-key-123"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "fake-key-123") || !strings.Contains(string(out), `"has_key":true`) {
		t.Fatalf("key must never be returned, only has_key: %s", out)
	}
	list, _ := svc.AdminHandle(context.Background(), a, "providers.list", nil)
	if strings.Contains(string(list), "fake-key") {
		t.Fatalf("provider list leaked key: %s", list)
	}
	if got := svc.providers.ListProviders(b); len(got) != 0 {
		t.Fatal("provider leaked to other project")
	}
	// Changing URL without re-entering key is refused.
	if _, err := svc.providers.PutProvider(a, Provider{Name: "p1", Kind: "chat",
		BaseURL: "https://evil.invalid"}, ""); err == nil {
		t.Fatal("url change with sealed key must require re-entering key")
	}
}

func TestNeverListCatalogAndConfirmation(t *testing.T) {
	svc, a, _ := setup(t)
	for _, name := range []string{"refund", "deploy", "grant-scope", "money"} {
		if _, err := svc.RunCommand(a, name, "", "", false); !errors.Is(err, ErrNeverList) {
			t.Fatalf("never-list %s: %v", name, err)
		}
		if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", ToolName: name}); !errors.Is(err, ErrNeverList) {
			t.Fatalf("never-list tool %s: %v", name, err)
		}
	}
	if _, err := svc.PutManifest(a, Manifest{Tools: []Tool{
		{Name: "refund", CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 10},
	}}, ""); !errors.Is(err, ErrNeverList) {
		t.Fatalf("manifest never-list: %v", err)
	}
	// Change command: external signed proof, one-time, replay fails.
	if _, err := svc.RunCommand(a, "settings.toggle_tool", "fake_echo", "", false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("change without external proof: %v", err)
	}
	proof := testConfirmer.Mint(a, "settings.toggle_tool", CommandConfirmArgs("settings.toggle_tool", "fake_echo"))
	if _, err := svc.RunCommand(a, "settings.toggle_tool", "fake_echo", proof, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunCommand(a, "settings.toggle_tool", "fake_echo", proof, false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("confirmation replay must fail: %v", err)
	}
	// Sensitive: external proof only, never in group, scope required.
	if _, err := svc.RunCommand(a, "project.suspend", "", "", false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("sensitive without external proof: %v", err)
	}
	sproof := testConfirmer.Mint(a, "project.suspend", CommandConfirmArgs("project.suspend", ""))
	if _, err := svc.RunCommand(a, "project.suspend", "", sproof, true); !errors.Is(err, ErrConfirm) {
		t.Fatalf("sensitive in group: %v", err)
	}
	// Audit recorded commands and rejections.
	if len(svc.AuditList(a)) == 0 {
		t.Fatal("audit must record commands and rejections")
	}
}

func TestAuditUnavailableFailClosed(t *testing.T) {
	svc, a, _ := setup(t)
	svc.audit.fail = true
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", Text: "hi"}); !errors.Is(err, ErrAudit) {
		t.Fatalf("no audit = no action: %v", err)
	}
}

func TestFakeToolExampleAndManifestTool(t *testing.T) {
	svc, a, b := setup(t)
	reply, err := svc.Chat(context.Background(), a, ChatRequest{
		RequestID: "r", Text: "hi", ToolName: "fake_echo", ToolArgs: map[string]string{"text": "yo"}})
	if err != nil || len(reply.ToolsUsed) != 1 {
		t.Fatalf("fake example tool: %v %+v", err, reply)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{
		RequestID: "r", ToolName: "fake_echo", ToolArgs: map[string]string{"evil": "x"}}); err == nil {
		t.Fatal("closed schema must reject unknown params")
	}
	// Project-specific tool via approved manifest; invisible to B.
	tool := Tool{Name: "proj_tool", Description: "fake project tool", ImplID: "proj.tool", ImplVersion: "1",
		Schema: map[string]string{}, CostClass: CostFree, Risk: RiskRead,
		Timeout: time.Second, MaxOutput: 100,
		Run: func(context.Context, map[string]string) (string, error) { return "ok", nil }}
	if err := svc.RegisterToolImplementation(tool); err != nil {
		t.Fatal(err)
	}
	unapproved, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}}, "")
	if err != nil || unapproved.Hash == "" || unapproved.Approved {
		t.Fatalf("manifest without proof must stay unapproved: %v %+v", err, unapproved)
	}
	m, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{tool}},
		testConfirmer.Mint(a, "manifest.approve", unapproved.Hash))
	if err != nil || m.Hash == "" || !m.Approved {
		t.Fatalf("manifest: %v %+v", err, m)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", ToolName: "proj_tool"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Chat(context.Background(), b, ChatRequest{RequestID: "r", ToolName: "proj_tool"}); err == nil {
		t.Fatal("project tool leaked to another project")
	}
}

func TestTelegramSimulatorAndMonitoringShadow(t *testing.T) {
	svc, a, b := setup(t)
	sim := NewTelegramSimulator(svc)
	if err := sim.RegisterBot(a, "fake-bot-token-a"); err != nil {
		t.Fatal(err)
	}
	out, err := sim.HandleMessage(context.Background(), a, "1", "salam", "", false)
	if err != nil || !strings.HasPrefix(out, "[proj-a]") {
		t.Fatalf("telegram simulator: %q %v", out, err)
	}
	if _, err := sim.HandleMessage(context.Background(), b, "1", "salam", "", false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("project without own bot token must be refused: %v", err)
	}
	if _, err := sim.HandleMessage(context.Background(), a, "2", "/cmd refund", "", false); !errors.Is(err, ErrNeverList) {
		t.Fatalf("telegram never-list command: %v", err)
	}
	rep, err := svc.DailyShadowReport(a)
	if err != nil || !strings.Contains(rep, "unknown") {
		t.Fatalf("monitor unknown must be explicit: %q %v", rep, err)
	}
	svc.RegisterMonitor(MonitorSource{ProjectID: "proj-a", Read: func() (string, []string, time.Time, bool) {
		return "ok", []string{"e1"}, time.Now(), true
	}})
	rep, _ = svc.DailyShadowReport(a)
	if !strings.Contains(rep, "shadow") || !strings.Contains(rep, "errors: 1") {
		t.Fatalf("daily shadow report: %q", rep)
	}
}

func TestQueueIdempotentAndSettingsVersion(t *testing.T) {
	svc, a, _ := setup(t)
	_, created1, _ := svc.EnqueueJob(a, Job{ID: "job-1", Kind: "reminder"})
	_, created2, _ := svc.EnqueueJob(a, Job{ID: "job-1", Kind: "reminder"})
	if !created1 || created2 {
		t.Fatal("durable queue must dedup by job id")
	}
	st := svc.store.GetSettings(a)
	st.Language = "en"
	out, err := svc.store.PutSettings(a, st)
	if err != nil || out.Version != 1 {
		t.Fatalf("settings put: %v %+v", err, out)
	}
	if _, err := svc.store.PutSettings(a, st); !errors.Is(err, ErrVersion) {
		t.Fatalf("stale settings version must conflict: %v", err)
	}
	// Delegation carries no Owner body field.
	raw, _ := json.Marshal(NilopsRequest{Action: "status", Delegation: Delegation{Owner: "o", ProjectID: "proj-a"}})
	if strings.Contains(string(raw), `"owner":`) && !strings.Contains(string(raw), "delegation") {
		t.Fatal("nilops identity must be delegation, not body owner")
	}
}
