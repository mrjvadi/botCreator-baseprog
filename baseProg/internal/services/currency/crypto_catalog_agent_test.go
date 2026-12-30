package currency

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestNewCryptoSymbol_BuildsAUsableRecord: whatever this produces has to
// pass the catalog's own validation, or the agent would log thousands of
// rejections on its first run.
func TestNewCryptoSymbol_BuildsAUsableRecord(t *testing.T) {
	rec, ok := newCryptoSymbol("diamond-hands-on-ton", "coinmarketcap_diamond-hands-on-ton")
	if !ok {
		t.Fatal("expected a record")
	}
	if _, err := validateSymbol(rec); err != nil {
		t.Fatalf("the catalog would reject this record: %v", err)
	}
	if rec.Symbol != "diamond-hands-on-ton" {
		t.Errorf("symbol = %q", rec.Symbol)
	}
	if len(rec.Aliases) != 1 || rec.Aliases[0].Language != "en" || rec.Aliases[0].Labels[0] != "Diamond Hands On Ton" {
		t.Errorf("aliases = %+v, want one English label derived from the slug", rec.Aliases)
	}
	if len(rec.Sources) != 1 {
		t.Fatalf("sources = %+v, want exactly one", rec.Sources)
	}
	src := rec.Sources[0]
	if src.Key != "coinmarketcap_diamond-hands-on-ton" || src.Source != "coinmarketcap" {
		t.Errorf("source = %+v, want it pointed at the raw key it came from", src)
	}
	// USD, because that is what CoinMarketCap quotes in — the converter
	// turns it into whatever a request asks for, so a Persian viewer gets
	// Toman without anything here knowing about Toman.
	if src.Currency != "USD" {
		t.Errorf("currency = %q, want USD", src.Currency)
	}
	// No DefaultCurrency: it must fall through to the service's own.
	if rec.DefaultCurrency != "" {
		t.Errorf("DefaultCurrency = %q, want it left to the service default", rec.DefaultCurrency)
	}
}

// TestNewCryptoSymbol_RejectsSlugsTheCatalogCannotHold — reported as
// skipped rather than retried forever, and never passed to Create.
func TestNewCryptoSymbol_RejectsSlugsTheCatalogCannotHold(t *testing.T) {
	for _, slug := range []string{"", "   ", "Bit Coin", "btc/usd", "coin!", "ب-کوین"} {
		if rec, ok := newCryptoSymbol(slug, "coinmarketcap_"+slug); ok {
			t.Errorf("slug %q produced %+v, want it skipped", slug, rec)
		}
	}
}

func TestNewCryptoSymbol_NormalisesCase(t *testing.T) {
	rec, ok := newCryptoSymbol("  BitCoin-Cash  ", "coinmarketcap_bitcoin-cash")
	if !ok {
		t.Fatal("expected a record")
	}
	if rec.Symbol != "bitcoin-cash" {
		t.Errorf("symbol = %q, want it lowercased and trimmed", rec.Symbol)
	}
}

func TestTitleFromSlug(t *testing.T) {
	cases := map[string]string{
		"bitcoin":              "Bitcoin",
		"bitcoin-cash":         "Bitcoin Cash",
		"diamond-hands-on-ton": "Diamond Hands On Ton",
		"usd_coin":             "Usd Coin",
		"0x":                   "0x",
	}
	for slug, want := range cases {
		if got := titleFromSlug(slug); got != want {
			t.Errorf("titleFromSlug(%q) = %q, want %q", slug, got, want)
		}
	}
}

// TestCryptoCatalogAgent_Interval has a floor: a zero from config must not
// turn into a ticker that fires continuously.
func TestCryptoCatalogAgent_Interval(t *testing.T) {
	a := &cryptoCatalogAgent{}
	if a.Interval() <= 0 {
		t.Errorf("interval = %v, want a sane default", a.Interval())
	}
	if a.Name() != "crypto-catalog-sync" {
		t.Errorf("name = %q", a.Name())
	}
}

