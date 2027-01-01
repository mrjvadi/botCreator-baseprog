# معماری — سرویس currency به‌عنوان اولین دامنه‌ی Data Hub

این سند نتیجه‌ی بررسیِ `Data Hub — Advanced Data Management Prompt.md`
رو مستند می‌کنه: چی واقعاً اضافه شد، چرا، و مهم‌تر — چی **عمداً** اضافه
نشد. طبق قاعده‌ی خودِ اون سند («کوچک‌ترین تغییرِ معماریِ لازم برای رسیدن
به یک Data Hub تولیدی؛ فقط به‌خاطر اینکه این سند اسمشو آورده چیزی اضافه
نکن»)، هر تصمیم اینجا با شواهدِ واقعیِ این ریپو توجیه شده، نه با یک
چک‌لیستِ عمومی.

## Pipeline

```text
Provider (tgju REST poll | Wallex WS | Tabdeal WS)
        ↓  parse (tgju.go / wallex_ws.go / tabdeal_ws.go)
Raw Quote
        ↓  applyQuality — zero/negative drop، جهش/برچسب‌زمان flag (quality.go)
Quality-checked Quote
        ↓  Store.UpsertAll — اسکریپتِ Lua اتمیک (store.go)
Redis (تنها منبعِ «آخرین قیمت»)  +  Mongo (price_history، فقط رکوردهای واقعاً تغییرکرده)
        ↓
API (HTTP + NATS request-reply)  +  currency.symbol.price_changed.v1 (مصرف‌کننده) / internal.currency.raw.* (داخلی)
```

هر ایجنت، همزمان با نوشتنِ Quote، یک رویدادِ موفقیت/شکست هم به
`health.go` می‌فرسته (Redis+Lua، جزئیات در [PROVIDERS.md](PROVIDERS.md)).

## تصمیمِ مدلِ داده: Asset+Instrument جدا نشدن

سند مرجع، `Asset`/`Currency`/`Provider`/`Source`/`Market`/`Instrument`/
`Quote`/... رو به‌عنوانِ مفاهیمِ جدا پیشنهاد می‌ده، با یک نمونه‌ی
`Quote{BaseAsset, QuoteAsset, Bid, Ask, Last}` که یک instrument رو به یک
واحدِ قیمتیِ ثابت (مثلاً «BTC/USDT») می‌بنده.

**این پروژه این کارو نکرد** — `SymbolRecord`
(`internal/services/currency/policy.go`) از قبل همین نقشِ
Asset+Instrument رو بازی می‌کنه، و بهتر از نمونه‌ی خودِ سند: چون واحدِ
خروجی هیچ‌وقت قفل نیست، بلکه لحظه‌ی درخواست، زنده، با نرخِ ارزِ خودِ همین
پلتفرم تبدیل می‌شه (`convert.go`). یعنی همون نمادِ `bitcoin` رو می‌شه
یک‌جا دلاری خواست، یک‌جا یوانی، بدون داشتنِ یک instrument جدا برای هر
واحد. یک `Instrument` جداگانه فقط `SymbolRecord` رو دوباره می‌ساخت
بدون حل‌کردنِ مشکلی که این دامنه واقعاً داره.

> **به‌روزرسانی**: از این‌جا به بعد، کاتالوگِ نمادها دیگه از
> `config/currency-symbols.yaml` خونده نمی‌شه — منبعِ حقیقت الان Redis‌ـه
> (`internal/services/currency/symbolstore.go`)، با CRUD کامل از طریقِ
> پنلِ مدیریتی. شناسه هم دیگه تیکر نیست، یک slug کوچک‌حرفه (`bitcoin` به‌جای
> `BTC`) — و هر برچسب می‌تونه چند نام/چند زبان داشته باشه (`Aliases`)، نه
> فقط یک `Label`. فایلِ YAML به‌عنوانِ آرشیوِ تاریخی روی دیسک می‌مونه؛ مهاجرتِ
> یک‌بارهٔ داده با `cmd/migrate-currency-symbols` انجام شد.

