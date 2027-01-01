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

// buildReverseKeyIndex maps every raw key to the symbols it can move:
// direct sources plus conversion dependency (B2-P1-03/B2-P1-13) — a
// symbol priced in USD moves when the usd rate symbol's sources move,
// even if none of its own sources ticked. Built once per catalog
// refresh so a batch lookup is O(changed keys), not a catalog scan.
func buildReverseKeyIndex(records []SymbolRecord) map[string][]string {
	bySlug := make(map[string]SymbolRecord, len(records))
	for _, r := range records {
		bySlug[r.Symbol] = r
	}
	out := map[string][]string{}
	add := func(key, slug string) {
		for _, s := range out[key] {
			if s == slug {
				return
			}
		}
		out[key] = append(out[key], slug)
	}
	for _, r := range records {
		for _, src := range r.Sources {
			add(src.Key, r.Symbol)
		}
		codes := map[string]bool{}
		if r.DefaultCurrency != "" {
			codes[r.DefaultCurrency] = true
		}
		for _, src := range r.Sources {
			if src.Currency != "" {
				codes[src.Currency] = true
			}
		}
		for code := range codes {
			rate, ok := bySlug[lowerCode(code)]
			if !ok || rate.Symbol == r.Symbol {
				continue
			}
			for _, src := range rate.Sources {
				add(src.Key, r.Symbol)
			}
		}
	}
	return out
}

func lowerCode(code string) string {
	b := []byte(code)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
