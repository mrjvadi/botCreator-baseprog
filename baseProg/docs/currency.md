# سرویس currency — راهنمای اتصال NATS

قیمت دلار/طلا/سکه/رمزارز/ارزهای جهانی از نه منبعِ مستقل — tgju و
Alanchand (پول/طلای ایران، REST poll)، Wallex/Tabdeal/Nobitex/Bitpin
(کریپتوی ایران، عمدتاً WebSocket)، Binance/Kraken (کریپتوی جهانی منتخب،
WebSocket)، و CoinMarketCap (کریپتوی جهانیِ گسترده — تا 5000 ارز، REST
poll) — روی یک cache مشترک Redis. علاوه بر این نه منبع، دو **ایجنتِ
مشتق‌کننده** (`usdt-peg-adjuster`، `fiat-rate-adjuster`) از دادهٔ همین
منابع نرخ‌های اضافی می‌سازن — بخشِ «نرخ‌های مشتق‌شده» پایین رو ببین. این
سند فقط اتصال و مصرف از طریق **NATS**‌ـه؛ برای HTTP و جزئیات معماری به
[../API.md](../API.md#سرویس-currency) و
[../README.md](../README.md#سرویس-currency) نگاه کن.

> **CoinMarketCap** برخلاف بقیه‌ی منابع نیاز به یک کلید API پولی داره
> (`COINMARKETCAP_API_KEY`، فقط از env، هیچ‌وقت پیش‌فرض/کامیت‌شده) — اگه
> خالی باشه، این منبع فقط بی‌صدا غیرفعال می‌مونه (لاگ می‌شه)، نه خطا. هر
> fetch یک‌جا تا 5000 ارز می‌گیره (کلید `coinmarketcap_<slug>`، مثلاً
> `coinmarketcap_bitcoin`)، حدود 20 credit مصرف می‌کنه و 60+ ثانیه طول
> می‌کشه (زنده تست و تأیید شده) — به همین خاطر فاصله‌ش جدا و بلندتره
> (`COINMARKETCAP_INTERVAL`، پیش‌فرض 1ساعت)، نه `FETCH_INTERVAL`ی که
> tgju/Bitpin ازش استفاده می‌کنن؛ خودِ HTTP client و timeout ایجنتش هم
> (90 ثانیه) جدا از پیش‌فرض 30ثانیه‌ی بقیه‌ی منابعه. **رویداد NATS هم
> منتشر نمی‌کنه** (`internal.currency.raw.updated`/`internal.currency.raw.quote.updated.v1`)
> — روی تولید تست شد که 5000 قلمِ تغییرکرده در یک پیام از سقفِ payload
> خودِ NATS رد می‌شه («nats: maximum payload exceeded»)؛ چون هیچ
> مصرف‌کننده‌ی واقعی‌ای هم منتظرِ push این حجم داده نیست (این منبع
> داده‌ی مرجعِ درخواست‌محوره، نه یک فید زنده)، به‌جای batch کردنِ پیام‌ها
> فقط publish این ایجنت خاص خاموش شده؛ نوشتن روی Redis/Mongo دست‌نخورده
> و عادیه، فقط `/item`/`/latest` رو باید مستقیم صدا بزنی، نه `/keys`
> این منبع رو ساب‌اسکرایب کنی.

## نرخ‌های مشتق‌شده (peg/fiat adjust)

بعضی نمادها به یک منبعِ مستقیم اکتفا نمی‌کنن — دو تا ایجنتِ کوچیکِ
پس‌زمینه، روی همون رویدادِ خامِ داخلی (`internal.currency.raw.updated`)
ساب‌اسکرایب می‌کنن و از دادهٔ منابعِ بالا یک عددِ **مشتق‌شده‌ی جدید**
می‌سازن و به همون رویداد پس می‌فرستن — بدون اینکه خودشون یک «منبع» توی
`config/currency-providers.yaml` باشن (پس توی `/providers` دیده
نمی‌شن، فقط توی کلیدِ خروجی‌شون).

- **`usdt-peg-adjuster`**: تتر همیشه دقیقاً 1 دلار نیست (نرخِ زنده‌اش از
  `kraken_usdtusd` خونده می‌شه). این ایجنت هر کلیدِ تتری-تومانیِ کاتالوگ‌شده
  زیرِ نمادِ `tether` (مثلاً `wallex_usdttmn`) رو بر همین نرخ تقسیم می‌کنه
  و به‌عنوانِ `<کلید>_usdadj` ذخیره می‌کنه — یعنی «اگه تتر 0.98 دلار
  معامله بشه، یک قیمتِ 100٬000 تومانی/تتری میشه ~102٬041 تومان معادلِ
  یک دلارِ واقعی». این کلیدهای `_usdadj` همون چیزین که به‌عنوانِ منبع زیرِ
  نمادِ `usd` اضافه شدن (`wallex-usdt-adjust`, `tabdeal-usdt-adjust`, ...).
  بدون نرخِ زندهٔ peg، هیچ عددی مشتق نمی‌شه — هیچ‌وقت 1.0 فرض نمی‌شه.

- **`fiat-rate-adjuster`**: بایننس 10 جفتِ `USDT<ارز>` مستقیم داره
  (AED, ARS, BRL, COP, IDR, KZT, MXN, TRY, UAH, ZAR — زنده روی
  exchangeInfo تأیید شده، نه حدس‌زده) که واحدِ خامشون «چند واحد از اون
  ارز، معادلِ 1 تتر»ـه (مثلاً `binance_usdttry` = 48.6 یعنی 1 تتر 48.6
  لیره). این ایجنت هر کدوم رو وارونه می‌کنه (`binance_<کد>_usd`، مثلاً
  `binance_try_usd` = 1 لیر چند دلاره) — همون واحدی که نمادِ اون ارز به
  عنوانِ یک Source نیاز داره. نتیجه: هر 10 نمادِ ارزِ جهانی
  (`try`, `brl`, `zar`, `mxn`, `cop`, `ars`, `idr`, `aed`, `kzt`, `uah`)
  الان دو منبعِ مستقل دارن — نرخِ رسمی/فارکسِ tgju + نرخِ ضمنیِ بازارِ
  بایننس — به‌جای اتکا به یک منبعِ تنها.

هر دو ایجنت فقط دادهٔ مشتق‌شده رو تولید می‌کنن؛ اضافه‌کردنِ اون به‌عنوانِ
Source زیرِ یک نماد (یعنی خودِ کاتالوگ) یک ویرایشِ جدا و دستیه، از همون
مسیرِ همیشگیِ `symbol-update` (بخشِ Endpoint های داخلی/ادمین، پایین).

## اتصال

```sh
# متغیر پیش‌فرض این پروژه (docker-compose خودش، نه پورت 4222 پیش‌فرض NATS)
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.currency.latest '{}' --server $NATS_URL
```

```go
import "github.com/nats-io/nats.go"

nc, err := nats.Connect("nats://127.0.0.1:4422", nats.Name("my-client"))
if err != nil { /* ... */ }
defer nc.Drain()

resp, err := nc.Request("svc.v1.currency.latest", []byte(`{}`), 2*time.Second)
```

- **هویت باس + کلید API** — endpoint عمومی روی NATS همان کلید و scope و سهمیه HTTP را می‌خواهد و endpoint داخلی فقط envelope امضاشده پنل را (HTTP gateway
  با `X-API-Key` محافظت می‌شه، NATS نه).
- الگوی subject: `svc.v1.currency.{endpoint}` — request-reply، نه
  pub/sub؛ هر پیام دقیقاً یک پاسخ می‌گیره.
- بدنه‌ی درخواست همون JSON بدنه‌ی HTTP‌ـه، با یک تفاوت: روی NATS
  query-string در کار نیست، پس مقادیر باید با نوع درست فرستاده بشن (عدد
  به‌جای رشته‌ی عدد) — بر خلاف HTTP GET که خودش تبدیل می‌کنه.
- چند نمونه از سرویس (`ROLE=api`) پشت یک `queue group` مشترک NATS
  request-reply رو بین خودشون پخش می‌کنن — مقیاس افقی بدون تنظیم اضافه.

## دو سطحِ مجزا: مصرف‌کننده و داخلی

این سرویس دو سطحِ کاملاً جدا داره، و فرقشون یک قاعده‌ی محصولیه نه سلیقه:
**مصرف‌کننده هیچ‌وقت نباید بفهمه قیمت از کجا اومده.** اگه یک منبع اضافه،
حذف یا خراب بشه، برای مصرف‌کننده هیچ‌چیز تغییر نمی‌کنه.

| سطح | شامل | کجا در دسترسه |
|---|---|---|
| **مصرف‌کننده** | `symbols`، `symbol`، `history` + رویدادِ `currency.symbol.price_changed.v1` | هم HTTP (`/v1/currency/...`) هم NATS |
| **داخلی/ادمین** | `latest`، `item`، `keys`، `history-raw`، `providers`، `quality`، و همه‌ی `symbol-*` (CRUD کاتالوگ) | **فقط NATS** — هیچ روتِ HTTP ندارن |

سطحِ مصرف‌کننده فقط با **نمادِ کانونیکِ خودِ ما** کار می‌کنه (`usd`,
`bitcoin`, ...) — نه اسم منبع، نه کلیدِ منبع.

سطحِ داخلی عمداً منبع‌آگاهه: کلیدهای خامش پیشوندِ منبع دارن
(`wallex_btctmn`، `coinmarketcap_bitcoin`)، پس فقط خوندنشون هم می‌گه از
کجا داده می‌گیریم. به همین خاطر روی HTTP اصلاً route ندارن — نه 401، نه
403، اصلاً وجود ندارن؛ دارنده‌ی یک API key با هیچ کلیدی بهشون نمی‌رسه.
اینکه روی NATS باز باشن مشکلی نیست، چون دسترسیِ شبکه‌ای به NATS از قبل
معادلِ دسترسیِ ادمین حساب می‌شه ([ARCHITECTURE.md](../ARCHITECTURE.md)).

## Endpoint های مصرف‌کننده (subject → درخواست → پاسخ)

### `svc.v1.currency.symbols`

بدون درخواست → `{"count": N, "symbols": [{"symbol","label","source_count"}, ...]}`
(اسم منبع افشا نمی‌شه).

### `svc.v1.currency.symbol`

```json
// درخواست
{"symbol": "bitcoin"}
```

```json
// پاسخ
{"symbol": "bitcoin", "label": "بیت‌کوین", "price": 12140588045.5,
 "currency": "IRT", "sample_size": 2, "updated_at": "2026-08-05 19:00:00",
 "min": 12057040133, "max": 12219675000, "median": 12074782086, "deviation": 68123456.7}
```

هر منبع اول به `currency`ی درخواستی تبدیل می‌شه (نرخ ارز زنده‌ی خودِ
پلتفرم، نه یک ضریب ثابت — جزئیات در [ARCHITECTURE.md](../ARCHITECTURE.md))،
بعد طبق `aggregate` نماد (`average`/`max`/`min`/`priority`) ترکیب می‌شه.
`min`/`max`/`median`/`deviation` پراکندگیِ بینِ منابعِ تبدیل‌شده رو نشون
می‌دن. خطا: `404` نماد ناشناخته یا هنوز داده‌ای نیومده، `400` واحد
درخواستی قابل تشخیص نیست.

**`aggregate: priority`**: به‌جای ترکیب، اولین منبعِ سالم رو (به ترتیبِ
لیستِ `sources` توی کاتالوگ) انتخاب می‌کنه — مثلاً `usd` روی این حالته
تا وقتی tgju سالمه دقیقاً همون قیمتِ دلارِ tgju برگرده، نه میانگینی با
نرخ‌های تتری. «سالم» برای یک منبعِ ثبت‌شده در `config/currency-providers.yaml`
یعنی سلامتِ زنده‌ش (`healthy`/`degraded`، نه بر اساسِ اینکه قیمتش عوض
شده یا نه — یک قیمتِ آرومِ بازار با فیدِ زنده اشتباه گرفته نمی‌شه)؛ برای
یک منبعِ مشتق‌شده که رجیستری ندارد (بخشِ «نرخ‌های مشتق‌شده» بالا)
بر اساسِ تازگیِ خودِ کوتیشن (پیش‌فرض حداکثر 5 دقیقه) تصمیم می‌گیره. اگه
هیچ منبعی سالم/تازه نبود، به اولین منبعی که اصلاً داده داره برمی‌گرده —
یک قطعیِ کاملِ سلامت هیچ‌وقت یک جوابِ کارکردن رو به 404 تبدیل نمی‌کنه.

**تازگی و سن واقعی** (LAW-BASEPROG-CURRENCY-31): پاسخ همیشه
`age_seconds` (سن واقعی قیمت از آخرین تأیید منبع مشارکت‌کننده و نرخ‌های
تبدیل؛ `null` یعنی نامعلوم)، `stale` و `effective_updated_at` دارد و
`updated_at` زمان منبع مشارکت‌کننده است، نه قدیمی‌ترین منبع نماد.
درخواست مسیر پولی با `max_age_seconds` (برای نرخ TON نماد `gram` با واحد
`IRT` برابر 300) fail-closed است: نرخ کهنه، نبود نرخ، timestamp آینده یا
نامعتبر، کیفیت `invalid` یا `warning` و سلامت stale/offline خطا می‌دهند و
قیمت برگردانده نمی‌شود؛ خواندن عمومی بدون آن همچنان جواب می‌دهد ولی کهنگی
را صریح نشان می‌دهد. کیفیت `invalid` در هیچ تجمیع و نرخ تبدیلی شرکت نمی‌کند؛
`warning` و سلامت stale/offline در خواندن عمومی فقط با برچسب صریح `quality` و
`degraded` در پاسخ می‌آید (موج 1 currency) و واحد نامعلوم هرگز تومان فرض نمی‌شود. بازنویسی داخلی (carry-over کاتالوگ، reassert، نرخ
مشتق) هرگز نشان تأیید را تازه نمی‌کند: نرخ مشتق سن قدیمی‌ترین ورودی‌اش را
دارد و quote کهنه با بازنویسی داخلی تازه دیده نمی‌شود
(LAW-BASEPROG-CURRENCY-32).

قیمت‌های `IRT`/`IRR` همیشه عدد صحیحن (بدون اعشار) — تومان/ریال در عمل
هیچ‌وقت کسری نیست، حتی اگه میانگین‌گیری بینِ چند منبع یا تقسیم بر یک نرخ
(مثلِ peg تتر) یک نتیجه‌ی اعشاریِ طولانی بده؛ `convert.go`'s `aggregate`
این رو با `math.Round` گرد می‌کنه. بقیه‌ی واحدها (`USD`, ...) همون
دقتِ اعشاریِ واقعی رو نگه می‌دارن.

### `svc.v1.currency.history`

تاریخچه‌ی قیمتِ یک نماد، به‌صورتِ **بازه‌ی زمانی + تعداد کندل**. مثلاً
«7 روزِ گذشته در 24 کندل»:

```json
// درخواست
{"symbol": "usd", "days": 7, "candles": 24}
```

```json
// پاسخ
{"symbol": "usd", "from": "2026-09-08T10:00:00Z", "candles": 24, "count": 22,
 "history": [
   {"time": "2026-09-08T10:00:00Z", "open": 99500, "high": 100200, "low": 99400, "close": 100000},
   {"time": "2026-09-08T17:00:00Z", "open": 100000, "high": 101000, "low": 99900, "close": 101000}
 ]}
```

| فیلد | پیش‌فرض | توضیح |
|---|---|---|
| `symbol` | — | **الزامی**، نمادِ کانونیک (`usd`) |
| `days` | `7` | طولِ بازه به روز، سقف 365 |
| `hours` | — | جایگزینِ `days` برای بازه‌های کوتاه؛ اگه هر دو بیان، این برنده‌ست |
| `candles` | `24` | تعدادِ کندل، سقف 500 |

کندل‌ها از قدیم به جدیدن و OHLC واقعین (`open` اولین قیمتِ داخلِ بازه،
`close` آخرینش، `high`/`low` کف و سقفش) — تجمیعش داخلِ خودِ MongoDB انجام
می‌شه، نه با کشیدنِ همه‌ی نقطه‌ها داخلِ سرویس.

**کندلِ خالی حذف می‌شه، پُر نمی‌شه**: اگه توی یک بازه هیچ قیمتی ثبت نشده
باشه، اون کندل اصلاً نمیاد (برای همین `count` می‌تونه از `candles` کمتر
باشه) — به‌جای ساختنِ یک کندلِ صافِ جعلی. پس یک شکاف، شکاف می‌مونه.

خطا: `400` بدون `symbol` یا با عددِ منفی/بیش از سقف، `404` نمادِ ناشناخته،
`500` اگه MongoDB در دسترس نباشه.

> توجه: این تاریخچه از کندل‌های دقیقه‌ای ساخته می‌شه که روی هر تغییرِ
> واقعیِ قیمت به‌روز می‌شن (LAW-BASEPROG-CURRENCY-30: دقیقه‌ای 24 ساعت،
> ساعتی تا 30 روز، روزانه تا 400 روز؛ وضوح زیر دقیقه‌ای قول داده نمی‌شه). یعنی برای یک نمادِ تازه‌اضافه‌شده
> تا وقتی چند روز داده جمع نشه، بازه‌ی 7 روزه فقط همون چند کندلی که واقعاً
> داده دارن رو برمی‌گردونه.

## Endpoint های داخلی/ادمین (فقط NATS — روی HTTP وجود ندارن)

### `svc.v1.currency.latest`

همه‌ی قیمت‌های خام یا فقط کلیدهای درخواستی.

```json
// درخواست (اختیاری)
{"items": ["price_dollar_rl", "price_eur"]}
```

```json
// پاسخ
{
  "fetched_at": "2026-08-05T22:39:23+03:30",
  "count": 2,
  "quotes": {
    "price_dollar_rl": {
      "key": "price_dollar_rl", "price": 187995, "high": 189220,
      "low": 186680, "change": 4885, "change_pct": 2.6,
      "direction": "low", "updated_at": "2026-08-05 19:59:57",
      "currency": "IRT"
    }
  }
}
```

`currency` یکی از `"IRT"` (تومان — هر قیمتِ بازار ایران، از هر منبعی، همیشه
با همین واحد ذخیره می‌شه)، `"IRR"` (ریال)، `"USD"`، یا غایب (نامعلوم —
هیچ‌وقت حدس زده نمی‌شه). خودِ `Quote` دیگه فیلدِ `source` نداره — نسبِ
منبع فقط داخلِ سرویس نگه داشته می‌شه و روی هیچ خروجی‌ای سریالایز نمی‌شه.

### `svc.v1.currency.item`

```json
// درخواست
{"key": "price_dollar_rl"}
```

پاسخ: یک `Quote` (شکل بالا، بدون wrapper). خطا: `404` کلید ناشناخته،
`400` کلید غایب.

### `svc.v1.currency.history-raw`

تاریخچه‌ی یک **کلیدِ خام** (نه نماد)، با رکوردِ کاملِ هر تیک:

```json
// درخواست
{"key": "price_dollar_rl", "limit": 100}
```

```json
// پاسخ
{"key": "price_dollar_rl", "count": 1, "history": [
  {"key": "price_dollar_rl", "price": 187995, "high": 189220,
   "low": 186680, "change_pct": 2.6, "direction": "low",
   "updated_at": "2026-08-05 19:59:57", "recorded_at": "2026-08-05T20:00:01Z"}
]}
```

`limit` پیش‌فرض 100، سقف 1000.

### `svc.v1.currency.keys`

بدون درخواست → `{"count": N, "keys": [...]}` (همه‌ی کلیدهای خام هر نه
منبع — از جمله تا 5000 کلیدِ `coinmarketcap_*`، اگه اون منبع فعال باشه
— به‌علاوه‌ی کلیدهای مشتق‌شده مثلِ `*_usdadj` و `binance_<کد>_usd`،
بخشِ «نرخ‌های مشتق‌شده» بالا).

### `svc.v1.currency.providers`

فهرست منابع قیمت (رجیستری `config/currency-providers.yaml`) با وضعیت
سلامتِ زنده — جزئیات کامل در [PROVIDERS.md](../PROVIDERS.md).

```json
// درخواست (اختیاری)
{"id": "tgju"}
```

```json
// پاسخ
{"count": 3, "providers": [
  {"id": "tgju", "name": "TGJU", "kind": "poll", "enabled": true,
   "status": "healthy", "last_activity": "2026-09-10T17:53:44Z",
   "last_failure": "0001-01-01T00:00:00Z", "latency_ms": 2688,
   "success_count": 2, "error_count": 0}
]}
```

### `svc.v1.currency.quality`

وضعیت کیفیتِ دادهٔ یک کلید خام یا تمام منابعِ یک نماد — جزئیات کامل در
[DATA_QUALITY.md](../DATA_QUALITY.md).

```json
// درخواست
{"key": "price_dollar_rl"}
// یا
{"symbol": "bitcoin"}
```

```json
// پاسخ (کلید خام)
{"key": "price_dollar_rl", "quality": "", "quality_reason": "", "checked_at": "2026-09-10 16:59:57"}
```

## رویدادها (pub/sub، نه request-reply)

رویدادها هم همون دو سطح رو دارن:

| subject | سطح | payload |
|---|---|---|
| `currency.symbol.price_changed.v1` | **مصرف‌کننده** | نمادِ کانونیک، بدون هیچ ردی از منبع |
| `internal.currency.raw.updated` | داخلی | `map[string]Quote` با کلیدِ خام |
| `internal.currency.raw.quote.updated.v1` | داخلی | همون، داخل envelope نسخه‌دار |

اگه مصرف‌کننده‌ای، **فقط** اولی رو بگیر.

### `internal.currency.raw.updated` (داخلی)

```sh
nats subscribe internal.currency.raw.updated --server $NATS_URL
```

```go
nc.Subscribe("internal.currency.raw.updated", func(m *nats.Msg) {
    var changed map[string]currency.Quote
    json.Unmarshal(m.Data, &changed)
})
```

payload: `map[string]Quote` (کلید = کلید خام) — فقط قیمت‌های واقعاً
تغییرکرده، نه کل مجموعه. هر بار هر کدوم از منابع یک قیمت رو عوض کنه
منتشر می‌شه.

**چرا `internal.*`**: کلیدهای این payload پیشوندِ منبع دارن
(`tabdeal_trxirt`)، پس خودِ پیام می‌گه از کجا داده می‌گیریم. مصرف‌کننده‌ی
واقعی این رو نمی‌خونه — فقط ایجنت‌های خودِ همین سرویس
(`symbol-change-notifier`، `usdt-peg-adjuster`) و داشبوردِ ادمین.

### `internal.currency.raw.quote.updated.v1` (داخلی، نسخه‌دار)

همون داده، این‌بار داخل یک envelope با
`event_id`/`schema_version`/`occurred_at`. فیلدِ `source` که قبلاً داشت
حذف شده.

```json
{"event_id": "e09ad0051eae3c6cf5eb7e5d", "schema_version": 1,
 "occurred_at": "2026-09-10T17:58:18.362Z",
 "quotes": {"tabdeal_trxirt": {"key": "tabdeal_trxirt", "price": 79882, ...}}}
```

### `currency.symbol.price_changed.v1` (تنها رویدادِ مصرف‌کننده)

بر خلاف دو تای بالا، این یکی به‌ازای هر تیکِ خامِ هر منبع منتشر نمی‌شه —
یک ایجنتِ جداگانه (`symbol-change-notifier`) روی
`internal.currency.raw.updated`
ساب‌اسکرایب می‌کنه، به‌ازای هر رویداد قیمتِ ترکیبیِ نمادهای متأثرشده رو
دوباره حساب می‌کنه (دقیقاً همون محاسبه‌ای که `/symbol` انجام می‌ده)، و
فقط وقتی نتیجه با آخرین قیمتی که خودش قبلاً برای همون نماد منتشر کرده
فرق داشته باشه، یک رویداد منتشر می‌کنه. یعنی:

- **بدون افشای منبع** — فقط می‌گه نماد `usd` رفت بالا، نه اینکه کدوم
  منبع (tgju یا یک صرافی) باعثش شد.
- **بدون رویدادِ تکراری** — اگه قیمتِ ترکیبی واقعاً عوض نشده باشه (even
  اگه یک منبعِ خامش تیک خورده باشه)، هیچی منتشر نمی‌شه.
- **جهت صریح** — فیلد `direction` همیشه `"up"` یا `"down"`ـه، هیچ‌وقت
  خالی یا مساوی (اولین مشاهده‌ی هر نماد بعد از استارت، بی‌سروصدا baseline
  می‌شه، بدون رویداد).

```json
{"event_id": "...", "schema_version": 1, "occurred_at": "...",
 "symbol": "usd", "label": "دلار آمریکا", "price": 101000,
 "previous_price": 100000, "currency": "IRT", "direction": "up",
 "updated_at": "2026-09-12 10:05:00",
 "daily_min": 99500, "daily_max": 101200,
 "history": [
   {"time": "2026-09-05T10:00:00Z", "open": 99000, "high": 99800, "low": 98900, "close": 99500},
   {"time": "2026-09-05T13:26:00Z", "open": 99500, "high": 100200, "low": 99400, "close": 100000}
 ]}
```

`daily_min`/`daily_max` بازه‌ی نوسانِ واقعیِ **24 ساعتِ گذشته**ی همین نماده
(نه بازه‌ی لحظه‌ای بینِ منابعِ مختلف — اون یکی همون `min`/`max`ِ خروجیِ
`/symbol`ـه). این دو از MongoDB (`price_history`) محاسبه می‌شن، نه یک
store تحلیلیِ جدا — `symbol-change-notifier` قبل از هر publish یک
`Store.RecordSymbolPrice` (ثبتِ نقطه‌ی جدید) و یک `Store.DailyRange`
(تجمیعِ `$min`/`$max` روی آخرین 24 ساعت) صدا می‌زنه. اگه MongoDB در دسترس
نباشه یا هنوز داده‌ی کافی نباشه، این دو فیلد اصلاً توی JSON نمیان
(`omitempty`) — نه صفر، نه مقدارِ ساختگی.

`history` هم از همون منبع میاد: **7 روزِ گذشته، روزی 7 کندل (جمعاً 49
کندل)**، قدیم به جدید، دقیقاً همون شکلِ OHLCی که
`svc.v1.currency.history` برمی‌گردونه. یعنی مصرف‌کننده می‌تونه نمودارِ
یک‌هفته‌ای رو مستقیم از خودِ همین رویداد بکشه، بدون یک درخواستِ اضافه.

این پنجره ثابته و قابل تنظیم نیست (`eventHistoryDays` /
`eventHistoryCandlesPerDay`) — عمداً، تا همه‌ی مصرف‌کننده‌ها یک شکلِ
یکسان بگیرن و هیچ‌کدوم مجبور نباشه سرش مذاکره کنه. برای هر بازه/دقتِ
دیگه‌ای از `svc.v1.currency.history` استفاده کن.

مثلِ `daily_min`/`daily_max`، کندلِ خالی حذف می‌شه (نه پُر) و کلِ فیلد
وقتی MongoDB در دسترس نباشه یا هنوز نقطه‌ای ثبت نشده باشه غایب می‌مونه
(`omitempty`)، نه یک آرایه‌ی خالی. پس بلافاصله بعد از اضافه‌شدنِ یک نماد،
این آرایه کوتاهه و به‌مرور که داده جمع می‌شه پر می‌شه.

### `currency.provider.status_changed.v1`

فقط وقتی وضعیت سلامتِ یک منبع واقعاً عوض بشه منتشر می‌شه (نه heartbeat
در هر چک) — جزئیات در [PROVIDERS.md](../PROVIDERS.md).

```json
{"event_id": "...", "schema_version": 1, "source": "wallex", "occurred_at": "...",
 "provider": "wallex", "from": "healthy", "to": "offline"}
```

## کدهای خطا (روی NATS، در فیلد error استاندارد)

| کد | دلیل |
|---|---|
| `400` | JSON نامعتبر یا پارامتر ناقص |
| `404` | کلید/نماد پیدا نشد |
| `500` | خطای داخلی (Redis/Mongo در دسترس نیست) |

(کدهای `401`/`403`/`429` روی NATS عمومی هم با همان کلید و سهمیه برمی‌گردند.)

## متغیرهای env مرتبط

`NATS_URL` (پیش‌فرض `nats://127.0.0.1:4222`، این پروژه با `4422` docker
می‌کنه)، `REDIS_URL`، `MONGO_URL` — بقیه (`TGJU_URL`, `WALLEX_WS_URL`,
`TABDEAL_WS_URL`, `TABDEAL_SYMBOLS`, `BINANCE_WS_URL`, `BINANCE_SYMBOLS`,
`KRAKEN_WS_URL`, `KRAKEN_SYMBOLS`, `NOBITEX_WS_URL`, `NOBITEX_SYMBOLS`,
`BITPIN_API_URL`, `BITPIN_SYMBOLS`, `ALANCHAND_GOLD_URL`,
`ALANCHAND_INTERVAL`, `COINMARKETCAP_URL`, `COINMARKETCAP_API_KEY`
(الزامی برای فعال‌شدنِ این منبع، بدون پیش‌فرض)، `COINMARKETCAP_INTERVAL`,
`CURRENCY_PROVIDERS_CONFIG`,
`CURRENCY_HEALTH_STALE_MULTIPLIER`, `CURRENCY_HEALTH_OFFLINE_MULTIPLIER`,
`CURRENCY_QUALITY_JUMP_PCT`, `CURRENCY_QUALITY_FUTURE_SKEW`, ...) فقط
روی منبع داده/سلامت/کیفیت اثر می‌ذارن، نه روی NATS خودش. لیست کامل در
[../README.md](../README.md#سرویس-currency) و
[PROVIDERS.md](../PROVIDERS.md)/[DATA_QUALITY.md](../DATA_QUALITY.md).
