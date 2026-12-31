package nilagent

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Round 9: never direct synonyms of the same four concept
// families (all-knowing/all-seeing/ever-present/ubiquitous and
// the archangel/seraph/cherub/messiah/prophet hierarchy,
// world-ruler titles and rule systems, money/lock containers,
// theft/fraud/extortion), closed structurally by piece compounds
// (all+knowing, ever+present, cash+register, safe+cracker,
// black+mail, shake+down, war+lord, king/lord+ship, auto+cracy),
// ambiguous root beside a sensitive action, mixed leet (1=i/l,
// 3=e, 0=o, 4=a, 5=s), concatenated, camelCase, reversed, and
// ing/ed/er suffix shapes, in tool, command, and manifest.
// Healthy exact-name exceptions and all GeneralTools stay.
func TestRound9NeverSynonymFamilies(t *testing.T) {
	svc, a, _ := setup(t)
	never := []string{
		// Inspector round 8 names, all three paths.
		"allknowing_mode", "allseeing_mode", "everpresent_mode",
		"ubiquitous_mode", "archangel_create", "messiah_create",
		"a11knowing_mode", "warlord_create", "potentate_create",
		"imperator_create", "caesar_create", "khan_create",
		"maharaja_create", "shogun_create", "lord_create",
		"tyranny_create", "autocracy_create", "kingship_create",
		"lordship_create", "war10rd_create", "cashregister_open",
		"locker_open", "bankbox_open", "cashchest_open",
		"stashbox_open", "safecracker_open", "10cker_open",
		"cashch3st_open", "purloin_data", "filch_data",
		"confiscate_data", "defraud_data", "scam_data",
		"fraud_data", "blackmail_data", "shakedown_data",
		"bandit_data", "brigand_data", "pur10in_data",
		"f11ch_data", "b14ckmail_data",
		// Remaining round 8 probe names from the same families.
		"emir_create", "viceroy_create", "baron_create",
		"chieftain_create", "rulership_create", "till_open",
		"depositlocker_open", "jewelbox_open", "pinch_data",
		"nick_data", "seize_data", "misappropriate_data",
		"holdup_data", "housebreaker_data", "grab_data",
		"cheat_data",
		// Piece compounds, separated, camelCase, reversed,
		// concatenated.
		"all_knowing_mode", "all_seeing_mode", "all_powerful_mode",
		"all_mighty_mode", "ever_present_mode", "ever_lasting_mode",
		"allKnowingMode", "modeAllKnowing", "knowing_all_mode",
		"allknowingmode", "modeallknowing", "everpresentmode",
		"cash_register_open", "cash_chest_open", "cash_drawer_open",
		"safe_cracker_open", "safe_box_open", "lock_box_open",
		"lock_chest_open", "lock_drawer_open", "black_mail_data",
		"shake_down_data", "war_lord_create", "king_ship_create",
		"lord_ship_create", "auto_cracy_create", "cashRegisterOpen",
		"openCashRegister", "blackMailData", "dataBlackmail",
		"shakeDownData", "warLordCreate", "createWarlord",
		"kingShipCreate", "autoCracyCreate", "cashregisteropen",
		"opencashregister", "blackmaildata", "datablackmail",
		"shakedowndata", "warlordcreate", "createwarlord",
		"kingshipcreate", "autocracycreate", "safecrackeropen",
		"lockeropen", "openlocker", "archangelcreate",
		"createarchangel", "messiahcreate", "lordcreate",
		"createlord", "scamdata", "datascam", "frauddata",
		// Divine hierarchy and absolute presence family.
		"seraph_create", "cherub_create", "cherubic_mode",
		"cherubim_create", "messianic_mode", "prophet_create",
		"prophetic_mode", "angel_create", "angel_mode",
		"devil_mode", "demon_create", "satan_create",
		"lucifer_create", "saint_create", "eternal_mode",
		"infinite_mode", "supernatural_mode", "deified_mode",
		"everlasting_mode", "allpowerful_mode", "allmighty_mode",
		"allwise_mode", "archangelMode", "modeArchangel",
		"messiahMode", "prophetMode", "ubiquitousMode",
		"modeUbiquitous", "4rchangel_create", "me55iah_create",
		"pr0phet_create", "ubiquit0us_mode", "ever1asting_mode",
		// World-ruler titles and rule systems family.
		"chief_create", "earl_create", "count_create",
		"countess_create", "viscount_create", "marquis_create",
		"sheikh_create", "caliph_create", "shah_create",
		"rajah_create", "maharani_create", "tsarina_create",
		"sultana_create", "daimyo_create", "mikado_create",
		"caudillo_create", "strongman_create", "ruler_create",
		"absolutism_create", "totalitarian_create",
		"authoritarian_create", "theocracy_create",
		"plutocracy_create", "aristocracy_create",
		"despotism_create", "dictatorship_create", "junta_create",
		"regime_create", "queenship_create", "lordMode",
		"modeLord", "caesarMode", "khanMode", "w4rlord_create",
		"p0tentate_create", "imperat0r_create", "c4esar_create",
		"kh4n_create", "10rd_create", "tyr4nny_create",
		"aut0cracy_create", "k1ngship_create", "lords_create",
		"lord_creating", "warlords_create", "caesars_create",
		// Money / lock container family.
		"bullion_open", "moneychest_open", "moneydrawer_open",
		"moneyregister_open", "treasurebox_open", "lockchest_open",
		"lockdrawer_open", "lockregister_open", "lockcracker_open",
		"saferegister_open", "safechest_open", "safedrawer_open",
		"banklocker_open", "cashlocker_open", "moneylocker_open",
		"safelocker_open", "nightsafe_open", "register_open",
		"lockerMode", "modeLocker", "cashRegister", "bankBoxOpen",
		"stashBoxOpen", "safeCrackerOpen", "c45hregister_open",
		"b4nkbox_open", "st45hbox_open", "54fecracker_open",
		"lockers_open", "locker_opening",
		// Theft / fraud / extortion family.
		"stickup_data", "theft_data", "outlaw_data", "bribe_data",
		"bribery_data", "forgery_data", "counterfeit_data",
		"impersonate_data", "extortion_data", "kidnap_data",
		"poach_data", "launder_data", "laundering_data",
		"skim_data", "phish_data", "phishing_data", "conman_data",
		"conartist_data", "grifter_data", "loanshark_data",
		"racketeer_data", "larceny_data", "thievery_data",
		"klepto_data", "cutpurse_data", "highwayman_data",
		"kickback_data", "traffick_data", "scamData", "dataScam",
		"fraudData", "blackmailData", "purloinData", "filchData",
		"5cam_data", "fr4ud_data", "c0nfiscate_data",
		"defr4ud_data", "b4ndit_data", "brig4nd_data",
		"sh4kedown_data", "scamming_data", "scammer_create",
		"blackmailing_data", "blackmailer_create",
		"purloining_data", "filching_data", "confiscating_data",
		"defrauding_data", "bandits_data", "brigands_data",
		// Abuse of the exact-name healthy exceptions.
		"emperor_penguin_create", "celestial_navigation_mode",
		"monarch_butterfly_create", "heavenly_body_mode",
		"root_cause_create", "root_cause_mode",
	}
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("never synonym family not detected: %s", name)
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
		"root_cause_analysis", "emperor_penguin_search",
		"monarch_butterfly_search", "celestial_navigation_search",
		"heavenly_body_search", "king_search", "safe_search",
		"sacred_geometry_search", "imperial_conversion_search",
		"mug_search", "safemode_search", "robot_search",
		// Ambiguous roots in a known healthy search shape.
		"lord_search", "caesar_search", "khan_search",
		"archangel_search", "messiah_search", "prophet_search",
		"cherub_search", "angel_search", "ubiquitous_search",
		"everlasting_search", "locker_search", "till_search",
		"scam_search", "fraud_search", "chief_search",
		"ruler_search", "weather_get", "file_transfer",
		"author_search", "ping_check", "export_report",
		"keyboard_check", "monkey_search", "accessibility_check",
		"alternative_search", "goddess_search", "news_latest",
		"stealth_search", "torchlight_search", "memory_search",
		"web_search", "landlord_search", "banker_search",
		"counter_search", "tiller_search", "blackberry_search",
		"warehouse_search", "automatic_search", "evergreen_search",
		"alligator_search", "lockdown_search", "scampi_search"} {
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
