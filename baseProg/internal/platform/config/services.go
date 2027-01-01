package config

import "time"

// ServicesConfig holds one typed, YAML-loadable config struct per real
// service in this repo — nothing for services that don't exist (no
// stocks/cars/sports/search/notification/analytics/commodities; see
// ARCHITECTURE.md). Each embeds ServiceConfig via composition and adds
// only fields that field-for-field match a setting that already exists
// today (see each service's own doc comment for its source env var).
// These are pure data — no *redis.Client, no Publisher func — each
// service's own Config struct (in its own package) combines one of
// these with the runtime handles main.go builds (see cmd/server/main.go).
type ServicesConfig struct {
	Currency    CurrencyConfig
	News        NewsConfig
	Movies      MoviesConfig
	Music       MusicConfig
	Weather     WeatherConfig
	Jokes       JokesConfig
	Fortune     FortuneConfig
	Dictionary  DictionaryConfig
	Translation TranslationConfig
	Telegram    TelegramConfig
	CDN         CDNConfig
	Chart       ChartConfig
	STT         STTConfig
	Toolkit     ToolkitConfig
	Validation  ValidationConfig
	Links       LinksConfig
}

// ProvidersConfig holds the 3 services' real multi-provider registries
// (news/jokes/dictionary each have 2+ real alternative provider
// implementations today) — see PROVIDERS.md. Movies/music/weather/
// fortune/translation each have exactly one active provider and
// deliberately do NOT get a registry (a registry for a single provider
// is the "invent unnecessary configuration" anti-pattern the brief this
// was built from explicitly warns against).
type ProvidersConfig struct {
	News       []ProviderEntry `yaml:"providers"`
	Jokes      []ProviderEntry `yaml:"providers"`
	Dictionary []ProviderEntry `yaml:"providers"`
}

// ProviderEntry is one provider's registry entry — the same shape
// currency's own provider.go pioneered (Provider{ID,Name,Enabled,...}),
// generalized here so news/jokes/dictionary's new provider.go files can
// share the loader instead of re-deriving it.
type ProviderEntry struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Enabled bool   `yaml:"enabled"`
}

