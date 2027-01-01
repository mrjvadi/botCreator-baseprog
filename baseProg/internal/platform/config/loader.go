package config

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"baseprog/internal/platform/env"

	"gopkg.in/yaml.v3"
)

// Load is the platform's single configuration entry point, called once
// at the top of main() exactly where config.Load() used to be called.
// Precedence, low to high: Go code defaults (Defaults()) < YAML files
// under config/ < .env < real environment variables — unchanged from
// before this package's rewrite (loadDotEnv still only fills in what
// isn't already set), so an operator's existing .env keeps working
// without any edits.
func Load() Config {
	loadDotEnv(".env")

	cfg := Defaults()
	loadYAMLStrict(configPath("application.yaml"), &cfg)
	loadServiceYAML(&cfg)
	loadProviderYAML(&cfg)
	applyEnvOverrides(&cfg)

	// Telegram's whole-service no-op-if-unconfigured behavior is
	// preserved exactly, just expressed as a computed field instead of
	// an inline check inside telegram's own New() — see ARCHITECTURE.md.
	cfg.Services.Telegram.Enabled = cfg.Services.Telegram.QueueEnabled ||
		(os.Getenv(cfg.Services.Telegram.BotTokenEnv) != "" && cfg.Services.Telegram.ChatID != "")

	Validate(&cfg)
	return cfg
}

// configDir is the explicit config base (A2-P1-06): BASEPROG_CONFIG_DIR
// wins; otherwise "config" next to the working directory, falling back
// to "config" next to the executable so running from another cwd reads
// the same files instead of silently using defaults.
func configDir() string {
	if d := os.Getenv("BASEPROG_CONFIG_DIR"); d != "" {
		return d
	}
	if _, err := os.Stat("config"); err == nil {
		return "config"
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "config")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "config"
}

func configPath(rel string) string { return filepath.Join(configDir(), rel) }

// loadYAML is strict for every file (A2-P1-06): malformed yaml, an
// unknown field or a second document is a fatal startup error naming
// the file, never silently-kept defaults or a partial unmarshal. A
// missing file still keeps defaults (config files are optional).
func loadYAML(path string, dst any) { loadYAMLStrict(path, dst) }

// loadYAMLStrict is loadYAML for the currency service file: a
// malformed file, an unknown/typo'd field, or a second yaml
// document after the first is a fatal, explicit startup error,
// never silently ignored defaults or a silently unread document
// (B2-P1-14). A missing file still keeps defaults.
func loadYAMLStrict(path string, dst any) {
	if err := decodeYAMLStrict(path, dst); err != nil {
		log.Fatalf("config: %s: %v", path, err)
	}
}

// decodeYAMLStrict is loadYAMLStrict's testable core: nil for a
// missing file (defaults stay), an explicit error for a malformed
// file, an unknown field, or a second yaml document.
func decodeYAMLStrict(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("second yaml document is not allowed")
		}
		return err
	}
	return nil
}

func loadServiceYAML(cfg *Config) {
	loadYAMLStrict(configPath("services/currency.yaml"), &cfg.Services.Currency)
	loadYAML(configPath("services/news.yaml"), &cfg.Services.News)
	loadYAML(configPath("services/movies.yaml"), &cfg.Services.Movies)
	loadYAML(configPath("services/music.yaml"), &cfg.Services.Music)
	loadYAML(configPath("services/weather.yaml"), &cfg.Services.Weather)
	loadYAML(configPath("services/jokes.yaml"), &cfg.Services.Jokes)
	loadYAML(configPath("services/fortune.yaml"), &cfg.Services.Fortune)
	loadYAML(configPath("services/dictionary.yaml"), &cfg.Services.Dictionary)
	loadYAML(configPath("services/translation.yaml"), &cfg.Services.Translation)
	loadYAML(configPath("services/telegram.yaml"), &cfg.Services.Telegram)
	loadYAML(configPath("services/cdn.yaml"), &cfg.Services.CDN)
	loadYAML(configPath("services/chart.yaml"), &cfg.Services.Chart)
	loadYAML(configPath("services/stt.yaml"), &cfg.Services.STT)
	loadYAML(configPath("services/toolkit.yaml"), &cfg.Services.Toolkit)
	loadYAML(configPath("services/validation.yaml"), &cfg.Services.Validation)
	loadYAML(configPath("services/links.yaml"), &cfg.Services.Links)
}

