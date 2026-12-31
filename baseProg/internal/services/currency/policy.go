package currency

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SymbolSource is one source's contribution to a canonical Symbol. This is
// the operator/admin-editable replacement for the old hand/generator-
// written Go symbolCatalog: map a raw Store key to a canonical Symbol,
// currency-aware, but as data changed without touching Go code or
// rebuilding.
type SymbolSource struct {
	Source   string `json:"source"`   // e.g. "tgju", "wallex", "tabdeal" — deliberately exposed via Quote.Source (lineage) and the /quality endpoint's per-source breakdown, not hidden
	Key      string `json:"key"`      // raw Store key
	Currency string `json:"currency"` // this source's native unit — the fallback when the live Quote itself doesn't carry one
}

// SymbolAlias is every label a canonical Symbol is known by in one
// language — plural, not singular: a symbol is commonly matched by more
// than one name in the same language (e.g. "بیت کوین" and "بیت" both mean
// bitcoin in Persian).
type SymbolAlias struct {
	Language string   `json:"language"` // e.g. "fa", "en"
	Labels   []string `json:"labels"`
}

// SymbolRecord is one canonical Symbol's full definition: what it's
// called (in however many languages/aliases), how to combine its
// sources, and which raw Store keys those sources are. Nothing here
// fixes an output currency — every source's price is converted (see
// convert.go) into whatever currency a request actually asks for, live,
// using this platform's own exchange-rate data. DefaultCurrency only
// supplies what to use when a request doesn't say.
//
// This is deliberately this domain's canonical Asset+Instrument type
// combined, not two separate types: the usual reason to split
// Asset/Instrument is to pin an instrument to one quote currency (e.g.
// "BTC/USDT"), but that's exactly the constraint this service's
// request-time conversion (convert.go) is designed to avoid — a symbol
// isn't "bitcoin priced in USD," it's just "bitcoin," prices any target
// currency can ask for. Introducing a separate Instrument type would
// duplicate this struct without solving a problem this domain actually
// has; each SymbolSource plays the provider-source-mapping role instead.
//
// Symbol is a lowercase slug id ("bitcoin"), not a ticker ("BTC") — see
// ARCHITECTURE.md's currency section for why, and CreatedAt/UpdatedAt
// exist because this is a real stored record now (in Redis, see
// symbolstore.go), not a value parsed fresh from a file on every read.
type SymbolRecord struct {
	Symbol          string         `json:"symbol"`
	Aliases         []SymbolAlias  `json:"aliases"`
	Aggregate       string         `json:"aggregate,omitempty"`        // "average" (default) | "max" | "min" | "priority"
	DefaultCurrency string         `json:"default_currency,omitempty"` // used when a request omits "currency"; falls back to CURRENCY_DEFAULT_CURRENCY if also empty
	Sources         []SymbolSource `json:"sources"`
	// Owner is who may rewrite this record: "admin", "crypto-sync",
	// "market-sync" or "seed" (B2-P1-05). Empty is a pre-owner legacy
	// record; the first admin edit stamps it. Sync agents never
	// rewrite an admin-owned record.
	Owner string `json:"owner,omitempty"`
	// Version is the compare-and-swap counter for catalog updates:
	// every successful update increments it, and an update based on a
	// stale version conflicts instead of overwriting (B2-P1-05).
	Version   int64     `json:"version,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EffectiveAggregate returns Aggregate, defaulting to "average" when
// unset — matches this being the common case (most symbols have exactly
// one source, where all four methods are equivalent anyway). "priority"
// picks the first source (in Sources' own list order — that order IS the
// priority, no separate field) whose provider is enabled and healthy or
// degraded, falling back to the first available value at all if none
// qualify; see convert.go's pickPriority.
func (p SymbolRecord) EffectiveAggregate() string {
	if p.Aggregate == "" {
		return "average"
	}
	return p.Aggregate
}

// SourceCount is exposed for the /symbols listing without naming the
// sources themselves — that listing stays a lightweight catalog overview;
// source names ARE available elsewhere (Quote.Source, the /quality
// endpoint's per-source breakdown), just not duplicated into /symbols.
func (p SymbolRecord) SourceCount() int { return len(p.Sources) }

// PrimaryLabel returns the first label for lang, falling back to "fa"
// (this platform's primary audience), then to the symbol id itself if
// there are no aliases at all — every place that used to read a plain
// .Label string reads this instead.
func (p SymbolRecord) PrimaryLabel(lang string) string {
	var faFallback string
	for _, a := range p.Aliases {
		if len(a.Labels) == 0 {
			continue
		}
		if a.Language == lang {
			return a.Labels[0]
		}
		if a.Language == "fa" && faFallback == "" {
			faFallback = a.Labels[0]
		}
	}
	if faFallback != "" {
		return faFallback
	}
	return p.Symbol
}

// AllLabels flattens every label across every language this symbol has
// (deduplicated, order-preserving) — built for search: PrimaryLabel
// alone only ever exposes one language at a time, so a client searching
// for a symbol by its English name, a short alias, or a ticker-style
// label that isn't the "fa" one would find nothing even though the data
// exists on the record. Never includes p.Symbol itself — callers that
// want the id searchable too already have it as its own field.
func (p SymbolRecord) AllLabels() []string {
	seen := make(map[string]bool)
	var out []string
	for _, a := range p.Aliases {
		for _, label := range a.Labels {
			if label == "" || seen[label] {
				continue
			}
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}

var validAggregates = map[string]bool{"average": true, "max": true, "min": true, "priority": true}

// slugPattern is what a Symbol id must match: lowercase, safe as both a
// Redis key segment and a URL/JSON identifier — replaces the old
// uppercase-ticker rule.
var slugPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// currencyCodePattern is an ISO-4217-shaped unit code (IRT, USD, ...).
var currencyCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)

// validateSymbol applies the same per-entry checks every write path
// needs (a well-formed slug id; at least one source; each source has a
// key; at least one alias; a recognized aggregate) — factored out so
// every caller (symbol_crud.go's handlers, the migration tool) validates
// one entry with exactly the same rules, rather than a second, looser
// copy of them. Does NOT check for a duplicate id against any existing
// collection — that's collection-level, checked by each caller against
// whatever set it actually has in hand (symbolstore.go's Create).
func validateSymbol(sym SymbolRecord) (SymbolRecord, error) {
	slug := strings.ToLower(strings.TrimSpace(sym.Symbol))
	if slug == "" {
		return sym, errors.New("missing \"symbol\"")
	}
	if len(slug) > 64 || !slugPattern.MatchString(slug) {
		return sym, fmt.Errorf("%q: symbol must be at most 64 lowercase letters, digits, \"-\" or \"_\" only", slug)
	}
	// Bounded catalog writes (B2-P1-05): a record is a small curated
	// mapping, never an unbounded upstream dump.
	if len(sym.Sources) == 0 || len(sym.Sources) > 16 {
		return sym, fmt.Errorf("%q: sources must number 1..16", slug)
	}
	if len(sym.Aliases) == 0 || len(sym.Aliases) > 8 {
		return sym, fmt.Errorf("%q: aliases must number 1..8 (need at least one label)", slug)
	}
	if agg := sym.EffectiveAggregate(); !validAggregates[agg] {
		return sym, fmt.Errorf("%q: invalid aggregate %q (want average, max, min, or priority)", slug, agg)
	}
	if dc := strings.ToUpper(strings.TrimSpace(sym.DefaultCurrency)); dc != "" && !currencyCodePattern.MatchString(dc) {
		return sym, fmt.Errorf("%q: invalid default_currency %q", slug, sym.DefaultCurrency)
	}
	seenKeys := make(map[string]bool, len(sym.Sources))
	seenSources := make(map[string]bool, len(sym.Sources))
	for j, src := range sym.Sources {
		name := strings.ToLower(strings.TrimSpace(src.Source))
		if name == "" || len(name) > 64 {
			return sym, fmt.Errorf("%q: source %d: missing or oversized \"source\"", slug, j)
		}
		if src.Key == "" || len(src.Key) > 128 || !validUpstreamKey(src.Key) {
			return sym, fmt.Errorf("%q: source %d: missing or oversized \"key\"", slug, j)
		}
		if cur := strings.ToUpper(strings.TrimSpace(src.Currency)); cur != "" && !currencyCodePattern.MatchString(cur) {
			return sym, fmt.Errorf("%q: source %d: invalid currency %q", slug, j, src.Currency)
		}
		if seenKeys[src.Key] {
			return sym, fmt.Errorf("%q: duplicate source key %q", slug, src.Key)
		}
		if seenSources[name] {
			return sym, fmt.Errorf("%q: duplicate source %q", slug, name)
		}
		seenKeys[src.Key] = true
		seenSources[name] = true
		sym.Sources[j].Source = name
		sym.Sources[j].Currency = strings.ToUpper(strings.TrimSpace(src.Currency))
	}
	for j, a := range sym.Aliases {
		if strings.TrimSpace(a.Language) == "" || len(a.Language) > 16 {
			return sym, fmt.Errorf("%q: alias %d: missing or oversized \"language\"", slug, j)
		}
		if len(a.Labels) == 0 || len(a.Labels) > 8 {
			return sym, fmt.Errorf("%q: alias %d (%s): labels must number 1..8", slug, j, a.Language)
		}
		for _, label := range a.Labels {
			if strings.TrimSpace(label) == "" || len(label) > 256 {
				return sym, fmt.Errorf("%q: alias %d (%s): empty or oversized label", slug, j, a.Language)
			}
		}
	}
	switch sym.Owner {
	case "", "admin", "crypto-sync", "market-sync", "seed":
	default:
		return sym, fmt.Errorf("%q: invalid owner %q", slug, sym.Owner)
	}
	sym.Symbol = slug
	sym.DefaultCurrency = strings.ToUpper(strings.TrimSpace(sym.DefaultCurrency))
	return sym, nil
}

// symbolIndex is a lookup over a loaded record set, rebuilt on every
// catalog change (see Service.symbolIdx, catalog_refresh_agent.go) — the
// in-memory read-hot cache over symbolstore.go's Redis-backed source of
// truth.
type symbolIndex map[string]SymbolRecord

func newSymbolIndex(records []SymbolRecord) symbolIndex {
	idx := make(symbolIndex, len(records))
	for _, p := range records {
		idx[p.Symbol] = p
	}
	return idx
}

func (idx symbolIndex) find(name string) (SymbolRecord, bool) {
	p, ok := idx[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
}