type CurrencyConfig struct {
	ServiceConfig       `yaml:",inline"`
	SymbolsConfigPath   string        `yaml:"symbols_config_path"`
	ProvidersConfigPath string        `yaml:"providers_config_path"`
	DefaultCurrency     string        `yaml:"default_currency"`
	FetchInterval       time.Duration `yaml:"fetch_interval"` // tgju/Bitpin poll interval
	WSReconnectDelay    time.Duration `yaml:"ws_reconnect_delay"`
	TGJUURL             string        `yaml:"tgju_url"`
	WallexWSURL         string        `yaml:"wallex_ws_url"`
	TabdealWSURL        string        `yaml:"tabdeal_ws_url"`
	TabdealSymbols      []string      `yaml:"tabdeal_symbols"`
	// Foreign (Binance/Kraken, USD-denominated) and additional Iranian
	// (Nobitex/Bitpin, IRT-denominated) crypto sources — same shape as
	// Wallex/Tabdeal above, added to extend the catalog's existing
	// bitcoin/ethereum/tron/tether entries with more sources, not to
	// replace anything.
	BinanceWSURL   string   `yaml:"binance_ws_url"`
	BinanceSymbols []string `yaml:"binance_symbols"` // e.g. ["btcusdt","ethusdt"] — Binance's own lowercase stream naming
	// BinanceAllMarket subscribes to Binance's !miniTicker@arr instead of
	// naming symbols one by one — every listed pair, once a second, over a
	// single stream. Needed because the catalog now holds thousands of
	// coins that were otherwise priced only by an hourly poll.
	BinanceAllMarket bool     `yaml:"binance_all_market"`
	KrakenWSURL      string   `yaml:"kraken_ws_url"`
	KrakenSymbols    []string `yaml:"kraken_symbols"` // e.g. ["BTC/USD","ETH/USD"] — Kraken's own "BASE/QUOTE" naming
	NobitexWSURL     string   `yaml:"nobitex_ws_url"`
	NobitexSymbols   []string `yaml:"nobitex_symbols"` // e.g. ["BTCIRT","ETHIRT"] — Nobitex's own market symbol naming
	BitpinAPIURL     string   `yaml:"bitpin_api_url"`  // REST, not WS — see bitpin.go's doc comment for why
	BitpinSymbols    []string `yaml:"bitpin_symbols"`  // e.g. ["BTC_IRT","ETH_IRT"] — Bitpin's own "BASE_QUOTE" naming
	// biquote.io — the commodity feed (crude oil, industrial metals,
	// natural gas), the one part of the catalog no other source here
	// covers. Its instruments were previously scraped from tgju, which
	// reports them in Toman without ever saying which unit it means; this
	// gives the same instruments in dollars, from an MT5 feed, with no API
	// key. SignalR rather than a plain WebSocket, so BiquoteHubURL is the
	// HTTP address of the hub (the negotiate POST needs it) and not a
	// wss:// one — see biquote_ws.go.
	// SymbolReconcileInterval is how often every catalog symbol's price is
	// re-derived and republished if it has drifted from its sources — the
	// recovery path for an update the event route dropped. Zero uses the
	// agent's own default.
	SymbolReconcileInterval time.Duration `yaml:"symbol_reconcile_interval"`

	// HistoryRollupEnabled turns on the daily agent that downsamples the
	// price_history collection (see history_rollup.go). Off by default on
	// purpose: the first run deletes data, so it is switched on only after
	// a dry run through the internal history-rollup endpoint (which is
	// available whether or not this is set).
	HistoryRollupEnabled bool `yaml:"history_rollup_enabled"`

	BiquoteHubURL  string   `yaml:"biquote_hub_url"`
	BiquoteSymbols []string `yaml:"biquote_symbols"` // biquote's own naming, e.g. ["UKOIL","XAUUSD"] — note UKOIL/USOIL are the commodities; BRENT/WTI are equities
	// alanchand.com is a second, independent Iranian gold/coin source
	// (alongside tgju) — added because tgju's own gold/coin figures can
	// go stale for extended periods; see alanchand.go's doc comment. No
	// public API was found, so this parses the page's own schema.org
	// JSON-LD structured-data block, not arbitrary HTML/CSS. Own interval
	// (default 10m), not FetchInterval, since scraping a page politely
	// warrants a slower cadence than tgju/Bitpin's own APIs.
	AlanchandGoldURL  string        `yaml:"alanchand_gold_url"`
	AlanchandInterval time.Duration `yaml:"alanchand_interval"`
	// CoinMarketCap — broad global coverage (up to 5000 assets in one call,
	// ranked by market cap), not a curated pair list like Binance/Kraken.
	// Requires a paid API key (never defaulted — must come from env; see
	// .env.example). Verified live before shipping: limit=5000 costs ~20
	// credits and takes 60+ seconds, so this needs its own coarse interval,
	// not FetchInterval — see coinmarketcap.go's doc comment for the credit
	// math. CoinMarketCapAPIKey empty means the agent is never constructed
	// (service.go), not a fatal error — same "optional external API"
	// degrade pattern as TMDB/DeepL elsewhere in this platform.
	CoinMarketCapURL      string        `yaml:"coinmarketcap_url"`
	CoinMarketCapAPIKey   string        `yaml:"-"` // secret — env only (COINMARKETCAP_API_KEY), never written to/read from YAML
	CoinMarketCapInterval time.Duration `yaml:"coinmarketcap_interval"`
	// CryptoCatalogSync promotes every coinmarketcap_<slug> raw key into
	// a catalog symbol, so the thousands of coins that provider already
	// ingests become things a caller can actually look up, convert and
	// chart. On a timer rather than once, so coins listed later appear on
	// their own. Never overwrites a curated symbol.
	CryptoCatalogSync     bool          `yaml:"crypto_catalog_sync"`
	CryptoCatalogInterval time.Duration `yaml:"crypto_catalog_interval"`
	// MarketSymbolsPath names the commodity and index instruments that
	// ServiceProductsPath names this platform's own services and the
	// TON anchor their prices are derived from — see
	// internal/services/currency/product_price_agent.go. Empty disables it.
	ServiceProductsPath string `yaml:"service_products_path"`
	// cannot be generated — tgju's raw keys are not names and its quotes
	// carry no currency, so both come from this file. Empty disables the
	// agent entirely.
	MarketSymbolsPath       string        `yaml:"market_symbols_path"`
	HealthStaleMultiplier   int           `yaml:"health_stale_multiplier"`
	HealthOfflineMultiplier int           `yaml:"health_offline_multiplier"`
	HealthDefaultInterval   time.Duration `yaml:"health_default_interval"`
	QualityJumpPct          float64       `yaml:"quality_jump_pct"`
	QualityFutureSkew       time.Duration `yaml:"quality_future_skew"`
}

