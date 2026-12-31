package currency

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// marketCatalogAgent publishes the commodity and index instruments this
// platform already ingests but never catalogued.
//
// tgju returns most of a thousand quotes per fetch — Brent, natural gas,
// the Tehran exchange index, base metals, silver — and until now only a
// curated handful of them were reachable as symbols. The rest sat in the
// raw store, priced and fresh, with no way to ask for them.
//
// Unlike the crypto sync (crypto_catalog_agent.go) this cannot be
// generated. A CoinMarketCap slug is already a usable name; a tgju key is
// not — "base_global_copper" and "gc64" are not things to show anyone, and
// the raw quotes carry no currency field either. Both have to be supplied
// by hand, which is what config/market-symbols.yaml is for.
//
// Same two rules as the crypto sync: it only ever creates, and it only
// touches what its own config names.
type marketCatalogAgent struct {
	svc      *Service
	store    *Store
	path     string
	interval time.Duration
}

func (a *marketCatalogAgent) Name() string { return "market-catalog-sync" }

// Interval is minutes, not hours, because this agent waits on other
// agents.
//
// It only creates a symbol whose raw key already carries a price —
// otherwise the symbol would exist and answer "no data yet" until the
// provider caught up. That guard is right, but it means the first run
// after a restart finds nothing for anything written by another agent:
// our own service prices are produced by productPriceAgent a minute in,
// and an hourly catalog pass would leave them uncatalogued for an hour.
// A pass that finds nothing costs one catalog read.
func (a *marketCatalogAgent) Interval() time.Duration {
	if a.interval <= 0 {
		return 5 * time.Minute
	}
	return a.interval
}

// marketSymbol is one hand-named instrument from the config file.
type marketSymbol struct {
	Symbol   string `yaml:"symbol"`
	Key      string `yaml:"key"`
	Source   string `yaml:"source"`
	Currency string `yaml:"currency"`
	// QuoteIn is the currency this instrument is reported in, whoever is
	// asking. Some things are quoted in one currency worldwide — oil is
	// dollars a barrel in every language — and converting them into the
	// reader's own money is arithmetically correct and meaningless: a
	// barrel of Brent at twenty-three million Toman is not a number
	// anyone uses. Empty leaves it to the platform default.
	QuoteIn string `yaml:"quote_in"`
	En      string `yaml:"en"`
	Fa      string `yaml:"fa"`

	// Sources, when set, replaces the single source/key/currency above
	// with an ordered list: the first healthy one wins, the rest are
	// fallbacks. Oil is why this exists. tgju carries it, but in Toman
	// and without ever stating the unit, so it is the fallback now that
	// biquote quotes the same barrel in dollars — and a fallback is worth
	// keeping, because commodities have an exchange calendar and a source
	// can simply be down.
	Sources []marketSource `yaml:"sources"`
}

// marketSource is one entry in a symbol's priority list.
type marketSource struct {
	Source   string `yaml:"source"`
	Key      string `yaml:"key"`
	Currency string `yaml:"currency"`
}

