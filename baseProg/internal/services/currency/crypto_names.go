package currency

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// crypto_names.go supplies Persian names for the crypto catalog.
//
// The catalog this platform generates from CoinMarketCap carries English
// labels only, because a slug is all the upstream gives: "solana" becomes
// "Solana" and that is the end of it. For a Persian reader that is not a
// name, it is a transliteration they have to do themselves — and it is
// what every card, message and listing would show them.
//
// Bitpin publishes a currency list with both an English and a Persian
// title, which is the one place on this platform that already knows
// "Solana" is "سولانا". It covers the coins Iranians actually trade —
// several hundred of the several thousand listed — and nothing else has a
// Persian name to give, because the long tail genuinely does not have one:
// Persian crypto writing uses the Latin name for those.
//
// Entirely best-effort. An unreachable Bitpin means the catalog keeps its
// English labels, which is what it had before.

// bitpinCurrenciesURL is the public currency list. Distinct from the
// ticker endpoint bitpin.go polls for prices — this one is names.
const bitpinCurrenciesURL = "https://api.bitpin.org/v4/mkt/currencies/"

// bitpinCurrency is the part of Bitpin's currency list this service uses:
// a coin's ticker code, its English title and its Persian one. The code is
// what bridges to Binance (crypto_binance.go); the titles are what bridge
// to CoinMarketCap's slugs and give a Persian name.
type bitpinCurrency struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	TitleFa string `json:"title_fa"`
}

// persianNames maps a lowercased English title to its Persian name.
type persianNames map[string]string

// fetchBitpinCurrencies returns Bitpin's currency list. A nil slice (any
// failure at all) simply means this cycle runs without the names and the
// Binance bridge it would have supplied.
func fetchBitpinCurrencies(ctx context.Context, url string, client *http.Client) []bitpinCurrency {
	if url == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var list []bitpinCurrency
	body, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil || int64(len(body)) > 8<<20 {
		return nil // oversized/truncated list is explicit no-names, never partial
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil
	}
	return list
}

// titleKeys returns the lookup keys a Bitpin title should answer to: the
// title itself, and — when the title carries a parenthetical note — the
// part before it.
//
// Bitpin annotates renamed coins in the title: Toncoin is listed as "Gram
// (prev. Toncoin)". An upstream slug only ever carries the bare name
// ("gram"), so an exact match misses every renamed coin, which is how TON
// ended up in the catalog with no Persian name, no icon and no live price
// despite Bitpin having all three.
func titleKeys(title string) []string {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	keys := []string{strings.ToLower(title)}
	if i := strings.Index(title, "("); i > 0 {
		if base := strings.ToLower(strings.TrimSpace(title[:i])); base != "" && base != keys[0] {
			keys = append(keys, base)
		}
	}
	return keys
}

// toPersianNames indexes the list by English title.
func toPersianNames(list []bitpinCurrency) persianNames {
	out := make(persianNames, len(list))
	for _, c := range list {
		name := strings.TrimSpace(c.TitleFa)
		// A "Persian" name that is just the English one repeated adds
		// nothing and would only make the catalog look bilingual when it
		// isn't.
		if name == "" || strings.EqualFold(name, c.Title) {
			continue
		}
		for _, key := range titleKeys(c.Title) {
			// First one wins: "Gram (prev. Toncoin)" claims "gram", and a
			// later coin literally titled "Gram" would not displace it.
			if _, taken := out[key]; !taken {
				out[key] = name
			}
		}
	}
	return out
}

// lookup returns the Persian name for an English label.
func (n persianNames) lookup(englishLabel string) (string, bool) {
	if n == nil {
		return "", false
	}
	name, ok := n[strings.ToLower(strings.TrimSpace(englishLabel))]
	return name, ok
}

// withPersianName returns rec with a Persian alias added, and reports
// whether anything changed. An existing Persian alias is never replaced —
// a name someone curated by hand outranks one matched by title.
func withPersianName(rec SymbolRecord, names persianNames) (SymbolRecord, bool) {
	for _, a := range rec.Aliases {
		if a.Language == "fa" && len(a.Labels) > 0 {
			return rec, false
		}
	}
	english := ""
	for _, a := range rec.Aliases {
		if a.Language == "en" && len(a.Labels) > 0 {
			english = a.Labels[0]
			break
		}
	}
	name, ok := names.lookup(english)
	if !ok {
		return rec, false
	}
	rec.Aliases = append(rec.Aliases, SymbolAlias{Language: "fa", Labels: []string{name}})
	return rec, true
}

// ownedByCryptoSync reports whether a record is one this agent created:
// exactly one source, and that source is CoinMarketCap.
//
// The test is deliberately narrow. Anything hand-curated — bitcoin,
// ethereum, tether and tron all aggregate several real-time exchanges —
// fails it, and is therefore never modified by the backfill below.
func ownedByCryptoSync(rec SymbolRecord) bool {
	if rec.Owner != "" {
		return rec.Owner == "crypto-sync"
	}
	// Legacy pre-owner record: the narrow shape test, until its first
	// admin edit stamps ownership. CAS still protects a concurrent edit.
	return len(rec.Sources) == 1 && rec.Sources[0].Source == "coinmarketcap"
}

// backfillExisting brings already-created crypto symbols up to date: a
// Persian name, and a live Binance source ahead of the hourly one.
//
// Needed because the agent only ever creates. The first run added
// thousands of symbols with English labels and a single hourly source,
// and without this they would keep both forever no matter what became
// available afterwards.
func (a *cryptoCatalogAgent) backfillExisting(ctx context.Context, names persianNames, liveKeys map[string]string) (named, live int) {
	if len(names) == 0 && len(liveKeys) == 0 {
		return 0, 0
	}
	records, err := a.svc.catalog.LoadAll(ctx)
	if err != nil {
		return 0, 0
	}
	for _, rec := range records {
		if !ownedByCryptoSync(rec) {
			continue
		}
		next, gotName := withPersianName(rec, names)
		next, gotLive := withBinanceSource(next, liveKeys[rec.Symbol])
		if !gotName && !gotLive {
			continue
		}
		if err := a.svc.catalog.Update(ctx, next); err != nil {
			continue
		}
		if gotName {
			named++
		}
		if gotLive {
			live++
		}
	}
	return named, live
}

// newNamesClient is the HTTP client the name fetch uses — separate from
// the price providers' so a slow name list can never eat into a price
// fetch's budget.
func newNamesClient() *http.Client { return &http.Client{Timeout: 30 * time.Second} }