`SymbolSource` نقشِ provider-source-mapping رو بازی می‌کنه؛ `Provider`
(جدید، `provider.go`) خلأ واقعیِ باقی‌مونده بود — قبلاً «tgju» فقط یک
رشته‌ی پراکنده بود، حالا یک رکوردِ رجیستری با هویت/فعال‌بودن/سلامت.
جزئیاتِ کامل در [PROVIDERS.md](PROVIDERS.md).

## کیفیت داده و تجمیعِ چندمنبعی

جزئیات کامل در [DATA_QUALITY.md](DATA_QUALITY.md). خلاصه: قوانینِ
قطعی (نه یک مدلِ confidence score)، قبل از `UpsertAll`، بدون دست‌زدن به
اسکریپتِ Lua اتمیکِ خودش. واگراییِ بینِ منابع دوباره پیاده‌سازی نشده —
همون `min`/`max`/`median`/`deviation`یِ جدیدِ `/symbol`ـه
(`convert.go`'s `aggregate`).

## چیدمانِ Storage — چرا چیزیِ جدید اضافه نشد

سند مرجع سه چیز رو مطرح می‌کنه: TTLِ صریح روی Redis، ClickHouse برای
داده‌ی تاریخی/تحلیلی، MinIO برای payloadِ خام. هر سه بررسی شدن و **هیچ‌کدوم
اضافه نشدن** — با اعداد واقعی، نه احتیاطِ عمومی:

### TTL روی Redis

`/latest`/`/item`/`/symbol` کاملاً به Redis به‌عنوانِ **تنها** منبعِ
«آخرین قیمت» وابسته‌ان. یک TTL یک کلید رو به‌خاطرِ کندبودنِ یک منبع حذف
می‌کرد، نه به‌خاطرِ غلط‌بودنِ داده — یعنی یک 404ی نادرست به‌جایِ یک قیمتِ
کمی قدیمی‌تر (که برای یک price feed مفیدتره). سیگنالِ درستِ «قدیمی شده»
همون وضعیتِ سلامتِ `providers`ـه (`health.go`)، نه eviction. هیچ تغییری
روی `HSET`های `store.go` داده نشد.

### ClickHouse

اعدادِ واقعی: ~970 کلیدِ خام، tgju هر دقیقه یک‌بار (فقط رکوردهای واقعاً
تغییرکرده به Mongo می‌رن)، Wallex/Tabdeal مجموعاً چند رویداد در ثانیه.
این کاملاً داخلِ محدوده‌ی راحتِ MongoDB (با ایندکسِ موجودِ
`{symbol, recorded_at}`) ـه، خیلی دور از نیاز به یک storeِ ستونی. سرورِ
تولید 3.7GB رمِ دارد، مشترک با ~24 کانتینرِ یک پروژه‌ی دیگه — همین سشن
قبلاً تصمیمِ مستندی گرفت که Elasticsearch (که کدِ واقعیِ سرویسِ jokes
بهش وابسته‌ست) عمداً روی سرورِ تولید بالا نیاد، فقط به‌خاطرِ فشارِ حافظه.
ClickHouse بدترم بود: **هیچ** کدی امروز بهش وابسته نیست. اضافه‌کردنش
الان 100٪ به‌خاطرِ سند بود، 0٪ به‌خاطرِ بارِ واقعی — دقیقاً همون چیزی که
قاعده‌ی خودِ سند («بهینه برای تعدادِ بیشترِ تکنولوژی نه») منع می‌کنه.

**نقطه‌ی بازبینی**: اگه نرخِ نوشتنِ `price_history` از حدودِ 1 میلیون
رکورد در روز رد بشه، یا یک نیازِ واقعیِ کوئریِ ستونیِ بین‌نمادی (نه فقط
بازه‌ی زمانیِ یک نماد، که ایندکسِ فعلی خوب جواب می‌ده) پیدا بشه.

### MinIO

payloadِ خامِ هیچ منبعی (نه JSON خامِ tgju، نه فریم‌های Socket.IOیِ
Wallex، نه پیام‌های عمقِ Tabdeal) امروز جایی ذخیره نمی‌شه — بعد از parse
شدن به یک `Quote`، بایت‌های خام دور ریخته می‌شن. **نقطه‌ی بازبینی**: اگه
یک نیازِ واقعیِ replay/debugِ payloadِ خام پیش بیاد.

## چیزهایی که عمداً انجام نشدن

| مورد | چرا |
|---|---|
| **مایگریشنِ Decimal/money** | `float64` توی کلِ ریپو استفاده می‌شه (نه فقط currency)، بدونِ هیچ باگِ دقتِ گزارش‌شده — تغییرِ نوعِ `Quote.Price` روی `tgju.go`/`wallex_ws.go`/`tabdeal_ws.go`/`store.go`/`convert.go`/`service.go` و همه‌ی تست‌ها موج می‌زد، برای مشکلی که فعلاً وجود نداره. |
| **فریم‌ورکِ عمومیِ چند-دامنه‌ایِ Provider/Collector** | currency هنوز تنها دامنه‌ایه که این‌قدر عمیق provider-adapting می‌کنه (`dictionary`/`translation`/`news` هرکدوم شکلِ خودشونو دارن، نه یکسان). تعمیم‌دادن قبل از وجودِ یک دامنه‌ی واقعیِ دومِ Data-Hub-مانند دقیقاً همون فریم‌ورکِ زودرسیه که خودِ سند (بخشِ 18/20) ازش منع می‌کنه. کدِ `Provider`/health همچنان داخلِ `package currency`ست. |
| **OpenTelemetry** | توی `go.mod` فقط به‌صورتِ یک dependency ترانزیتیوِ استفاده‌نشده هست (از طریقِ کتابخانه‌ی transportِ Elasticsearch) — هیچ importِ واقعی‌ای توی کدِ اپلیکیشن نداره. وصل‌کردنِ واقعیِ tracing/metrics یک ابتکارِ platform-wide ـه، نه یک تغییرِ محدود به currency. |
| **TTLِ Redis** | بالا، بخشِ Storage. |

## پرونده‌های جدید

| پرونده | مسئولیت |
|---|---|
| `provider.go` | schema + loader رجیستریِ منابع (`config/currency-providers.yaml`) |
| `health.go` | ردیابیِ سلامتِ هر منبع (Redis+Lua) و استخراجِ وضعیت |
| `quality.go` | قوانینِ کیفیتِ داده، اجراشده قبل از `UpsertAll` |
| `events.go` | envelope و publish‌کننده‌ی رویدادهای نسخه‌دارِ جدید |

همه‌چیز اضافی بود — هیچ endpoint، رویداد، یا فیلدِ موجود شکل عوض نکرد
یا حذف نشد. رویداد کهنه events.currency.updated حذف شده است؛ 6 اندپوینتِ قبلی، و اسکریپتِ Lua
اتمیکِ `UpsertAll` دقیقاً همونیه که بود.

---

# معماری پیکربندیِ سراسری (Platform Configuration Architecture)

این بخش، برخلافِ بالا، فقط currency نیست — یک بازنگریِ آگاهانه‌ی نحوه‌ی
پیکربندیِ **هر 10 سرویسِ** این ریپوـه، طبقِ یک سندِ جداگانه (`Data Hub —
Service Configuration Examples & Global Architecture.md`). این تغییر
**عمداً و آگاهانه** تصمیمِ قبلاً مستندشده در `plans/README.md` («هر
سرویس پیکربندیِ خودشو مستقیم از env می‌خونه، هیچ‌وقت از یک struct
متمرکز») رو برعکس کرد — دلیلش رو `plans/README.md`'s خودش (یادداشتِ
تاریخ‌دارِ SUPERSEDED) مستند می‌کنه؛ خلاصه: وقتی currency به‌تنهایی
~15 متغیرِ env داشت و 8 از 10 سرویس همون کدِ connect/ping/fatal-or-degrade
رو برای Redis/Mongo مستقل از هم کپی‌پیست کرده بودن، هزینه‌ی تمرکز دیگه
از فایده‌ش کمتر بود.

