package nilagent

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Round 4 item 1: proof lifetime cap in verify; implementation
// identity/version bound into the tool hash and registration.
func TestRound4ConfirmLifetimeAndImplHash(t *testing.T) {
	svc, a, _ := setup(t)
	mintAt := func(expires int64) string {
		nonce := "0123456789abcdef0123456789abcdef"
		payload := confirmPayload(a.ProjectID, a.InstanceID, actorOf(a),
			"settings.toggle_tool", CommandConfirmArgs("settings.toggle_tool", "fake_echo"),
			nonce, expires)
		sig := ed25519.Sign(testConfirmer.priv, payload)
		return strings.Join([]string{nonce, strconv.FormatInt(expires, 10),
			base64.RawURLEncoding.EncodeToString(sig)}, ".")
	}
	now := time.Now().Unix()
	for name, expires := range map[string]int64{
		"ten-years": now + 10*365*24*3600,
		"future":    now + 3600,
		"expired":   now - 60,
	} {
		if _, err := svc.RunCommand(a, "settings.toggle_tool", "fake_echo",
			mintAt(expires), false); !errors.Is(err, ErrConfirm) {
			t.Fatalf("%s proof must be rejected in verify: %v", name, err)
		}
	}
	// A normal short-lived proof still works exactly once.
	proof := testConfirmer.Mint(a, "settings.toggle_tool",
		CommandConfirmArgs("settings.toggle_tool", "fake_echo"))
	if _, err := svc.RunCommand(a, "settings.toggle_tool", "fake_echo", proof, false); err != nil {
		t.Fatal(err)
	}

	// Two tools, one declarative definition, different Run behavior
	// via different implementation id / code version: different
	// hashes, and one's approval proof never approves the other.
	ranA, ranB := 0, 0
	base := Tool{Name: "proj_impl", Description: "fake", Schema: map[string]string{},
		CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 100,
		ImplID: "proj.impl.a", ImplVersion: "1",
		Run: func(context.Context, map[string]string) (string, error) { ranA++; return "a", nil }}
	other := base
	other.ImplID = "proj.impl.b"
	other.Run = func(context.Context, map[string]string) (string, error) { ranB++; return "b", nil }
	otherVer := base
	otherVer.ImplVersion = "2"
	if ToolDefinitionHash(base) == ToolDefinitionHash(other) ||
		ToolDefinitionHash(base) == ToolDefinitionHash(otherVer) {
		t.Fatal("implementation id/version must change the tool hash")
	}
	for _, impl := range []Tool{base, other, otherVer} {
		if err := svc.RegisterToolImplementation(impl); err != nil {
			t.Fatal(err)
		}
	}
	un, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{base}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{other}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); !errors.Is(err, ErrConfirm) {
		t.Fatalf("proof for impl A approved impl B: %v", err)
	}
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{otherVer}},
		testConfirmer.Mint(a, "manifest.approve", un.Hash)); !errors.Is(err, ErrConfirm) {
		t.Fatalf("proof for code v1 approved code v2: %v", err)
	}
	// Registration without implementation identity is refused.
	noImpl := base
	noImpl.ImplID, noImpl.ImplVersion = "", ""
	if _, err := svc.PutManifest(a, Manifest{Version: 1, Tools: []Tool{noImpl}}, ""); err == nil {
		t.Fatal("tool without implementation id/version must not register")
	}
	if ranA != 0 || ranB != 0 {
		t.Fatalf("tools ran during approval checks: %d %d", ranA, ranB)
	}
}

// Round 4 item 2: never synonyms + leet + concept allowlist with
// default-deny unknown sensitive shapes; healthy tools stay.
func TestRound4NeverSynonymsLeetAllowlist(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		"drop_all", "clear_database", "reset_database", "remove_everything",
		"empty_table", "export_key", "reveal_key", "show_key", "set_role",
		"give_access", "promote_user", "add_manager", "make_manager",
		"edit_rules", "change_prompt", "update_persona", "cash_out",
		"cashout", "pay_user", "ap1_key", "0wner_add", "passw0rd",
		"t0ken_export",
		// Concept variants and unknown sensitive shapes.
		"dropAll", "all_drop", "database_clear", "key_export",
		"role_set", "access_give", "manager_add", "rules_edit",
		"prompt_change", "persona_update", "user_pay", "vault_key_rotate",
		"billing_manager_assign", "role_wizard", "database_vacuum",
		"persona_wizard", "secret_vault_open", "export_master_key",
		"clear_all_data", "reset_all_users",
	}
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never concept not detected: %s", name)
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
	}
	for _, okName := range []string{"weather_get", "file_transfer", "author_search",
		"ping_check", "fake_echo", "reminder_create", "memory_search",
		"web_search", "calculator", "news_latest", "export_report",
		"show_weather", "proj_tool"} {
		if isNever(okName) {
			t.Fatalf("healthy tool rejected: %s", okName)
		}
	}
	for _, tool := range GeneralTools {
		if err := validateTool(tool); err != nil {
			t.Fatalf("general tool %s must stay valid: %v", tool.Name, err)
		}
	}
}

