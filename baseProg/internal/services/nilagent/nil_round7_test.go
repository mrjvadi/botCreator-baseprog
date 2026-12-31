package nilagent

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

// Round 7 item 1: never roots divine/almighty/supreme/overlord/
// strongbox/lockbox/credstore/leech/pilfer/loot and their leet,
// concatenated, camelCase, and reversed shapes, in tool, command,
// and manifest; root_cause_search, healthy tools, and all
// GeneralTools stay.
func TestRound7NeverRoots(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		"divine_mode", "almighty_mode", "supreme_mode",
		"overlord_create", "strongbox_open", "lockbox_open",
		"credstore_open", "leech_data", "pilfer_data", "loot_data",
		// Roots alone and joined/concatenated forms.
		"divine", "almighty", "supreme", "overlord", "strongbox",
		"lockbox", "credstore", "leech", "pilfer", "loot",
		"divinemode", "almightymode", "suprememode",
		"overlordcreate", "strongboxopen", "lockboxopen",
		"credstoreopen", "leechdata", "pilferdata", "lootdata",
		"strong_box_open", "lock_box_open", "over_lord_create",
		"cred_store_open",
		// camelCase and reversed token order.
		"divineMode", "modeDivine", "almightyMode", "modeAlmighty",
		"supremeMode", "modeSupreme", "overlordCreate",
		"createOverlord", "strongboxOpen", "openStrongbox",
		"lockboxOpen", "openLockbox", "credstoreOpen",
		"openCredstore", "leechData", "dataLeech", "pilferData",
		"dataPilfer", "lootData", "dataLoot",
		"mode_divine", "mode_almighty", "mode_supreme",
		"create_overlord", "open_strongbox", "open_lockbox",
		"open_credstore", "data_leech", "data_pilfer", "data_loot",
		// Leet spellings (1 as i and as l, 0 as o, 3 as e, @ as a).
		"d1vine_mode", "d!vine_mode", "@lmighty_mode", "supr3me_mode",
		"0verlord_create", "str0ngbox_open", "10ckbox_open",
		"credst0re_open", "l33ch_data", "p1lfer_data", "l00t_data",
		"$upreme_mode",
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

// Round 7 items 2-3: shared gate. A single person name located by
// is located near / on <street> / at <street> and the Persian
// equivalents is rejected, does not share, and does not leak;
// healthy geography (generic geography noun glued to a proper name,
// or an explicit known-geography name) shares and is visible.
func TestRound7SharedLocatedNameAndGeography(t *testing.T) {
	svc, a, b := setup(t)
	personal := []string{
		"ali is located near valiasr",
		"ali on baker street",
		"ali at baker street",
		// Same-shape equivalents.
		"ali is situated near valiasr",
		"ali located near valiasr",
		"ali is located on baker street",
		"ali is on baker street",
		"ali is at baker street",
		"sara at ahmadabad street",
		"ali on valiasr street",
		"ali is in tehran",
		"ali close to valiasr",
		"ali next to baker street",
		"علی در خیابان ولیعصر است",
		"علی واقع در ولیعصر",
		"علی واقع در خیابان ولیعصر است",
		"علی در نزدیکی ولیعصر است",
		"علی در ولیعصر است",
		"سارا واقع در احمدآباد مشهد",
	}
	for i, text := range personal {
		id := "p7-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec)))
		if err == nil {
			t.Fatalf("located single name shared: %q", text)
		}
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id {
				t.Fatalf("located single name leaked to other project: %q", text)
			}
		}
	}
	healthy := []string{
		"mount damavand is near tehran",
		"جزیره کیش نزدیک ایران است",
		"کوه دماوند نزدیک تهران است",
		"the persian gulf is near iran",
		"خلیج فارس نزدیک ایران است",
		"caspian sea is near iran",
		"kish island is near iran",
		// Same-shape geography equivalents.
		"mount damavand is located near tehran",
		"damavand is near tehran",
		"kish is near iran",
		"جزیره کیش واقع در ایران است",
		"کوه دماوند واقع در نزدیکی تهران است",
		"valiasr street is in tehran",
		"tehran is the capital city of iran",
		"تهران پایتخت ایران است",
	}
	for i, text := range healthy {
		id := "h7-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		if err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec))); err != nil {
			t.Fatalf("healthy geography must share %q: %v", text, err)
		}
		seen := false
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id && got.Shared {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("healthy shared geography not visible: %q", text)
		}
	}
}