## لایه‌بندی

```text
internal/platform/config/
├── config.go       — Config{App, Server, Infrastructure, Services, Providers, Observability}
├── types.go        — ServiceConfig/ProviderConfig/RetryConfig/CacheConfig (composition، نه یک struct غول‌پیکر)
├── services.go     — یک XConfig تایپ‌شده به‌ازای هر 10 سرویسِ واقعی (نه بیشتر)
├── defaults.go     — Defaults() — همون پیش‌فرض‌هایی که قبلاً هرکدوم از 10 سرویس در New() خودش داشت
├── loader.go       — Load(): .env → YAML → env override، همون ترتیبِ قبلی، فقط متمرکز
├── validation.go   — چک‌های ساختاری مشترک (URL معتبره، ...)؛ قوانینِ خاصِ یک سرویس (مثلاً MUSIC_USER_AGENT الزامی) همچنان داخلِ New()ِ خودِ اون سرویس می‌مونه
└── clients.go      — Redis/Mongo/Elasticsearch مشترک، یک‌بار در main.go ساخته می‌شن

config/
├── application.yaml            — شکل/رفتار عمومی (بدون secret، بدون connection string واقعی)
├── services/currency.yaml      — تنها نمونه‌ی واقعیِ ساخته‌شده (9 سرویسِ دیگه هنوز فایل ندارن — نبودِ فایل یعنی همون Defaults())
├── currency-symbols.yaml       — دست‌نخورده (کاتالوگ/registry، نه رفتار سرویس)
├── currency-providers.yaml     — دست‌نخورده
└── news-feeds.json             — دست‌نخورده
```

