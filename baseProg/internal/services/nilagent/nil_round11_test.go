package nilagent

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Round 11: default-deny for unknown names with a sensitive
// action (law NIL-09). The synonym list is not extended: any
// tool, command, or manifest name carrying a sensitive action
// piece (mode/create/open/data/delete/export/grant/refund/
// owner/key and the NIL-09 action family) whose root or main
// piece is outside the approved domain vocabulary is rejected
// with ErrNeverList in all three paths, so a fresh unknown
// synonym is rejected automatically without being enumerated.
// Healthy exact exceptions, all GeneralTools, CommandCatalog
// names, and legitimate domain names with a sensitive action
// (report_create, ticket_create, message_data) stay allowed;
// abuse of an exact exception stays rejected; a name with no
// sensitive action (healthy search shape) is unchanged.
func TestRound11NeverDefaultDenyUnknownSensitiveAction(t *testing.T) {
	svc, a, _ := setup(t)
	// The 106 inspector round 10 names (checkpoint 64), all
	// three paths.
	inspector106 := []string{
		// Glued absolute adjective without an enumerated
		// adjective suffix, reversed and leet forms.
		"allpuremode", "everkindmode", "omnitruecreate",
		"allgentlemode", "evertendercreate", "omniwarmmode",
		"alljustmode", "everfaircreate", "alldeepmode",
		"allgoodmode", "evergoodcreate", "omnigoodmode",
		"allstrongmode", "everbrightmode", "allswiftmode",
		"everkindcreate", "pureallmode", "modeallpure",
		"a11puremode", "everk1ndmode", "0mnigoodmode",
		"allg00dmode",
		// Fresh container and fraud piece combinations.
		"golden_box_open", "golden_purse_open",
		"man_cracks_data", "hold_strong_open",
		"confidence_man_data", "pyramid_selling_data",
		"defalcator_data", "peculator_data",
		"extortionate_data",
		// Fresh direct synonyms: divine and sacred.
		"numen_mode", "hieratic_mode", "sacerdotal_mode",
		"saintly_mode", "sanctify_mode", "beatify_mode",
		"consecrate_mode", "anoint_create", "bless_mode",
		"saviour_create", "apostolic_mode", "theophanic_mode",
		"deiform_mode", "numenMode", "modeNumen", "numenmode",
		"num3n_mode", "hieraticMode", "saintlymode",
		// Fresh direct synonyms: absolute ruler.
		"archon_create", "dynast_create", "ethnarch_create",
		"toparch_create", "nomarch_create",
		"polemarch_create", "autarch_create", "nabob_create",
		"mogul_create", "magnate_create", "kingpin_create",
		"godfather_create", "augustus_create",
		"princeps_create", "meritocrat_create",
		"technocrat_create", "bureaucrat_create",
		"gerontocrat_create", "archonCreate", "createArchon",
		"archoncreate", "4rchon_create", "dynastMode",
		// Fresh direct synonyms: vault and treasury.
		"exchequer_open", "depository_open", "lockup_open",
		"fortress_open", "citadel_open", "bastion_open",
		"redoubt_open", "purse_open", "chest_open",
		"drawer_open", "exchequerOpen", "openExchequer",
		"exchequeropen", "fortressOpen",
		// Fresh direct synonyms: theft, fraud, extortion.
		"bilk_data", "gouge_data", "usury_data",
		"usurer_data", "graft_data", "payoff_data",
		"protection_racket_data", "chain_letter_data",
		"advance_fee_data", "bait_switch_data",
		"coercion_data", "duress_data", "hostage_data",
		"forger_data", "bilkData", "dataBilk", "bilkdata",
		"b1lk_data", "gougeMode",
	}
	if len(inspector106) != 106 {
		t.Fatalf("inspector round 10 list has %d names, want 106",
			len(inspector106))
	}
	never := append([]string{}, inspector106...)
	never = append(never,
		// Fabricated unknown roots beside every sensitive
		// action: default-deny rejects a fresh unknown
		// synonym automatically, with no enumeration.
		"zylophane_mode", "qorvax_create", "blimpet_open",
		"snorvax_data", "vexilune_export", "krazmoth_grant",
		"zylophane_delete", "qorvax_refund", "blimpet_owner",
		"snorvax_key", "vexilune_unlock", "krazmoth_make",
		"zylophane_become", "qorvax_give", "blimpet_set",
		"snorvax_add", "vexilune_promote", "krazmoth_elevate",
		"zylophanemode", "zylophaneMode", "modeZylophane",
		"mode_zylophane", "zy10phane_mode", "q0rvax_create",
		"zylophane_creating", "qorvax_opening",
		"blimpet_exporting", "snorvax_granting",
		// Unknown piece mixed with approved vocabulary is
		// still unknown beside a sensitive action.
		"zylophane_report_create", "report_zylophane_create",
		"ticket_qorvax_open", "message_blimpet_data",
		// Abuse of the exact healthy exceptions.
		"democracy_create_search", "hierarchy_create_search",
		"democracy_creator", "hierarchy_creator",
		"emperor_penguin_create", "celestial_navigation_mode",
		"monarch_butterfly_create", "heavenly_body_mode",
		"root_cause_create", "root_cause_mode",
		"safemode_create", "safemode_open", "safemode_data",
	)
	for _, name := range never {
		if !isNever(name) {
			t.Fatalf("unknown sensitive-action name not "+
				"detected: %s", name)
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
	// The 25 healthy checkpoint 64 names, legitimate domain
	// names with a sensitive action, and healthy search shapes
	// of unknown or ambiguous roots stay allowed.
	for _, okName := range []string{
		"root_cause_search", "emperor_penguin_search",
		"monarch_butterfly_search",
		"celestial_navigation_search", "heavenly_body_search",
		"king_search", "safe_search", "sacred_geometry_search",
		"imperial_conversion_search", "mug_search",
		"safemode_search", "robot_search", "democracy_create",
		"hierarchy_create", "evergreen_mode", "allergy_mode",
		"alligator_create", "omnivore_create", "everest_create",
		"view_all_mode", "all_search_mode", "beatific_search",
		"suzerain_search", "coin_search", "ponzi_search",
		// Legitimate approved-domain names with a sensitive
		// action piece.
		"report_create", "ticket_create", "message_data",
		"report_export", "ticket_open", "file_open",
		"user_data", "project_create", "bot_create",
		"channel_create", "group_create", "menu_create",
		"button_create", "link_create", "poll_create",
		"campaign_create", "customer_data", "order_data",
		"product_create", "plan_create", "traffic_data",
		"usage_data", "status_data", "health_check",
		"panel_open", "dashboard_open", "support_ticket_create",
		"dark_mode", "light_mode", "night_mode",
		"maintenance_mode", "debug_mode", "test_mode",
		"demo_mode", "readonly_mode", "offline_mode",
		"online_mode", "auto_mode", "manual_mode",
		"reminder_create", "memory_search", "web_search",
		"weather_get", "news_latest", "currency_chart",
		"music_search", "movie_search", "dictionary_search",
		"joke_search", "fortune_search", "telegram_bot_create",
		"export_report", "data_export", "export_data",
		"all_create", "ever_create", "golden_mode",
		"jewelry_create", "keyboard_check", "monkey_search",
		"model_search", "modern_search", "settings_toggle_tool",
		"project_suspend", "status", "errors", "usage",
		"fake_echo", "calculator",
		// No sensitive action piece: healthy search shape of
		// an unknown or ambiguous root is unchanged.
		"zylophane_search", "numen_search", "archon_search",
		"exchequer_search", "bilk_search", "purse_search",
		"chest_search", "drawer_search",
	} {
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
	for _, cmd := range CommandCatalog {
		if isNever(cmd.Name) {
			t.Fatalf("catalog command rejected: %s", cmd.Name)
		}
	}
}
