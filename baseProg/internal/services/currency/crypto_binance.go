package currency

import (
	"strings"
)

// crypto_binance.go attaches a live price feed to the generated crypto
// catalog.
//
// Those symbols are built from CoinMarketCap, which this service polls
// hourly — deliberately, because the call is slow and costs credits. That
// is fine as reference breadth and poor as a price: the number can be an
// hour old, and a symbol that records one point an hour has essentially no
// chart. Binance publishes most of the same coins as a live stream, once a
// second, and this service already ingests it.
//
// What stands between the two is naming. Binance trades tickers
// (SOLUSDT), CoinMarketCap lists slugs (solana), and neither knows about
// the other. Bitpin's currency list happens to carry both a code and a
// title, so it is the bridge: SOL -> "Solana" -> solana.
//
// Where the bridge holds, the symbol gets both sources with Binance first.

// binanceQuoteAsset is the quote side this join looks for. USDT pairs are
// the broadest market on Binance by a wide margin, and this service
// already treats a USDT quote as USD-native (see binance_ws.go).
const binanceQuoteAsset = "usdt"

// binanceKeyForCode builds the raw store key the Binance agent writes for
// a coin's USDT pair — binanceKey("SOLUSDT") in that agent's own terms.
func binanceKeyForCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return ""
	}
	return "binance_" + code + binanceQuoteAsset
}

// slugToBinanceKey maps CoinMarketCap slugs to Binance raw keys, for the
// coins where the bridge holds and Binance actually trades the pair.
//
// available is the set of raw keys the store currently has, so a symbol
// only ever gains a source that exists: Binance lists a few thousand
// pairs, Bitpin names a few hundred coins, and the overlap is what can
// honestly be wired up. A pair Binance does not trade is simply left with
// its hourly source rather than pointed at a key nothing writes.
func slugToBinanceKey(bitpin []bitpinCurrency, slugByTitle map[string]string, available map[string]bool) map[string]string {
	out := make(map[string]string)
	for _, c := range bitpin {
		key := binanceKeyForCode(c.Code)
		if key == "" || !available[key] {
			continue
		}
		// Every name this title answers to, so a renamed coin — Bitpin
		// titles Toncoin "Gram (prev. Toncoin)" — still finds its slug.
		for _, title := range titleKeys(c.Title) {
			slug, ok := slugByTitle[title]
			if !ok {
				continue
			}
			if _, taken := out[slug]; !taken {
				out[slug] = key
			}
		}
	}
	return out
}

// withBinanceSource adds the live source to rec, ahead of the hourly one,
// and reports whether anything changed.
//
// Ordering is the point, not decoration: these records aggregate by
// "priority" so the first source that is healthy wins, which is how a
// live price takes precedence over an hour-old one without discarding the
// fallback.
func withBinanceSource(rec SymbolRecord, key string) (SymbolRecord, bool) {
	if key == "" {
		return rec, false
	}
	for _, src := range rec.Sources {
		if src.Key == key {
			return rec, false
		}
	}
	rec.Aggregate = "priority"
	rec.Sources = append([]SymbolSource{{
		Source:   "binance",
		Key:      key,
		Currency: "USD",
	}}, rec.Sources...)
	return rec, true
}