// TestFetchPersianNames_ParsesAndFiltersTheList.
func TestFetchPersianNames_ParsesAndFiltersTheList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[
			{"title":"Bitcoin","title_fa":"بیت کوین","code":"BTC"},
			{"title":"Solana","title_fa":"سولانا","code":"SOL"},
			{"title":"Ondo","title_fa":"Ondo","code":"ONDO"},
			{"title":"","title_fa":"هیچ","code":"X"},
			{"title":"NoFa","title_fa":"","code":"Y"}
		]`))
	}))
	defer srv.Close()

	names := toPersianNames(fetchBitpinCurrencies(context.Background(), srv.URL, srv.Client()))
	if got, _ := names.lookup("bitcoin"); got != "بیت کوین" {
		t.Errorf("bitcoin = %q, want the Persian name", got)
	}
	if got, _ := names.lookup("SOLANA"); got != "سولانا" {
		t.Errorf("lookup should not care about case, got %q", got)
	}
	// A "Persian" name that is just the English one repeated adds nothing
	// and would make the catalog look bilingual when it isn't.
	if _, ok := names.lookup("ondo"); ok {
		t.Error("an English name repeated as Persian should be dropped")
	}
	if _, ok := names.lookup("nofa"); ok {
		t.Error("an entry with no Persian name should be dropped")
	}
	if len(names) != 2 {
		t.Errorf("kept %d names, want 2", len(names))
	}
}

func TestFetchPersianNames_FailuresAreJustNoNames(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	junk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer junk.Close()

	for _, url := range []string{"", bad.URL, junk.URL, "http://127.0.0.1:1/nope"} {
		if got := toPersianNames(fetchBitpinCurrencies(context.Background(), url, &http.Client{Timeout: 500 * time.Millisecond})); len(got) != 0 {
			t.Errorf("url %q returned %d names, want none", url, len(got))
		}
	}
	// And a nil map answers lookups without blowing up.
	var nilNames persianNames
	if _, ok := nilNames.lookup("bitcoin"); ok {
		t.Error("a nil name table should find nothing")
	}
}

// TestWithPersianName_AddsOnlyWhatIsMissing.
func TestWithPersianName_AddsOnlyWhatIsMissing(t *testing.T) {
	names := persianNames{"solana": "سولانا"}

	rec, _ := newCryptoSymbol("solana", "coinmarketcap_solana")
	got, changed := withPersianName(rec, names)
	if !changed {
		t.Fatal("expected a Persian alias to be added")
	}
	var fa []string
	for _, a := range got.Aliases {
		if a.Language == "fa" {
			fa = a.Labels
		}
	}
	if len(fa) != 1 || fa[0] != "سولانا" {
		t.Errorf("fa aliases = %v, want the Persian name", fa)
	}
	if _, err := validateSymbol(got); err != nil {
		t.Errorf("the result must still be a valid record: %v", err)
	}

	// An existing Persian alias is never replaced — a hand-curated name
	// outranks one matched by title.
	curated := got
	curated.Aliases = []SymbolAlias{
		{Language: "en", Labels: []string{"Solana"}},
		{Language: "fa", Labels: []string{"سولانای دستی"}},
	}
	if _, changed := withPersianName(curated, names); changed {
		t.Error("an existing Persian name must not be overwritten")
	}

	// Nothing known: left exactly as it was.
	unknown, _ := newCryptoSymbol("diamond-hands-on-ton", "coinmarketcap_diamond-hands-on-ton")
	if _, changed := withPersianName(unknown, names); changed {
		t.Error("a coin with no Persian name should be left alone")
	}
}

// TestOwnedByCryptoSync_NeverClaimsCuratedSymbols is the guard on the
// backfill: it may only touch records this agent itself created.
func TestOwnedByCryptoSync_NeverClaimsCuratedSymbols(t *testing.T) {
	mine, _ := newCryptoSymbol("solana", "coinmarketcap_solana")
	if !ownedByCryptoSync(mine) {
		t.Error("a single-source coinmarketcap record is this agent's own")
	}

	curated := SymbolRecord{
		Symbol: "bitcoin",
		Sources: []SymbolSource{
			{Source: "bitpin", Key: "bitpin_btc_irt", Currency: "IRT"},
			{Source: "coinmarketcap", Key: "coinmarketcap_bitcoin", Currency: "USD"},
		},
	}
	if ownedByCryptoSync(curated) {
		t.Error("a multi-source curated record must never be modified by the backfill")
	}

	other := SymbolRecord{Symbol: "usd", Sources: []SymbolSource{{Source: "tgju", Key: "tgju_usd"}}}
	if ownedByCryptoSync(other) {
		t.Error("another provider's record must never be claimed")
	}
}

// TestSlugToBinanceKey_OnlyWiresUpPairsThatExist. Binance lists a few
// thousand pairs, Bitpin names a few hundred coins, and only the overlap
// can honestly be connected — a symbol must never gain a source pointing
// at a key nothing writes.
func TestSlugToBinanceKey_OnlyWiresUpPairsThatExist(t *testing.T) {
	bitpin := []bitpinCurrency{
		{Code: "SOL", Title: "Solana"},
		{Code: "BTC", Title: "Bitcoin"},
		{Code: "XYZ", Title: "Not Listed On Binance"},
		{Code: "ABC", Title: "Not In The Catalog"},
	}
	slugByTitle := map[string]string{
		"solana":                "solana",
		"bitcoin":               "bitcoin",
		"not listed on binance": "not-listed-on-binance",
	}
	available := map[string]bool{
		"binance_solusdt": true,
		"binance_btcusdt": true,
	}

	got := slugToBinanceKey(bitpin, slugByTitle, available)
	if got["solana"] != "binance_solusdt" {
		t.Errorf("solana = %q, want binance_solusdt", got["solana"])
	}
	if got["bitcoin"] != "binance_btcusdt" {
		t.Errorf("bitcoin = %q", got["bitcoin"])
	}
	if _, ok := got["not-listed-on-binance"]; ok {
		t.Error("a pair Binance does not trade must not be wired up")
	}
	if len(got) != 2 {
		t.Errorf("mapped %d coins, want 2", len(got))
	}
}

// TestWithBinanceSource_PutsTheLiveFeedFirst: ordering is the mechanism,
// not decoration — these records aggregate by priority, so the live price
// wins while the hourly one stays as a fallback.
func TestWithBinanceSource_PutsTheLiveFeedFirst(t *testing.T) {
	rec, _ := newCryptoSymbol("solana", "coinmarketcap_solana")

	got, changed := withBinanceSource(rec, "binance_solusdt")
	if !changed {
		t.Fatal("expected the live source to be added")
	}
	if len(got.Sources) != 2 {
		t.Fatalf("sources = %+v, want both the live and the hourly one", got.Sources)
	}
	if got.Sources[0].Source != "binance" {
		t.Errorf("first source is %q, want binance ahead of the hourly feed", got.Sources[0].Source)
	}
	if got.Sources[1].Source != "coinmarketcap" {
		t.Errorf("the hourly source must be kept as a fallback, got %+v", got.Sources)
	}
	if got.EffectiveAggregate() != "priority" {
		t.Errorf("aggregate = %q, want priority so the healthy first source wins", got.EffectiveAggregate())
	}
	if _, err := validateSymbol(got); err != nil {
		t.Errorf("the result must still be a valid record: %v", err)
	}

	// Idempotent: running again changes nothing.
	if _, changed := withBinanceSource(got, "binance_solusdt"); changed {
		t.Error("adding the same source twice must be a no-op")
	}
	// And an empty key is simply nothing to add.
	if _, changed := withBinanceSource(rec, ""); changed {
		t.Error("an empty key must not add a source")
	}
}

// TestBinanceMiniTickerEvent_HandlesBothStreamShapes: the per-symbol
// stream sends one ticker, the all-market stream sends an array, and one
// decode has to serve both.
func TestBinanceMiniTickerEvent_HandlesBothStreamShapes(t *testing.T) {
	var single binanceMiniTickerEvent
	if err := json.Unmarshal([]byte(`{"stream":"btcusdt@miniTicker","data":{"s":"BTCUSDT","c":"96000.5"}}`), &single); err != nil {
		t.Fatal(err)
	}
	if got := single.tickers(); len(got) != 1 || got[0].Symbol != "BTCUSDT" || got[0].Close != "96000.5" {
		t.Errorf("single ticker = %+v", got)
	}

	var many binanceMiniTickerEvent
	if err := json.Unmarshal([]byte(`{"stream":"!miniTicker@arr","data":[{"s":"BTCUSDT","c":"96000.5"},{"s":"SOLUSDT","c":"150.25"}]}`), &many); err != nil {
		t.Fatal(err)
	}
	got := many.tickers()
	if len(got) != 2 || got[1].Symbol != "SOLUSDT" {
		t.Errorf("array = %+v, want both tickers", got)
	}

	var empty binanceMiniTickerEvent
	if err := json.Unmarshal([]byte(`{"stream":"x"}`), &empty); err != nil {
		t.Fatal(err)
	}
	if got := empty.tickers(); got != nil {
		t.Errorf("no data should yield nothing, got %+v", got)
	}
}

func TestBinanceWSAgent_StreamsForEachMode(t *testing.T) {
	per := &binanceWSAgent{symbols: []string{"BTCUSDT", "ethusdt"}}
	if got := per.streams(); len(got) != 2 || got[0] != "btcusdt@miniTicker" {
		t.Errorf("per-symbol streams = %v", got)
	}
	// One subscription for the whole market: the per-symbol form puts each
	// stream in the dial URL, which does not scale to thousands of coins.
	all := &binanceWSAgent{allMarket: true, symbols: []string{"btcusdt"}}
	if got := all.streams(); len(got) != 1 || got[0] != "!miniTicker@arr" {
		t.Errorf("all-market streams = %v, want the single array stream", got)
	}
}

// TestTitleKeys_MatchesRenamedCoins. Bitpin annotates a renamed coin in
// its title — Toncoin is listed as "Gram (prev. Toncoin)" — while an
// upstream slug only ever carries the bare name. Matching on the full
// title alone is how TON ended up in the catalog with no Persian name, no
// icon and no live price, despite Bitpin publishing all three.
func TestTitleKeys_MatchesRenamedCoins(t *testing.T) {
	got := titleKeys("Gram (prev. Toncoin)")
	if len(got) != 2 || got[0] != "gram (prev. toncoin)" || got[1] != "gram" {
		t.Errorf("titleKeys = %v, want both the full title and the bare name", got)
	}

	if got := titleKeys("Solana"); len(got) != 1 || got[0] != "solana" {
		t.Errorf("an unannotated title needs only one key, got %v", got)
	}
	if got := titleKeys("  "); got != nil {
		t.Errorf("an empty title has no keys, got %v", got)
	}
	// A title that is nothing but a parenthetical has no bare name to add.
	if got := titleKeys("(legacy)"); len(got) != 1 {
		t.Errorf("got %v, want just the title itself", got)
	}
}

// TestToPersianNames_ReachesARenamedCoinByItsSlug is the same bug from the
// naming side.
func TestToPersianNames_ReachesARenamedCoinByItsSlug(t *testing.T) {
	names := toPersianNames([]bitpinCurrency{
		{Code: "GRAM", Title: "Gram (prev. Toncoin)", TitleFa: "گرام (تون‌کوین سابق)"},
		{Code: "SOL", Title: "Solana", TitleFa: "سولانا"},
	})
	// "gram" is the slug CoinMarketCap lists this coin under.
	if got, ok := names.lookup("gram"); !ok || got != "گرام (تون‌کوین سابق)" {
		t.Errorf("lookup(\"gram\") = %q, %v; want the Persian name", got, ok)
	}
	if got, _ := names.lookup("Gram (prev. Toncoin)"); got != "گرام (تون‌کوین سابق)" {
		t.Errorf("the full title must keep working too, got %q", got)
	}
}

// TestSlugToBinanceKey_ReachesARenamedCoin — and from the live-price side.
func TestSlugToBinanceKey_ReachesARenamedCoin(t *testing.T) {
	got := slugToBinanceKey(
		[]bitpinCurrency{{Code: "GRAM", Title: "Gram (prev. Toncoin)"}},
		map[string]string{"gram": "gram"},
		map[string]bool{"binance_gramusdt": true},
	)
	if got["gram"] != "binance_gramusdt" {
		t.Errorf("gram = %q, want the live Binance pair", got["gram"])
	}
}