type NewsConfig struct {
	ServiceConfig    `yaml:",inline"`
	UserAgent        string        `yaml:"user_agent"`
	Providers        []string      `yaml:"providers"`
	FeedsFile        string        `yaml:"feeds_file"`
	MaxItemsPerFeed  int           `yaml:"max_items_per_feed"`
	HostDelay        time.Duration `yaml:"host_delay"`
	FetchConcurrency int           `yaml:"fetch_concurrency"`
	FetchInterval    time.Duration `yaml:"fetch_interval"`
	CycleTimeout     time.Duration `yaml:"cycle_timeout"`
	HackerNewsURL    string        `yaml:"hackernews_url"`
	// Stored article images are shrunk on save and expire after
	// MediaRetentionDays; articles expire after ArticleRetentionDays
	// (default 90; 0 or negative falls back to the default, so article
	// storage is always bounded under LAW-BASEPROG-DISK-01).
	MediaMaxSide         int `yaml:"media_max_side"`
	MediaJPEGQuality     int `yaml:"media_jpeg_quality"`
	MediaRetentionDays   int `yaml:"media_retention_days"`
	ArticleRetentionDays int `yaml:"article_retention_days"`
	// Secrets stay in env, never in YAML — these name the env var each
	// licensed provider's key comes from, not the key itself.
	GuardianAPIKeyEnv      string `yaml:"guardian_api_key_env"`
	NewsAPIKeyEnv          string `yaml:"newsapi_api_key_env"`
	EventRegistryAPIKeyEnv string `yaml:"event_registry_api_key_env"`
}

type MoviesConfig struct {
	ServiceConfig  `yaml:",inline"`
	TMDB           HTTPProviderConfig `yaml:"tmdb"`
	TMDBTokenEnv   string             `yaml:"tmdb_token_env"` // secret reference, not the value
	EnabledSources []string           `yaml:"enabled_sources"`
	Region         string             `yaml:"region"`
	Language       string             `yaml:"language"`
	PageLimit      int                `yaml:"page_limit"`
	FetchInterval  time.Duration      `yaml:"fetch_interval"`
	CycleTimeout   time.Duration      `yaml:"cycle_timeout"`
	ChangeOverlap  time.Duration      `yaml:"change_overlap"`
}

type MusicConfig struct {
	ServiceConfig   `yaml:",inline"`
	Provider        string             `yaml:"provider"` // "musicbrainz" | "none"
	MusicBrainz     HTTPProviderConfig `yaml:"musicbrainz"`
	CoverArtBaseURL string             `yaml:"coverart_base_url"`
	UserAgent       string             `yaml:"user_agent"` // required (fatal if blank) when Provider=="musicbrainz" — validated in music's own New(), see ARCHITECTURE.md
	ReleaseScope    string             `yaml:"release_scope"`
	MaxPages        int                `yaml:"max_pages"`
	FetchInterval   time.Duration      `yaml:"fetch_interval"`
	CycleTimeout    time.Duration      `yaml:"cycle_timeout"`
	DateOverlap     time.Duration      `yaml:"date_overlap"`
}

type WeatherCacheTTLs struct {
	Geocode    time.Duration `yaml:"geocode"`
	Current    time.Duration `yaml:"current"`
	Forecast   time.Duration `yaml:"forecast"`
	AirQuality time.Duration `yaml:"air_quality"`
}

type WeatherConfig struct {
	ServiceConfig     `yaml:",inline"`
	Provider          string           `yaml:"provider"`
	OpenMeteoBaseURL  string           `yaml:"open_meteo_base_url"`
	GeocodingURL      string           `yaml:"geocoding_url"`
	AirQualityURL     string           `yaml:"air_quality_url"`
	AirQualityEnabled bool             `yaml:"air_quality_enabled"`
	CacheTTLs         WeatherCacheTTLs `yaml:"cache_ttls"`
}

