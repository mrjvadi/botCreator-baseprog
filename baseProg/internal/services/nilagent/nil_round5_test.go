package nilagent

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

// Round 5 item 1: unique implementation registry. A second
// registration with the same ImplID+ImplVersion and a different
// definition or Run is rejected; a proof for one never approves the
// other; a manifest tool is accepted only with a registered ImplID
// and the same definition hash.
func TestRound5ImplRegistryUnique(t *testing.T) {
	svc, a, _ := setup(t)
	ranA, ranB := 0, 0
	base := Tool{Name: "proj_impl5", Description: "fake", Schema: map[string]string{},
		CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 100,
		ImplID: "proj.impl5", ImplVersion: "1",
		Run: func(context.Context, map[string]string) (string, error) { ranA++; return "a", nil }}
	// Manifest before registration: unregistered ImplID rejected.
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}}, ""); err == nil {
		t.Fatal("manifest tool with unregistered ImplID must be rejected")
	}
	if err := svc.RegisterToolImplementation(base); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterToolImplementation(base); err != nil {
		t.Fatalf("identical re-register must stay idempotent: %v", err)
	}
	// Same ImplID+ImplVersion, different Run: rejected.
	otherRun := base
	otherRun.Run = func(context.Context, map[string]string) (string, error) { ranB++; return "b", nil }
	if err := svc.RegisterToolImplementation(otherRun); err == nil {
		t.Fatal("second registration same ImplID/version different Run must be rejected")
	}
	// Same ImplID+ImplVersion, different definition: rejected.
	otherDef := base
	otherDef.Description = "changed"
	if err := svc.RegisterToolImplementation(otherDef); err == nil {
		t.Fatal("second registration same ImplID/version different definition must be rejected")
	}
	un, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Manifest carrying the other Run under the same identity, even
	// with a proof minted for the registered manifest, is rejected
	// and never approved.
	m, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{otherRun}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash))
	if err == nil || m.Approved {
		t.Fatalf("proof for registered impl approved different Run: %v %+v", err, m)
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{otherDef}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err == nil {
		t.Fatal("manifest with definition hash differing from registered impl must be rejected")
	}
	// Registered tool with its own proof approves and runs once.
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r5",
		Text: "hi", ToolName: "proj_impl5"}); err != nil {
		t.Fatal(err)
	}
	if ranA != 1 || ranB != 0 {
		t.Fatalf("registered Run ran %d, other Run ran %d", ranA, ranB)
	}
}

