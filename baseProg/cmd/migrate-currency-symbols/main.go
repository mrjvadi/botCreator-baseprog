// Command migrate-currency-symbols is a one-time bridge: read the old
// config/currency-symbols.yaml (ticker ids, one label, no database) and
// write every entry into Redis as a currency.SymbolRecord (slug ids,
// multi-language/multi-alias labels) via currency.SymbolStore — the new
// source of truth the running service now reads from exclusively.
//
// Not run automatically by cmd/server on boot; run this manually, once,
// locally against a scratch Redis first, then — only after that's been
// verified — once against production. Safe to re-run: Create fails
// loudly (reported in the summary, not aborted) on a symbol id that's
// already there rather than silently overwriting it.
//
// Deliberately does not import baseprog/internal/services/currency's
// YAML-parsing types (there are none left — that package no longer
// reads YAML at all) — this file carries its own small, one-time copy
// of the old shape instead of keeping a legacy code path alive in the
// runtime package just for this bridge.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gopkg.in/yaml.v3"

	"baseprog/internal/services/currency"
)

// oldSourceRef / oldSymbolPolicy mirror the pre-migration YAML shape
// (internal/services/currency/policy.go, before this migration) — kept
// here only, not in the runtime package.
type oldSourceRef struct {
	Source   string `yaml:"source"`
	Key      string `yaml:"key"`
	Currency string `yaml:"currency"`
}

type oldSymbolPolicy struct {
	Symbol          string         `yaml:"symbol"`
	Label           string         `yaml:"label"`
	Aggregate       string         `yaml:"aggregate,omitempty"`
	DefaultCurrency string         `yaml:"default_currency,omitempty"`
	Sources         []oldSourceRef `yaml:"sources"`
}

type oldSymbolsFile struct {
	Symbols []oldSymbolPolicy `yaml:"symbols"`
}

// cryptoSlugOverrides gives the handful of already-hand-curated crypto
// entries (the only ones this catalog has ever tracked — see
// config/currency-symbols.yaml's BTC/ETH/TRX/USDT entries) a real slug
// instead of the default lowercase-ticker fallback. Every other symbol
// (the ~800 world-currency/commodity codes) becomes its lowercased
// ticker — deterministic, no guessing, matches this file's own header
// comment about what's generated vs hand-maintained.
var cryptoSlugOverrides = map[string]string{
	"BTC":  "bitcoin",
	"ETH":  "ethereum",
	"TRX":  "tron",
	"USDT": "tether",
}

func slugFor(ticker string) string {
	if slug, ok := cryptoSlugOverrides[strings.ToUpper(ticker)]; ok {
		return slug
	}
	return strings.ToLower(strings.TrimSpace(ticker))
}

func main() {
	yamlPath := flag.String("yaml", "config/currency-symbols.yaml", "path to the old currency-symbols.yaml")
	redisURL := flag.String("redis", "redis://127.0.0.1:6379/0", "Redis URL to migrate into")
	dryRun := flag.Bool("dry-run", false, "parse and report, but write nothing to Redis")
	renameQuoteHashes := flag.Bool("rename-quote-hashes", true, "best-effort RENAME each symbol's existing live-quote hash from its old ticker-keyed name to the new slug-keyed name")
	flag.Parse()

	raw, err := os.ReadFile(*yamlPath)
	if err != nil {
		log.Fatalf("read %s: %v", *yamlPath, err)
	}
	var f oldSymbolsFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		log.Fatalf("decode %s: %v", *yamlPath, err)
	}
	log.Printf("parsed %d symbols from %s", len(f.Symbols), *yamlPath)

	opts, err := redis.ParseURL(*redisURL)
	if err != nil {
		log.Fatalf("invalid -redis %q: %v", *redisURL, err)
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis unreachable at %s: %v", *redisURL, err)
	}

	store := currency.NewSymbolStore(rdb)

	var migrated, renamed, skippedExists, failed int
	for _, old := range f.Symbols {
		ticker := strings.ToUpper(strings.TrimSpace(old.Symbol))
		if ticker == "" {
			log.Printf("skip: entry with a blank symbol (label %q)", old.Label)
			failed++
			continue
		}
		slug := slugFor(ticker)

		sources := make([]currency.SymbolSource, len(old.Sources))
		for i, s := range old.Sources {
			sources[i] = currency.SymbolSource{Source: s.Source, Key: s.Key, Currency: s.Currency}
		}
		rec := currency.SymbolRecord{
			Symbol:          slug,
			Aliases:         []currency.SymbolAlias{{Language: "fa", Labels: []string{old.Label}}},
			Aggregate:       old.Aggregate,
			DefaultCurrency: old.DefaultCurrency,
			Sources:         sources,
		}

		if *dryRun {
			log.Printf("[dry-run] would create %q (from ticker %q, %d sources)", slug, ticker, len(sources))
			migrated++
			continue
		}

		if err := store.Create(context.Background(), rec); err != nil {
			if errors.Is(err, currency.ErrSymbolAlreadyExists) {
				log.Printf("skip %q: already present in Redis (re-run is safe, not overwriting)", slug)
				skippedExists++
				continue
			}
			log.Printf("FAILED to create %q: %v", slug, err)
			failed++
			continue
		}
		migrated++

		if *renameQuoteHashes && ticker != slug {
			n, err := renameQuoteHash(context.Background(), rdb, ticker, slug)
			if err != nil {
				log.Printf("WARN: rename quote hash for %q -> %q: %v (live data will just repopulate under the new key on the next fetch cycle)", ticker, slug, err)
			}
			renamed += n
		}
	}

	log.Printf("done: %d migrated, %d quote-hash(es) renamed, %d skipped (already existed), %d failed", migrated, renamed, skippedExists, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// renameQuoteHash finds any live-quote hash keyed by the old ticker
// (e.g. "currency:crypto:BTC") and RENAMEs it to the new slug-keyed name
// ("currency:crypto:bitcoin") — so data that's already flowing isn't
// orphaned for even one fetch cycle. The category segment is read back
// out of the matched key itself (via SCAN's glob match), not
// recomputed — this tool deliberately does not duplicate
// category.go's categoryForKey logic. Best-effort: a symbol with no
// existing hash (never fetched yet, or already offline) yields 0
// renames, not an error.
func renameQuoteHash(ctx context.Context, rdb *redis.Client, oldTicker, newSlug string) (int, error) {
	pattern := "currency:*:" + oldTicker
	var cursor uint64
	renamed := 0
	for {
		keys, next, err := rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return renamed, err
		}
		for _, oldKey := range keys {
			parts := strings.SplitN(oldKey, ":", 3)
			if len(parts) != 3 {
				continue
			}
			category := parts[1]
			newKey := "currency:" + category + ":" + newSlug
			if err := rdb.RenameNX(ctx, oldKey, newKey).Err(); err != nil {
				return renamed, fmt.Errorf("RENAME %s -> %s: %w", oldKey, newKey, err)
			}
			log.Printf("  renamed quote hash %s -> %s", oldKey, newKey)
			renamed++
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return renamed, nil
}