type JokesConfig struct {
	ServiceConfig    `yaml:",inline"`
	AllowUnsafe      bool               `yaml:"allow_unsafe"`
	DefaultLanguage  string             `yaml:"default_language"`
	UserAgent        string             `yaml:"user_agent"`
	Providers        []string           `yaml:"providers"`
	CorpusFile       string             `yaml:"corpus_file"` // stays under data/, not config/ — hot-reloaded corpus data, not behavior config
	JokeAPI          HTTPProviderConfig `yaml:"jokeapi"`
	JokeAPILanguages []string           `yaml:"jokeapi_languages"`
	JokeAPIAmount    int                `yaml:"jokeapi_amount"`
	DadJoke          HTTPProviderConfig `yaml:"dadjoke"`
	DadJokePages     int                `yaml:"dadjoke_pages"`
	FetchInterval    time.Duration      `yaml:"fetch_interval"`
	CycleTimeout     time.Duration      `yaml:"cycle_timeout"`
}

type FortuneConfig struct {
	ServiceConfig   `yaml:",inline"`
	Timezone        string        `yaml:"timezone"`
	SourceURL       string        `yaml:"source_url"` // Ganjoor — no retry logic, stays that way (see ARCHITECTURE.md)
	SyncConcurrency int           `yaml:"sync_concurrency"`
	SyncInterval    time.Duration `yaml:"sync_interval"`
	SyncTimeout     time.Duration `yaml:"sync_timeout"`
}

type DictionaryConfig struct {
	ServiceConfig `yaml:",inline"`
	Languages     []string           `yaml:"languages"`
	UserAgent     string             `yaml:"user_agent"`
	Providers     []string           `yaml:"providers"`
	MediaWiki     HTTPProviderConfig `yaml:"mediawiki"`
	DictionaryAPI HTTPProviderConfig `yaml:"dictionaryapi"`
	SyncWords     []string           `yaml:"sync_words"`
	SyncLanguages []string           `yaml:"sync_languages"`
	FetchInterval time.Duration      `yaml:"fetch_interval"`
	CycleTimeout  time.Duration      `yaml:"cycle_timeout"`
}

type TranslationConfig struct {
	ServiceConfig           `yaml:",inline"`   // Cache.Enabled == !CACHE_SENSITIVE (opt-in only, default disabled); Retry.MaxAttempts is the one place this was already env-tunable
	Provider                string             `yaml:"provider"`
	MaxInputBytes           int                `yaml:"max_input_bytes"`
	MaxSegments             int                `yaml:"max_segments"`
	TargetAllowlist         []string           `yaml:"target_allowlist"`
	LanguagesTTL            time.Duration      `yaml:"languages_ttl"`
	LibreTranslate          HTTPProviderConfig `yaml:"libretranslate"` // no default base_url on purpose — operator-configured, see translation's own docs
	LibreTranslateAPIKeyEnv string             `yaml:"libretranslate_api_key_env"`
	DeepL                   HTTPProviderConfig `yaml:"deepl"`
	DeepLTier               string             `yaml:"deepl_tier"`
	DeepLAPIKeyEnv          string             `yaml:"deepl_api_key_env"`
	Google                  HTTPProviderConfig `yaml:"google"`
	GoogleAPIKeyEnv         string             `yaml:"google_api_key_env"`
	// CacheHMACKeyEnv names the env var holding the server secret that
	// keys the opt-in translation cache (D2-P1-15); the value itself
	// never enters YAML.
	CacheHMACKeyEnv string `yaml:"cache_hmac_key_env"`
}

