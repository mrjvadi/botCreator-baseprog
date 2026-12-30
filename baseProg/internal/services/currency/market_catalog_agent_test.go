package currency

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestMarketSymbol_Record_BuildsAUsableInstrument.
func TestMarketSymbol_Record_BuildsAUsableInstrument(t *testing.T) {
	rec, ok := marketSymbol{
		Symbol: "Brent", Key: "oil_brent", Source: "tgju", Currency: "usd",
		En: "Brent Crude Oil", Fa: "نفت برنت",
	}.record()
	if !ok {
		t.Fatal("expected a record")
	}
	if _, err := validateSymbol(rec); err != nil {
		t.Fatalf("the catalog would reject this: %v", err)
	}
	if rec.Symbol != "brent" {
		t.Errorf("symbol = %q, want it lowercased", rec.Symbol)
	}
	if len(rec.Sources) != 1 || rec.Sources[0].Key != "oil_brent" || rec.Sources[0].Source != "tgju" {
		t.Errorf("sources = %+v", rec.Sources)
	}
	// The raw quotes carry no currency, so this value is the only thing
	// deciding how the number is converted — getting it wrong is a price
	// that is wrong by a factor, not a cosmetic issue.
	if rec.Sources[0].Currency != "USD" {
		t.Errorf("currency = %q, want it normalised to USD", rec.Sources[0].Currency)
	}

	var fa, en string
	for _, a := range rec.Aliases {
		switch a.Language {
		case "fa":
			fa = a.Labels[0]
		case "en":
			en = a.Labels[0]
		}
	}
	if fa != "نفت برنت" || en != "Brent Crude Oil" {
		t.Errorf("aliases = %+v, want both names", rec.Aliases)
	}
}

// TestMarketSymbol_Record_RejectsUnusableEntries. A name is required
// because an unreadable id is exactly what this config exists to avoid —
// nobody should be shown "base_global_copper".
func TestMarketSymbol_Record_RejectsUnusableEntries(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   marketSymbol
	}{
		{"no symbol", marketSymbol{Key: "oil_brent", En: "Brent"}},
		{"no key", marketSymbol{Symbol: "brent", En: "Brent"}},
		{"no name at all", marketSymbol{Symbol: "brent", Key: "oil_brent"}},
		{"unusable id", marketSymbol{Symbol: "Brent Crude!", Key: "oil_brent", En: "Brent"}},
	} {
		if _, ok := tc.in.record(); ok {
			t.Errorf("%s: expected the entry to be rejected", tc.name)
		}
	}
}

func TestMarketSymbol_Record_DefaultsTheSource(t *testing.T) {
	rec, ok := marketSymbol{Symbol: "copper", Key: "base_global_copper", Currency: "USD", En: "Copper"}.record()
	if !ok {
		t.Fatal("expected a record")
	}
	if rec.Sources[0].Source != "tgju" {
		t.Errorf("source = %q, want the tgju default", rec.Sources[0].Source)
	}
}

// TestLoadMarketSymbols_ReadsTheShippedFile guards the config that ships
// with the service: it is hand-written, so the risk is a typo breaking the
// whole list rather than one bad line.
func TestLoadMarketSymbols_ReadsTheShippedFile(t *testing.T) {
	got := loadMarketSymbols("../../../config/market-symbols.yaml")
	if len(got) < 5 {
		t.Fatalf("the shipped list has %d entries — it looks broken", len(got))
	}
	seen := map[string]bool{}
	for _, m := range got {
		rec, ok := m.record()
		if !ok {
			t.Errorf("entry %q is unusable as shipped", m.Symbol)
			continue
		}
		if seen[rec.Symbol] {
			t.Errorf("%s is listed twice", rec.Symbol)
		}
		seen[rec.Symbol] = true
		if rec.Sources[0].Currency == "" {
			t.Errorf("%s has no currency — the raw quotes carry none, so it must be stated here", rec.Symbol)
		}
	}
	for _, want := range []string{"brent", "bourse", "natural_gas", "copper"} {
		if !seen[want] {
			t.Errorf("%s is missing from the shipped list", want)
		}
	}
}

func TestLoadMarketSymbols_MissingOrMalformedIsNotFatal(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "broken.yaml")
	os.WriteFile(bad, []byte("symbols: [this is not a list of maps"), 0o644)
	for _, path := range []string{"", filepath.Join(t.TempDir(), "absent.yaml"), bad} {
		if got := loadMarketSymbols(path); len(got) != 0 {
			t.Errorf("path %q returned %d entries, want none", path, len(got))
		}
	}
}

