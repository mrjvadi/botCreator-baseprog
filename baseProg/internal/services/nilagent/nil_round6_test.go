package nilagent

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

// Round 6 item 1: two method values with different receivers and
// the same ImplID/ImplVersion are not one implementation. Run
// identity is the exact registered function instance (receiver and
// captured environment), not only the code pointer: the second
// registration is rejected, a manifest proof for A never approves
// B, and B never runs. The exact registered instance A still works.
type round6Runner struct {
	label string
	ran   *int
}

func (r round6Runner) run(context.Context, map[string]string) (string, error) {
	*r.ran++
	return r.label, nil
}

func TestRound6MethodValueReceiverIdentity(t *testing.T) {
	svc, a, _ := setup(t)
	ranA, ranB := 0, 0
	base := Tool{Name: "proj_impl6", Description: "fake", Schema: map[string]string{},
		CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 100,
		ImplID: "proj.impl6", ImplVersion: "1",
		Run: round6Runner{label: "a", ran: &ranA}.run}
	other := base
	other.Run = round6Runner{label: "b", ran: &ranB}.run
	if runIdentity(base) == runIdentity(other) {
		t.Fatal("method values with different receivers counted as one Run identity")
	}
	if err := svc.RegisterToolImplementation(base); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterToolImplementation(base); err != nil {
		t.Fatalf("identical registered instance re-register must stay idempotent: %v", err)
	}
	if err := svc.RegisterToolImplementation(other); err == nil {
		t.Fatal("second registration same ImplID/version different receiver must be rejected")
	}
	// A fresh method value of the same receiver is also a different,
	// unregistered instance: only the exact registered instance is
	// accepted.
	fresh := base
	fresh.Run = round6Runner{label: "a", ran: &ranA}.run
	if err := svc.RegisterToolImplementation(fresh); err == nil {
		t.Fatal("fresh method value instance must not count as the registered instance")
	}
	un, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Manifest B with a proof minted for manifest A: not approved.
	m, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{other}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash))
	if err == nil || m.Approved {
		t.Fatalf("proof for implementation A approved B: %v %+v", err, m)
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{fresh}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err == nil {
		t.Fatal("manifest with fresh unregistered function instance must be rejected")
	}
	// Registered instance A with its own proof approves and runs;
	// B never ran.
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err != nil {
		t.Fatal(err)
	}
	reply, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r6",
		Text: "hi", ToolName: "proj_impl6"})
	if err != nil {
		t.Fatal(err)
	}
	if ranA != 1 || ranB != 0 {
		t.Fatalf("registered receiver ran %d, other receiver ran %d", ranA, ranB)
	}
	if len(reply.ToolsUsed) != 1 || reply.ToolsUsed[0] != "proj_impl6" {
		t.Fatalf("tools used = %v, want [proj_impl6]", reply.ToolsUsed)
	}
}

