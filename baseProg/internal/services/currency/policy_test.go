package currency

import "testing"

func validRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:  " Bitcoin ",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"بیت‌کوین"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "crypto-bitcoin", Currency: "USD"}},
	}
}

func TestValidateSymbolNormalizesToLowercaseSlug(t *testing.T) {
	rec, err := validateSymbol(validRecord())
	if err != nil {
		t.Fatalf("validateSymbol: %v", err)
	}
	if rec.Symbol != "bitcoin" {
		t.Fatalf("rec.Symbol = %q, want trimmed+lowercased \"bitcoin\"", rec.Symbol)
	}
}

func TestValidateSymbolDefaultsAggregateToAverage(t *testing.T) {
	rec, err := validateSymbol(validRecord())
	if err != nil {
		t.Fatalf("validateSymbol: %v", err)
	}
	if rec.EffectiveAggregate() != "average" {
		t.Fatalf("EffectiveAggregate() = %q, want \"average\"", rec.EffectiveAggregate())
	}
}

func TestValidateSymbolAcceptsExplicitAggregateAndDefaultCurrency(t *testing.T) {
	r := validRecord()
	r.Aggregate = "max"
	r.DefaultCurrency = "USD"
	rec, err := validateSymbol(r)
	if err != nil {
		t.Fatalf("validateSymbol: %v", err)
	}
	if rec.EffectiveAggregate() != "max" {
		t.Fatalf("EffectiveAggregate() = %q, want \"max\"", rec.EffectiveAggregate())
	}
	if rec.DefaultCurrency != "USD" {
		t.Fatalf("DefaultCurrency = %q, want USD", rec.DefaultCurrency)
	}
}

func TestValidateSymbolRejectsMissingSymbol(t *testing.T) {
	r := validRecord()
	r.Symbol = "   "
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for a missing/blank symbol")
	}
}

func TestValidateSymbolRejectsInvalidSlugCharacters(t *testing.T) {
	for _, bad := range []string{"Bitcoin!", "bit coin", "بیت‌کوین", "BTC/USD"} {
		r := validRecord()
		r.Symbol = bad
		if _, err := validateSymbol(r); err == nil {
			t.Errorf("expected an error for invalid slug %q", bad)
		}
	}
}

func TestValidateSymbolAcceptsUnderscoreAndHyphen(t *testing.T) {
	r := validRecord()
	r.Symbol = "gold_ounce-18k"
	rec, err := validateSymbol(r)
	if err != nil {
		t.Fatalf("validateSymbol: %v", err)
	}
	if rec.Symbol != "gold_ounce-18k" {
		t.Fatalf("rec.Symbol = %q, want \"gold_ounce-18k\" unchanged", rec.Symbol)
	}
}

func TestValidateSymbolRejectsNoSources(t *testing.T) {
	r := validRecord()
	r.Sources = nil
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for a symbol with zero sources")
	}
}

func TestValidateSymbolRejectsSourceWithNoKey(t *testing.T) {
	r := validRecord()
	r.Sources = []SymbolSource{{Source: "tgju"}}
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for a source missing \"key\"")
	}
}

func TestValidateSymbolRejectsNoAliases(t *testing.T) {
	r := validRecord()
	r.Aliases = nil
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for a symbol with zero aliases")
	}
}

func TestValidateSymbolRejectsAliasWithNoLabels(t *testing.T) {
	r := validRecord()
	r.Aliases = []SymbolAlias{{Language: "fa", Labels: nil}}
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for an alias with zero labels")
	}
}

func TestValidateSymbolRejectsAliasWithNoLanguage(t *testing.T) {
	r := validRecord()
	r.Aliases = []SymbolAlias{{Language: "", Labels: []string{"x"}}}
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for an alias missing \"language\"")
	}
}

func TestValidateSymbolRejectsInvalidAggregate(t *testing.T) {
	r := validRecord()
	r.Aggregate = "mean"
	if _, err := validateSymbol(r); err == nil {
		t.Fatal("expected an error for an invalid aggregate value")
	}
}

func TestPrimaryLabelPrefersRequestedLanguageThenFaThenSymbol(t *testing.T) {
	rec := SymbolRecord{
		Symbol: "bitcoin",
		Aliases: []SymbolAlias{
			{Language: "fa", Labels: []string{"بیت‌کوین", "بیت"}},
			{Language: "en", Labels: []string{"Bitcoin"}},
		},
	}
	if got := rec.PrimaryLabel("en"); got != "Bitcoin" {
		t.Fatalf("PrimaryLabel(en) = %q, want \"Bitcoin\"", got)
	}
	if got := rec.PrimaryLabel("fa"); got != "بیت‌کوین" {
		t.Fatalf("PrimaryLabel(fa) = %q, want first fa label", got)
	}
	if got := rec.PrimaryLabel("de"); got != "بیت‌کوین" {
		t.Fatalf("PrimaryLabel(de) (no de alias) = %q, want fa fallback", got)
	}

	noAliases := SymbolRecord{Symbol: "gold"}
	if got := noAliases.PrimaryLabel("fa"); got != "gold" {
		t.Fatalf("PrimaryLabel with no aliases = %q, want the symbol id itself", got)
	}
}

func TestAllLabelsFlattensEveryLanguageDeduped(t *testing.T) {
	rec := SymbolRecord{
		Symbol: "bitcoin",
		Aliases: []SymbolAlias{
			{Language: "fa", Labels: []string{"بیت‌کوین", "بیت"}},
			{Language: "en", Labels: []string{"Bitcoin", "BTC"}},
			{Language: "ar", Labels: []string{"بيتكوين", "بيت"}},
		},
	}
	got := rec.AllLabels()
	want := []string{"بیت‌کوین", "بیت", "Bitcoin", "BTC", "بيتكوين", "بيت"}
	if len(got) != len(want) {
		t.Fatalf("AllLabels() = %v, want %v", got, want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("AllLabels()[%d] = %q, want %q (order should follow alias order)", i, got[i], w)
		}
	}
}

func TestAllLabelsDedupesAcrossLanguages(t *testing.T) {
	rec := SymbolRecord{
		Symbol: "usd",
		Aliases: []SymbolAlias{
			{Language: "fa", Labels: []string{"دلار"}},
			{Language: "en", Labels: []string{"دلار", "Dollar"}}, // same label repeated under a different language tag
		},
	}
	got := rec.AllLabels()
	if len(got) != 2 || got[0] != "دلار" || got[1] != "Dollar" {
		t.Fatalf("AllLabels() = %v, want [دلار Dollar] (exact duplicate label collapsed)", got)
	}
}

func TestAllLabelsEmptyForNoAliases(t *testing.T) {
	rec := SymbolRecord{Symbol: "gold"}
	if got := rec.AllLabels(); len(got) != 0 {
		t.Fatalf("AllLabels() = %v, want empty", got)
	}
}