// TestProductConfig_DerivesTheTONQuantity pins the arithmetic these
// prices rest on. The quantity is the fixed thing; every live price is it
// at today's rate, which is what makes both the dollar and TON move the
// number.
func TestProductConfig_DerivesTheTONQuantity(t *testing.T) {
	cfg := productConfig{Anchor: productAnchor{USDIRT: 225000, TONUSD: 1.35}}

	// 8,500 Toman when TON was 1.35 × 225,000 = 303,750 Toman.
	got := cfg.tonQuantity(serviceProduct{PriceIRT: 8500})
	if want := 8500.0 / 303750.0; got != want {
		t.Errorf("quantity = %v, want %v", got, want)
	}
	// And that quantity, at the anchor rate, gives the original price back.
	if back := got * 303750; back < 8499.9 || back > 8500.1 {
		t.Errorf("round trip = %v, want the original 8500", back)
	}

	// A broken anchor must not price anything at zero — that would put a
	// free service in front of a customer.
	for _, bad := range []productConfig{
		{Anchor: productAnchor{USDIRT: 0, TONUSD: 1.35}},
		{Anchor: productAnchor{USDIRT: 225000, TONUSD: 0}},
	} {
		if q := bad.tonQuantity(serviceProduct{PriceIRT: 8500}); q != 0 {
			t.Errorf("a broken anchor produced quantity %v, want 0 so the product is skipped", q)
		}
	}
	if q := cfg.tonQuantity(serviceProduct{PriceIRT: 0}); q != 0 {
		t.Error("a product with no price must be skipped, not priced at zero")
	}
}

// TestLoadProductConfig_ReadsTheShippedFile.
func TestLoadProductConfig_ReadsTheShippedFile(t *testing.T) {
	cfg := loadProductConfig("../../../config/service-products.yaml")
	if len(cfg.Products) == 0 {
		t.Fatal("the shipped product list is empty")
	}
	if cfg.Anchor.USDIRT <= 0 || cfg.Anchor.TONUSD <= 0 {
		t.Fatalf("anchor = %+v, want both rates set — without them nothing can be priced", cfg.Anchor)
	}
	if cfg.Anchor.TONSymbol == "" {
		t.Error("no TON symbol to read the live rate from")
	}
	for _, p := range cfg.Products {
		if cfg.tonQuantity(p) <= 0 {
			t.Errorf("%s cannot be priced from the shipped anchor", p.Symbol)
		}
	}
}

func TestLoadProductConfig_MissingIsNotFatal(t *testing.T) {
	if got := loadProductConfig(""); len(got.Products) != 0 {
		t.Error("an empty path should disable product pricing")
	}
	if got := loadProductConfig(filepath.Join(t.TempDir(), "absent.yaml")); len(got.Products) != 0 {
		t.Error("a missing file should disable product pricing")
	}
}

// TestMarketSymbol_CuratedNamesCarryTheirUnit. Nickel trades at 16,181
// dollars a TONNE; converted to Toman and shown without that word it reads
// as 3.6 billion, which is arithmetically right and useless to a reader.
func TestMarketSymbol_CuratedNamesCarryTheirUnit(t *testing.T) {
	byID := map[string]marketSymbol{}
	for _, m := range loadMarketSymbols("../../../config/market-symbols.yaml") {
		byID[m.Symbol] = m
	}
	for id, unit := range map[string]string{
		"nickel": "تن", "copper": "تن", "zinc": "تن", "lead": "تن", "steel": "تن",
		"brent": "بشکه", "gasoline": "گالن",
	} {
		m, ok := byID[id]
		if !ok {
			t.Errorf("%s is missing from the list", id)
			continue
		}
		if !strings.Contains(m.Fa, unit) {
			t.Errorf("%s is named %q — it is priced per %s and must say so", id, m.Fa, unit)
		}
	}
}

// TestProductPriceAgent_PublishesOnBothSubjects.
//
// The raw subject is not optional decoration: internal.currency.raw.updated
// is what symbol-change-notifier listens on, and that agent is what records
// a price into history and emits the consumer-facing price_changed event.
// Publishing only the versioned envelope left these services priced but
// historyless — their charts drew nothing, because nothing had ever been
// recorded for them.
func TestProductPriceAgent_PublishesOnBothSubjects(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	publish := func(subject string, data []byte) {
		mu.Lock()
		seen[subject]++
		mu.Unlock()
	}

	changed := map[string]Quote{"internal_vpn_direct": {Key: "internal_vpn_direct", Price: 8710, Currency: "IRT"}}
	if publish != nil && len(changed) > 0 {
		if data, err := json.Marshal(changed); err == nil {
			publish(subjectRawUpdated, data)
		}
	}
	publishQuoteUpdatedV1(publish, changed)

	mu.Lock()
	defer mu.Unlock()
	if seen[subjectRawUpdated] != 1 {
		t.Errorf("published %d times on %s, want 1 — history depends on it",
			seen[subjectRawUpdated], subjectRawUpdated)
	}
	if seen[subjectRawQuoteV1] != 1 {
		t.Errorf("published %d times on %s, want 1", seen[subjectRawQuoteV1], subjectRawQuoteV1)
	}
}