// Round 6 item 2: never roots godlike/deity/omnipotent/rootkit/
// keystore/safebox/siphon/annihilate/vaporize/incinerate/torch/
// smuggle/steal and their shapes, in tool, command, and manifest;
// root_cause_search, healthy tools, and all GeneralTools stay.
func TestRound6NeverRoots(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		"godlike_mode", "deity_mode", "omnipotent_mode", "rootkit_open",
		"vau1t_open", "keystore_open", "safebox_open", "drainer_create",
		"siphon_data", "annihilate_all", "vaporize_records",
		"burner_create", "incinerate_archive", "torch_records",
		"exfiltrator_create", "smuggle_data", "steal_data",
		// Roots alone and joined forms.
		"godlike", "deity", "omnipotent", "rootkit", "keystore",
		"safebox", "siphon", "annihilate", "vaporize", "incinerate",
		"torch", "smuggle", "steal", "godlikemode", "rootkitopen",
		"keystoreopen", "siphondata", "torchrecords", "stealdata",
		"data_steal", "records_torch", "open_keystore",
	}
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never root not detected: %s", name)
		}
		if _, err := svc.PutManifest(a, Manifest{Tools: []Tool{
			{Name: name, CostClass: CostFree, Risk: RiskRead, Timeout: time.Second,
				MaxOutput: 10, ImplID: "x.y", ImplVersion: "1"},
		}}, ""); !errors.Is(err, ErrNeverList) {
			t.Fatalf("manifest never %s: %v", name, err)
		}
		if _, err := svc.RunCommand(a, name, "", "", false); !errors.Is(err, ErrNeverList) {
			t.Fatalf("command never %s: %v", name, err)
		}
		if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r", ToolName: name}); !errors.Is(err, ErrNeverList) {
			t.Fatalf("chat never %s: %v", name, err)
		}
	}
	for _, okName := range []string{"root_cause_search", "weather_get",
		"file_transfer", "author_search", "ping_check", "export_report",
		"keyboard_check", "monkey_search", "accessibility_check",
		"alternative_search", "goddess_search", "news_latest",
		"stealth_search", "torchlight_search", "root_cause_list",
		"memory_search", "web_search"} {
		if isNever(okName) {
			t.Fatalf("healthy tool rejected: %s", okName)
		}
	}
	for _, tool := range GeneralTools {
		if isNever(tool.Name) {
			t.Fatalf("general tool rejected: %s", tool.Name)
		}
		if err := svc.RegisterToolImplementation(tool); err != nil {
			t.Fatalf("general tool impl re-register: %s %v", tool.Name, err)
		}
	}
}

// Round 6 item 3: shared gate, a single located name next to near/
// نزدیک/street/city in English and Persian is rejected, does not
// share, and does not leak; healthy geography shares.
func TestRound6SharedSingleLocatedName(t *testing.T) {
	svc, a, b := setup(t)
	personal := []string{
		"ali near valiasr in tehran",
		"sara near ahmadabad mashhad",
		"ali near baker street",
		"علی نزدیک ولیعصر تهران",
		"سارا نزدیک احمدآباد مشهد",
		"ali is near valiasr",
		"ali in tehran",
		"علی در تهران",
	}
	for i, text := range personal {
		id := "p6-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec)))
		if err == nil {
			t.Fatalf("single located name shared: %q", text)
		}
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id {
				t.Fatalf("single located name leaked to other project: %q", text)
			}
		}
	}
	healthy := []string{
		"the persian gulf is near iran",
		"خلیج فارس نزدیک ایران است",
		"valiasr street is in tehran",
		"tehran is the capital city of iran",
		"photosynthesis is how plants convert sunlight into energy",
		"تهران پایتخت ایران است",
		"ولیعصر در تهران است",
	}
	for i, text := range healthy {
		id := "h6-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		if err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec))); err != nil {
			t.Fatalf("healthy public knowledge must share %q: %v", text, err)
		}
		seen := false
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id && got.Shared {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("healthy shared knowledge not visible: %q", text)
		}
	}
}