## چرا `internal/platform/config`، نه یک پکیجِ Go در `config/`

سندِ مرجع یک درختِ `config/config.go` پیشنهاد می‌ده، ولی در این ریپو
`config/` از قبل یعنی «داده» (YAML/JSON)، نه کدِ Go — و هر پکیجِ Go دیگه‌ای
هم زیرِ `internal/` زندگی می‌کنه. دنبال‌کردنِ این قرارداد به‌جای درختِ
پیشنهادیِ سند، فقط یک انتخابِ سبکی نبود؛ `config/` رو دوباره تکلیفش روشن
نگه داشت: فقط داده.

## تزریقِ وابستگی — خودِ برگردوندنِ تصمیم

`main.go` حالا دقیقاً یک `*redis.Client`، یک `*mongo.Client` (به‌شکلِ
`*mongo.Database`ی مشترک — همه‌ی سرویس‌ها از قبل هم یک `MONGO_URL` مشترک
داشتن، پس یک نامِ دیتابیسِ مشترک هم داشتن، فقط collection هاشون فرق
می‌کرد)، و یک `*elasticsearch.Client` می‌سازه و به هر سرویسی که لازم داره
تزریق می‌کنه — به‌جای اینکه 8 سرویس هرکدوم کدِ connect/ping/fatal-or-degrade
خودشونو مستقل بسازن. **تصمیمِ fatal-یا-degrade همچنان کاملاً دستِ خودِ
هر سرویسه**، دقیقاً مثلِ قبل: `currency.New()` اگه `cfg.Redis` نال باشه
همچنان `log.Fatalf` می‌زنه (store بدونِ Redis معنی نداره)؛
weather/translation/movies/music/jokes/dictionary/fortune/news همچنان
فقط nil-check می‌کنن و graceful degrade می‌کنن — رفتارِ واقعیِ هیچ سرویسی
عوض نشده، فقط منبعِ client عوض شده.