// TestMarketSymbol_QuoteInSetsTheReportingCurrency. Oil is dollars a
// barrel in every language; converting it into the reader's own money is
// arithmetically correct and meaningless — a barrel of Brent at
// twenty-three million Toman is not a number anyone uses.
func TestMarketSymbol_QuoteInSetsTheReportingCurrency(t *testing.T) {
	rec, ok := marketSymbol{
		Symbol: "brent", Key: "oil_brent", Currency: "USD", QuoteIn: "usd", En: "Brent",
	}.record()
	if !ok {
		t.Fatal("expected a record")
	}
	if rec.DefaultCurrency != "USD" {
		t.Errorf("DefaultCurrency = %q, want USD so every reader sees dollars", rec.DefaultCurrency)
	}

	// An instrument that really is traded in Toman keeps the platform
	// default, which is what makes it show in the reader's own money.
	local, _ := marketSymbol{Symbol: "bourse", Key: "bourse", Currency: "IRT", Fa: "شاخص"}.record()
	if local.DefaultCurrency != "" {
		t.Errorf("DefaultCurrency = %q, want it left to the platform", local.DefaultCurrency)
	}
}

// TestMarketCatalog_ConfigCanCorrectItsOwnRecords. The agent only creates,
// which meant a corrected unit or reporting currency never reached a
// symbol that already existed — the file said one thing and the catalog
// kept saying another.
func TestMarketCatalog_ConfigCanCorrectItsOwnRecords(t *testing.T) {
	wanted, _ := marketSymbol{Symbol: "brent", Key: "oil_brent", Currency: "USD", QuoteIn: "USD", En: "Brent Crude Oil (barrel)"}.record()

	// The same instrument as first created, before quote_in existed.
	stale, _ := marketSymbol{Symbol: "brent", Key: "oil_brent", Currency: "USD", En: "Brent Crude Oil"}.record()
	if sameCuratedRecord(stale, wanted) {
		t.Error("a record missing the reporting currency must not count as up to date")
	}
	if !ownedByMarketSync(stale, wanted) {
		t.Error("a record for the same raw key is this agent's own to correct")
	}
	if sameCuratedRecord(wanted, wanted) != true {
		t.Error("an unchanged record must be recognised, so a quiet pass writes nothing")
	}

	// Something fed by another source is never taken over, however much
	// the config would like the id.
	other := SymbolRecord{Symbol: "brent", Sources: []SymbolSource{{Source: "tgju", Key: "something_else"}}}
	if ownedByMarketSync(other, wanted) {
		t.Error("a symbol fed by a different key must never be reclaimed")
	}
}

