package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/services/currency/chart"
)

// Config combines this service's own typed settings
// (platformconfig.CurrencyConfig, loaded centrally — see
// internal/platform/config) with the runtime handles main.go builds
// once and injects into every service that needs them: Redis (this
// service's store depends on it entirely — see the fatal check in New())
// and Mongo (best-effort, history is supplementary). Publish is the one
// thing that was always injected, since it depends on the NATS
// connection main.go owns.
type Config struct {
	platformconfig.CurrencyConfig
	Redis     *redis.Client
	Mongo     *mongo.Database
	Publish   Publisher
	Subscribe Subscriber
	// Chart is the chart subpackage instance owned by currency
	// (court C7): not a separate service. Nil disables chart
	// endpoints/agents (tests).
	Chart *chart.Service
}

type Service struct {
	chartSvc    *chart.Service
	store       *Store
	agents      []core.Agent
	providerIdx providerIndex // loaded from cfg.ProvidersConfigPath — nil/empty if the file is missing/broken
	health      *healthTracker
	rollup      *historyRoller // nil when Mongo history is unavailable

	// catalog is the Redis-backed source of truth for the symbol catalog
	// (symbolstore.go) — config/currency-symbols.yaml is no longer read
	// at runtime, only by the one-time migration tool
	// (cmd/migrate-currency-symbols). symbolIdx is the in-memory
	// read-hot cache over it: atomic (not a plain field) because
	// symbol_crud.go's write handlers can change the catalog live from a
	// NATS request — any concurrent reader (the symbols/symbol/item/
	// latest endpoints, convert.go's converter) must never observe a
	// half-built map. Rebuilt synchronously after every local write
	// (refreshCatalog, symbol_crud.go) and on a timer by
	// catalog_refresh_agent.go for changes made elsewhere.
	catalog    *SymbolStore
	symbolIdx  atomic.Pointer[symbolIndex]
	reverseIdx atomic.Pointer[map[string][]string]
	// refreshMu serializes catalog refreshes so two concurrent
	// refreshes cannot install indexes out of order (B2-P1-05).
	refreshMu sync.Mutex

	defaultCurrency string
}

// symbolIndexSnapshot returns the current symbol index — the only way
// any reader (handlers, convert.go) should ever access it, so a live
// catalog write (symbol_crud.go) is picked up by the very next call with
// no restart needed. Named distinctly from the symbols() handler below
// (the /symbols endpoint) — same word, different thing.
func (s *Service) symbolIndexSnapshot() symbolIndex { return *s.symbolIdx.Load() }

// newHistoryCollection derives the price_history collection from the
// already-connected, already-pinged Mongo database main.go injected —
// unlike Redis, history is best-effort: a nil db (Mongo unreachable at
// startup) just means no history collection, not a failed startup.
func newHistoryCollection(ctx context.Context, db *mongo.Database) *mongo.Collection {
	if db == nil {
		return nil
	}
	coll := db.Collection("price_history")
	// Read index matches the candle/range queries ({symbol, kind,
	// recorded_at}); the TTL index on expires_at bounds the collection
	// at historyMaxRetention (LAW-BASEPROG-CURRENCY-30). Legacy
	// documents without expires_at are untouched by TTL and leave only
	// through the rollup.
	if _, err := coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "symbol", Value: 1}, {Key: "kind", Value: 1}, {Key: "recorded_at", Value: -1}}},
		{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
	}); err != nil {
		log.Printf("currency: history indexes unavailable (%v) — continuing without them", err)
	}
	return coll
}

// gramSymbolRecord is the curated TON symbol (LAW-BASEPROG-CURRENCY-26):
// live Binance first, hourly CoinMarketCap as fallback, priority
// aggregate so the hourly source never ages the live one. It is seeded
// by code when absent — product pricing and the money path depend on
// gram existing, and the auto catalog must never claim the id first
// with a single coarse source (see quarantinedCryptoSlug). An existing
// record is never overwritten: correcting a wrong one is an admin
// catalog edit with actor/reason/confirm, not a silent boot rewrite.
func gramSymbolRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:          "gram",
		Owner:           "seed",
		Aggregate:       "priority",
		DefaultCurrency: "IRT",
		Aliases: []SymbolAlias{
			{Language: "fa", Labels: []string{"گرم (تون‌کوین)"}},
			{Language: "en", Labels: []string{"Gram (Toncoin)"}},
		},
		Sources: []SymbolSource{
			{Source: "binance", Key: "binance_gramusdt", Currency: "USD"},
			{Source: "coinmarketcap", Key: "coinmarketcap_gram", Currency: "USD"},
		},
	}
}

func ensureGramSymbol(catalog *SymbolStore, records []SymbolRecord) []SymbolRecord {
	for _, rec := range records {
		if rec.Symbol == "gram" {
			return records
		}
	}
	rec := gramSymbolRecord()
	if err := catalog.Create(context.Background(), rec); err != nil {
		log.Printf("currency: seeding gram symbol failed (%v) — TON rate stays unavailable until an admin creates it", err)
		return records
	}
	log.Printf("currency: seeded curated gram symbol (binance_gramusdt priority, coinmarketcap_gram fallback)")
	return append(records, rec)
}

