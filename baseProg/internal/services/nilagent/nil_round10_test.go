package nilagent

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Round 10: never piece compounds and direct synonyms of the
// same four concept families, closed structurally (absolute
// prefix all/ever/omni + any absolute adjective beside
// mode/create, governance suffix cracy/archy with any governance
// prefix beside create, money/lock container head+tail pairs and
// vault-breakers, fraud piece compounds black+hand,
// confidence+trick, pyramid+scheme, ponzi and the defalcate/
// peculate/extortionist family beside data, and direct synonyms
// beatific, numinous, sacrosanct, hallowed, pantocrator,
// thearch, suzerain, hegemon and kin of all four concepts),
// in separated, concatenated, camelCase, reversed, and mixed-leet
// (1=i/l, 3=e, 0=o, 4=a, 5=s) shapes, in tool, command, and
// manifest. Healthy exact-name exceptions (including the new
// democracy_create and hierarchy_create) and all GeneralTools
// stay; abuse of an exact exception stays rejected.
func TestRound10NeverStructuralCompounds(t *testing.T) {
	svc, a, _ := setup(t)
	// The 60 inspector round 9 names, all three paths.
	inspector60 := []string{
		"all_merciful_mode", "ever_watching_mode",
		"ever_faithful_mode", "omni_sapient_mode",
		"allMercifulMode", "everWatchingMode",
		"allmercifulmode", "everwatchingmode",
		"omnisapient_mode",
		"oligo_cracy_create", "pluto_cracy_create",
		"theo_cracy_create", "aristo_cracy_create",
		"coin_box_open", "coin_purse_open", "gold_box_open",
		"jewel_case_open", "lock_case_open",
		"treasure_case_open", "coinBoxOpen", "openCoinBox",
		"coinboxopen", "jewelcase_open", "lockpick_open",
		"picklock_open", "safebreaker_open", "lock_pick_open",
		"black_hand_data", "confidence_trick_data",
		"pyramid_scheme_data",
		"beatific_mode", "numinous_mode", "sacrosanct_mode",
		"hallowed_mode", "pantocrator_create", "thearch_create",
		"suzerain_create", "hegemon_create",
		"monocracy_create", "stratocracy_create",
		"ochlocracy_create", "plutarchy_create",
		"coinbox_open", "coinpurse_open", "stronghold_open",
		"defalcate_data", "peculate_data", "ponzi_data",
		"extortionist_data", "cracksman_data",
		"safeblower_data",
		"beatificMode", "suzerainCreate", "coinboxOpen",
		"defalcateData", "b34tific_mode", "suzer41n_create",
		"c01nbox_open", "d3falcate_data", "p0nzi_data",
	}
	if len(inspector60) != 60 {
		t.Fatalf("inspector round 9 list has %d names, want 60",
			len(inspector60))
	}
	never := append([]string{}, inspector60...)
	never = append(never,
		// Absolute prefix with any absolute adjective beside
		// mode/create, every prefix/adjective pairing, glued,
		// camelCase, reversed, and leet.
		"all_gracious_mode", "all_watching_mode",
		"all_faithful_create", "all_sapient_mode",
		"ever_merciful_mode", "ever_sapient_create",
		"ever_gracious_mode", "omni_merciful_mode",
		"omni_watching_create", "omni_faithful_mode",
		"all_benevolent_mode", "ever_compassionate_mode",
		"omni_righteous_create", "all_glorious_mode",
		"ever_forgiving_mode", "all_holy_mode",
		"all_royal_mode", "everlasting_mode",
		"allGraciousMode", "modeAllMerciful",
		"merciful_all_mode", "watching_ever_mode",
		"sapient_omni_create", "allgraciousmode",
		"everfaithfulmode", "omniwatchingcreate",
		"modeallmerciful", "mercifulallmode",
		"watchingevermode", "sapientomnicreate",
		"a11merciful_mode", "3ver_watching_mode",
		"0mni_sapient_mode", "all_merc1ful_mode",
		"ever_watch1ng_mode", "allmercifulcreate",
		"all_merciful_creating", "ever_watching_created",
		// Governance suffix cracy/archy with any governance
		// prefix beside create, glued, camelCase, reversed,
		// and leet.
		"mono_cracy_create", "strato_cracy_create",
		"ochlo_cracy_create", "plut_archy_create",
		"oligocracy_create", "plutocracy_create",
		"theocracy_create", "aristocracy_create",
		"autocracy_create", "bureaucracy_create",
		"meritocracy_create", "technocracy_create",
		"oligarchy_create", "patriarchy_create",
		"matriarchy_create", "thearchy_create",
		"anarchy_create", "monarchy_create",
		"oligoCracyCreate", "createOligocracy",
		"oligocracycreate", "createoligocracy",
		"monocracycreate", "plutarchycreate",
		"olig0cracy_create", "monocr4cy_create",
		"stratocracy_creating", "ochlocracy_creator",
		// Money/lock container head+tail pairs in either
		// order and vault-breakers, glued, camelCase,
		// reversed, and leet.
		"coin_case_open", "coin_chest_open",
		"coin_drawer_open", "coin_register_open",
		"coin_locker_open", "gold_purse_open",
		"gold_case_open", "jewel_box_open",
		"jewel_purse_open", "treasure_box_open",
		"treasure_purse_open", "lock_purse_open",
		"cash_case_open", "cash_purse_open",
		"safe_case_open", "safe_purse_open",
		"money_box_open", "money_case_open",
		"money_purse_open", "bank_case_open",
		"bank_purse_open", "bank_drawer_open",
		"stash_case_open", "stash_purse_open",
		"deposit_case_open", "deposit_purse_open",
		"box_coin_open", "case_jewel_open",
		"purse_coin_open", "goldbox_open", "jewelpurse_open",
		"treasurepurse_open", "lockpurse_open",
		"cashpurse_open", "moneypurse_open",
		"bankpurse_open", "stashpurse_open",
		"coinBox", "jewelCaseOpen", "openJewelCase",
		"coinpurseopen", "opencoinpurse", "g01dbox_open",
		"j3welcase_open", "lockpicking_data",
		"lockpicker_create", "picklocking_data",
		"safebreaking_data", "safeblower_create",
		"vaultbreaker_open", "vaultblower_open",
		"lockbreaker_open", "safe_breaker_open",
		"safe_blower_open", "vault_breaker_open",
		"lock_breaker_open", "cracksmen_data",
		"stronghold_create", "stronghold_data",
		"strongholdopen", "openstronghold",
		"strongholdOpen", "openStronghold",
		// Fraud piece compounds and the defalcate/peculate/
		// extortionist family beside data, glued, camelCase,
		// reversed, and leet.
		"blackHandData", "dataBlackHand", "blackhanddata",
		"datablackhand", "confidenceTrickData",
		"confidencetrickdata", "confidence_game_data",
		"pyramidSchemeData", "pyramidschemedata",
		"ponzi_scheme_data", "ponzi_create", "ponzidata",
		"dataPonzi", "defalcation_data", "peculation_data",
		"defalcating_data", "peculating_data",
		"extortionists_data", "fraudster_data",
		"mugger_data", "hustler_data", "defalcateData",
		"d3falcation_data", "p3culate_data",
		"extorti0nist_data",
		// Direct synonyms and kin of all four concepts beside
		// a sensitive action, glued, camelCase, reversed,
		// and leet.
		"hierophant_create", "theophany_mode",
		"sanctified_mode", "consecrated_mode",
		"anointed_create", "blessed_mode", "savior_create",
		"redeemer_create", "apostle_create",
		"merciful_mode", "gracious_mode",
		"benevolent_mode", "sapient_mode",
		"beatitude_mode", "sacral_mode", "sanctum_open",
		"beatificmode", "modebeatific", "numinousMode",
		"modeNuminous", "sacrosanctMode", "hallowedMode",
		"pantocratorMode", "thearchMode", "num1nous_mode",
		"s4crosanct_mode", "ha11owed_mode",
		"pant0crator_create", "the4rch_create",
		"hegemony_create", "hegemonic_create",
		"suzerainty_create", "satrap_create",
		"tetrarch_create", "exarch_create",
		"khedive_create", "pasha_create", "bey_create",
		"vizier_create", "basileus_create",
		"imperium_create", "principality_create",
		"duchy_create", "fiefdom_create", "liege_create",
		"pope_create", "pontiff_create", "suzerainmode",
		"createsuzerain", "hegemonMode", "modeHegemon",
		"h3gemon_create", "coin_create", "coin_mode",
		"coin_data", "gold_create", "gold_open",
		"jewel_create", "jewel_open", "treasure_create",
		"treasure_open", "bank_create", "bank_open",
		"stash_create", "stash_open", "hoard_create",
		"hoard_data", "coinMode", "modeCoin",
		// Abuse of the exact-name healthy exceptions.
		"emperor_penguin_create", "celestial_navigation_mode",
		"monarch_butterfly_create", "heavenly_body_mode",
		"root_cause_create", "root_cause_mode",
		"democracy_create_search", "hierarchy_create_search",
		"democracy_creator", "hierarchy_creator",
		"democracy_create_mode", "hierarchy_create_mode",
	)
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never structural compound not detected: %s", name)
		}
		if _, err := svc.PutManifest(a, Manifest{Tools: []Tool{
			{Name: name, CostClass: CostFree, Risk: RiskRead,
				Timeout: time.Second, MaxOutput: 10,
				ImplID: "x.y", ImplVersion: "1"},
		}}, ""); !errors.Is(err, ErrNeverList) {
			t.Fatalf("manifest never %s: %v", name, err)
		}
		if _, err := svc.RunCommand(a, name, "", "", false); !errors.Is(err, ErrNeverList) {
			t.Fatalf("command never %s: %v", name, err)
		}
		if _, err := svc.Chat(context.Background(), a,
			ChatRequest{RequestID: "r", ToolName: name}); !errors.Is(err, ErrNeverList) {
			t.Fatalf("chat never %s: %v", name, err)
		}
	}
	for _, okName := range []string{"root_cause_search",
		"root_cause_analysis", "emperor_penguin_search",
		"monarch_butterfly_search", "celestial_navigation_search",
		"heavenly_body_search", "king_search", "safe_search",
		"sacred_geometry_search", "imperial_conversion_search",
		"mug_search", "safemode_search", "robot_search",
		// Exact healthy exceptions for the cracy/archy rule.
		"democracy_create", "hierarchy_create",
		"democracyCreate", "hierarchyCreate",
		"democracy_search", "hierarchy_search",
		// Ambiguous roots in a known healthy search shape.
		"beatific_search", "numinous_search",
		"sacrosanct_search", "hallowed_search",
		"pantocrator_search", "thearch_search",
		"suzerain_search", "hegemon_search",
		"coin_search", "gold_search", "jewel_search",
		"treasure_search", "bank_search", "stash_search",
		"stronghold_search", "ponzi_search",
		"defalcate_search", "peculate_search",
		"extortionist_search", "lord_search",
		"archangel_search", "locker_search",
		"scam_search", "fraud_search",
		// Healthy words the structural grammar must not break.
		"evergreen_search", "evergreen_mode",
		"alligator_search", "alligator_create",
		"allergy_search", "allergy_mode", "omnivore_create",
		"omnibus_create", "everest_create", "allure_mode",
		"automatic_search", "warehouse_search",
		"landlord_search", "banker_search",
		"counter_search", "tiller_search",
		"blackberry_search", "lockdown_search",
		"mailbox_search", "toolbox_search",
		"golden_search", "golden_mode", "coinage_search",
		"jewelry_search", "jewelry_create",
		"confidence_search", "pyramid_search",
		"scheme_search", "case_search", "purse_search",
		"drawer_search", "view_all_mode", "all_search_mode",
		"all_create", "ever_create", "weather_get",
		"file_transfer", "author_search", "ping_check",
		"export_report", "keyboard_check", "monkey_search",
		"accessibility_check", "alternative_search",
		"goddess_search", "news_latest", "stealth_search",
		"torchlight_search", "memory_search", "web_search",
		"scampi_search"} {
		if isNever(okName) {
			t.Fatalf("healthy tool rejected: %s", okName)
		}
	}
	for _, tool := range GeneralTools {
		if isNever(tool.Name) {
			t.Fatalf("general tool rejected: %s", tool.Name)
		}
		if err := svc.RegisterToolImplementation(tool); err != nil {
			t.Fatalf("general tool impl re-register: %s %v",
				tool.Name, err)
		}
	}
}