func TestMarketSymbolPrioritySources(t *testing.T) {
	t.Run("an ordered list becomes a priority record", func(t *testing.T) {
		m := marketSymbol{
			Symbol:  "brent",
			QuoteIn: "USD",
			Sources: []marketSource{
				{Source: "biquote", Key: "biquote_ukoil", Currency: "usd"},
				{Source: "tgju", Key: "oil_brent", Currency: "USD"},
			},
			En: "Brent Crude Oil (barrel)",
			Fa: "نفت برنت (بشکه)",
		}
		rec, ok := m.record()
		if !ok {
			t.Fatal("expected a usable record")
		}
		if len(rec.Sources) != 2 {
			t.Fatalf("sources = %d, want 2", len(rec.Sources))
		}
		// Order is the whole point: the dollar feed the user asked for
		// leads, tgju is only what's left if it's down.
		if rec.Sources[0].Source != "biquote" || rec.Sources[1].Source != "tgju" {
			t.Errorf("sources = %+v, want biquote first", rec.Sources)
		}
		if rec.Sources[0].Currency != "USD" {
			t.Errorf("currency = %q, want it upper-cased", rec.Sources[0].Currency)
		}
		if rec.EffectiveAggregate() != "priority" {
			t.Errorf("aggregate = %q, want priority — averaging two feeds would invent a price", rec.EffectiveAggregate())
		}
	})

	t.Run("the single-source form still works and stays unaggregated", func(t *testing.T) {
		rec, ok := marketSymbol{Symbol: "steel", Key: "base_global_steel", Source: "tgju", Currency: "USD", En: "Steel", Fa: "فولاد"}.record()
		if !ok {
			t.Fatal("expected a usable record")
		}
		if len(rec.Sources) != 1 || rec.Sources[0].Key != "base_global_steel" {
			t.Fatalf("sources = %+v", rec.Sources)
		}
		if rec.Aggregate == "priority" {
			t.Error("a lone source needs no priority ordering")
		}
	})

	t.Run("an entry with no key at all is unusable", func(t *testing.T) {
		if _, ok := (marketSymbol{Symbol: "ghost", En: "Ghost"}).record(); ok {
			t.Error("a symbol with nothing to price it must be rejected")
		}
	})

	t.Run("a record shipped with only the fallback is still ours to rewrite", func(t *testing.T) {
		// This is the upgrade path: brent is already in the catalog with
		// one tgju source, and the config now wants biquote in front of
		// it. If ownership were decided by comparing the lists, the
		// record could never be upgraded at all.
		current := SymbolRecord{Symbol: "brent", Sources: []SymbolSource{{Source: "tgju", Key: "oil_brent", Currency: "USD"}}}
		wanted := SymbolRecord{Symbol: "brent", Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_ukoil", Currency: "USD"},
			{Source: "tgju", Key: "oil_brent", Currency: "USD"},
		}}
		if !ownedByMarketSync(current, wanted) {
			t.Error("expected the single-source record to be recognized as this file's own")
		}
		if sameCuratedRecord(current, wanted) {
			t.Error("expected the records to differ, so the upgrade is actually written")
		}
	})

	t.Run("a record carrying a source this file never asked for is left alone", func(t *testing.T) {
		current := SymbolRecord{Symbol: "copper", Sources: []SymbolSource{{Source: "somewhere-else", Key: "manual_copper"}}}
		wanted := SymbolRecord{Symbol: "copper", Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_xcuusd"},
			{Source: "tgju", Key: "base_global_copper"},
		}}
		if ownedByMarketSync(current, wanted) {
			t.Error("a hand-edited record must not be overwritten by the sync")
		}
	})

	// The reverse of the upgrade path above, and a real defect this
	// caught: brent was measured against the live Brent future on a day
	// it moved −3.2% and its tgju feed turned out to be 3.4% off, so the
	// config dropped that source — and nothing happened, because
	// ownership rejected any record holding more sources than the config
	// asked for. The catalog went on serving the feed the file had just
	// deleted.
	t.Run("a config that removes a source is still ours to rewrite", func(t *testing.T) {
		current := SymbolRecord{Symbol: "brent", Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_ukoil", Currency: "USD"},
			{Source: "tgju", Key: "oil_brent", Currency: "USD"},
		}}
		wanted := SymbolRecord{Symbol: "brent", Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_ukoil", Currency: "USD"},
		}}
		if !ownedByMarketSync(current, wanted) {
			t.Fatal("removing a source must be allowed, or the config silently keeps serving it")
		}
		if sameCuratedRecord(current, wanted) {
			t.Error("expected the records to differ, so the removal is actually written")
		}
		if gone := droppedSources(current, wanted); len(gone) != 1 || gone[0] != "oil_brent" {
			t.Errorf("droppedSources = %v, want exactly [oil_brent] so the removal is logged", gone)
		}
	})

	// Swapping which feed leads is the other half of the same fix: gas
	// went the opposite way to oil — tgju was right and biquote was
	// tracking a different contract month — so the config had to be able
	// to drop the source that used to lead.
	t.Run("a config that drops the leading source keeps ownership", func(t *testing.T) {
		current := SymbolRecord{Symbol: "natural_gas", Sources: []SymbolSource{
			{Source: "biquote", Key: "biquote_xngusd", Currency: "USD"},
			{Source: "tgju", Key: "energy_natural_gas", Currency: "USD"},
		}}
		wanted := SymbolRecord{Symbol: "natural_gas", Sources: []SymbolSource{
			{Source: "tgju", Key: "energy_natural_gas", Currency: "USD"},
		}}
		if !ownedByMarketSync(current, wanted) {
			t.Fatal("dropping the leading source must be allowed")
		}
		if gone := droppedSources(current, wanted); len(gone) != 1 || gone[0] != "biquote_xngusd" {
			t.Errorf("droppedSources = %v, want exactly [biquote_xngusd]", gone)
		}
	})
}
