package currency

import (
	"context"
	"log"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Seed-on-empty catalog (B2-P1-14): Redis is the catalog source of
// truth, but a fresh/empty Redis must not start with no symbols at
// all. When (and only when) the catalog is empty, the curated seed
// file at SymbolsConfigPath is loaded once — including gram, whose
// live existence stays draft until proven in production
// (LAW-BASEPROG-CURRENCY-26). A non-empty catalog is never touched:
// admin edits outrank the seed file.
type seedSource struct {
	Source   string `yaml:"source"`
	Key      string `yaml:"key"`
	Currency string `yaml:"currency"`
}

type seedSymbol struct {
	Symbol          string       `yaml:"symbol"`
	Label           string       `yaml:"label"`
	Aggregate       string       `yaml:"aggregate,omitempty"`
	DefaultCurrency string       `yaml:"default_currency,omitempty"`
	Sources         []seedSource `yaml:"sources"`
}

var seedSlugOverrides = map[string]string{
	"BTC": "bitcoin", "ETH": "ethereum", "TRX": "tron", "USDT": "tether",
}

func seedCatalogIfEmpty(ctx context.Context, catalog *SymbolStore, path string, records []SymbolRecord) []SymbolRecord {
	if len(records) > 0 || path == "" {
		return records
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("currency: catalog empty and seed file %s unreadable (%v); symbols stay unavailable until an admin creates them", path, err)
		return records
	}
	var file struct {
		Symbols []seedSymbol `yaml:"symbols"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		log.Printf("currency: catalog empty and seed file %s malformed (%v)", path, err)
		return records
	}
	created := 0
	for _, s := range file.Symbols {
		slug := strings.ToLower(strings.TrimSpace(s.Symbol))
		if override, ok := seedSlugOverrides[strings.ToUpper(s.Symbol)]; ok {
			slug = override
		}
		rec := SymbolRecord{
			Symbol:          slug,
			Owner:           "seed",
			Aggregate:       s.Aggregate,
			DefaultCurrency: s.DefaultCurrency,
			Aliases:         []SymbolAlias{{Language: "fa", Labels: []string{s.Label}}},
		}
		for _, src := range s.Sources {
			rec.Sources = append(rec.Sources, SymbolSource{Source: src.Source, Key: src.Key, Currency: src.Currency})
		}
		validated, err := validateSymbol(rec)
		if err != nil {
			log.Printf("currency: seed symbol %q skipped: %v", s.Symbol, err)
			continue
		}
		if err := catalog.Create(ctx, validated); err != nil {
			continue // already exists (concurrent seed) or Redis error; counted below by reload
		}
		created++
	}
	if created == 0 {
		return records
	}
	log.Printf("currency: seeded %d symbols into empty catalog from %s", created, path)
	reloaded, err := catalog.LoadAll(ctx)
	if err != nil {
		log.Printf("currency: seeded catalog reload failed: %v", err)
		return records
	}
	return reloaded
}