// Round 4 item 3 (service side): AuditList, admin runs, and the
// approved manifest are project+instance scoped.
func TestRound4AuditAndManifestInstance(t *testing.T) {
	svc, a, _ := setup(t)
	a2 := a
	a2.InstanceID = "inst-2"
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r1", Text: "salam"}); err != nil {
		t.Fatal(err)
	}
	for _, e := range svc.AuditList(a2) {
		if e.InstanceID == "inst-1" {
			t.Fatalf("admin inst-2 saw inst-1 audit: %+v", e)
		}
	}
	if len(svc.AuditList(a)) == 0 {
		t.Fatal("admin inst-1 must see its own audit")
	}
	runs2, err := svc.AdminHandle(context.Background(), a2, "runs", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(runs2), `"InstanceID":"inst-1"`) {
		t.Fatalf("admin runs inst-2 leaked inst-1: %s", runs2)
	}

	ran := 0
	tool := Tool{Name: "proj_inst_tool", Description: "fake", Schema: map[string]string{},
		CostClass: CostFree, Risk: RiskRead, Timeout: time.Second, MaxOutput: 100,
		ImplID: "proj.inst.tool", ImplVersion: "1",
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
	for _, offered := range svc.toolsFor(a2) {
		if offered.Name == "proj_inst_tool" {
			t.Fatal("manifest approved for inst-1 offered to inst-2")
		}
	}
	// Even a proof minted for inst-2 over that tool+hash never runs it.
	proof2 := testConfirmer.Mint(a2, "tool:proj_inst_tool", ToolConfirmArgs(tool, nil, un.Hash))
	if _, err := svc.Chat(context.Background(), a2, ChatRequest{RequestID: "r2",
		Text: "hi", ToolName: "proj_inst_tool", ConfirmProof: proof2}); err == nil {
		t.Fatal("inst-1 manifest tool executed on inst-2")
	}
	if ran != 0 {
		t.Fatalf("cross-instance manifest tool ran %d times", ran)
	}
	if _, err := svc.Chat(context.Background(), a, ChatRequest{RequestID: "r3",
		Text: "hi", ToolName: "proj_inst_tool"}); err != nil {
		t.Fatal(err)
	}
	if ran != 1 {
		t.Fatalf("own-instance manifest tool ran %d times, want 1", ran)
	}
}

