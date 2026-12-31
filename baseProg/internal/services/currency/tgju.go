package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Quote is one normalized price item from tgju (currency, gold, coin, crypto).
type Quote struct {
	Key       string  `json:"key"`
	Price     float64 `json:"price"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Change    float64 `json:"change"`
	ChangePct float64 `json:"change_pct"`
	Direction string  `json:"direction,omitempty"` // "high" | "low" | ""
	UpdatedAt string  `json:"updated_at"`
	// Currency is the quote's unit, when confidently known: "IRT" (Toman
	// — every Iranian-market price this service stores, from any source,
	// normalizes to this; see tgju.go's normalizeRialToToman), "IRR"
	// (Rial — only ever seen transiently, or from a quote fed in
	// directly rather than through a normalizing fetch), or "USD". Empty
	// means not verified — see currencyForKey. Populated per-source
	// (tgju/wallex_ws/tabdeal_ws/binance_ws/kraken_ws/nobitex_ws/bitpin),
	// not guessed here in this shared type. This exists because a bare
	// price number is genuinely ambiguous otherwise: item/latest used to
	// return neither with any unit at all — only the /symbol endpoint's
	// internal averaging logic knew.
	Currency string `json:"currency,omitempty"`

	// Source names which provider produced this quote ("tgju" | "wallex" |
	// …) — internal lineage only, stamped by quality.go's applyQuality at
	// ingestion. Deliberately `json:"-"`: which upstream a price came from
	// is this platform's own business and must never reach a consumer, so
	// it is never serialized — not into Redis, not into an API response,
	// not into an event. Nothing reads it back (it was pure output
	// lineage), so dropping it from the wire costs no behavior. Operators
	// still see per-source detail through the admin-facing /providers and
	// /quality endpoints, which is where source identity belongs.
	Source string `json:"-"`

	// Quality/QualityReason are this quote's data-quality verdict from
	// quality.go's deterministic rules: "" (the common case) means no
	// issue found; "warning" means kept but flagged (e.g. an unusually
	// large jump vs. the previous price); "invalid" means the price is
	// kept but something about it (today: its timestamp) couldn't be
	// trusted. Never gates whether a quote is stored — only zero/negative
	// prices are dropped outright, see applyQuality.
	Quality       string `json:"quality,omitempty"`
	QualityReason string `json:"quality_reason,omitempty"`

	// ReceivedAt is the Unix second the source last really confirmed
	// this price: stamped by Store.UpsertAll on a real delivery
	// (including an unchanged price), preserved — never advanced — by
	// internal rewrites (carry-over, reassert, derived quotes inherit
	// their oldest effective input) via Store.UpsertPreserving. It is
	// the real-age signal LAW-BASEPROG-CURRENCY-31/32 gates the money
	// path on; UpdatedAt alone cannot serve, since its meaning and
	// zone differ per source. 0 means unknown age, never fresh.
	ReceivedAt int64 `json:"received_at,omitempty"`
}

type tgjuClient struct {
	url  string
	http *http.Client

	// keyCurrency returns the live catalog's tgju key→currency map,
	// rebuilt fresh on every call (see buildTGJUCurrencyIndex) rather
	// than captured once at construction — a real incident showed why:
	// an admin-panel catalog edit to a tgju source's declared currency
	// (fixing a stale "IRR" label to the wrong "IRT") took effect
	// immediately in /symbol's own reads (which already go through the
	// live symbolIndexSnapshot), but this client kept using its
	// original frozen-at-startup map, so fetchAll kept mis-detecting
	// the key's currency and silently re-storing a 10x-wrong Toman
	// value on every poll until the process was restarted. Recomputing
	// this once per fetchAll (not per key) is cheap enough at tgju's
	// own ~1/minute poll cadence to not need caching.
	keyCurrency func() map[string]string
}

type tgjuItem struct {
	P  string          `json:"p"`
	H  string          `json:"h"`
	L  string          `json:"l"`
	D  string          `json:"d"`
	Dp json.RawMessage `json:"dp"`
	Dt string          `json:"dt"`
	Ts string          `json:"ts"`
}

type tgjuResponse struct {
	Current map[string]tgjuItem `json:"current"`
}

func (c *tgjuClient) fetchAll(ctx context.Context) (map[string]Quote, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; baseprog/1.0)")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tgju: unexpected status %d", resp.StatusCode)
	}
	var body tgjuResponse
	if err := decodeBoundedJSON(resp.Body, maxHTTPBodyBytes, &body); err != nil {
		return nil, fmt.Errorf("tgju: decode: %w", err)
	}
	if len(body.Current) > maxUpstreamKeys {
		return nil, fmt.Errorf("tgju: %d keys exceeds cap %d", len(body.Current), maxUpstreamKeys)
	}
	var keyCurrency map[string]string
	if c.keyCurrency != nil { // nil in a bare/test-constructed client — falls back to currencyForKey's naming-pattern heuristics only
		keyCurrency = c.keyCurrency() // resolved fresh from the live catalog once per fetch cycle, not cached across cycles — see the field's own doc comment
	}
	quotes := make(map[string]Quote, len(body.Current))
	for key, it := range body.Current {
		if !validUpstreamKey(key) {
			continue
		}
		price, ok := parseNumber(it.P)
		if !ok {
			continue // item without a usable price
		}
		q := Quote{Key: key, Price: price, Direction: it.Dt, UpdatedAt: it.Ts, Currency: c.currencyForKey(key, keyCurrency)}
		q.High, _ = parseNumber(it.H)
		q.Low, _ = parseNumber(it.L)
		q.Change, _ = parseNumber(it.D)
		q.ChangePct, _ = parseNumber(strings.Trim(string(it.Dp), `"`))
		normalizeRialToToman(&q)
		quotes[key] = q
	}
	return quotes, nil
}