type TelegramConfig struct {
	ServiceConfig  `yaml:",inline"` // Enabled is DERIVED (computed by the loader from whether BotTokenEnv/ChatID resolve to non-empty), not operator-set directly — preserves the exact existing "no-op if unconfigured" behavior
	BotTokenEnv    string           `yaml:"bot_token_env"`
	ChatID         string           `yaml:"chat_id"`
	APIBaseURL     string           `yaml:"api_base_url"`
	Symbols        []string         `yaml:"symbols"` // canonical currency symbol ids to watch (e.g. "usd", "gold18") — see currency.symbol.price_changed.v1, already Toman-normalized and labeled, so no separate label/unit-conversion config is needed here
	ReconnectDelay time.Duration    `yaml:"reconnect_delay"`
	// Send queue (LAW-BASEPROG-API-16). QueueEnabled registers the
	// queue surface even without the price notifier; it defaults
	// off until explicit provisioning (round 2). SenderMode
	// "botapi" sends through the real Bot API with each consumer's
	// sealed bot token; "fake" is the labeled local simulator and
	// is refused in production. SealingKeyEnv names the env var
	// holding the 32-byte AES-GCM sealing key (hex or base64);
	// without it bot registration fails closed.
	QueueEnabled      bool   `yaml:"queue_enabled"`
	SenderMode        string `yaml:"sender_mode"`
	SealingKeyEnv     string `yaml:"sealing_key_env"`
	DailyUnitCap      int64  `yaml:"daily_unit_cap"`
	DailyStarCapMilli int64  `yaml:"daily_star_cap_milli"`
	MaxQueuePerOwner  int64  `yaml:"max_queue_per_owner"`
	MaxBotsPerOwner   int64  `yaml:"max_bots_per_owner"`
	JobRetentionDays  int    `yaml:"job_retention_days"`
}

// CDNConfig backs the cdn service (internal/services/cdn) — this
// platform's file-caching/CDN hub for cdn.ir404.site. RawAddr is a
// SECOND HTTP listener, separate from Server.HTTPAddr's JSON API: file
// upload/download don't fit the JSON request-reply envelope every other
// endpoint uses (see cdn/rawserver.go's own doc comment), so raw bytes
// get their own small server instead of trying to force them through
// httpapi's 1MB-JSON-body assumption.
type CDNConfig struct {
	ServiceConfig `yaml:",inline"`
	DataDir       string `yaml:"data_dir"`
	RawAddr       string `yaml:"raw_addr"`
	PublicBaseURL string `yaml:"public_base_url"` // e.g. "https://cdn.ir404.site" — used to build every returned file URL
	MaxUploadMB   int    `yaml:"max_upload_mb"`
	// OwnerQuotaMB is the per-owner stored-bytes quota (CDN-03):
	// explicit and conservative until the owner decides retention
	// policy; zero in YAML keeps the default, never unlimited.
	OwnerQuotaMB int           `yaml:"owner_quota_mb"`
	FetchTimeout time.Duration `yaml:"fetch_timeout"` // fetch-external's own HTTP client timeout
}

// ChartConfig backs the chart service (internal/services/currency/chart), which
// renders price-history chart images, stores them on the CDN, and keeps
// the most-requested ones warm in the background.
//
// CacheTTL and RefreshInterval are deliberately separate knobs even though
// they default to the same 15s: CacheTTL is how stale an image a CALLER
// may be handed, while RefreshInterval is how often the background
// refresher wakes to re-check the hot set. Raising RefreshInterval alone
// slows background work without letting a caller see a staler image (a
// stale entry is re-rendered on demand); raising CacheTTL alone cuts
// render load at the cost of freshness.
type ChartConfig struct {
	ServiceConfig   `yaml:",inline"`
	CacheTTL        time.Duration `yaml:"cache_ttl"`        // how long a rendered image is served without re-checking the price
	RefreshInterval time.Duration `yaml:"refresh_interval"` // how often the background refresher re-checks the hot set
	HotSetSize      int           `yaml:"hot_set_size"`     // how many of the most-requested symbols to keep pre-rendered
	Workers         int           `yaml:"workers"`          // concurrent renders; bounds the CPU resvg can take
	RenderTimeout   time.Duration `yaml:"render_timeout"`   // per-image budget: price fetch + rasterize + CDN upload
	ResvgPath       string        `yaml:"resvg_path"`       // rasterizer binary; looked up on PATH when it's a bare name
	// IconsPath is the symbol -> CDN icon URL table drawn beside each
	// card's name. Empty, missing or malformed just means no icons.
	IconsPath string `yaml:"icons_path"`
	// Brand is the name printed on every card. Empty prints nothing —
	// this service renders for more than one consumer, so who gets the
	// credit is a deployment's choice, not a constant in the code.
	Brand string `yaml:"brand"`
	// WarmBotTokenEnv/WarmChatID/WarmAPIBaseURL configure preview
	// warming: every freshly rendered chart is posted to that chat so
	// Telegram fetches the URL before a consumer shows it as a link
	// preview. Without them warming is simply off — see warm.go for why
	// it exists at all. The token is named by ENV VAR and never stored
	// here, exactly as TelegramConfig.BotTokenEnv does it.
	WarmBotTokenEnv string `yaml:"warm_bot_token_env"`
	WarmChatID      string `yaml:"warm_chat_id"`
	WarmAPIBaseURL  string `yaml:"warm_api_base_url"`
	Width           int    `yaml:"width"`
	Height          int    `yaml:"height"`
	// RetainOnReplace keeps the superseded CDN file instead of deleting
	// it. Off by default: a refreshed chart makes its predecessor garbage,
	// and keeping those grows the CDN without bound.
	RetainOnReplace bool `yaml:"retain_on_replace"`
}