func loadProviderYAML(cfg *Config) {
	loadYAML(configPath("providers/news/providers.yaml"), &cfg.Providers.News)
	loadYAML(configPath("providers/jokes/providers.yaml"), &cfg.Providers.Jokes)
	loadYAML(configPath("providers/dictionary/providers.yaml"), &cfg.Providers.Dictionary)
}

// splitCSV parses a comma-separated env var into a trimmed, non-empty
// slice — the same helper every service used to define locally.
func splitCSV(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// envNonNegInt is env.Int for settings where 0 is a real value (for example
// "never expire"); negative or unparsable input keeps def.
func envNonNegInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Fatalf("config: env %s is not a non-negative integer", key)
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		// NaN/Inf must never silently disable a threshold (B2-P2-08),
		// and a typo must never silently become the default (A2-P1-06).
		log.Fatalf("config: env %s is not a finite number", key)
	}
	return f
}

// applyEnvOverrides re-applies every env var this platform has always
// read, on top of whatever YAML supplied — same variable names as
// before this package existed, so an operator's real environment/.env
// keeps taking effect completely unchanged.
func applyEnvOverrides(cfg *Config) {
	// Platform-wide.
	cfg.Server.HTTPAddr = env.String("HTTP_ADDR", cfg.Server.HTTPAddr)
	cfg.Server.Role = parseRole(env.String("ROLE", string(cfg.Server.Role)))
	cfg.Infrastructure.NATS.URL = env.String("NATS_URL", cfg.Infrastructure.NATS.URL)
	cfg.Infrastructure.Redis.URL = env.String("REDIS_URL", cfg.Infrastructure.Redis.URL)
	cfg.Infrastructure.Mongo.URL = env.String("MONGO_URL", cfg.Infrastructure.Mongo.URL)
	cfg.Infrastructure.Elasticsearch.URL = env.String("ELASTICSEARCH_URL", cfg.Infrastructure.Elasticsearch.URL)

	c := &cfg.Services.Currency
	c.TGJUURL = env.String("TGJU_URL", c.TGJUURL)
	c.FetchInterval = env.Duration("FETCH_INTERVAL", c.FetchInterval)
	c.WallexWSURL = env.String("WALLEX_WS_URL", c.WallexWSURL)
	c.TabdealWSURL = env.String("TABDEAL_WS_URL", c.TabdealWSURL)
	if v := os.Getenv("TABDEAL_SYMBOLS"); v != "" {
		c.TabdealSymbols = splitCSV(v)
	}
	c.BinanceWSURL = env.String("BINANCE_WS_URL", c.BinanceWSURL)
	if v := os.Getenv("BINANCE_SYMBOLS"); v != "" {
		c.BinanceSymbols = splitCSV(v)
	}
	c.BinanceAllMarket = env.Bool("BINANCE_ALL_MARKET", c.BinanceAllMarket)
	c.KrakenWSURL = env.String("KRAKEN_WS_URL", c.KrakenWSURL)
	if v := os.Getenv("KRAKEN_SYMBOLS"); v != "" {
		c.KrakenSymbols = splitCSV(v)
	}
	c.NobitexWSURL = env.String("NOBITEX_WS_URL", c.NobitexWSURL)
	if v := os.Getenv("NOBITEX_SYMBOLS"); v != "" {
		c.NobitexSymbols = splitCSV(v)
	}
	c.BitpinAPIURL = env.String("BITPIN_API_URL", c.BitpinAPIURL)
	if v := os.Getenv("BITPIN_SYMBOLS"); v != "" {
		c.BitpinSymbols = splitCSV(v)
	}
	c.SymbolReconcileInterval = env.Duration("SYMBOL_RECONCILE_INTERVAL", c.SymbolReconcileInterval)
	c.HistoryRollupEnabled = env.Bool("CURRENCY_HISTORY_ROLLUP_ENABLED", c.HistoryRollupEnabled)
	c.BiquoteHubURL = env.String("BIQUOTE_HUB_URL", c.BiquoteHubURL)
	if v := os.Getenv("BIQUOTE_SYMBOLS"); v != "" {
		c.BiquoteSymbols = splitCSV(v)
	}
	c.AlanchandGoldURL = env.String("ALANCHAND_GOLD_URL", c.AlanchandGoldURL)
	c.AlanchandInterval = env.Duration("ALANCHAND_INTERVAL", c.AlanchandInterval)
	c.CoinMarketCapURL = env.String("COINMARKETCAP_URL", c.CoinMarketCapURL)
	c.CoinMarketCapAPIKey = env.String("COINMARKETCAP_API_KEY", c.CoinMarketCapAPIKey)
	c.CoinMarketCapInterval = env.Duration("COINMARKETCAP_INTERVAL", c.CoinMarketCapInterval)
	c.CryptoCatalogSync = env.Bool("CURRENCY_CRYPTO_CATALOG_SYNC", c.CryptoCatalogSync)
	c.CryptoCatalogInterval = env.Duration("CURRENCY_CRYPTO_CATALOG_INTERVAL", c.CryptoCatalogInterval)
	c.MarketSymbolsPath = env.String("CURRENCY_MARKET_SYMBOLS", c.MarketSymbolsPath)
	c.ServiceProductsPath = env.String("CURRENCY_SERVICE_PRODUCTS", c.ServiceProductsPath)
	c.WSReconnectDelay = env.Duration("WS_RECONNECT_DELAY", c.WSReconnectDelay)
	c.SymbolsConfigPath = env.String("CURRENCY_SYMBOLS_CONFIG", c.SymbolsConfigPath)
	c.ProvidersConfigPath = env.String("CURRENCY_PROVIDERS_CONFIG", c.ProvidersConfigPath)
	c.DefaultCurrency = env.String("CURRENCY_DEFAULT_CURRENCY", c.DefaultCurrency)
	c.HealthStaleMultiplier = env.Int("CURRENCY_HEALTH_STALE_MULTIPLIER", c.HealthStaleMultiplier)
	c.HealthOfflineMultiplier = env.Int("CURRENCY_HEALTH_OFFLINE_MULTIPLIER", c.HealthOfflineMultiplier)
	c.HealthDefaultInterval = env.Duration("CURRENCY_HEALTH_DEFAULT_INTERVAL", c.HealthDefaultInterval)
	c.QualityJumpPct = envFloat("CURRENCY_QUALITY_JUMP_PCT", c.QualityJumpPct)
	c.QualityFutureSkew = env.Duration("CURRENCY_QUALITY_FUTURE_SKEW", c.QualityFutureSkew)

	n := &cfg.Services.News
	n.UserAgent = env.String("NEWS_USER_AGENT", n.UserAgent)
	n.Timeout = env.Duration("NEWS_HTTP_TIMEOUT", n.Timeout)
	if v := os.Getenv("NEWS_PROVIDERS"); v != "" {
		n.Providers = splitCSV(v)
	}
	n.FeedsFile = env.String("NEWS_FEEDS_FILE", n.FeedsFile)
	n.MaxItemsPerFeed = env.Int("NEWS_MAX_ITEMS_PER_FEED", n.MaxItemsPerFeed)
	n.HostDelay = env.Duration("NEWS_HOST_DELAY", n.HostDelay)
	n.FetchConcurrency = env.Int("NEWS_FETCH_CONCURRENCY", n.FetchConcurrency)
	n.FetchInterval = env.Duration("NEWS_FETCH_INTERVAL", n.FetchInterval)
	n.CycleTimeout = env.Duration("NEWS_CYCLE_TIMEOUT", n.CycleTimeout)
	n.HackerNewsURL = env.String("NEWS_URL", n.HackerNewsURL)
	n.MediaMaxSide = env.Int("NEWS_MEDIA_MAX_SIDE", n.MediaMaxSide)
	n.MediaJPEGQuality = env.Int("NEWS_MEDIA_JPEG_QUALITY", n.MediaJPEGQuality)
	n.MediaRetentionDays = envNonNegInt("NEWS_MEDIA_RETENTION_DAYS", n.MediaRetentionDays)
	n.ArticleRetentionDays = env.Int("NEWS_ARTICLE_RETENTION_DAYS", n.ArticleRetentionDays)

	m := &cfg.Services.Movies
	m.TMDB.BaseURL = env.String("TMDB_API_URL", m.TMDB.BaseURL)
	m.Region = env.String("MOVIES_REGION", m.Region)
	m.Language = env.String("MOVIES_LANGUAGE", m.Language)
	m.FetchInterval = env.Duration("MOVIES_FETCH_INTERVAL", m.FetchInterval)
	m.PageLimit = env.Int("MOVIES_PAGE_LIMIT", m.PageLimit)
	m.CycleTimeout = env.Duration("MOVIES_CYCLE_TIMEOUT", m.CycleTimeout)
	m.ChangeOverlap = env.Duration("MOVIES_CHANGE_OVERLAP", m.ChangeOverlap)
	m.Timeout = env.Duration("MOVIES_HTTP_TIMEOUT", m.Timeout)
	m.TMDB.Timeout = m.Timeout
	if v := os.Getenv("MOVIES_ENABLED_SOURCES"); v != "" {
		m.EnabledSources = splitCSV(strings.ToLower(v))
	}

	mu := &cfg.Services.Music
	mu.Provider = strings.ToLower(strings.TrimSpace(env.String("MUSIC_PROVIDER", mu.Provider)))
	mu.MusicBrainz.BaseURL = env.String("MUSICBRAINZ_BASE_URL", mu.MusicBrainz.BaseURL)
	mu.CoverArtBaseURL = env.String("MUSIC_COVERART_BASE_URL", mu.CoverArtBaseURL)
	mu.UserAgent = env.String("MUSIC_USER_AGENT", mu.UserAgent)
	mu.ReleaseScope = env.String("MUSIC_RELEASE_SCOPE", mu.ReleaseScope)
	mu.FetchInterval = env.Duration("MUSIC_FETCH_INTERVAL", mu.FetchInterval)
	mu.CycleTimeout = env.Duration("MUSIC_CYCLE_TIMEOUT", mu.CycleTimeout)
	mu.DateOverlap = env.Duration("MUSIC_DATE_OVERLAP", mu.DateOverlap)
	mu.MaxPages = env.Int("MUSIC_MAX_PAGES", mu.MaxPages)
	mu.Timeout = env.Duration("MUSIC_HTTP_TIMEOUT", mu.Timeout)
	mu.MusicBrainz.Timeout = mu.Timeout

	w := &cfg.Services.Weather
	w.Provider = env.String("WEATHER_PROVIDER", w.Provider)
	w.OpenMeteoBaseURL = env.String("OPEN_METEO_BASE_URL", w.OpenMeteoBaseURL)
	w.GeocodingURL = env.String("OPEN_METEO_GEOCODING_URL", w.GeocodingURL)
	w.AirQualityURL = env.String("OPEN_METEO_AIR_QUALITY_URL", w.AirQualityURL)
	w.Timeout = env.Duration("WEATHER_HTTP_TIMEOUT", w.Timeout)
	w.AirQualityEnabled = env.Bool("WEATHER_ENABLE_AIR_QUALITY", w.AirQualityEnabled)

	j := &cfg.Services.Jokes
	j.AllowUnsafe = strings.EqualFold(strings.TrimSpace(env.String("JOKES_ALLOW_UNSAFE", strconv.FormatBool(j.AllowUnsafe))), "true")
	j.DefaultLanguage = env.String("JOKES_DEFAULT_LANGUAGE", j.DefaultLanguage)
	j.Timeout = env.Duration("JOKES_HTTP_TIMEOUT", j.Timeout)
	j.UserAgent = env.String("JOKES_USER_AGENT", j.UserAgent)
	if v := os.Getenv("JOKES_PROVIDERS"); v != "" {
		j.Providers = splitCSV(v)
	}
	j.CorpusFile = env.String("JOKES_CORPUS_FILE", j.CorpusFile)
	j.JokeAPI.BaseURL = env.String("JOKEAPI_URL", j.JokeAPI.BaseURL)
	if v := os.Getenv("JOKES_JOKEAPI_LANGUAGES"); v != "" {
		j.JokeAPILanguages = splitCSV(v)
	}
	j.JokeAPIAmount = env.Int("JOKES_JOKEAPI_AMOUNT", j.JokeAPIAmount)
	j.DadJoke.BaseURL = env.String("ICANHAZDADJOKE_URL", j.DadJoke.BaseURL)
	j.DadJokePages = env.Int("JOKES_DADJOKE_PAGES", j.DadJokePages)
	j.FetchInterval = env.Duration("JOKES_FETCH_INTERVAL", j.FetchInterval)
	j.CycleTimeout = env.Duration("JOKES_CYCLE_TIMEOUT", j.CycleTimeout)
	j.JokeAPI.Timeout, j.DadJoke.Timeout = j.Timeout, j.Timeout

	f := &cfg.Services.Fortune
	f.SourceURL = env.String("FORTUNE_SOURCE_URL", f.SourceURL)
	f.Timezone = env.String("FORTUNE_TIMEZONE", f.Timezone)
	f.SyncInterval = env.Duration("FORTUNE_SYNC_INTERVAL", f.SyncInterval)
	f.SyncTimeout = env.Duration("FORTUNE_SYNC_TIMEOUT", f.SyncTimeout)
	f.SyncConcurrency = env.Int("FORTUNE_SYNC_CONCURRENCY", f.SyncConcurrency)
	f.Timeout = env.Duration("FORTUNE_HTTP_TIMEOUT", f.Timeout)

	d := &cfg.Services.Dictionary
	if v := os.Getenv("DICTIONARY_PROVIDERS"); v != "" {
		d.Providers = splitCSV(v)
	}
	if v := os.Getenv("DICTIONARY_LANGUAGES"); v != "" {
		d.Languages = splitCSV(v)
	}
	d.UserAgent = env.String("DICTIONARY_USER_AGENT", d.UserAgent)
	d.Timeout = env.Duration("DICTIONARY_HTTP_TIMEOUT", d.Timeout)
	d.MediaWiki.BaseURL = env.String("MEDIAWIKI_BASE_URL", d.MediaWiki.BaseURL)
	d.DictionaryAPI.BaseURL = env.String("DICTIONARYAPI_BASE_URL", d.DictionaryAPI.BaseURL)
	if v := os.Getenv("DICTIONARY_SYNC_WORDS"); v != "" {
		d.SyncWords = splitCSV(v)
	}
	if v := os.Getenv("DICTIONARY_SYNC_LANGUAGES"); v != "" {
		d.SyncLanguages = splitCSV(v)
	}
	d.FetchInterval = env.Duration("DICTIONARY_FETCH_INTERVAL", d.FetchInterval)
	d.CycleTimeout = env.Duration("DICTIONARY_CYCLE_TIMEOUT", d.CycleTimeout)
	d.MediaWiki.Timeout, d.DictionaryAPI.Timeout = d.Timeout, d.Timeout

	t := &cfg.Services.Translation
	t.Provider = env.String("TRANSLATION_PROVIDER", t.Provider)
	t.Timeout = env.Duration("TRANSLATION_HTTP_TIMEOUT", t.Timeout)
	t.Retry.MaxAttempts = env.Int("TRANSLATION_MAX_RETRIES", t.Retry.MaxAttempts)
	t.MaxInputBytes = env.Int("TRANSLATION_MAX_INPUT_BYTES", t.MaxInputBytes)
	t.MaxSegments = env.Int("TRANSLATION_MAX_SEGMENTS", t.MaxSegments)
	if v := os.Getenv("TRANSLATION_TARGET_ALLOWLIST"); v != "" {
		t.TargetAllowlist = splitCSV(v)
	}
	t.LanguagesTTL = env.Duration("TRANSLATION_LANGUAGES_TTL", t.LanguagesTTL)
	t.Cache.Enabled = strings.EqualFold(strings.TrimSpace(env.String("TRANSLATION_CACHE_SENSITIVE", "true")), "false")
	t.Cache.TTL = env.Duration("TRANSLATION_CACHE_TTL", t.Cache.TTL)
	t.LibreTranslate.BaseURL = env.String("TRANSLATION_LIBRETRANSLATE_URL", t.LibreTranslate.BaseURL)
	t.LibreTranslateAPIKeyEnv = env.String("TRANSLATION_LIBRETRANSLATE_API_KEY_ENV", t.LibreTranslateAPIKeyEnv)
	t.Google.BaseURL = env.String("GOOGLE_TRANSLATE_BASE_URL", t.Google.BaseURL)
	t.GoogleAPIKeyEnv = env.String("GOOGLE_TRANSLATE_API_KEY_ENV", t.GoogleAPIKeyEnv)
	t.DeepL.BaseURL = env.String("DEEPL_BASE_URL", t.DeepL.BaseURL)
	t.DeepLAPIKeyEnv = env.String("DEEPL_API_KEY_ENV", t.DeepLAPIKeyEnv)
	t.CacheHMACKeyEnv = env.String("TRANSLATION_CACHE_HMAC_KEY_ENV", t.CacheHMACKeyEnv)
	t.DeepLTier = env.String("DEEPL_API_TIER", t.DeepLTier)
	t.LibreTranslate.Timeout, t.DeepL.Timeout, t.Google.Timeout = t.Timeout, t.Timeout, t.Timeout
	t.Retry.BaseDelay = 200 * time.Millisecond

	tg := &cfg.Services.Telegram
	tg.ChatID = env.String("TELEGRAM_CHAT_ID", tg.ChatID)
	tg.APIBaseURL = strings.TrimRight(env.String("TELEGRAM_API_BASE_URL", tg.APIBaseURL), "/")
	if v := os.Getenv("TELEGRAM_SYMBOLS"); v != "" {
		tg.Symbols = splitCSV(v)
	}
	tg.Timeout = env.Duration("TELEGRAM_HTTP_TIMEOUT", tg.Timeout)
	tg.ReconnectDelay = env.Duration("TELEGRAM_RECONNECT_DELAY", tg.ReconnectDelay)
	tg.QueueEnabled = env.Bool("TELEGRAM_QUEUE_ENABLED", tg.QueueEnabled)
	tg.SenderMode = strings.ToLower(env.String("TELEGRAM_QUEUE_SENDER_MODE", tg.SenderMode))
	tg.SealingKeyEnv = env.String("TELEGRAM_QUEUE_SEALING_KEY_ENV", tg.SealingKeyEnv)

	tk := &cfg.Services.Toolkit
	tk.Enabled = env.Bool("TOOLKIT_ENABLED", tk.Enabled)
	va := &cfg.Services.Validation
	va.Enabled = env.Bool("VALIDATION_ENABLED", va.Enabled)
	va.MXLookupEnabled = env.Bool("VALIDATION_MX_LOOKUP", va.MXLookupEnabled)
	if v := os.Getenv("VALIDATION_VPN_NETWORKS"); v != "" {
		va.VPNNetworks = splitCSV(v)
	}
	if v := os.Getenv("VALIDATION_PROXY_NETWORKS"); v != "" {
		va.ProxyNetworks = splitCSV(v)
	}
	if v := os.Getenv("VALIDATION_DATACENTER_NETWORKS"); v != "" {
		va.DatacenterNetworks = splitCSV(v)
	}
	li := &cfg.Services.Links
	li.Enabled = env.Bool("LINKS_ENABLED", li.Enabled)
	li.PublicBaseURL = strings.TrimRight(env.String("LINKS_PUBLIC_BASE_URL", li.PublicBaseURL), "/")

	cdnCfg := &cfg.Services.CDN
	cdnCfg.DataDir = env.String("CDN_DATA_DIR", cdnCfg.DataDir)
	cdnCfg.RawAddr = env.String("CDN_RAW_ADDR", cdnCfg.RawAddr)
	cdnCfg.PublicBaseURL = strings.TrimRight(env.String("CDN_PUBLIC_BASE_URL", cdnCfg.PublicBaseURL), "/")
	cdnCfg.MaxUploadMB = env.Int("CDN_MAX_UPLOAD_MB", cdnCfg.MaxUploadMB)
	cdnCfg.FetchTimeout = env.Duration("CDN_FETCH_TIMEOUT", cdnCfg.FetchTimeout)

	chartCfg := &cfg.Services.Chart
	chartCfg.CacheTTL = env.Duration("CHART_CACHE_TTL", chartCfg.CacheTTL)
	chartCfg.RefreshInterval = env.Duration("CHART_REFRESH_INTERVAL", chartCfg.RefreshInterval)
	chartCfg.HotSetSize = env.Int("CHART_HOT_SET_SIZE", chartCfg.HotSetSize)
	chartCfg.Workers = env.Int("CHART_WORKERS", chartCfg.Workers)
	chartCfg.RenderTimeout = env.Duration("CHART_RENDER_TIMEOUT", chartCfg.RenderTimeout)
	chartCfg.ResvgPath = env.String("CHART_RESVG_PATH", chartCfg.ResvgPath)
	chartCfg.IconsPath = env.String("CHART_ICONS_PATH", chartCfg.IconsPath)
	chartCfg.Brand = env.String("CHART_BRAND", chartCfg.Brand)
	chartCfg.WarmBotTokenEnv = env.String("CHART_WARM_BOT_TOKEN_ENV", chartCfg.WarmBotTokenEnv)
	chartCfg.WarmChatID = env.String("CHART_WARM_CHAT_ID", chartCfg.WarmChatID)
	chartCfg.WarmAPIBaseURL = env.String("CHART_WARM_API_BASE_URL", chartCfg.WarmAPIBaseURL)
	chartCfg.Width = env.Int("CHART_WIDTH", chartCfg.Width)
	chartCfg.Height = env.Int("CHART_HEIGHT", chartCfg.Height)
	chartCfg.RetainOnReplace = env.Bool("CHART_RETAIN_ON_REPLACE", chartCfg.RetainOnReplace)

	sttCfg := &cfg.Services.STT
	sttCfg.Engine = strings.ToLower(env.String("STT_ENGINE", sttCfg.Engine))
	sttCfg.Workers = env.Int("STT_WORKERS", sttCfg.Workers)
	sttCfg.QueueSize = env.Int("STT_QUEUE_SIZE", sttCfg.QueueSize)
	sttCfg.PerInstanceConcurrency = env.Int("STT_PER_INSTANCE_CONCURRENCY", sttCfg.PerInstanceConcurrency)
	sttCfg.ModelPath = env.String("STT_MODEL_PATH", sttCfg.ModelPath)
	sttCfg.ModelSHA256 = strings.ToLower(env.String("STT_MODEL_SHA256", sttCfg.ModelSHA256))
	sttCfg.ModelVersion = env.String("STT_MODEL_VERSION", sttCfg.ModelVersion)
	if v := os.Getenv("STT_WORKER_COMMAND"); v != "" {
		sttCfg.WorkerCommand = strings.Fields(v)
	}
	sttCfg.TempDir = env.String("STT_TEMP_DIR", sttCfg.TempDir)
}