## چی ساخته نشد، و چرا (فعلاً)

| مورد | چرا |
|---|---|
| **`config/services/*.yaml` برای 9 سرویسِ دیگه** | `Defaults()` دقیقاً همون مقدارهاییه که قبلاً هرکدوم در env داشتن — نبودِ فایل یعنی رفتارِ قبلی، بدون نیاز به فایل. `currency.yaml` یک نمونه‌ی واقعیِ کاملـه که می‌شه برای بقیه کپی کرد وقتی واقعاً لازم شد. |
| **`internal/platform/httpclient` (یکی‌کردنِ retry/backoff مشترکِ movies/music/weather/dictionary/translation)** | یک ساده‌سازیِ واقعی و justified‌ست، ولی جدا از اصلِ درخواست (تمرکزِ config) — به تعویق افتاد، نه رد شد. |
| **رجیستریِ provider برای news/jokes/dictionary (`config/providers/*/providers.yaml`)** | این سه سرویس واقعاً چند provider دارن (کاندیدِ خوبی برای الگوی `currency/provider.go`)، ولی همین الان از طریقِ `NEWS_PROVIDERS`/`JOKES_PROVIDERS`/`DICTIONARY_PROVIDERS` (که حالا از `Config` میان، نه مستقیم از env) کاملاً کار می‌کنن — به تعویق افتاد. |
| **`config/environments/{local,development,staging,production}.yaml`** | این ریپو دقیقاً 2 هدفِ استقرارِ واقعی داره (dev محلی، سرورِ تولید)، هر دو از قبل با `.env` کاملاً متمایزن. یک لایه‌ی سومِ تمایز روی یک مکانیزمِ دوتاییِ همین الان کاملاً کارآمد، پیچیدگیه بدونِ مصرف‌کننده. |
| **فیلدِ `Postgres` در `InfrastructureConfig`** | `plans/README.md` دوبار رد کرده («هیچی توی نقشه‌ی راهِ فعلی به تراکنش/رابطه‌ای نیاز نداره»). یک بلوکِ استفاده‌نشده فقط چون نمونه‌ی سند یکی داره، دقیقاً همون اشتباهیه که خودِ این سند برای ClickHouse/MinIO رد کرده بود. |

## مثالِ فرضی: اضافه‌کردنِ یک سرویسِ «Crypto» (پیاده‌سازی نشده)

برای اثباتِ توسعه‌پذیری، طبقِ 7 قدمِ خودِ سند، بدونِ ساختنِ هیچ فایلِ
واقعی:

1. `CryptoConfig` در `internal/platform/config/services.go` (embed
   `ServiceConfig`، + فیلدهای خاصِ خودش).
2. `crypto.CurrencyConfig` رو به `ServicesConfig` اضافه کن.
3. مقدارِ پیش‌فرض در `defaults.go`.
4. `config/services/crypto.yaml` (اختیاری — نبودش یعنی همون پیش‌فرض).
5. `reg.Register(crypto.New(crypto.Config{CryptoConfig: cfg.Services.Crypto, Redis: redisClient, ...}))`
   در `main.go` — یک خط، مثلِ 10 تای دیگه.
6. اگه چند provider واقعی داره: `crypto/provider.go` رو از روی
   `currency/provider.go` کپی کن + `config/providers/crypto/providers.yaml`.
7. تست‌ها — دقیقاً همون الگویی که هر 10 سرویسِ دیگه دارن.

هیچ‌کدومِ این قدم‌ها به تغییرِ منطقِ config یا service ای دیگه نیاز نداره
— دقیقاً همون چیزی که سند (بخشِ 20) خواسته بود.

# پنل مدیریتی — یک ریپوی کاملاً جدا (`baseprog-admin`)