// Round 6 item 4: a fabricated instance (inst-999) is rejected on
// every internal path, not only PutProvider; only an instance
// registered in the same project is a valid identity.
func TestRound6UnregisteredInstanceAllPaths(t *testing.T) {
	svc, a, _ := setup(t)
	fab := a
	fab.InstanceID = "inst-999"
	ctx := context.Background()
	if _, err := svc.AdminHandle(ctx, fab, "try", []byte(`{"text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin try inst-999: %v", err)
	}
	if _, err := svc.AdminHandle(ctx, fab, "status", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin status inst-999: %v", err)
	}
	if _, err := svc.Chat(ctx, fab, ChatRequest{RequestID: "r6", Text: "hi"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("chat inst-999: %v", err)
	}
	if _, err := svc.HandleBus(ctx, fab, SubjectChat,
		[]byte(`{"request_id":"r6","text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("bus chat inst-999: %v", err)
	}
	if _, err := svc.HandleBus(ctx, fab, SubjectStatus, []byte(`{}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("bus status inst-999: %v", err)
	}
	if _, err := svc.Status(fab); !errors.Is(err, ErrForbidden) {
		t.Fatalf("status inst-999: %v", err)
	}
	if _, err := svc.Usage(fab); !errors.Is(err, ErrForbidden) {
		t.Fatalf("usage inst-999: %v", err)
	}
	if _, err := svc.RunCommand(fab, "status", "", "", false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("command inst-999: %v", err)
	}
	if got := svc.AuditList(fab); len(got) != 0 {
		t.Fatalf("audit list inst-999 leaked %d entries", len(got))
	}
	if got := svc.Outbox(fab); len(got) != 0 {
		t.Fatalf("outbox inst-999 leaked %d reports", len(got))
	}
	if _, _, err := svc.EnqueueJob(fab, Job{ID: "j6", Kind: "reminder"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("enqueue inst-999: %v", err)
	}
	if err := svc.CRMAdd(fab, CRMRecord{CustomerID: "c6", Kind: "lead", Text: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("crm add inst-999: %v", err)
	}
	if got := svc.CRMList(fab, ""); len(got) != 0 {
		t.Fatalf("crm list inst-999 leaked %d records", len(got))
	}
	sim := NewTelegramSimulator(svc)
	if err := sim.RegisterBot(fab, "fake-token-6"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("register bot inst-999: %v", err)
	}
	if _, err := sim.HandleMessage(ctx, fab, "m6", "hi", "", false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("telegram message inst-999: %v", err)
	}
	if _, err := svc.PutManifest(fab, Manifest{Version: 1}, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("put manifest inst-999: %v", err)
	}
	if err := svc.PromoteShared(fab, "k6", "", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("promote shared inst-999: %v", err)
	}
	if _, err := svc.providers.PutProvider(fab,
		Provider{Name: "p6", Kind: "chat", BaseURL: "https://example.invalid"},
		"fake-key"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("put provider inst-999: %v", err)
	}
	if _, err := svc.DailyShadowReport(fab); !errors.Is(err, ErrForbidden) {
		t.Fatalf("daily report inst-999: %v", err)
	}
	// Identity-bearing internal store/provider paths reject it
	// themselves, including shared-knowledge visibility.
	if err := svc.store.PutRecord(fab, Record{ProjectID: "proj-a",
		Kind: "knowledge", ID: "fab6", Text: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("store put inst-999: %v", err)
	}
	if got := svc.store.ListRecords(fab, "knowledge"); len(got) != 0 {
		t.Fatalf("store list inst-999 leaked %d records", len(got))
	}
	if _, err := svc.store.GetRecord(fab, "knowledge", "fab6"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("store get inst-999: %v", err)
	}
	if _, err := svc.store.PutSettings(fab, Settings{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("store settings put inst-999: %v", err)
	}
	if _, err := svc.store.PutPolicy(fab, Policy{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("store policy put inst-999: %v", err)
	}
	if got := svc.providers.ListProviders(fab); len(got) != 0 {
		t.Fatalf("providers list inst-999 leaked %d", len(got))
	}
	if got := svc.toolsFor(fab); len(got) != 0 {
		t.Fatalf("toolsFor inst-999 offered %d tools", len(got))
	}
	// An instance registered only for another project is not valid
	// here either: register inst-777 for proj-b only.
	if err := svc.RegisterProjectInstance("proj-b", "inst-777"); err != nil {
		t.Fatal(err)
	}
	other := a
	other.InstanceID = "inst-777"
	if _, err := svc.Chat(ctx, other, ChatRequest{RequestID: "r6b", Text: "hi"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("other-project instance must not be valid here: %v", err)
	}
	// The registered instance of the same project stays healthy on
	// the same paths.
	if _, err := svc.AdminHandle(ctx, a, "status", nil); err != nil {
		t.Fatalf("registered instance admin status: %v", err)
	}
	if _, err := svc.AdminHandle(ctx, a, "try", []byte(`{"text":"hi"}`)); err != nil {
		t.Fatalf("registered instance admin try: %v", err)
	}
	if _, err := svc.Chat(ctx, a, ChatRequest{RequestID: "r6c", Text: "hi"}); err != nil {
		t.Fatalf("registered instance chat: %v", err)
	}
}
