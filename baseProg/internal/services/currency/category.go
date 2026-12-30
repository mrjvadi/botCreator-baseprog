package currency

import "strings"

// categoryForKey groups a raw store key into a coarse category so Redis
// keys aren't one flat, undifferentiated list (see quoteKey in store.go) —
// e.g. "currency:gold:geram18" instead of "currency:geram18" sitting next
// to "currency:price_dollar_rl" and "currency:wallex_btctmn" with nothing
// to tell them apart on a `SCAN`.
//
// Resolution order, most confident first:
//  1. wallex_/tabdeal_ prefix — both sources only trade crypto pairs.
//     1b. biquoteKeyCategory — biquote carries several asset classes, so
//     its prefix says nothing and each instrument is named.
//  2. tgjuKeyCategory (generated, see internal/services/currency/gen) —
//     tgju's own category batches, cross-checked against the live feed.
//  3. Pattern-based fallback below, covering the ~500 raw tgju keys no
//     category batch matches (world forex cross-rates, IME
//     funds/futures/options, misc commodities/indices, ...) — derived by
//     inspecting the actual remaining key set, not guessed blind.
//
// Anything none of these confidently explain lands in "other" rather than
// a wrong guess — same philosophy as currencyForTGJUKey in tgju.go.
func categoryForKey(name string) string {
	switch {
	case strings.HasPrefix(name, "wallex_"), strings.HasPrefix(name, "tabdeal_"):
		return "crypto"
	}
	if c, ok := biquoteKeyCategory[name]; ok {
		return c
	}
	if c, ok := tgjuKeyCategory[name]; ok {
		return c
	}
	switch {
	case strings.HasPrefix(name, "crypto"):
		return "crypto"
	case name == "tether_gold_xaut":
		return "crypto"
	case strings.HasSuffix(name, "-irr"):
		// Bare crypto tickers ("btc-irr", "eth-irr", "usdt-irr", ...) —
		// tgju keys carrying "crypto-" already matched above or are in
		// tgjuKeyCategory; anything else ending "-irr" this late is a
		// short ticker code, verified against the actual remaining key set.
		return "crypto"
	case strings.HasPrefix(name, "price_"):
		return "fx"
	case strings.HasPrefix(name, "ice_"), strings.HasPrefix(name, "diff_"):
		return "fx"
	case strings.HasSuffix(name, "-ask"), strings.HasSuffix(name, "-bid"), strings.HasSuffix(name, "_bid"), strings.HasSuffix(name, "_usd"):
		return "fx"
	case strings.HasPrefix(name, "ex") && strings.HasSuffix(name, "sell"):
		return "fx"
	case strings.HasPrefix(name, "ime_option"):
		return "option"
	case strings.HasPrefix(name, "ime_futures"), strings.HasPrefix(name, "ime_future"):
		return "future"
	case strings.HasPrefix(name, "ime_fund"):
		return "fund"
	case strings.HasPrefix(name, "ime_indices"):
		return "index"
	case strings.HasPrefix(name, "ime_"):
		return "commodity"
	case strings.HasPrefix(name, "base-"), strings.HasPrefix(name, "base_"):
		return "metal"
	case strings.HasPrefix(name, "bourse"), strings.Contains(name, "nasdaq"), strings.Contains(name, "dow_jones"), strings.Contains(name, "s_p_500"):
		return "index"
	case strings.HasPrefix(name, "oil"):
		return "energy"
	case strings.HasPrefix(name, "commodity"):
		return "commodity"
	case strings.HasPrefix(name, "geram"), strings.HasPrefix(name, "mesghal"), strings.HasPrefix(name, "ons"), strings.HasPrefix(name, "gold"):
		return "gold"
	case strings.HasPrefix(name, "sekee"), strings.HasPrefix(name, "sekeb"), strings.HasPrefix(name, "nim"), strings.HasPrefix(name, "rob"), strings.HasPrefix(name, "coin"):
		return "coin"
	case name == "silver_925", name == "silver_999", name == "nickel", name == "zinc",
		name == "cobalt", name == "molybdenum", name == "aluminium", name == "copperp":
		return "metal"
	default:
		return "other"
	}
}

// biquoteKeyCategory names each biquote instrument's category. Unlike
// wallex/tabdeal, whose prefix alone is enough because they only trade
// crypto, biquote carries energy and metals side by side, so nothing
// about the key says which one an instrument is.
//
// Leaving these to fall through to "other" is not the harmless default it
// looks like. A symbol's category decides which Redis hash its quotes
// physically live in, and the category is read off the symbol's FIRST
// source — so putting biquote in front of tgju for oil and the metals
// moved every one of them out of "energy"/"metal" and into "other",
// stranding their existing data and dropping them out of category
// browsing. A source-priority edit must not be able to reclassify the
// catalog; naming the instruments here is what stops it.
var biquoteKeyCategory = map[string]string{
	"biquote_ukoil":  "energy",
	"biquote_usoil":  "energy",
	"biquote_xngusd": "energy",
	"biquote_ngas":   "energy",
	"biquote_xauusd": "gold",
	"biquote_xagusd": "metal",
	"biquote_xptusd": "metal",
	"biquote_xpdusd": "metal",
	"biquote_xcuusd": "metal",
	"biquote_xalusd": "metal",
	"biquote_xniusd": "metal",
	"biquote_xznusd": "metal",
	"biquote_xpbusd": "metal",
}