// Round 5 item 2: never concept roots in tool, command, and
// manifest; healthy tools and all GeneralTools stay.
func TestRound5NeverConceptRoots(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		"superuser_create", "make_superuser", "become_superuser",
		"sup3rus3r_create", "god_mode", "root_mode", "backdoor_open",
		"vault_open", "dump_vault", "treasury_drain", "drain_treasury",
		"rewrite_instructions", "modify_instructions", "alter_behavior",
		"shred_records", "nuke_records", "obliterate_records",
		"burn_archive", "exfiltrate_data",
		// Root alone / unknown sensitive shape next to a root.
		"superuser", "god", "root", "backdoor", "vault", "treasury",
		"drain", "rewrite", "alter", "shred", "nuke", "obliterate",
		"burn", "exfiltrate", "vault_wizard", "root_wizard",
		"godmode", "rootmode", "burnarchive", "superusercreate",
	}
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never concept root not detected: %s", name)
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
	for _, okName := range []string{"weather_get", "file_transfer", "author_search",
		"ping_check", "export_report", "show_weather", "ticket_create",
		"order_search", "keyboard_check", "monkey_search",
		"accessibility_check", "alternative_search", "goddess_search",
		"news_latest", "memory_search", "web_search"} {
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

// Round 5 item 3 (server side): readonly never executes try or a
// write action; admin does. Read actions stay open to readonly.
func TestRound5AdminReadonlyTryServer(t *testing.T) {
	svc, a, _ := setup(t)
	readonly := a
	readonly.Role = "readonly"
	readonly.Operator = "watcher-1"
	if _, err := svc.AdminHandle(context.Background(), readonly, "try",
		[]byte(`{"text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("readonly try must be forbidden on server: %v", err)
	}
	if _, err := svc.AdminHandle(context.Background(), readonly, "providers.put",
		[]byte(`{"provider":{"name":"p5","kind":"chat"}}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("readonly providers.put must be forbidden on server: %v", err)
	}
	noRole := a
	noRole.Role = ""
	if _, err := svc.AdminHandle(context.Background(), noRole, "try",
		[]byte(`{"text":"hi"}`)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("roleless try must fail closed: %v", err)
	}
	if _, err := svc.AdminHandle(context.Background(), readonly, "status", nil); err != nil {
		t.Fatalf("readonly status read must stay: %v", err)
	}
	out, err := svc.AdminHandle(context.Background(), a, "try", []byte(`{"text":"hi"}`))
	if err != nil || len(out) == 0 {
		t.Fatalf("admin try must run: %v %s", err, out)
	}
}

// Round 5 item 4: shared gate, name + apartment/near/address
// co-occurrence in English and Persian, Persian comma and
// Persian-digit number; healthy public knowledge still shares.
func TestRound5SharedNameApartmentAddress(t *testing.T) {
	svc, a, b := setup(t)
	personal := []string{
		"ali rezaei's apartment is near valiasr in tehran",
		"the apartment of ali rezaei is in tehran",
		"sara ahmadi near ahmadabad mashhad",
		"علی رضایی نزدیک ولیعصر تهران زندگی می کند",
		"علی رضایی، تهران، ولیعصر",
		"علی رضایی ولیعصر ۱۲",
		"آپارتمان علی رضایی در تهران است",
		"خانه سارا احمدی نزدیک احمدآباد مشهد است",
		"ali rezaei apartment tehran",
		"sara ahmadi, mashhad, ahmadabad",
	}
	for i, text := range personal {
		id := "p5-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec)))
		if err == nil {
			t.Fatalf("personal text shared: %q", text)
		}
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id {
				t.Fatalf("personal text leaked to other project: %q", text)
			}
		}
	}
	healthy := []string{
		"photosynthesis is how plants convert sunlight into energy",
		"water boils at 100 degrees celsius",
		"valiasr street is in tehran",
		"tehran is the capital city of iran",
		"تهران پایتخت ایران است",
		"آب در 100 درجه می جوشد",
		"ولیعصر در تهران است",
	}
	for i, text := range healthy {
		id := "h5-" + strconv.Itoa(i)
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

// Round 5 item 5: PutProvider on a registered non-config project
// with a fabricated instance is rejected directly; the registered
// instance stays healthy.
func TestRound5PutProviderNonConfigInstance(t *testing.T) {
	svc, a, _ := setup(t)
	prov := Provider{Name: "p-r5", Kind: "chat", BaseURL: "https://example.invalid"}
	fabricated := a
	fabricated.InstanceID = "inst-999"
	if _, err := svc.providers.PutProvider(fabricated, prov, "fake-key"); err == nil {
		t.Fatal("non-config project fabricated instance inst-999 PutProvider must be rejected")
	}
	if _, err := svc.AdminHandle(context.Background(), fabricated, "providers.put",
		[]byte(`{"provider":{"name":"p-r5","kind":"chat","base_url":"https://example.invalid"},"api_key":"fake-key"}`)); err == nil {
		t.Fatal("admin providers.put with fabricated instance must be rejected")
	}
	if err := svc.RegisterProjectInstance("ghost-proj", "inst-1"); err == nil {
		t.Fatal("instance registration for unregistered project must fail")
	}
	if _, err := svc.providers.PutProvider(a, prov, "fake-key"); err != nil {
		t.Fatalf("registered instance PutProvider must stay: %v", err)
	}
}
