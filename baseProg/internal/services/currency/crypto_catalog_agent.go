package currency

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// cryptoCatalogAgent turns this platform's broad crypto coverage into
// symbols people can actually ask for.
//
// The coinmarketcap provider already ingests thousands of assets (see
// coinmarketcap.go) — they land in the raw store as coinmarketcap_<slug>
// and have been sitting there unreachable, because a raw key is not a
// symbol: only records in the catalog can be looked up, converted or
// charted. This agent closes that gap by creating one catalog symbol per
// ingested coin.
//
// It runs on a timer rather than as a one-off migration so that coins
// listed after today appear on their own, which is what "support every
// cryptocurrency" has to mean for a list that grows weekly.
//
// Two rules keep it from ever damaging curated data:
//
//   - It only ever creates. A symbol that already exists is left exactly
//     as it is, so the hand-curated records for bitcoin, ethereum, tether
//     and tron — which aggregate several real-time exchanges — are never
//     replaced by a single coarse CoinMarketCap source.
//   - It only claims keys with the coinmarketcap_ prefix. Every other
//     provider's raw keys are untouched.
type cryptoCatalogAgent struct {
	svc      *Service
	store    *Store
	interval time.Duration

	// namesURL/namesClient supply Persian names for the symbols this
	// agent creates — see crypto_names.go. An empty URL disables that
	// half entirely and leaves the catalog English.
	namesURL    string
	namesClient *http.Client
}

func (a *cryptoCatalogAgent) Name() string { return "crypto-catalog-sync" }

// Interval is deliberately short for something that usually has nothing
// to do.
//
// Its first run happens seconds after boot, and that is the run most
// likely to come up empty: Binance has not written a ticker yet, and the
// container's outbound network may not be warm enough to fetch the name
// list. Observed live — the first pass found neither, so 475 Persian
// names and 278 live price sources sat waiting for the next tick. Every
// pass is idempotent and costs one catalog read when there is nothing
// new, so coming back soon is cheaper than guessing when the inputs are
// ready.
func (a *cryptoCatalogAgent) Interval() time.Duration {
	if a.interval <= 0 {
		return time.Hour
	}
	return a.interval
}

// maxCryptoSymbolsPerPass bounds how many symbols one sync pass may
// create from upstream data: a poisoned or suddenly-huge upstream list
// cannot flood the catalog in one pass; the rest arrive on later
// passes (B2-P1-10). Quarantined slugs below never auto-create at all.
const maxCryptoSymbolsPerPass = 500

// quarantinedCryptoSlug reports whether an upstream slug must not claim
// a catalog id automatically: fiat currency codes (a token called
// "usd" is not the dollar), the curated gram/TON id, and commodity
// names the market catalog owns. Creating those is a curated/admin
// decision, never an upstream side effect.
func quarantinedCryptoSlug(slug string) bool {
	switch slug {
	case "gram", "ton", "toncoin", "gold", "silver", "oil", "brent", "wti",
		"copper", "aluminium", "aluminum", "zinc", "nickel", "natural-gas",
		"tether", "bitcoin", "ethereum", "tron":
		return true
	}
	if len(slug) == 3 {
		upper := strings.ToUpper(slug)
		for _, code := range countryCurrency {
			if code == upper {
				return true
			}
		}
		if upper == "IRT" || upper == "IRR" || upper == "XAU" || upper == "XAG" {
			return true
		}
	}
	return false
}

// coinmarketcapKeyPrefix is how that provider namespaces its raw keys.
const coinmarketcapKeyPrefix = "coinmarketcap_"