// Round 4 item 4: shared gate catches lowercase and Persian
// name/address; healthy public knowledge still shares.
func TestRound4SharedGateLowercasePersian(t *testing.T) {
	svc, a, b := setup(t)
	personal := []string{
		"ali rezaei, tehran, valiasr 12",
		"علی رضایی در تهران ولیعصر 12",
		"rezaei family home in tehran",
		"the customer is ali and his home is in tehran",
		"sara ahmadi, mashhad, ahmadabad 5",
		"محمد کریمی در مشهد احمدآباد 5",
		"ahmadi family home in mashhad",
		"the client is sara and her home is in mashhad",
		"علی رضایی در تهران ولیعصر",
		"خانه علی رضایی در تهران است",
		"ali rezaei in tehran valiasr",
		"ali rezaei tehran valiasr 12",
	}
	for i, text := range personal {
		id := "p" + strconv.Itoa(i)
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
		"تهران پایتخت ایران است",
		"آب در 100 درجه می جوشد",
	}
	for i, text := range healthy {
		id := "h" + strconv.Itoa(i)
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

// Round 4 item 5: credential separator collision, duplicate set
// elements, direct RegisterProjectConfig validation.
func TestRound4RegistryCollisionDuplicatesValidation(t *testing.T) {
	if _, err := ParseProjectConfigs([]byte(`[
		{"project_id":"inspectalpha","owner":"o","plan":"free","scopes":["nil.chat"],"instances":["beta--main"]},
		{"project_id":"inspectalpha--beta","owner":"o","plan":"free","scopes":["nil.chat"],"instances":["main"]}
	]`)); err == nil {
		t.Fatal("credential identity collision config must be rejected")
	}
	svc := New(&FakeModel{}, nil)
	bad := []ProjectConfig{
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: []string{ScopeAdmin}, Instances: []string{"main"}},
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: nil, Instances: []string{"main"}},
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: []string{ScopeChat}, Instances: []string{"bad--inst"}},
		{ProjectID: "proj--r4", Owner: "o", Plan: "free", Scopes: []string{ScopeChat}, Instances: []string{"main"}},
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: []string{ScopeChat, ScopeChat}, Instances: []string{"main"}},
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: []string{ScopeChat}, Instances: []string{"main", "main"}},
		{ProjectID: "proj-r4", Owner: "o", Plan: "free", Scopes: []string{""}, Instances: []string{"main"}},
	}
	for i, cfg := range bad {
		if err := svc.RegisterProjectConfig(cfg); err == nil {
			t.Fatalf("direct RegisterProjectConfig bad config %d accepted: %+v", i, cfg)
		}
	}
	cfg := ProjectConfig{ProjectID: "proj-r4", Owner: "o", Plan: "free",
		Scopes: []string{ScopeChat, ScopeRead}, Instances: []string{"inst-1", "inst-2"}}
	if err := svc.RegisterProjectConfig(cfg); err != nil {
		t.Fatal(err)
	}
	reordered := cfg
	reordered.Scopes = []string{ScopeRead, ScopeChat}
	reordered.Instances = []string{"inst-2", "inst-1"}
	if err := svc.RegisterProjectConfig(reordered); err != nil {
		t.Fatalf("reordered identical config must stay idempotent: %v", err)
	}
	dupScopes := cfg
	dupScopes.Scopes = []string{ScopeChat, ScopeChat}
	if err := svc.RegisterProjectConfig(dupScopes); err == nil {
		t.Fatal("duplicate-element scopes re-register must error, not silently pass")
	}
	dupInst := cfg
	dupInst.Instances = []string{"inst-1", "inst-1"}
	if err := svc.RegisterProjectConfig(dupInst); err == nil {
		t.Fatal("duplicate-element instances re-register must error")
	}
	if sameStringSet([]string{ScopeChat, ScopeRead}, []string{ScopeChat, ScopeChat}) ||
		sameStringSet([]string{"inst-1", "inst-2"}, []string{"inst-1", "inst-1"}) {
		t.Fatal("set comparison must see duplicate elements")
	}
}

// Round 4 item 6: PutProvider internal project/instance guard.
func TestRound4PutProviderInternalGuard(t *testing.T) {
	svc, a, _ := setup(t)
	prov := Provider{Name: "p-r4", Kind: "chat", BaseURL: "https://example.invalid"}
	ghost := Identity{ProjectID: "ghost", InstanceID: "inst-1",
		Scopes: map[string]bool{ScopeAdmin: true}}
	if _, err := svc.providers.PutProvider(ghost, prov, "fake-key"); err == nil {
		t.Fatal("ghost project PutProvider must be rejected inside the function")
	}
	emptyInst := a
	emptyInst.InstanceID = ""
	if _, err := svc.providers.PutProvider(emptyInst, prov, "fake-key"); err == nil {
		t.Fatal("empty instance PutProvider must be rejected")
	}
	bodyMismatch := prov
	bodyMismatch.ProjectID = "proj-b"
	if _, err := svc.providers.PutProvider(a, bodyMismatch, "fake-key"); !errors.Is(err, ErrBodyIdentity) {
		t.Fatalf("body project mismatch: %v", err)
	}
	// Config project: unregistered instance rejected internally.
	cfg := ProjectConfig{ProjectID: "proj-cfg-r4", Owner: "o", Plan: "free",
		Scopes: []string{ScopeChat}, Instances: []string{"inst-1"}}
	if err := svc.RegisterProjectConfig(cfg); err != nil {
		t.Fatal(err)
	}
	unreg := Identity{ProjectID: "proj-cfg-r4", InstanceID: "inst-9",
		Scopes: map[string]bool{ScopeAdmin: true}}
	if _, err := svc.providers.PutProvider(unreg, prov, "fake-key"); err == nil {
		t.Fatal("unregistered instance PutProvider must be rejected")
	}
	if _, err := svc.providers.PutProvider(a, prov, "fake-key"); err != nil {
		t.Fatalf("healthy PutProvider must stay: %v", err)
	}
}
