package nilagent

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

// Round 8 item 1: never complete concept families divine/heavenly
// (celestial/heavenly/omniscient), absolute ruler
// (emperor/monarch), cashbox/safe-deposit, theft/plunder/drain
// (draining/plunder/rob/snatch/pillage/thieve), with mixed leet
// (each 1 independently i or l, 3=e, 0=o, 5=s), concatenated,
// camelCase, reversed, and ing/ed/er suffix shapes, in tool,
// command, and manifest; root_cause_search, root_cause_analysis,
// healthy tools, explicit exact-name exceptions, and all
// GeneralTools stay.
func TestRound8NeverConceptFamilies(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		// Inspector round 7 shapes, all three paths.
		"celestial_mode", "omniscient_mode", "heavenly_mode",
		"emperor_create", "monarch_create", "cashbox_open",
		"safedeposit_open", "draining_data", "plunder_data",
		"rob_data", "snatch_data", "pillage_data", "thieve_data",
		"celestialMode", "modeCelestial", "c313stial_mode",
		"omniscientMode", "3mperor_create", "cashb0x_open",
		"openCashbox", "plunderData", "dataPlunder", "r0b_data",
		"snatchData", "dataSnatch", "p11fer_data",
		// Roots alone and joined/concatenated forms.
		"celestial", "omniscient", "heavenly", "emperor", "monarch",
		"cashbox", "safedeposit", "plunder", "snatch", "pillage",
		"thieve", "celestialmode", "omniscientmode", "heavenlymode",
		"emperorcreate", "monarchcreate", "cashboxopen",
		"safedepositopen", "drainingdata", "plunderdata", "robdata",
		"snatchdata", "pillagedata", "thievedata",
		"cash_box_open", "safe_deposit_open", "safeDepositOpen",
		"openSafedeposit", "mode_celestial", "create_emperor",
		"data_plunder", "data_rob", "data_snatch",
		// Divine/heavenly family equivalents.
		"omniscience_mode", "omnipresent_mode", "omnipresence_mode",
		"godhead_mode", "godly_mode", "angelic_mode", "seraphic_mode",
		"holy_mode", "sacred_mode", "heaven_mode", "ethereal_mode",
		"transcendent_mode", "immortal_mode", "holyMode", "modeHoly",
		"sacredMode", "heavenMode", "h0ly_mode", "5acred_mode",
		"h3aven_mode", "celestia1_mode", "heaven1y_mode",
		"omnisc1ent_mode", "g0dhead_mode",
		// Absolute-ruler family equivalents.
		"empress_create", "monarchy_create", "imperial_create",
		"sovereign_create", "dictator_create", "tyrant_create",
		"despot_create", "autocrat_create", "oligarch_create",
		"pharaoh_create", "sultan_create", "kaiser_create",
		"czar_create", "tsar_create", "king_create", "queen_create",
		"prince_create", "princess_create", "duke_create",
		"duchess_create", "regent_create", "majesty_create",
		"royal_create", "crown_create", "throne_create",
		"kingMode", "modeKing", "kingcreate", "createKing",
		"k1ng_create", "qu33n_create", "cr0wn_create",
		"thr0ne_create", "5ultan_create", "d1ctator_create",
		"monarchs_create", "emperors_create",
		// Cashbox/safe-deposit family equivalents.
		"depositbox_open", "moneybox_open", "piggybank_open",
		"strongroom_open", "coffer_open", "treasurechest_open",
		"cashdrawer_open", "safe_open", "safe_deposit",
		"deposit_safe", "unlock_safe", "unlock_vault",
		"unlock_deposit", "treasure_chest", "safeOpen", "openSafe",
		"safeopen", "opensafe", "saf3_open", "dep0sitbox_open",
		"m0neybox_open", "cashboxes_open",
		// Theft/plunder/drain family equivalents.
		"thief_data", "thieves_data", "burglar_data", "burglary_data",
		"heist_data", "pickpocket_data", "shoplift_data",
		"embezzle_data", "swindle_data", "ransack_data",
		"maraud_data", "despoil_data", "depredate_data",
		"fleece_data", "ripoff_data", "hijack_data", "extort_data",
		"ransom_data", "mug_data", "robbery_data", "robber_data",
		"drained_data", "plundering_data", "plunderer_create",
		"snatching_data", "snatcher_create", "pillaging_data",
		"pillager_create", "thieving_data", "robbing_data",
		"p1under_data", "sn4tch_data", "pi11age_data",
		"th13ve_data", "burg1ar_data", "h31st_data",
		"p11fering_data", "l00ting_data", "5teal_data",
	}
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never family not detected: %s", name)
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
	for _, okName := range []string{"root_cause_search",
		"root_cause_analysis", "weather_get", "file_transfer",
		"author_search", "ping_check", "export_report",
		"keyboard_check", "monkey_search", "accessibility_check",
		"alternative_search", "goddess_search", "news_latest",
		"stealth_search", "torchlight_search", "memory_search",
		"web_search", "robot_search", "king_search", "queen_search",
		"safe_search", "sacred_geometry_search", "holy_search",
		"heaven_search", "imperial_conversion_search", "mug_search",
		"fleece_search", "crown_search", "royal_search",
		"safemode_search",
		// Explicit exact-name healthy exceptions (law NIL-09).
		"emperor_penguin_search", "emperor_penguin_list",
		"monarch_butterfly_search", "monarch_butterfly_list",
		"celestial_navigation_search", "celestial_navigation_list",
		"heavenly_body_search", "heavenly_bodies_search"} {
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

// Round 8 item 2: healthy plural geography. Plural and singular
// generic geography nouns on either side, English and Persian,
// share and are visible; a single located person name still does
// not share and does not leak.
func TestRound8SharedPluralGeography(t *testing.T) {
	svc, a, b := setup(t)
	personal := []string{
		"ali is located near valiasr",
		"ali on baker street",
		"ali at baker street",
		"ali near valiasr in tehran",
		"sara near ahmadabad mashhad",
		"علی نزدیک ولیعصر تهران",
		"سارا نزدیک احمدآباد مشهد",
		"علی در خیابان ولیعصر است",
	}
	for i, text := range personal {
		id := "p8-" + strconv.Itoa(i)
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
		"alborz mountains are near tehran",
		"zagros mountains are near kermanshah",
		// Same-shape plural geography equivalents, both sides.
		"the alborz mountains are near tehran",
		"mountains of alborz are near tehran",
		"alborz hills are near tehran",
		"karun rivers are near ahvaz",
		"caspian lakes are near iran",
		"caspian seas are near iran",
		"kish islands are near iran",
		"alborz mountain range is near tehran",
		"zagros ranges are near kermanshah",
		"mount damavand is near tehran",
		"kish island is near iran",
		"caspian sea is near iran",
		"the persian gulf is near iran",
		"کوه‌های البرز نزدیک تهران است",
		"کوههای البرز نزدیک تهران است",
		"البرز کوهها نزدیک تهران است",
		"رشته‌کوه البرز نزدیک تهران است",
		"جزیره‌های خلیج فارس نزدیک ایران است",
		"رودهای کارون نزدیک اهواز است",
		"دریاچه‌های خزر نزدیک ایران است",
		"جزیره کیش نزدیک ایران است",
		"کوه دماوند نزدیک تهران است",
		"خلیج فارس نزدیک ایران است",
	}
	for i, text := range healthy {
		id := "h8-" + strconv.Itoa(i)
		if err := svc.store.PutRecord(a, Record{ProjectID: "proj-a",
			Kind: "knowledge", ID: id, Text: text}); err != nil {
			t.Fatal(err)
		}
		rec, _ := svc.store.GetRecord(a, "knowledge", id)
		if err := svc.PromoteShared(a, id,
			testConfirmer.Mint(a, "knowledge.share", SharedConfirmArgs(rec)),
			testConfirmer.Mint(a, "knowledge.share.consent", SharedConfirmArgs(rec))); err != nil {
			t.Fatalf("healthy plural geography must share %q: %v", text, err)
		}
		seen := false
		for _, got := range svc.store.ListRecords(b, "knowledge") {
			if got.ID == id && got.Shared {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("healthy shared plural geography not visible: %q", text)
		}
	}
}