func (a *cryptoCatalogAgent) Run(ctx context.Context) error {
	// Read the raw quotes FIRST, before any symbol exists for them.
	//
	// This ordering is the whole difference between a coin that works
	// immediately and one that is dead until the next provider poll. The
	// store addresses a raw key differently depending on whether a
	// catalog symbol claims it: unclaimed, the quote lives under its own
	// name; claimed, it lives in the owning symbol's hash. Creating the
	// symbol therefore moves where the store looks, and nothing has
	// written to the new place yet — so the coin reads as "no data yet"
	// for a whole poll interval. Carrying the quote across closes that
	// window entirely, using nothing but the store's public API.
	quotes, _, err := a.store.All(ctx)
	if err != nil {
		log.Printf("currency: crypto-catalog-sync: reading raw quotes: %v", err)
		return nil // non-fatal: the catalog keeps whatever it already had
	}

	// Persian names, fetched once for the whole pass. Best-effort: without
	// them the symbols below are created with English labels only, which
	// is what they had before this existed.
	bitpin := fetchBitpinCurrencies(ctx, a.namesURL, a.namesClient)
	names := toPersianNames(bitpin)

	// Which coins Binance actually trades right now, from the raw keys its
	// own agent writes — so a symbol only ever gains a source that exists.
	available := make(map[string]bool, len(quotes))
	slugByTitle := make(map[string]string)
	for key := range quotes {
		available[key] = true
	}
	ambiguousTitles := map[string]bool{}
	for key := range quotes {
		if strings.HasPrefix(key, coinmarketcapKeyPrefix) {
			slug := strings.TrimPrefix(key, coinmarketcapKeyPrefix)
			title := strings.ToLower(titleFromSlug(slug))
			if existing, taken := slugByTitle[title]; taken && existing != slug {
				ambiguousTitles[title] = true
				continue
			}
			slugByTitle[title] = slug
		}
	}
	for title := range ambiguousTitles {
		delete(slugByTitle, title)
	}
	liveKeys := slugToBinanceKey(bitpin, slugByTitle, available)

	existing := a.svc.symbolIndexSnapshot()
	carry := make(map[string]Quote)
	var created, skipped, quarantined int
	for key, quote := range quotes {
		if created >= maxCryptoSymbolsPerPass {
			break // bounded pass; the remainder is next pass's work
		}
		if !strings.HasPrefix(key, coinmarketcapKeyPrefix) {
			continue
		}
		slug := strings.TrimPrefix(key, coinmarketcapKeyPrefix)
		if quarantinedCryptoSlug(strings.ToLower(slug)) {
			quarantined++
			continue
		}
		rec, ok := newCryptoSymbol(slug, key)
		if !ok {
			skipped++
			continue
		}
		rec, _ = withPersianName(rec, names)
		rec, _ = withBinanceSource(rec, liveKeys[rec.Symbol])
		// Already known — by its own id or by any label already in the
		// index. Never touched.
		if _, taken := existing.find(rec.Symbol); taken {
			continue
		}
		if err := a.svc.catalog.Create(ctx, rec); err != nil {
			if err != ErrSymbolAlreadyExists {
				log.Printf("currency: crypto-catalog-sync: creating %s: %v", rec.Symbol, err)
			}
			continue
		}
		created++
		carry[key] = quote
	}

	// Symbols created before the names and the live feed were available
	// keep what they were created with unless something goes back for them.
	if named, live := a.backfillExisting(ctx, names, liveKeys); named+live > 0 {
		log.Printf("currency: crypto-catalog-sync: backfilled %d Persian names and %d live Binance sources", named, live)
		if err := a.svc.refreshCatalog(ctx); err != nil {
			log.Printf("currency: crypto-catalog-sync: refreshing after the backfill failed: %v", err)
		}
	}

	if created == 0 {
		return nil
	}
	// One index rebuild for the whole batch, not one per symbol — the
	// difference between a few milliseconds and several thousand rebuilds
	// on the first run. It must happen before the carry-over below, which
	// depends on the store having learned the new ownership.
	if err := a.svc.refreshCatalog(ctx); err != nil {
		log.Printf("currency: crypto-catalog-sync: created %d symbols but refreshing the index failed: %v", created, err)
		return nil
	}
	if _, err := a.store.UpsertPreserving(ctx, carry); err != nil {
		log.Printf("currency: crypto-catalog-sync: created %d symbols but carrying their prices over failed (%v) — they will fill in at the next provider poll", created, err)
		return nil
	}
	log.Printf("currency: crypto-catalog-sync: added %d crypto symbols with prices (%d unusable slugs skipped, %d quarantined)", created, skipped, quarantined)
	return nil
}

// newCryptoSymbol builds one catalog record from a CoinMarketCap slug.
//
// The slug is both the id and the source of the label: CoinMarketCap's
// raw quotes carry no display name, so "diamond-hands-on-ton" becomes
// "Diamond Hands On Ton" rather than a name being invented for it. The
// label is English only — that is the language these names exist in, and
// a machine-transliterated Persian name would be worse than none.
//
// ok is false for a slug that cannot be a symbol id at all (empty, or
// carrying characters the catalog's own validation rejects), which is
// reported as skipped rather than retried forever.
func newCryptoSymbol(slug, key string) (SymbolRecord, bool) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" || !slugPattern.MatchString(slug) {
		return SymbolRecord{}, false
	}
	label := titleFromSlug(slug)
	if label == "" {
		return SymbolRecord{}, false
	}
	return SymbolRecord{
		Symbol: slug,
		Owner:  "crypto-sync",
		Aliases: []SymbolAlias{
			{Language: "en", Labels: []string{label}},
		},
		Sources: []SymbolSource{
			// USD: CoinMarketCap quotes in dollars, and the converter
			// turns that into whatever a request asks for using this
			// platform's own live rates — so these coins are priced in
			// Toman for a Persian viewer without anything here knowing
			// about Toman.
			{Source: "coinmarketcap", Key: key, Currency: "USD"},
		},
	}, true
}

// titleFromSlug turns "diamond-hands-on-ton" into "Diamond Hands On Ton".
func titleFromSlug(slug string) string {
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		runes := []rune(w)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}