مانیتورینگ و کنترلِ پایه (وضعیتِ سرویس‌ها، جریانِ زنده‌ی رویدادها، اجرا/
توقف/ازسرگیریِ agentها، مدیریتِ کلیدهای API) حالا در یک ماژولِ Go و ریپوی
کاملاً جدا زندگی می‌کنه (`baseprog-admin`، کنارِ همین ریپو)، نه زیرِ
`internal/`. این ریپو **هیچ import گوی‌ای از کدِ baseProg نداره و هیچ
اتصالِ مستقیمِ Redis/Mongo خودش رو نداره** — تنها راهش برای رسیدن به کلِ
پلتفرم، یک آدرسِ NATS مشترکه (request-reply برای پروب/کنترل‌هایی که
پاسخِ واقعی لازم دارن، pub/sub برای جریانِ رویدادها و کنترل‌های
fire-and-forget مثلِ trigger/pause/resume).

سمتِ این‌جا (baseProg) که با اون صحبت می‌کنه:

- `cmd/server/main.go`: subscribe به `admin.trigger` / `admin.pause` /
  `admin.resume` (→ `core.Scheduler.Trigger/Pause/Resume`) و
  `admin.keys.list` / `admin.keys.create` / `admin.keys.revoke` (→
  `internal/platform/apikeys.Store`، روی همون Redis مشترکِ سرویس‌ها).
- `internal/platform/apikeys`: کلیدهای API گیت‌ویِ مشتری، حالا در Redis و
  runtime-mutable (قبلاً فقط از env، نیازمندِ ری‌استارت برای تغییر) — با
  fallback به همون نقشه‌ی استاتیکِ `API_KEYS`، پس یک کلیدی که فقط در env
  ست شده همچنان کار می‌کنه، حتی وقتی Redis در دسترسه (چون توی Redis
  رکوردی نداره، fallback همون‌جا وارد عمل می‌شه). Lookup هیچ‌وقت روی
  خطای Redis «باز» نمی‌شه (fail-closed) — فقط رو نبودِ رکورد می‌ره سراغِ
  fallback، نه رو خطا؛ و یک کلیدِ صریحاً revoke‌شده هیچ‌وقت از طریقِ
  fallback دوباره تأیید نمی‌شه (Revoke رکورد رو `enabled=0` می‌کنه، پاک
  نمی‌کنه — دقیقاً برای همین).
- «غیرفعال‌کردنِ زنده‌ی یک providerِ ارز» یک مکانیزمِ جداگانه نداره:
  tgju/wallex/tabdeal هرکدوم دقیقاً یک agent دارن
  (tgju-fetcher/wallex-ws/tabdeal-ws)، پس pause کردنِ همون agent دقیقاً
  همون کاره — به‌جای اختراعِ یک فیلدِ enabled/Redis جدید.

## نکته‌ی امنیتی — NATS هنوز auth نداره

هر endpoint سرویس (`svc.v1.*`) و هر subjectِ `admin.*` بالا، بدونِ
احرازهویت روی NATSـه — هر چیزی که به سرورِ NATS دسترسی داشته باشه
می‌تونه مستقیماً `admin.keys.create` رو صدا بزنه، از گیتِ کلیدِ خودِ پنل
مدیریتی رد بشه، و برای خودش کلیدِ API مشتری بسازه. این یک حفره‌ی جدید
نیست (هر endpointِ سرویسی از قبل همین‌طوری در دسترس بود) ولی چون حالا
یک قابلیتِ حساس‌ترم پشتِ همون مرزِ اعتماده، باید صریح گفته بشه: دسترسیِ
شبکه‌ای به سرورِ NATS رو معادلِ دسترسیِ ادمین در نظر بگیر تا وقتی
auth سطحِ NATS (nkeys/creds) اضافه بشه — که کارِ جداییه، هنوز انجام‌نشده.
