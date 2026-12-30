package currency

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTempProviders(t *testing.T, yamlContent string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "currency-providers.yaml")
	if err := os.WriteFile(path, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write temp providers file: %v", err)
	}
	return path
}

func TestLoadProvidersParsesRealFields(t *testing.T) {
	path := writeTempProviders(t, `
providers:
  - id: TGJU
    name: TGJU
    kind: poll
    enabled: true
    poll_interval: 1m
  - id: wallex
    name: Wallex
    kind: websocket
    enabled: false
    reconnect_delay: 5s
`)
	providers, err := loadProviders(path)
	if err != nil {
		t.Fatalf("loadProviders: %v", err)
	}
	if len(providers) != 2 {
		t.Fatalf("len(providers) = %d, want 2", len(providers))
	}
	idx := newProviderIndex(providers)

	tgju, ok := idx.find("tgju")
	if !ok {
		t.Fatal("tgju not found")
	}
	if tgju.ID != "tgju" { // uppercase input normalized to lowercase
		t.Fatalf("tgju.ID = %q, want normalized \"tgju\"", tgju.ID)
	}
	if tgju.Interval() != time.Minute {
		t.Fatalf("tgju.Interval() = %v, want 1m", tgju.Interval())
	}
	if !idx.isEnabled("tgju") {
		t.Error("expected tgju to be enabled")
	}

	wallex, ok := idx.find("wallex")
	if !ok {
		t.Fatal("wallex not found")
	}
	if wallex.Interval() != 5*time.Second {
		t.Fatalf("wallex.Interval() = %v, want 5s", wallex.Interval())
	}
	if idx.isEnabled("wallex") {
		t.Error("expected wallex to be disabled")
	}
}

func TestProviderIndexIsEnabledDefaultsTrueForUnknownID(t *testing.T) {
	idx := newProviderIndex(nil)
	if !idx.isEnabled("tabdeal") {
		t.Error("a provider absent from the registry must default to enabled (additive control, not a prerequisite)")
	}
}

func TestLoadProvidersMissingFileIsAnError(t *testing.T) {
	if _, err := loadProviders("/nonexistent/path/currency-providers.yaml"); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func TestLoadProvidersRejectsInvalidYAML(t *testing.T) {
	path := writeTempProviders(t, "not: [valid yaml")
	if _, err := loadProviders(path); err == nil {
		t.Fatal("expected a decode error for malformed YAML")
	}
}

func TestLoadProvidersRejectsMissingID(t *testing.T) {
	path := writeTempProviders(t, `
providers:
  - name: "no id"
    kind: poll
`)
	if _, err := loadProviders(path); err == nil {
		t.Fatal("expected an error for an entry missing \"id\"")
	}
}

func TestLoadProvidersRejectsDuplicateID(t *testing.T) {
	path := writeTempProviders(t, `
providers:
  - id: tgju
    kind: poll
  - id: TGJU
    kind: poll
`)
	if _, err := loadProviders(path); err == nil {
		t.Fatal("expected an error for a duplicate id (case-insensitive)")
	}
}

func TestLoadProvidersRejectsInvalidKind(t *testing.T) {
	path := writeTempProviders(t, `
providers:
  - id: tgju
    kind: streaming
`)
	if _, err := loadProviders(path); err == nil {
		t.Fatal("expected an error for an invalid kind")
	}
}

func TestLoadProvidersAcceptsRealConfigFile(t *testing.T) {
	providers, err := loadProviders("../../../config/currency-providers.yaml")
	if err != nil {
		t.Fatalf("loadProviders(real config): %v", err)
	}
	idx := newProviderIndex(providers)
	for _, id := range []string{"tgju", "wallex", "tabdeal"} {
		if _, ok := idx.find(id); !ok {
			t.Errorf("expected %q to be present in the real config", id)
		}
	}
}

func TestValidateSourceProvidersDoesNotPanicOnMissingRegistryEntry(t *testing.T) {
	records := []SymbolRecord{{
		Symbol:  "bitcoin",
		Sources: []SymbolSource{{Source: "some-new-exchange", Key: "x"}},
	}}
	// Purely a non-fatal warning path — just confirm it doesn't error/panic.
	validateSourceProviders(records, newProviderIndex(nil))
}
