package config

import "time"

// Defaults returns a Config with every field set to exactly what its
// old env.String/Duration/Int call defaulted to before this package's
// rewrite (cross-checked against .env.example, the previously-
// authoritative inventory of every env var in this system) — Load()
// starts from this, then layers YAML and env overrides on top. Keeping
// every default in one place, instead of scattered across 10 services'
// New() functions, is the actual point of centralizing this.
func Defaults() Config {
	return Config{
		App: AppConfig{Name: "baseprog", Environment: "development"},
		Server: ServerConfig{
			HTTPAddr: "127.0.0.1:8080", // loopback default (A2-P1-14); wider bind is explicit
			Role:     RoleAll,
		},
		Infrastructure: InfrastructureConfig{
			NATS:          NATSConfig{URL: "nats://127.0.0.1:4222"},
			Redis:         RedisConfig{URL: "redis://127.0.0.1:6379/0"},
			Mongo:         MongoConfig{URL: "mongodb://127.0.0.1:27017/baseprog"},
			Elasticsearch: ElasticsearchConfig{Enabled: true, URL: "http://127.0.0.1:9200"},
		},
		Observability: ObservabilityConfig{
			Logging: LoggingConfig{Level: "info"},
			Metrics: MetricsConfig{Enabled: false},
		},
		Services: ServicesConfig{
			Currency: CurrencyConfig{
				ServiceConfig:       ServiceConfig{Enabled: true, Timeout: 30 * time.Second},
				SymbolsConfigPath:   "config/currency-symbols.yaml",
				ProvidersConfigPath: "config/currency-providers.yaml",
				DefaultCurrency:     "IRT",
				FetchInterval:       time.Minute,
				WSReconnectDelay:    5 * time.Second,
				TGJUURL:             "https://call1.tgju.org/ajax.json",
				WallexWSURL:         "wss://api.wallex.ir/socket.io/?EIO=4&transport=websocket",
				TabdealWSURL:        "wss://api1.tabdeal.org/stream/",
				TabdealSymbols:      []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT", "PAXGIRT", "BTCUSDT", "ETHUSDT"},
				BinanceWSURL:        "wss://data-stream.binance.vision",
				BinanceSymbols:      []string{"btcusdt", "ethusdt", "trxusdt", "paxgusdt", "gramusdt", "usdtaed", "usdtars", "usdtbrl", "usdtcop", "usdtidr", "usdtkzt", "usdtmxn", "usdttry", "usdtuah", "usdtzar"},
				BinanceAllMarket:    true,
				KrakenWSURL:         "wss://ws.kraken.com/v2",
				KrakenSymbols:       []string{"BTC/USD", "ETH/USD", "USDT/USD"},
				NobitexWSURL:        "wss://ws.nobitex.ir/connection/websocket",
				NobitexSymbols:      []string{"BTCIRT", "ETHIRT", "USDTIRT", "TRXIRT"},
				BitpinAPIURL:        "https://api.bitpin.market/api/v1/mkt/tickers/",
				BitpinSymbols:       []string{"BTC_IRT", "ETH_IRT", "USDT_IRT", "TRX_IRT"},
				BiquoteHubURL:       "https://biquote.io/hubs/tick",
				// Every type:"Commodity" symbol biquote lists that this
				// service has a use for — the two crude grades first,
				// since oil is what this source was added for.
				BiquoteSymbols: []string{
					"UKOIL", "USOIL", "XNGUSD", "NGAS",
					"XAUUSD", "XAGUSD", "XPTUSD", "XPDUSD",
					"XCUUSD", "XALUSD", "XNIUSD", "XZNUSD", "XPBUSD",
				},
				AlanchandGoldURL:      "https://alanchand.com/gold-price",
				AlanchandInterval:     10 * time.Minute,
				CoinMarketCapURL:      "https://pro-api.coinmarketcap.com/v1/cryptocurrency/listings/latest?limit=5000",
				CoinMarketCapAPIKey:   "", // must come from COINMARKETCAP_API_KEY — never defaulted
				CoinMarketCapInterval: time.Hour,

				CryptoCatalogSync: true,

				CryptoCatalogInterval:   time.Hour,
				MarketSymbolsPath:       "config/market-symbols.yaml",
				ServiceProductsPath:     "config/service-products.yaml",
				HealthStaleMultiplier:   3,
				HealthOfflineMultiplier: 10,
				HealthDefaultInterval:   time.Minute,
				QualityJumpPct:          20,
				QualityFutureSkew:       5 * time.Minute,
			},
			News: NewsConfig{
				ServiceConfig:          ServiceConfig{Enabled: true, Timeout: 15 * time.Second, Cache: CacheConfig{Enabled: true, TTL: 10 * time.Second}},
				UserAgent:              "BaseProgNewsBot/1.0 (+https://example.invalid/news-crawler)",
				Providers:              []string{"google", "rss", "gdelt"},
				FeedsFile:              "config/news-feeds.json",
				MaxItemsPerFeed:        100,
				HostDelay:              time.Second,
				FetchConcurrency:       8,
				FetchInterval:          5 * time.Minute,
				CycleTimeout:           4 * time.Minute,
				HackerNewsURL:          "https://hacker-news.firebaseio.com/v0",
				MediaMaxSide:           1280,
				MediaJPEGQuality:       80,
				MediaRetentionDays:     30,
				ArticleRetentionDays:   90,
				GuardianAPIKeyEnv:      "GUARDIAN_API_KEY",
				NewsAPIKeyEnv:          "NEWSAPI_API_KEY",
				EventRegistryAPIKeyEnv: "EVENT_REGISTRY_API_KEY",
			},
			Movies: MoviesConfig{
				ServiceConfig:  ServiceConfig{Enabled: true, Timeout: 15 * time.Second, Retry: RetryConfig{MaxAttempts: 4, BaseDelay: 250 * time.Millisecond}, Cache: CacheConfig{Enabled: true, TTL: 10 * time.Second}},
				TMDB:           HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 15 * time.Second}, BaseURL: "https://api.themoviedb.org/3"},
				TMDBTokenEnv:   "TMDB_READ_ACCESS_TOKEN",
				EnabledSources: []string{"tmdb"},
				Region:         "US",
				Language:       "en-US",
				PageLimit:      3,
				FetchInterval:  30 * time.Minute,
				CycleTimeout:   5 * time.Minute,
				ChangeOverlap:  48 * time.Hour,
			},
			Music: MusicConfig{
				ServiceConfig:   ServiceConfig{Enabled: true, Timeout: 15 * time.Second, Retry: RetryConfig{MaxAttempts: 4, BaseDelay: 250 * time.Millisecond}, Cache: CacheConfig{Enabled: true, TTL: 10 * time.Second}},
				Provider:        "musicbrainz",
				MusicBrainz:     HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 15 * time.Second}, BaseURL: "https://musicbrainz.org/ws/2"},
				CoverArtBaseURL: "https://coverartarchive.org",
				UserAgent:       "BaseProgMusicBot/1.0 (+https://example.invalid/music-crawler)",
				MaxPages:        1,
				FetchInterval:   30 * time.Minute,
				CycleTimeout:    5 * time.Minute,
				DateOverlap:     72 * time.Hour,
			},
			Weather: WeatherConfig{
				ServiceConfig:     ServiceConfig{Enabled: true, Timeout: 10 * time.Second},
				Provider:          "open-meteo",
				OpenMeteoBaseURL:  "https://api.open-meteo.com/v1",
				GeocodingURL:      "https://geocoding-api.open-meteo.com/v1",
				AirQualityURL:     "https://air-quality-api.open-meteo.com/v1",
				AirQualityEnabled: false,
				CacheTTLs: WeatherCacheTTLs{
					Geocode:    24 * time.Hour,
					Current:    5 * time.Minute,
					Forecast:   15 * time.Minute,
					AirQuality: 15 * time.Minute,
				},
			},
			Jokes: JokesConfig{
				ServiceConfig:    ServiceConfig{Enabled: true, Timeout: 15 * time.Second, Cache: CacheConfig{Enabled: true, TTL: 10 * time.Second}},
				AllowUnsafe:      false,
				DefaultLanguage:  "en",
				UserAgent:        "BaseProgJokesBot/1.0 (+https://example.invalid/jokes)",
				Providers:        []string{"corpus", "jokeapi", "icanhazdadjoke"},
				CorpusFile:       "data/jokes/fa.json",
				JokeAPI:          HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 15 * time.Second}, BaseURL: "https://v2.jokeapi.dev"},
				JokeAPILanguages: []string{"en"},
				JokeAPIAmount:    10,
				DadJoke:          HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 15 * time.Second}, BaseURL: "https://icanhazdadjoke.com"},
				DadJokePages:     5,
				FetchInterval:    30 * time.Minute,
				CycleTimeout:     3 * time.Minute,
			},
			Fortune: FortuneConfig{
				ServiceConfig:   ServiceConfig{Enabled: true, Timeout: 15 * time.Second, Cache: CacheConfig{Enabled: true, TTL: 10 * time.Minute}},
				Timezone:        "Asia/Tehran",
				SourceURL:       "https://api.ganjoor.net",
				SyncConcurrency: 8,
				SyncInterval:    24 * time.Hour,
				SyncTimeout:     5 * time.Minute,
			},
			Dictionary: DictionaryConfig{
				ServiceConfig: ServiceConfig{Enabled: true, Timeout: 10 * time.Second, Retry: RetryConfig{MaxAttempts: 4, BaseDelay: 200 * time.Millisecond}, Cache: CacheConfig{Enabled: true, TTL: 30 * time.Second}},
				Languages:     []string{"en", "fa", "ar", "fr", "de", "es", "it", "pt", "ru", "zh", "ja", "ko", "tr", "nl", "hi", "ur", "tl"},
				UserAgent:     "BaseProgDictionaryBot/1.0 (+https://example.invalid/dictionary)",
				Providers:     []string{"mediawiki", "dictionaryapi"},
				MediaWiki:     HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 10 * time.Second}, BaseURL: "https://en.wiktionary.org"},
				DictionaryAPI: HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 10 * time.Second}, BaseURL: "https://api.dictionaryapi.dev/api/v2/entries"},
				SyncLanguages: []string{"en"},
				FetchInterval: 12 * time.Hour,
				CycleTimeout:  5 * time.Minute,
			},
			Translation: TranslationConfig{
				ServiceConfig:           ServiceConfig{Enabled: true, Timeout: 10 * time.Second, Retry: RetryConfig{MaxAttempts: 2, BaseDelay: 200 * time.Millisecond}, Cache: CacheConfig{Enabled: false, TTL: 24 * time.Hour}},
				Provider:                "libretranslate",
				MaxInputBytes:           100 * 1024,
				MaxSegments:             25,
				LanguagesTTL:            time.Hour,
				LibreTranslate:          HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 10 * time.Second}}, // BaseURL empty on purpose
				LibreTranslateAPIKeyEnv: "TRANSLATION_LIBRETRANSLATE_API_KEY",
				DeepL:                   HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 10 * time.Second}},
				DeepLTier:               "free",
				DeepLAPIKeyEnv:          "DEEPL_API_KEY",
				Google:                  HTTPProviderConfig{ProviderConfig: ProviderConfig{Enabled: true, Timeout: 10 * time.Second}, BaseURL: "https://translation.googleapis.com/language/translate/v2"},
				GoogleAPIKeyEnv:         "GOOGLE_TRANSLATE_API_KEY",
				CacheHMACKeyEnv:         "TRANSLATION_CACHE_HMAC_KEY",
			},
			Telegram: TelegramConfig{
				ServiceConfig:     ServiceConfig{Enabled: false}, // derived by the loader from BotTokenEnv/ChatID, see loader.go
				BotTokenEnv:       "TELEGRAM_BOT_TOKEN",
				APIBaseURL:        "https://api.telegram.org",
				Symbols:           []string{"usd", "eur", "gold18", "coin_emami"}, // dollar, euro, 18-karat gold, Emami coin — the well-known headline prices, not tgju's many gold/coin sub-variants (futures, "blubber"/bubble-value, retail-single-piece, ...); expand via TELEGRAM_SYMBOLS
				ReconnectDelay:    5 * time.Second,
				QueueEnabled:      false, // off until explicit provisioning (LAW-BASEPROG-API-16 round 2)
				SenderMode:        "botapi",
				SealingKeyEnv:     "TELEGRAM_QUEUE_SEALING_KEY",
				DailyUnitCap:      100000,
				DailyStarCapMilli: 100000, // 100 stars per owner per day
				MaxQueuePerOwner:  10000,
				MaxBotsPerOwner:   100,
				JobRetentionDays:  7,
			},
			CDN: CDNConfig{
				ServiceConfig: ServiceConfig{Enabled: true, Timeout: 30 * time.Second},
				DataDir:       "data/cdn",
				RawAddr:       ":8095",
				PublicBaseURL: "https://cdn.ir404.site",
				MaxUploadMB:   500,
				OwnerQuotaMB:  1024,
				FetchTimeout:  30 * time.Second,
			},
			STT: STTConfig{
				ServiceConfig:          ServiceConfig{Enabled: true, Timeout: 30 * time.Second},
				Engine:                 "tinyasr",
				Workers:                0, // real core count; hard cap, above cores rejected/clamped
				QueueSize:              64,
				PerInstanceConcurrency: 4,
			},
			// Wave-1 API services default off until explicit provisioning (round 2).
			Toolkit: ToolkitConfig{
				ServiceConfig: ServiceConfig{Enabled: false, Timeout: 10 * time.Second},
				DailyUnitCap:  100000,
			},
			Validation: ValidationConfig{
				ServiceConfig:       ServiceConfig{Enabled: false, Timeout: 10 * time.Second},
				DailyUnitCap:        10000,
				MXLookupEnabled:     true,
				MXTimeout:           2 * time.Second,
				CacheTTL:            10 * time.Minute,
				AppealRetentionDays: 90,
			},
			Links: LinksConfig{
				ServiceConfig:        ServiceConfig{Enabled: false, Timeout: 10 * time.Second},
				DailyUnitCap:         10000,
				MaxLinksPerOwner:     10000,
				StatsRetentionDays:   90,
				AbuseReportThreshold: 3,
			},
			Chart: ChartConfig{
				ServiceConfig: ServiceConfig{Enabled: true, Timeout: 30 * time.Second},
				// One minute, not fifteen seconds. The shorter window made
				// fresher charts but a new image URL on nearly every price
				// tick, and Telegram has to fetch a link-preview URL it has
				// never seen before it can show it — so the freshest setting
				// was also the one most likely to show no chart at all. A
				// week-long chart does not meaningfully change in a minute,
				// and the price in the message text is always live.
				CacheTTL:        time.Minute,
				RefreshInterval: time.Minute,
				HotSetSize:      20,
				Workers:         2, // resvg is CPU-bound; 2 keeps a burst of renders from monopolising a small server
				RenderTimeout:   20 * time.Second,
				ResvgPath:       "resvg",
				IconsPath:       "config/chart-icons.yaml",
				Brand:           "@MarketRateBot",
				WarmBotTokenEnv: "CHART_WARM_BOT_TOKEN",
				WarmAPIBaseURL:  "http://telegram-bot-api:8081",
				Width:           800,
				Height:          450,
			},
		},
		Providers: ProvidersConfig{
			News: []ProviderEntry{
				{ID: "google", Name: "Google News", Enabled: true},
				{ID: "rss", Name: "RSS feeds", Enabled: true},
				{ID: "gdelt", Name: "GDELT", Enabled: true},
				{ID: "guardian", Name: "The Guardian", Enabled: false},
				{ID: "newsapi", Name: "NewsAPI", Enabled: false},
				{ID: "eventregistry", Name: "Event Registry", Enabled: false},
			},
			Jokes: []ProviderEntry{
				{ID: "corpus", Name: "Local Persian corpus", Enabled: true},
				{ID: "jokeapi", Name: "JokeAPI", Enabled: true},
				{ID: "icanhazdadjoke", Name: "icanhazdadjoke", Enabled: true},
			},
			Dictionary: []ProviderEntry{
				{ID: "mediawiki", Name: "Wiktionary", Enabled: true},
				{ID: "dictionaryapi", Name: "dictionaryapi.dev", Enabled: true},
			},
		},
	}
}