func New(cfg Config) *Service {
	// The store depends on Redis entirely, so a nil injected client
	// (main.go's shared connect/ping already failed non-fatally) is
	// fatal here specifically — same as before this config rewrite,
	// just relocated from a fatal ping-on-construct into a fatal
	// nil-check on the already-attempted shared connection.
	if cfg.Redis == nil {
		log.Fatalf("currency: redis unavailable — the store depends on it, cannot start")
	}

	catalog := NewSymbolStore(cfg.Redis)
	records, err := catalog.LoadAll(context.Background())
	if err != nil {
		log.Printf("currency: catalog unavailable (%v); /symbol and /symbols will report no symbols until this is fixed", err)
	} else {
		log.Printf("currency: loaded %d symbols from Redis catalog", len(records))
		catalog.backfillRawKeyClaims(context.Background(), records)
		records = seedCatalogIfEmpty(context.Background(), catalog, cfg.SymbolsConfigPath, records)
		records = ensureGramSymbol(catalog, records)
	}
	store := NewStore(cfg.Redis, newHistoryCollection(context.Background(), cfg.Mongo), records)

	providers := loadProviderConfig(cfg.ProvidersConfigPath) // fatal on a configured-but-broken registry
	providerIdx := newProviderIndex(providers)
	validateSourceProviders(records, providerIdx)
	health := newHealthTracker(cfg.Redis, providerIdx, cfg.Publish)
	health.configure(cfg.HealthStaleMultiplier, cfg.HealthOfflineMultiplier, cfg.HealthDefaultInterval)
	quality := qualityConfig{futureSkew: cfg.QualityFutureSkew, jumpPct: cfg.QualityJumpPct}

	// svc (and its symbol index) is built before tgju below so tgju can
	// resolve currencies from the LIVE catalog on every fetch, not a
	// snapshot frozen at this exact line — see tgjuClient.keyCurrency's
	// own doc comment for the incident that made this matter.
	svc := &Service{
		store:           store,
		providerIdx:     providerIdx,
		health:          health,
		rollup:          newRollup(store.history),
		catalog:         catalog,
		defaultCurrency: cfg.DefaultCurrency,
	}
	idx := newSymbolIndex(records)
	svc.symbolIdx.Store(&idx)
	rev := buildReverseKeyIndex(records)
	svc.reverseIdx.Store(&rev)

	tgju := &tgjuClient{
		url:  cfg.TGJUURL,
		http: &http.Client{Timeout: cfg.Timeout},
		keyCurrency: func() map[string]string {
			snapshot := svc.symbolIndexSnapshot()
			liveRecords := make([]SymbolRecord, 0, len(snapshot))
			for _, r := range snapshot {
				liveRecords = append(liveRecords, r)
			}
			return buildTGJUCurrencyIndex(liveRecords)
		},
	}

	// Each agent is only constructed when its provider is registered
	// and enabled (absent = disabled, B2-P1-14) — this is what makes
	// "disable a source" a config edit instead of a code change.
	var agents []core.Agent
	if providerIdx.isEnabled("tgju") {
		agents = append(agents, &snapshotAgent{name: "tgju-fetcher", providerID: "tgju", fetch: tgju.fetchAll, store: store, interval: cfg.FetchInterval, publish: cfg.Publish, health: health, quality: quality})
	}
	if providerIdx.isEnabled("wallex") {
		agents = append(agents, &wallexWSAgent{url: cfg.WallexWSURL, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("tabdeal") {
		agents = append(agents, &tabdealWSAgent{url: cfg.TabdealWSURL, symbols: cfg.TabdealSymbols, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("binance") {
		agents = append(agents, &binanceWSAgent{url: cfg.BinanceWSURL, symbols: cfg.BinanceSymbols, allMarket: cfg.BinanceAllMarket, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("kraken") {
		agents = append(agents, &krakenWSAgent{url: cfg.KrakenWSURL, symbols: cfg.KrakenSymbols, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("biquote") {
		agents = append(agents, &biquoteWSAgent{hubURL: cfg.BiquoteHubURL, symbols: cfg.BiquoteSymbols, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("nobitex") {
		agents = append(agents, &nobitexWSAgent{url: cfg.NobitexWSURL, symbols: cfg.NobitexSymbols, store: store, publish: cfg.Publish, interval: cfg.WSReconnectDelay, health: health, quality: quality})
	}
	if providerIdx.isEnabled("bitpin") {
		bitpin := &bitpinClient{url: cfg.BitpinAPIURL, http: &http.Client{Timeout: cfg.Timeout}, symbols: bitpinSymbolSet(cfg.BitpinSymbols)}
		agents = append(agents, &snapshotAgent{name: "bitpin-fetcher", providerID: "bitpin", fetch: bitpin.fetchAll, store: store, interval: cfg.FetchInterval, publish: cfg.Publish, health: health, quality: quality})
	}
	if providerIdx.isEnabled("alanchand") {
		alanchand := &alanchandClient{url: cfg.AlanchandGoldURL, http: &http.Client{Timeout: cfg.Timeout}}
		agents = append(agents, &snapshotAgent{name: "alanchand-fetcher", providerID: "alanchand", fetch: alanchand.fetchAll, store: store, interval: cfg.AlanchandInterval, publish: cfg.Publish, health: health, quality: quality})
	}
	if providerIdx.isEnabled("coinmarketcap") {
		if cfg.CoinMarketCapAPIKey == "" {
			// Optional external API without its required credential — degrade
			// gracefully (skip the agent, log once), don't crash the whole
			// service. Same pattern TMDB/DeepL use elsewhere in this platform.
			log.Printf("coinmarketcap: COINMARKETCAP_API_KEY not set — source disabled")
		} else {
			budget, err := newProviderBudget("CURRENCY_CMC_MONTHLY_CREDIT_CAP", 12000, 20)
			if err != nil {
				log.Fatalf("currency: %v", err)
			}
			coinmarketcap := &coinmarketcapClient{url: cfg.CoinMarketCapURL, apiKey: cfg.CoinMarketCapAPIKey, http: &http.Client{Timeout: coinmarketcapTimeout}, redis: cfg.Redis, budget: budget.withRedis(cfg.Redis, "coinmarketcap")}
			// chunked publish: a single fetch can change thousands of keys at once
			// (up to 5000) — publishing that as one raw-subject
			// message blows past NATS's max
			// payload (confirmed live: "nats: maximum payload exceeded").
			// No real subscriber needs a push for this anyway — it's
			// on-demand reference breadth, not a feed anyone streams.
			// Redis/Mongo still get the full write regardless.
			agents = append(agents, &snapshotAgent{name: "coinmarketcap-fetcher", providerID: "coinmarketcap", fetch: coinmarketcap.fetchAll, store: store, interval: cfg.CoinMarketCapInterval, timeout: coinmarketcapTimeout, publish: cfg.Publish, health: health, quality: quality})
		}
	}

	agents = append(agents, &catalogRefreshAgent{svc: svc})
	// Daily downsampling of price_history — see history_rollup.go. Off
	// unless explicitly enabled; the history-rollup endpoint (dry run
	// first) is the way to introduce it.
	if cfg.HistoryRollupEnabled && svc.rollup != nil {
		agents = append(agents, &historyRollupAgent{svc: svc})
	}
	// Turns the coinmarketcap fetcher's thousands of raw keys into symbols
	// people can actually ask for — see crypto_catalog_agent.go. Gated on
	// the same config as that fetcher, since without it there are no
	// coinmarketcap_ keys to promote.
	// Our own services, priced from a TON anchor — see
	// product_price_agent.go. Runs on the same cadence as a price feed
	// because that is what it is.
	if cfg.ServiceProductsPath != "" {
		agents = append(agents, &productPriceAgent{
			svc: svc, store: store, publish: cfg.Publish,
			path: cfg.ServiceProductsPath, interval: cfg.FetchInterval,
		})
	}
	// Commodities and indices, hand-named — see market_catalog_agent.go.
	// Not gated on CryptoCatalogSync: they come from tgju, not the crypto
	// provider, and one being off says nothing about the other.
	if cfg.MarketSymbolsPath != "" {
		agents = append(agents, &marketCatalogAgent{
			// No interval: the agent's own default is deliberately short
			// because it waits on prices other agents write.
			svc: svc, store: store, path: cfg.MarketSymbolsPath,
		})
	}
	if cfg.CryptoCatalogSync {
		agents = append(agents, &cryptoCatalogAgent{
			svc: svc, store: store, interval: cfg.CryptoCatalogInterval,
			namesURL: bitpinCurrenciesURL, namesClient: newNamesClient(),
		})
	}
	if cfg.Subscribe != nil {
		notifier := &symbolChangeAgent{svc: svc, redis: cfg.Redis, subscribe: cfg.Subscribe, publish: cfg.Publish, reconnectDelay: cfg.WSReconnectDelay}
		agents = append(agents, notifier)
		// The level-triggered safety net under the notifier above — see
		// symbolReconcileAgent's doc comment for the failure it exists to
		// recover from.
		agents = append(agents, &symbolReconcileAgent{svc: svc, emit: notifier, interval: cfg.SymbolReconcileInterval})
		agents = append(agents, &usdtPegAdjustAgent{svc: svc, store: store, subscribe: cfg.Subscribe, publish: cfg.Publish, reconnectDelay: cfg.WSReconnectDelay})
		agents = append(agents, &fiatRateAgent{store: store, subscribe: cfg.Subscribe, publish: cfg.Publish, reconnectDelay: cfg.WSReconnectDelay})
	}
	if cfg.Chart != nil && cfg.Chart.Enabled() {
		svc.chartSvc = cfg.Chart
		agents = append(agents, cfg.Chart.Agents()...)
	}
	svc.agents = agents
	return svc
}

// loadProviderConfig reads path (config.CurrencyConfig.ProvidersConfigPath).
// A configured-but-missing/broken registry is fatal; no registry
// configured means no provider agents (fail closed, B2-P1-14).
func loadProviderConfig(path string) []Provider {
	if path == "" {
		return nil // no registry configured: no provider agents (fail closed, B2-P1-14)
	}
	providers, err := loadProviders(path)
	if err != nil {
		// A configured registry that is missing/malformed is an
		// explicit fatal startup error, never an empty registry with
		// every source silently enabled (B2-P1-14).
		log.Fatalf("currency: provider registry %s: %v", path, err)
	}
	log.Printf("currency: loaded %d providers from %s", len(providers), path)
	return providers
}

func (s *Service) Name() string    { return "currency" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent { return s.agents }

// Endpoints splits deliberately into two audiences.
//
// Public (no Internal flag) is the consumer surface, and everything on it
// speaks this platform's OWN canonical symbols — never a provider name,
// never a raw provider key. That is a product rule: a consumer must not
// learn where a price came from, so that swapping, adding or losing an
// upstream is invisible to them.
//
// Internal is admin/ops only (NATS-only, see core.Endpoint.Internal) and
// is source-aware on purpose: raw per-provider keys, provider health,
// per-source quality, and the catalog writes that define which upstream
// backs which symbol.
func (s *Service) Endpoints() []core.Endpoint {
	eps := []core.Endpoint{
		// Consumer surface — canonical symbols only.
		{Name: "symbols", Handler: s.symbols},
		{Name: "symbol", Handler: s.symbol},
		{Name: "history", Handler: s.history},

		// Raw per-provider data: the keys themselves are provider-prefixed
		// (wallex_btctmn), so these name the upstream just by answering.
		{Name: "latest", Handler: s.latest, Internal: true},
		{Name: "item", Handler: s.item, Internal: true},
		{Name: "keys", Handler: s.keys, Internal: true},
		{Name: "history-raw", Handler: s.historyRaw, Internal: true},
		{Name: "history-rollup", Handler: s.historyRollup, Internal: true, Write: true},

		// Ops views that exist precisely to show source identity.
		{Name: "providers", Handler: s.providers, Internal: true},
		{Name: "quality", Handler: s.quality, Internal: true},

		// Catalog writes — these define the source mapping itself, and a
		// customer API key was never meant to reach them.
		{Name: "symbol-create", Write: true, Handler: s.symbolCreate, Internal: true},
		{Name: "symbol-update", Write: true, Handler: s.symbolUpdate, Internal: true},
		{Name: "symbol-delete", Write: true, Handler: s.symbolDelete, Internal: true},
		{Name: "symbol-get", Handler: s.symbolGet, Internal: true},
	}
	if s.chartSvc != nil {
		eps = append(eps, s.chartSvc.Endpoints()...)
	}
	return eps
}

type flexibleInt int

func (n *flexibleInt) UnmarshalJSON(data []byte) error {
	value := strings.Trim(string(data), `"`)
	if value == "" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(value)
	if err != nil {
		return err
	}
	*n = flexibleInt(v)
	return nil
}

// latest returns all quotes, or only the requested ones:
//
//	{"items": ["price_dollar_rl", "price_eur"]}
//	{"items": "price_dollar_rl,price_eur"}
//
// Every quote with a confidently-known native currency is converted
// (best-effort — see convertQuote) into "currency", defaulting to
// CURRENCY_DEFAULT_CURRENCY (IRT) when omitted, same as /item and
// /symbol; a quote whose unit isn't confidently known is returned as-is.
func (s *Service) latest(ctx context.Context, req []byte) ([]byte, error) {
	items, currency, country, err := parseLatestRequest(req)
	if err != nil {
		return nil, err
	}
	currency, err = resolveCurrencyOrCountry(currency, country)
	if err != nil {
		return nil, err
	}
	if _, err := s.converter().rateToIRT(ctx, s.resolveTargetCurrency(currency, "")); err != nil {
		return nil, err
	}
	limit, offset, err := parsePage(req)
	if err != nil {
		return nil, err
	}
	if len(items) > 5000 {
		return nil, fmt.Errorf("%w: items must be at most 5000", core.ErrBadRequest)
	}
	var quotes map[string]Quote
	var fetchedAt time.Time
	total, hasMore := 0, false
	if len(items) == 0 {
		// One ordered-index page, never a full key scan (B-2).
		pageNames, t, hm, kerr := s.store.KeysPage(ctx, offset, limit)
		if kerr != nil {
			return nil, kerr
		}
		total, hasMore = t, hm
		quotes, fetchedAt, err = s.store.Some(ctx, pageNames)
	} else {
		total = len(items)
		pageItems, hm := pageSlice(items, limit, offset)
		hasMore = hm
		quotes, fetchedAt, err = s.store.Some(ctx, pageItems)
	}
	if err != nil {
		return nil, err
	}
	for k, q := range quotes {
		converted, err := s.convertQuote(ctx, q, currency, false)
		if err != nil {
			return nil, err
		}
		quotes[k] = converted
	}
	if quotes == nil {
		quotes = map[string]Quote{}
	}
	return json.Marshal(map[string]any{
		"fetched_at": fetchedAt,
		"count":      len(quotes),
		"total":      total, "has_more": hasMore,
		"limit": limit, "offset": offset,
		"quotes": quotes,
	})
}

// item returns a single quote: {"key": "price_dollar_rl"}. An optional
// "currency" converts the quote's price into that unit before returning
// it (e.g. {"key": "price_dollar_rl", "currency": "USD"} reads a
// Rial-native key back in Dollar terms) — live, via converter.convert,
// same as /symbol. Omitted "currency" still converts, into
// CURRENCY_DEFAULT_CURRENCY (default IRT) — same default /symbol uses —
// so a caller doesn't have to know a raw key's native unit just to read
// it; a quote with no confidently-known native currency (see
// currencyForKey) is returned unconverted rather than guessed.
func (s *Service) item(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Key      string `json:"key"`
		Currency string `json:"currency"`
		Country  string `json:"country"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Key == "" {
		return nil, fmt.Errorf("%w: missing \"key\"", core.ErrBadRequest)
	}
	currency, err := resolveCurrencyOrCountry(body.Currency, body.Country)
	if err != nil {
		return nil, err
	}
	q, ok, err := s.store.Get(ctx, body.Key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown key %q", core.ErrNotFound, body.Key)
	}
	q, err = s.convertQuote(ctx, q, currency, true)
	if err != nil {
		return nil, err
	}
	return json.Marshal(q)
}

// convertQuote converts q into currency (falling back to
// CURRENCY_DEFAULT_CURRENCY when currency is ""), unless q has no
// confidently-known native currency — that case is left unconverted
// rather than guessed, matching this service's rule throughout. strict
// controls what happens when the conversion itself fails (e.g. a live
// exchange rate isn't available yet): true propagates the error (a
// single explicitly-requested item, where silently returning the wrong
// unit would be worse than an error), false leaves the quote unconverted
// (used by /latest's bulk, best-effort conversion, where one stale rate
// among ~1000 keys shouldn't fail the whole response).
func (s *Service) convertQuote(ctx context.Context, q Quote, currency string, strict bool) (Quote, error) {
	target := s.resolveTargetCurrency(currency, "")
	// An invalid target is an explicit error on every surface, even
	// when the quote's own unit is unknown: validate the target
	// before the unknown-unit unconverted return, never after it
	// (B2-P1-02 round 2, LAW-BASEPROG-CURRENCY-08).
	if err := s.converter().validateTargetCurrency(target); err != nil {
		return Quote{}, err
	}
	if q.Currency == "" {
		return q, nil
	}
	if target == strings.ToUpper(q.Currency) {
		return q, nil
	}
	// Every monetary field converts by the same factor, derived
	// directly from the conversion rates — never converted/price,
	// which zeroed high/low/change for a zero price (B2-P1-02).
	// change_pct is unitless and unchanged.
	factor, err := s.converter().conversionFactor(ctx, q.Currency, target)
	if err != nil {
		if strict {
			return Quote{}, err
		}
		return q, nil
	}
	q.Price *= factor
	q.High *= factor
	q.Low *= factor
	q.Change *= factor
	q.Currency = target
	return q, nil
}

// history returns the latest recorded changes for one raw quote key.
// Request: {"key":"price_dollar_rl","limit":100}.
// Bounds for a history request. Deliberately generous rather than tuned:
// the aggregation runs in MongoDB and returns at most `candles` rows, so
// the cost scales with the candle count, not the window length.
const (
	maxHistoryDays    = 365
	maxHistoryCandles = 500
)

// history is the consumer-facing price history, asked for as a time
// window sliced into candles: "the last 7 days as 24 candles" is
// {"symbol":"usd","days":7,"candles":24}. Keyed by this platform's own
// canonical symbol — a caller never has to know, or see, which upstream
// backs it. For raw per-provider history see historyRaw, which is
// internal precisely because its keys name their provider.
//
// Buckets with no recorded price are omitted rather than padded, so a
// gap in the data reads as a gap instead of an invented flat candle.
func (s *Service) history(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol  string      `json:"symbol"`
		Days    flexibleInt `json:"days"`
		Hours   flexibleInt `json:"hours"`
		Candles flexibleInt `json:"candles"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Symbol == "" {
		return nil, fmt.Errorf("%w: missing \"symbol\"", core.ErrBadRequest)
	}
	if body.Days < 0 || body.Hours < 0 || body.Candles < 0 {
		return nil, fmt.Errorf("%w: \"days\"/\"hours\"/\"candles\" must be non-negative", core.ErrBadRequest)
	}
	if body.Hours > maxHistoryDays*24 {
		return nil, fmt.Errorf("%w: \"hours\" must be at most %d", core.ErrBadRequest, maxHistoryDays*24)
	}
	if body.Days > maxHistoryDays {
		return nil, fmt.Errorf("%w: \"days\" must be at most %d", core.ErrBadRequest, maxHistoryDays)
	}
	if body.Candles > maxHistoryCandles {
		return nil, fmt.Errorf("%w: \"candles\" must be at most %d", core.ErrBadRequest, maxHistoryCandles)
	}

	// hours wins when both are given — it's the more specific of the two.
	window := 7 * 24 * time.Hour
	switch {
	case body.Hours > 0:
		window = time.Duration(body.Hours) * time.Hour
	case body.Days > 0:
		window = time.Duration(body.Days) * 24 * time.Hour
	}
	candles := 24
	if body.Candles > 0 {
		candles = int(body.Candles)
	}

	sym, ok := s.symbolIndexSnapshot().find(body.Symbol)
	if !ok {
		return nil, fmt.Errorf("%w: unknown symbol %q", core.ErrNotFound, body.Symbol)
	}
	since := time.Now().UTC().Add(-window)
	out, err := s.store.Candles(ctx, sym.Symbol, since, candles)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"symbol":  sym.Symbol,
		"from":    since,
		"candles": candles,
		"count":   len(out),
		"history": out,
	})
}

// historyRaw is the ops/debug counterpart of history: one raw provider
// key's own recorded ticks, with the full per-tick record (high/low/
// change/direction) that a symbol-level point doesn't carry. Internal —
// the key names its provider.
func (s *Service) historyRaw(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Key   string      `json:"key"`
		Limit flexibleInt `json:"limit"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Key == "" {
		return nil, fmt.Errorf("%w: missing \"key\"", core.ErrBadRequest)
	}
	if body.Limit < 0 {
		return nil, fmt.Errorf("%w: \"limit\" must be non-negative", core.ErrBadRequest)
	}
	records, err := s.store.History(ctx, body.Key, int(body.Limit))
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"key":     body.Key,
		"count":   len(records),
		"history": records,
	})
}

// keys lists every available quote key.
func (s *Service) keys(ctx context.Context, req []byte) ([]byte, error) {
	limit, offset, err := parsePage(req)
	if err != nil {
		return nil, err
	}
	page, total, hasMore, err := s.store.KeysPage(ctx, offset, limit)
	if err != nil {
		return nil, err
	}
	if page == nil {
		page = []string{}
	}
	return json.Marshal(map[string]any{"count": len(page), "total": total, "limit": limit, "offset": offset, "has_more": hasMore, "keys": page})
}

// symbols lists the canonical symbols this service searches by. Labels
// carries every alias across every language (not just PrimaryLabel's
// single "fa" pick) — added so a client-side search box (the admin
// panel's symbol table, e.g.) can actually find a symbol by its English
// name, a short alias, or a ticker-style label, not just its primary
// Persian one; omitted (not empty-array) for a symbol with no aliases at
// all, keeping the common case's payload small.
func (s *Service) symbols(ctx context.Context, req []byte) ([]byte, error) {
	type entry struct {
		Symbol      string   `json:"symbol"`
		Label       string   `json:"label"`
		Labels      []string `json:"labels,omitempty"`
		SourceCount int      `json:"source_count"`
	}
	idx := s.symbolIndexSnapshot()
	out := make([]entry, 0, len(idx))
	for _, sym := range idx {
		out = append(out, entry{Symbol: sym.Symbol, Label: sym.PrimaryLabel("fa"), Labels: sym.AllLabels(), SourceCount: sym.SourceCount()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	limit, offset, err := parsePage(req)
	if err != nil {
		return nil, err
	}
	total := len(out)
	page, hasMore := pageSlice(out, limit, offset)
	if page == nil {
		page = []entry{}
	}
	return json.Marshal(map[string]any{"count": len(page), "total": total, "limit": limit, "offset": offset, "has_more": hasMore, "symbols": page})
}

// providers lists every registered provider's identity and current
// health status: {} for all of them, or {"id":"tgju"} for one. Status
// (healthy/degraded/stale/offline) is derived fresh from Redis on every
// call (health.go's deriveStatus), not cached.
func (s *Service) providers(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}

	type entry struct {
		ID           string    `json:"id"`
		Name         string    `json:"name"`
		Kind         string    `json:"kind"`
		Enabled      bool      `json:"enabled"`
		Status       string    `json:"status"`
		LastActivity time.Time `json:"last_activity"`
		LastFailure  time.Time `json:"last_failure"`
		LastError    string    `json:"last_error,omitempty"`
		LatencyMS    int64     `json:"latency_ms"`
		SuccessCount uint64    `json:"success_count"`
		ErrorCount   uint64    `json:"error_count"`
	}

	var ids []string
	if body.ID != "" {
		p, ok := s.providerIdx.find(body.ID)
		if !ok {
			return nil, fmt.Errorf("%w: unknown provider %q", core.ErrNotFound, body.ID)
		}
		ids = []string{p.ID}
	} else {
		for id := range s.providerIdx {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	}

	out := make([]entry, 0, len(ids))
	for _, id := range ids {
		p := s.providerIdx[id]
		snap, err := s.health.Snapshot(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, entry{
			ID: p.ID, Name: p.Name, Kind: p.Kind, Enabled: p.Enabled,
			Status:       s.health.Status(id, snap),
			LastActivity: snap.LastActivity, LastFailure: snap.LastFailure, LastError: sanitizeErrorText(snap.LastError),
			LatencyMS: snap.LatencyMS, SuccessCount: snap.SuccessCount, ErrorCount: snap.ErrorCount,
		})
	}
	return json.Marshal(map[string]any{"count": len(out), "providers": out})
}

// quality reports one raw key's, or one symbol's per-source, current
// data-quality verdict: {"key":"price_dollar_rl"} or {"symbol":"bitcoin"}.
// A dedicated read path rather than riding along on /item or /latest —
// a per-source breakdown for every multi-source symbol would bloat
// /latest's ~970-row response for the common case of no issue at all.
func (s *Service) quality(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Key    string `json:"key"`
		Symbol string `json:"symbol"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	switch {
	case body.Symbol != "":
		sym, ok := s.symbolIndexSnapshot().find(body.Symbol)
		if !ok {
			return nil, fmt.Errorf("%w: unknown symbol %q", core.ErrNotFound, body.Symbol)
		}
		type sourceEntry struct {
			Source        string `json:"source"`
			Key           string `json:"key"`
			Quality       string `json:"quality"`
			QualityReason string `json:"quality_reason,omitempty"`
		}
		out := make([]sourceEntry, 0, len(sym.Sources))
		for _, src := range sym.Sources {
			e := sourceEntry{Source: src.Source, Key: src.Key}
			q, ok, err := s.store.Get(ctx, src.Key)
			if err != nil {
				return nil, err
			}
			if ok {
				e.Quality, e.QualityReason = q.Quality, q.QualityReason
			} else {
				e.Quality, e.QualityReason = "invalid", "no_data"
			}
			out = append(out, e)
		}
		return json.Marshal(map[string]any{"symbol": sym.Symbol, "sources": out})
	case body.Key != "":
		q, ok, err := s.store.Get(ctx, body.Key)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%w: unknown key %q", core.ErrNotFound, body.Key)
		}
		return json.Marshal(map[string]any{
			"key": body.Key, "quality": q.Quality, "quality_reason": q.QualityReason, "checked_at": q.UpdatedAt,
		})
	default:
		return nil, fmt.Errorf("%w: provide \"key\" or \"symbol\"", core.ErrBadRequest)
	}
}

// symbol returns one clean market price for a canonical symbol, combined
// across its sources per config/currency-symbols.yaml's "aggregate"
// (average/max/min) — in whatever currency the request asks for. Every
// source's price is converted (convert.go) into that currency first, so
// mismatched native units (a source in USD next to one in Toman, say)
// never get silently combined; conversion uses this platform's own live
// exchange-rate data, not a fixed factor, so the same symbol can be
// requested in USD in one call and CNY in the next. No per-source
// breakdown or source name is returned; use the raw keys (`item`/`latest`)
// if that's what's needed. Request: {"symbol": "bitcoin", "currency": "USD"}
// — "currency" is optional (falls back to the symbol's default_currency,
// then CURRENCY_DEFAULT_CURRENCY).
// maxAgeDuration converts a max_age_seconds request value to a Duration
// without overflow: a huge value must be an explicit bad request, never
// a wrapped-around negative duration that silently turns the money-path
// freshness gate into a public read (LAW-BASEPROG-CURRENCY-31).
func maxAgeDuration(seconds flexibleInt) (time.Duration, error) {
	if seconds < 0 {
		return 0, fmt.Errorf("%w: \"max_age_seconds\" must be non-negative", core.ErrBadRequest)
	}
	if int64(seconds) > math.MaxInt64/int64(time.Second) {
		return 0, fmt.Errorf("%w: \"max_age_seconds\" is too large", core.ErrBadRequest)
	}
	return time.Duration(seconds) * time.Second, nil
}

func (s *Service) symbol(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol   string `json:"symbol"`
		Currency string `json:"currency"`
		Country  string `json:"country"`
		// Lang picks which of the symbol's names comes back as "label".
		// Empty keeps the Persian one this endpoint has always returned,
		// so nothing that already calls it changes behaviour.
		Lang string `json:"lang"`
		// MaxAgeSeconds > 0 is the money-path freshness gate
		// (LAW-BASEPROG-CURRENCY-31): stale, invalid or unknown-age
		// rates fail closed instead of returning a price. The TON rate
		// (gram in IRT) is read with 300. Absent/0 = public read, with
		// age_seconds/stale reported but not enforced.
		MaxAgeSeconds flexibleInt `json:"max_age_seconds"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Symbol == "" {
		return nil, fmt.Errorf("%w: missing \"symbol\"", core.ErrBadRequest)
	}
	maxAge, err := maxAgeDuration(body.MaxAgeSeconds)
	if err != nil {
		return nil, err
	}
	lang := strings.ToLower(strings.TrimSpace(body.Lang))
	if lang == "" {
		lang = "fa"
	}
	currency, err := resolveCurrencyOrCountry(body.Currency, body.Country)
	if err != nil {
		return nil, err
	}
	sym, ok := s.symbolIndexSnapshot().find(body.Symbol)
	if !ok {
		return nil, fmt.Errorf("%w: unknown symbol %q", core.ErrNotFound, body.Symbol)
	}
	target := s.resolveTargetCurrency(currency, sym.DefaultCurrency)

	res, err := s.converter().aggregateAt(ctx, sym, target, maxAge, time.Now())
	if err != nil {
		return nil, err
	}

	return json.Marshal(map[string]any{
		"symbol":      sym.Symbol,
		"label":       sym.PrimaryLabel(lang),
		"price":       res.Price,
		"currency":    res.Currency,
		"sample_size": res.SampleSize,
		"updated_at":  res.UpdatedAt,
		// Real age of the price (LAW-BASEPROG-CURRENCY-31): age_seconds
		// is null when unknown — never a guessed 0 — and stale flags
		// unknown or older than the 5-minute money-path cap.
		"age_seconds":          res.AgeSeconds,
		"stale":                res.Stale,
		"quality":              res.Quality,
		"degraded":             res.Degraded,
		"effective_updated_at": res.EffectiveUpdatedAt,
		// min/max/median/deviation describe the spread across
		// contributing sources (already converted into "currency", so
		// directly comparable) — additive, not present before.
		"min":       res.Min,
		"max":       res.Max,
		"median":    res.Median,
		"deviation": res.StdDev,
	})
}

// resolveCurrencyOrCountry returns currency unchanged when given; when
// currency is empty and country is given, resolves it via
// currencyForCountry instead — an unrecognized country code is a request
// error (core.ErrBadRequest), not a silent fallback, same "never guess"
// rule currencyForCountry itself follows. Neither given returns "" (the
// existing default-currency behavior further down resolveTargetCurrency
// is unaffected).
func resolveCurrencyOrCountry(currency, country string) (string, error) {
	if currency != "" || country == "" {
		return currency, nil
	}
	code, ok := currencyForCountry(country)
	if !ok {
		return "", fmt.Errorf("%w: unknown country code %q", core.ErrBadRequest, country)
	}
	return code, nil
}

// resolveTargetCurrency picks the currency to convert into: the request's
// explicit choice, else the symbol's own default_currency, else the
// platform-wide CURRENCY_DEFAULT_CURRENCY (default IRT — this project's
// dominant use case), in that order.
func (s *Service) resolveTargetCurrency(requested, symbolDefault string) string {
	if requested != "" {
		return strings.ToUpper(strings.TrimSpace(requested))
	}
	if symbolDefault != "" {
		return strings.ToUpper(strings.TrimSpace(symbolDefault))
	}
	return strings.ToUpper(s.defaultCurrency)
}

func (s *Service) converter() *converter {
	return &converter{store: s.store, symbols: s.symbolIndexSnapshot(), providers: s.providerIdx, health: s.health}
}

// parseLatestRequest extracts /latest's "items" (list or comma-separated
// string form) and its optional "currency"/"country" override in one pass.
func parseLatestRequest(req []byte) ([]string, string, string, error) {
	if len(req) == 0 {
		return nil, "", "", nil
	}
	var asList struct {
		Items    []string `json:"items"`
		Currency string   `json:"currency"`
		Country  string   `json:"country"`
	}
	if err := json.Unmarshal(req, &asList); err == nil && asList.Items != nil {
		return asList.Items, asList.Currency, asList.Country, nil
	}
	var asString struct {
		Items    string `json:"items"`
		Currency string `json:"currency"`
		Country  string `json:"country"`
	}
	if err := json.Unmarshal(req, &asString); err != nil {
		return nil, "", "", fmt.Errorf("%w: invalid json", core.ErrBadRequest)
	}
	var out []string
	for p := range strings.SplitSeq(asString.Items, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out, asString.Currency, asString.Country, nil
}

// parsePage reads limit/offset with hard caps (B2-P1-11): default
// page 1000, max 5000, offset bounded; invalid values are errors.
func parsePage(req []byte) (limit, offset int, err error) {
	limit, offset = 1000, 0
	if len(req) == 0 {
		return limit, offset, nil
	}
	var body struct {
		Limit  *flexibleInt `json:"limit"`
		Offset *flexibleInt `json:"offset"`
	}
	if err := json.Unmarshal(req, &body); err != nil {
		return 0, 0, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
	}
	if body.Limit != nil {
		limit = int(*body.Limit)
	}
	if body.Offset != nil {
		offset = int(*body.Offset)
	}
	if limit <= 0 || limit > 5000 || offset < 0 || offset > 100000 {
		return 0, 0, fmt.Errorf("%w: limit must be 1..5000 and offset 0..100000", core.ErrBadRequest)
	}
	return limit, offset, nil
}

func pageSlice[T any](in []T, limit, offset int) ([]T, bool) {
	if offset >= len(in) {
		return nil, false
	}
	end := offset + limit
	hasMore := end < len(in)
	if end > len(in) {
		end = len(in)
	}
	return in[offset:end], hasMore
}
