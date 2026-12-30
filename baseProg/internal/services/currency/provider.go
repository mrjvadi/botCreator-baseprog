package currency

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Provider is one price source's registry entry — see
// config/currency-providers.yaml's header comment for the full field
// reference. This is a real, small catalog (today: tgju/wallex/tabdeal),
// not a generic multi-tenant registry: fields here are only what this
// service actually consumes (gating agent construction, computing health
// thresholds), not a wishlist of unused metadata.
type Provider struct {
	ID             string        `yaml:"id"`
	Name           string        `yaml:"name"`
	Kind           string        `yaml:"kind"` // "poll" | "websocket"
	Enabled        bool          `yaml:"enabled"`
	PollInterval   time.Duration `yaml:"poll_interval,omitempty"`   // reference value for "poll" providers (tgju) — the agent's actual cadence still comes from FETCH_INTERVAL
	ReconnectDelay time.Duration `yaml:"reconnect_delay,omitempty"` // reference value for "websocket" providers (wallex/tabdeal) — actual delay still comes from WS_RECONNECT_DELAY
}

// Interval returns whichever of PollInterval/ReconnectDelay applies to
// this provider's Kind — the single duration health.go compares
// last-activity age against, regardless of whether this is a poll or a
// persistent-connection provider.
func (p Provider) Interval() time.Duration {
	if p.Kind == "websocket" {
		return p.ReconnectDelay
	}
	return p.PollInterval
}

var validProviderKinds = map[string]bool{"poll": true, "websocket": true}

type providersFile struct {
	Providers []Provider `yaml:"providers"`
}

// loadProviders reads and validates config/currency-providers.yaml (or
// whatever CURRENCY_PROVIDERS_CONFIG points at). Errors are returned, not
// fatal — same precedent as loadSymbolPolicies: a missing/broken registry
// degrades the providers endpoint and the health/priority-aggregate
// features that depend on it, but never blocks the 3 agents (which read
// their own settings straight from env, unchanged) from starting.
func loadProviders(path string) ([]Provider, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("currency providers: %w", err)
	}
	var f providersFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("currency providers: decode %s: %w", path, err)
	}
	seen := make(map[string]bool, len(f.Providers))
	for i, p := range f.Providers {
		id := strings.ToLower(strings.TrimSpace(p.ID))
		if id == "" {
			return nil, fmt.Errorf("currency providers: entry %d: missing \"id\"", i)
		}
		if seen[id] {
			return nil, fmt.Errorf("currency providers: duplicate provider %q", id)
		}
		seen[id] = true
		if !validProviderKinds[p.Kind] {
			return nil, fmt.Errorf("currency providers: %q: invalid kind %q (want poll or websocket)", id, p.Kind)
		}
		f.Providers[i].ID = id
	}
	return f.Providers, nil
}

// providerIndex is a lookup over a loaded provider registry, built once
// in New() — mirrors symbolIndex's shape.
type providerIndex map[string]Provider

func newProviderIndex(providers []Provider) providerIndex {
	idx := make(providerIndex, len(providers))
	for _, p := range providers {
		idx[p.ID] = p
	}
	return idx
}

func (idx providerIndex) find(id string) (Provider, bool) {
	p, ok := idx[strings.ToLower(strings.TrimSpace(id))]
	return p, ok
}

// isEnabled reports whether id is both present in the registry and
// enabled. An id absent from the registry (e.g. the registry file is
// missing/broken, or hasn't been updated for a new source yet) is
// treated as enabled — the registry is additive control, not a
// prerequisite for a source to run; see New()'s call sites.
func (idx providerIndex) isEnabled(id string) bool {
	p, ok := idx.find(id)
	return !ok || p.Enabled
}

// validateSourceProviders logs a non-fatal warning for every source in
// records whose provider id has no matching registry entry — an
// integrity check (catches a typo or an un-registered new source), not a
// hard foreign key: records still work fully without it.
func validateSourceProviders(records []SymbolRecord, providers providerIndex) {
	warned := make(map[string]bool)
	for _, sym := range records {
		for _, src := range sym.Sources {
			id := strings.ToLower(strings.TrimSpace(src.Source))
			if id == "" || warned[id] {
				continue
			}
			if _, ok := providers.find(id); !ok {
				warned[id] = true
			}
		}
	}
	for id := range warned {
		log.Printf("currency: source provider %q has no entry in the provider registry — it will still run, but won't appear in /providers", id)
	}
}