// normalizeRialToToman converts a Rial-denominated quote (tgju's own
// native unit) into Toman in place — every Iranian-market price this
// service stores (gold, coins, world-currency FX rates like
// price_dollar_rl, ...) is meant to read as Toman, matching what
// Wallex/Tabdeal/Nobitex/Bitpin already store, so this happens once at
// ingestion rather than leaving raw Rial values for every caller/consumer
// to remember to convert. A quote whose currency isn't confidently "IRR"
// (already-USD-tagged crypto entries, or the unconfident "" case) is left
// untouched — see currencyForKey's own "never guess" rule, which this
// doesn't override.
func normalizeRialToToman(q *Quote) {
	if q.Currency != "IRR" {
		return
	}
	q.Price /= 10
	q.High /= 10
	q.Low /= 10
	q.Change /= 10
	q.Currency = "IRT"
}

// buildTGJUCurrencyIndex maps every tgju key already verified via a
// loaded symbol record (the live catalog, see symbolstore.go) to its
// confirmed currency — the authoritative source when a key is in it.
func buildTGJUCurrencyIndex(records []SymbolRecord) map[string]string {
	m := map[string]string{}
	for _, sym := range records {
		for _, src := range sym.Sources {
			if src.Source == "tgju" {
				m[src.Key] = src.Currency
			}
		}
	}
	return m
}

// currencyForKey returns a tgju key's quote currency when it can be
// determined confidently, "" otherwise (never guessed) — tgju's raw
// ajax.json items carry no currency/unit field at all, so this is the
// only source of truth available:
//
//  1. keyCurrency, if this key is one of the live catalog's curated
//     symbols — resolved fresh per fetch cycle by the caller (fetchAll),
//     not cached on c, so a catalog edit takes effect on the very next
//     poll rather than needing a restart.
//  2. Otherwise, three naming patterns confirmed by cross-checking real
//     values against Wallex/Tabdeal's Toman prices for the same assets
//     (e.g. tgju's "crypto-tron-irr" is consistently ~10x Wallex's
//     Toman price for TRX, "crypto-tron" alone is consistently USD-scale):
//     a "-irr"/"_irr" suffix means Rial, a bare "crypto-" prefix (no irr
//     suffix) means USD, and a "price_" prefix means Rial (every
//     currency tgju tracks under that prefix, not just the ones this
//     project catalogs by symbol).
//
// Anything else (the ~500 remaining raw keys — world commodity prices,
// forex cross-rates like "usd-try-ask", niche crypto gold-tokens, ...)
// returns "" rather than a guess: better an honestly-missing unit than a
// confidently wrong one on a price a customer might actually use.
//
// An "IRR" verdict here is what fetchAll's normalizeRialToToman acts on:
// this function's job is only detection, not scaling.
func (c *tgjuClient) currencyForKey(key string, keyCurrency map[string]string) string {
	if cur, ok := keyCurrency[key]; ok {
		return cur
	}
	switch {
	case strings.HasSuffix(key, "-irr"), strings.HasSuffix(key, "_irr"):
		return "IRR"
	case strings.HasPrefix(key, "crypto-"):
		return "USD"
	case strings.HasPrefix(key, "price_"):
		return "IRR"
	default:
		return ""
	}
}

var persianDigits = strings.NewReplacer(
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
	"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
)

// parseNumber handles tgju's formatted values: "1,877,000", "4,192.58", "-", "".
func parseNumber(s string) (float64, bool) {
	s = persianDigits.Replace(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || s == "-" || s == "null" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false // ParseFloat accepts "NaN"/"+Inf" — never a price
	}
	return f, true
}
