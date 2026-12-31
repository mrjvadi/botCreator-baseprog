package currency

import (
	"bytes"
	"context"
	"fmt"
	"io"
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
// admin edits outrank the seed file. When the catalog is empty and a
// seed path is configured, a missing or malformed seed file —
// including a second yaml document — is a fatal explicit startup
// error, never a log line with an empty catalog (B2-P1-14 round 2).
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

// loadSeedFile reads and strictly decodes the seed file: unknown
// fields and a second yaml document are errors, not silently
// ignored.
func loadSeedFile(path string) ([]seedSymbol, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("seed file: %w", err)
	}
	var file struct {
		Symbols []seedSymbol `yaml:"symbols"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("seed file %s: %w", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("seed file %s: second yaml document is not allowed", path)
		}
		return nil, fmt.Errorf("seed file %s: %w", path, err)
	}
	if len(file.Symbols) == 0 {
		return nil, fmt.Errorf("seed file %s: no symbols declared", path)
	}
	return file.Symbols, nil
}

func seedCatalogIfEmpty(ctx context.Context, catalog *SymbolStore, path string, records []SymbolRecord) []SymbolRecord {
	if len(records) > 0 || path == "" {
		return records
	}
	symbols, err := loadSeedFile(path)
	if err != nil {
		log.Fatalf("currency: catalog empty and %v; refusing to start with no symbols", err)
	}
	created := 0
	for _, s := range symbols {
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