// loadMarketSymbols reads the config. A missing or malformed file means no
// commodity symbols, logged once — never a failed startup.
func loadMarketSymbols(path string) []marketSymbol {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("currency: no market symbol list at %s (%v) — commodities stay uncatalogued", path, err)
		return nil
	}
	var file struct {
		Symbols []marketSymbol `yaml:"symbols"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		log.Printf("currency: market symbol list at %s is malformed (%v)", path, err)
		return nil
	}
	return file.Symbols
}

// record turns one config entry into a catalog record, or reports that the
// entry is unusable. Everything it needs is required: a symbol with no key
// has nothing to price it, and one with no name is exactly the unreadable
// id this file exists to avoid.
func (m marketSymbol) record() (SymbolRecord, bool) {
	symbol := strings.ToLower(strings.TrimSpace(m.Symbol))
	if symbol == "" || !slugPattern.MatchString(symbol) {
		return SymbolRecord{}, false
	}
	sources := m.sourceList()
	if len(sources) == 0 {
		return SymbolRecord{}, false
	}

	var aliases []SymbolAlias
	if fa := strings.TrimSpace(m.Fa); fa != "" {
		aliases = append(aliases, SymbolAlias{Language: "fa", Labels: []string{fa}})
	}
	if en := strings.TrimSpace(m.En); en != "" {
		aliases = append(aliases, SymbolAlias{Language: "en", Labels: []string{en}})
	}
	if len(aliases) == 0 {
		return SymbolRecord{}, false
	}

	rec := SymbolRecord{
		Symbol:          symbol,
		DefaultCurrency: strings.ToUpper(strings.TrimSpace(m.QuoteIn)),
		Aliases:         aliases,
		Sources:         sources,
		Owner:           "market-sync",
	}
	if len(sources) > 1 {
		// First healthy source wins, in the order the file lists them —
		// averaging a dollar feed with a Toman one would produce a number
		// that is neither.
		rec.Aggregate = "priority"
	}
	return rec, true
}

// sourceList normalizes both forms the config accepts — one source
// inline, or an ordered `sources:` list — into the catalog's own shape.
// The inline form stays because most entries have exactly one source and
// spelling it out as a one-item list would only add noise.
func (m marketSymbol) sourceList() []SymbolSource {
	entries := m.Sources
	if len(entries) == 0 {
		entries = []marketSource{{Source: m.Source, Key: m.Key, Currency: m.Currency}}
	}
	out := make([]SymbolSource, 0, len(entries))
	for _, e := range entries {
		key := strings.TrimSpace(e.Key)
		if key == "" {
			continue
		}
		source := strings.TrimSpace(e.Source)
		if source == "" {
			source = "tgju"
		}
		out = append(out, SymbolSource{
			Source: source,
			Key:    key,
			// The raw quotes carry no currency of their own, so this is
			// the only thing that decides how the number is converted —
			// which is why the config file states it per source rather
			// than assuming one.
			Currency: strings.ToUpper(strings.TrimSpace(e.Currency)),
		})
	}
	return out
}

func (a *marketCatalogAgent) Run(ctx context.Context) error {
	wanted := loadMarketSymbols(a.path)
	if len(wanted) == 0 {
		return nil
	}

	// Read the raw quotes before creating anything, for the same reason
	// the crypto sync does: creating a symbol moves where the store looks
	// for its key, and nothing has written to the new place yet.
	quotes, _, err := a.store.All(ctx)
	if err != nil {
		log.Printf("currency: market-catalog-sync: reading raw quotes: %v", err)
		return nil
	}

	existing := a.svc.symbolIndexSnapshot()
	carry := make(map[string]Quote)
	var created, skipped int
	for _, m := range wanted {
		rec, ok := m.record()
		if !ok {
			log.Printf("currency: market-catalog-sync: skipping unusable entry %q", m.Symbol)
			skipped++
			continue
		}
		// A curated entry outranks a generated one. The crypto sync
		// claims thousands of upstream slugs, and some of them are
		// ordinary words — CoinMarketCap lists a token called "Copper",
		// which took the id this file means for the metal and left it
		// priced at zero. Where the two want the same id, the hand-written
		// name wins; anything else in the catalog is left alone.
		if current, taken := existing.find(rec.Symbol); taken {
			// Already ours and still says the same thing: nothing to do.
			if sameCuratedRecord(current, rec) {
				continue
			}
			// Ours, but the config has changed — a renamed instrument, a
			// corrected unit, a different reporting currency. The file is
			// the source of truth for these, so it wins.
			if !ownedByCryptoSync(current) && !ownedByMarketSync(current, rec) {
				continue
			}
			rec.Version = current.Version
			if err := a.svc.catalog.Update(ctx, rec); err != nil {
				log.Printf("currency: market-catalog-sync: reclaiming %s: %v", rec.Symbol, err)
				continue
			}
			// Dropping a feed changes which number readers see, so it is
			// never a silent line in a count of "added N symbols".
			if gone := droppedSources(current, rec); len(gone) > 0 {
				log.Printf("currency: market-catalog-sync: %s no longer sourced from %s", rec.Symbol, strings.Join(gone, ", "))
			}
			created++
			if quote, priced := quotes[rec.Sources[0].Key]; priced {
				carry[rec.Sources[0].Key] = quote
			}
			continue
		}
		// A symbol whose key has never been ingested would be created and
		// then answer "no data yet" forever. Better to leave it out and
		// pick it up on a later pass, once the provider has written it.
		quote, priced := quotes[rec.Sources[0].Key]
		if !priced {
			continue
		}
		if err := a.svc.catalog.Create(ctx, rec); err != nil {
			if err != ErrSymbolAlreadyExists {
				log.Printf("currency: market-catalog-sync: creating %s: %v", rec.Symbol, err)
			}
			continue
		}
		created++
		carry[rec.Sources[0].Key] = quote
	}

	if created == 0 {
		return nil
	}
	if err := a.svc.refreshCatalog(ctx); err != nil {
		log.Printf("currency: market-catalog-sync: created %d symbols but refreshing the index failed: %v", created, err)
		return nil
	}
	if _, err := a.store.UpsertPreserving(ctx, carry); err != nil {
		log.Printf("currency: market-catalog-sync: created %d symbols but carrying their prices over failed: %v", created, err)
		return nil
	}
	log.Printf("currency: market-catalog-sync: added %d commodity/index symbols (%d unusable entries skipped)", created, skipped)
	return nil
}

// ownedByMarketSync reports whether an existing record is one this agent
// created for the same raw key — the test for "this is mine to update".
//
// Keyed on the source key rather than the symbol id, so the config can
// correct a label or a reporting currency without ever being able to
// take over a symbol that is fed by something else.
// ownedByMarketSync reports whether the catalog entry is one this file
// produced, and so may be rewritten from it.
//
// It cannot simply compare the two source lists, because the whole point
// of rewriting is that they differ: an entry shipped with one tgju source
// and now wants a biquote one in front of it. What identifies the record
// as ours is that the two lists are nested one way or the other — every
// source the record holds is one this file asks for (an entry gaining a
// source), or every source this file asks for is already on the record
// (one losing a source). Either way nothing foreign is present, which is
// the property that actually matters: a symbol fed by something else
// shares no keys with this file at all, so neither direction matches it.
//
// The losing-a-source direction is not symmetry for its own sake. This
// test used to reject it outright, which meant a config change that
// REMOVED a source silently did nothing — the catalog kept serving the
// source the file had just deleted. That is exactly the correction this
// file most needs to be able to make: a second feed measured against the
// live market and found to be tracking a different contract month has to
// be removable. The caller logs what a shrink dropped rather than
// leaving it silent, since this is also the one case where a source
// added by hand through the admin CRUD would be removed.
func ownedByMarketSync(current, wanted SymbolRecord) bool {
	if len(current.Sources) == 0 || len(wanted.Sources) == 0 {
		return false
	}
	return sourcesSubset(current.Sources, wanted.Sources) ||
		sourcesSubset(wanted.Sources, current.Sources)
}

// sourcesSubset reports whether every key in a also appears in b.
func sourcesSubset(a, b []SymbolSource) bool {
	keys := make(map[string]struct{}, len(b))
	for _, src := range b {
		keys[src.Key] = struct{}{}
	}
	for _, src := range a {
		if _, ok := keys[src.Key]; !ok {
			return false
		}
	}
	return true
}

// droppedSources names the keys on current that wanted no longer asks
// for, so a shrink can say out loud what it removed.
func droppedSources(current, wanted SymbolRecord) []string {
	keep := make(map[string]struct{}, len(wanted.Sources))
	for _, src := range wanted.Sources {
		keep[src.Key] = struct{}{}
	}
	var gone []string
	for _, src := range current.Sources {
		if _, ok := keep[src.Key]; !ok {
			gone = append(gone, src.Key)
		}
	}
	return gone
}

// sameCuratedRecord reports whether the catalog already holds exactly what
// the config asks for, so an unchanged pass writes nothing.
func sameCuratedRecord(current, wanted SymbolRecord) bool {
	if current.DefaultCurrency != wanted.DefaultCurrency || len(current.Sources) != len(wanted.Sources) {
		return false
	}
	if current.EffectiveAggregate() != wanted.EffectiveAggregate() {
		return false
	}
	for i := range wanted.Sources {
		if current.Sources[i].Key != wanted.Sources[i].Key ||
			current.Sources[i].Currency != wanted.Sources[i].Currency {
			return false
		}
	}
	return labelsMatch(current, wanted)
}

// labelsMatch compares the names the two records carry, per language.
func labelsMatch(current, wanted SymbolRecord) bool {
	for _, w := range wanted.Aliases {
		found := false
		for _, c := range current.Aliases {
			if c.Language == w.Language && len(c.Labels) > 0 && len(w.Labels) > 0 && c.Labels[0] == w.Labels[0] {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
