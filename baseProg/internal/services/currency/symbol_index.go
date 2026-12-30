package currency

// keySource is where one raw store key sits within the canonical symbol
// catalog: which Symbol (slug id) it's a source for, and under what
// source name. Built fresh on every catalog change (see policy.go,
// symbolstore.go) so store.go can group every source's quote for one
// asset (tgju/Wallex/Tabdeal) into a single Redis hash instead of one
// hash per raw key — e.g. bitcoin's crypto-bitcoin, wallex_btctmn, and
// tabdeal_btcirt end up as three fields on one hash, not three separate
// top-level keys.
type keySource struct {
	Symbol string
	Source string
}

// buildKeySourceIndex maps every raw source key across every loaded
// record to its (Symbol, Source) — the runtime replacement for what used
// to be a package-level var computed from a compiled-in symbolCatalog.
// Called once in NewStore and again on every catalog refresh; an
// empty/nil records slice just means no raw key groups into a symbol
// hash — every key gets its own hash, same as a key with no canonical
// symbol always has.
func buildKeySourceIndex(records []SymbolRecord) map[string]keySource {
	m := make(map[string]keySource, len(records)*2)
	for _, sym := range records {
		for _, src := range sym.Sources {
			m[src.Key] = keySource{Symbol: sym.Symbol, Source: src.Source}
		}
	}
	return m
}

// buildSymbolCategoryIndex caches each canonical Symbol's Redis category,
// keyed by its first source's raw key — wallex/tabdeal sources always
// resolve to "crypto" via categoryForKey, and tgju sources resolve
// exactly like any other tgju key would, so a symbol with mixed sources
// still lands somewhere consistent (e.g. an ounce-of-gold symbol,
// tgju-only, resolves to "gold").
func buildSymbolCategoryIndex(records []SymbolRecord) map[string]string {
	m := make(map[string]string, len(records))
	for _, sym := range records {
		if len(sym.Sources) == 0 {
			continue
		}
		m[sym.Symbol] = categoryForKey(sym.Sources[0].Key)
	}
	return m
}