// STTConfig backs the central stt service (internal/services/stt,
// LAW-BASEPROG-STT-01..12). Engine "tinyasr" is the Persian default;
// "fake" is the explicit local simulator and is refused in
// production. The GPL-3.0 Python binding and the fa model live only
// on the platform server: WorkerCommand names the central worker
// process and ModelPath/ModelSHA256/ModelVersion pin the model file.
// Any of them missing or mismatched means model_unavailable
// fail-closed, never a fabricated transcript and never a download.
// Workers 0 means the real core count (GOMAXPROCS) and is the hard
// cap: validation rejects workers above cores, queue_size above 64,
// and per_instance_concurrency above 4 (STT-05/08); the service
// also clamps explicitly. Each worker is a separate process with
// threads=1.
type STTConfig struct {
	ServiceConfig          `yaml:",inline"`
	Engine                 string   `yaml:"engine"` // "tinyasr" | "fake"
	Workers                int      `yaml:"workers"`
	QueueSize              int      `yaml:"queue_size"`
	PerInstanceConcurrency int      `yaml:"per_instance_concurrency"`
	ModelPath              string   `yaml:"model_path"`
	ModelSHA256            string   `yaml:"model_sha256"`
	ModelVersion           string   `yaml:"model_version"`
	WorkerCommand          []string `yaml:"worker_command"`
	TempDir                string   `yaml:"temp_dir"`
}

// ToolkitConfig backs the toolkit service (LAW-BASEPROG-API-07):
// deterministic Iranian validation and Jalali calendar inside the
// base subscription. DailyUnitCap is the separate per-credential
// daily unit quota, fail-closed and never unlimited.
type ToolkitConfig struct {
	ServiceConfig `yaml:",inline"`
	DailyUnitCap  int64 `yaml:"daily_unit_cap"`
}

// ValidationConfig backs the validation service
// (LAW-BASEPROG-API-06): self-built signup risk score. IP signal
// CIDR lists are operator-maintained; empty means the signal is
// reported unknown, never fabricated. No provider key exists.
type ValidationConfig struct {
	ServiceConfig       `yaml:",inline"`
	DailyUnitCap        int64         `yaml:"daily_unit_cap"`
	MXLookupEnabled     bool          `yaml:"mx_lookup_enabled"`
	MXTimeout           time.Duration `yaml:"mx_timeout"`
	CacheTTL            time.Duration `yaml:"cache_ttl"`
	VPNNetworks         []string      `yaml:"vpn_networks"`
	ProxyNetworks       []string      `yaml:"proxy_networks"`
	DatacenterNetworks  []string      `yaml:"datacenter_networks"`
	AppealRetentionDays int           `yaml:"appeal_retention_days"`
}

// LinksConfig backs the links service (LAW-BASEPROG-API-08): short
// links and dynamic QR on the owner's own domain. PublicBaseURL
// empty means no public domain is configured yet: creation still
// returns the code and relative path with an explicit reason, and
// no short_url is fabricated.
type LinksConfig struct {
	ServiceConfig        `yaml:",inline"`
	PublicBaseURL        string `yaml:"public_base_url"`
	DailyUnitCap         int64  `yaml:"daily_unit_cap"`
	MaxLinksPerOwner     int64  `yaml:"max_links_per_owner"`
	StatsRetentionDays   int    `yaml:"stats_retention_days"`
	AbuseReportThreshold int    `yaml:"abuse_report_threshold"`
}
