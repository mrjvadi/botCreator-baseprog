# مرجع API

این سند تمام endpoint های HTTP و NATS پلتفرم رو مستند می‌کنه — قرارداد
درخواست/پاسخ، کدهای خطا، و رویدادها. برای معماری کلی و راه‌اندازی محلی به
[README.md](README.md) نگاه کن؛ این‌جا فقط قرارداد API‌ـه.

## فهرست

- [احراز هویت و محدودیت نرخ](#احراز-هویت-و-محدودیت-نرخ)
- [قرارداد کلی](#قرارداد-کلی)
- [کدهای خطا](#کدهای-خطا)
- [سرویس currency](#سرویس-currency)
- [سرویس news](#سرویس-news)
- [سرویس movies](#سرویس-movies)
- [سرویس music](#سرویس-music)
- [سرویس jokes](#سرویس-jokes)
- [سرویس fortune](#سرویس-fortune)
- [سرویس weather](#سرویس-weather)
- [سرویس dictionary](#سرویس-dictionary)
- [سرویس translation](#سرویس-translation)
- [سرویس chart](#سرویس-chart)
- [رویدادهای NATS (push)](#رویدادهای-nats-push)

## احراز هویت و محدودیت نرخ

هر endpoint‌ی HTTP به‌جز `GET /healthz` نیاز به هدر `X-API-Key` داره:

```sh
curl -H "X-API-Key: <کلید شما>" "http://localhost:8080/v1/currency/latest"
```

| کلید نداری یا نامعتبره | `401 Unauthorized` |
|---|---|
| از سقف پلن رد شدی | `429 Too Many Requests` + هدر `Retry-After: 60` |

سقف درخواست در دقیقه بر اساس پلنِ کلید: `free` = 30، `pro` = 600. اگه
Redis در دسترس نباشه، auth همچنان اجرا می‌شه ولی rate limit غیرفعال
می‌شه (fail-open) — یک قطعی Redis نباید ترافیک واقعی رو مسدود کنه.

**NATS هویت per-service و ACL سمت سرور دارد** (LAW-BASEPROG-INTERNAL-12) — اتصال بی‌هویت ممنوع، هر درخواست svc.v1 envelope امضاشده هویت دارای یال می‌خواهد؛ مصرف‌کننده نام‌برده روی endpoint عمومی علاوه بر امضا همان کلید API و scope و سهمیه و ترافیک HTTP را دارد و endpoint داخلی و admin فقط delegation امضاشده پنل با scope برابر subject را.

## قرارداد کلی

- **HTTP**: هر endpoint روی `/{version}/{service}/{endpoint}` سرو می‌شه
  (مثلاً `/v1/currency/latest`). درخواست‌های `GET` می‌تونن پارامتر رو با
  query string بفرستن (`?key=x`) — این‌ها به یک شیء JSON تخت تبدیل می‌شن
  قبل از رسیدن به handler، پس نتیجه‌ش با فرستادن همون JSON در بدنه یکیه.
  درخواست‌های `POST` می‌تونن مستقیم JSON در بدنه بفرستن.
- **NATS**: همون endpoint روی subject شکل `svc.{version}.{service}.{endpoint}`
  در دسترسه (مثلاً `svc.v1.currency.latest`) — با request-reply. بدنه‌ی
  درخواست همون JSON‌ـه؛ اینجا query-string در کار نیست، پس مقادیر باید با
  نوع درست (عدد به‌جای رشته‌ی عدد) فرستاده بشن.
- پاسخ موفق همیشه `Content-Type: application/json` هست.
- تمام زمان‌ها به فرمت `"2006-01-02 15:04:05"` (یا `RFC3339` برای
  `fetched_at`) هستن.

## استفاده مشترک همه پروژه‌ها

baseprog برای همه پروژه‌های مالک است، نه فقط یک پروژه. نیاز مشترک
(مثل قیمت‌ها و نرخ TON) یک بار همین‌جا اضافه می‌شود و هر پروژه‌ای که
به آن نیاز دارد همان قرارداد را صدا می‌زند؛ هیچ پروژه‌ای fetcher یا
مسیر قیمت/نرخ خودش را دوباره نمی‌سازد و کپی نمی‌کند. فقط قانون تجاری
خود پروژه (مثل قیمت‌های خودش و تبدیل واحدش) داخل همان پروژه می‌ماند.

مثال نرخ TON: هر پروژه مستقیم روی NATS این را می‌پرسد:

```text
svc.v1.currency.symbol   {"symbol":"gram","currency":"IRT"}
```

پاسخ `price` (تومان برای 1 TON)، `currency` و `updated_at` دارد.
مصرف‌کننده‌ای که با نرخ پول می‌گیرد باید تازگی `updated_at` را خودش
چک کند و با نرخ کهنه یا بدون پاسخ، fail-closed بماند؛ نرخ حدسی یا
hard-coded ممنوع است.

## گزارش ترافیک دانلود و آپلود به پروژه درخواست‌کننده

baseprog ترافیک دانلود و آپلود سرویس‌هایش را جدا جدا حساب می‌کند و به
پروژه‌ای که درخواست داده گزارش می‌دهد تا از موجودی مشترک ترافیک حساب
مشتری همان پروژه کم شود (در CreatorBot: قانون LAW-TRAFFIC-01). مصرف هر
ربات و هر سرویس جدا دیده می‌شود، ولی هر بایت فقط یک بار شمرده می‌شود:
ترافیکی که baseprog گزارش کرده را ربات دوباره نمی‌شمارد.

قرارداد گزارش روی NATS، به سمت پروژه درخواست‌کننده:

```text
svc.v1.creator.traffic.report
{
  "report_id": "baseprog:<instance>:<service>:<seq>",
  "instance": "<instance id پروژه درخواست‌کننده>",
  "source": "baseprog",
  "service": "<نام سرویس baseprog>",
  "download_bytes": 0,
  "upload_bytes": 0,
  "occurred_at": "RFC3339"
}
```

- `report_id` برای هر گزارش یکتا و پایدار است؛ ارسال دوباره همان گزارش
  دوباره از موجودی کم نمی‌کند.
- حساب مشتری از روی `instance` سمت پروژه پیدا می‌شود؛ baseprog حساب یا
  موجودی مشتری را نمی‌شناسد و نمی‌فرستد.
- دانلود و آپلود جدا گزارش می‌شوند و جمعشان از موجودی مشترک حساب کم
  می‌شود.
- وضعیت ساخت: این قرارداد هماهنگ شده است؛ سنجش دانلود/آپلود در هر
  سرویس baseprog و صدا زدن این گزارش هنوز باید سمت baseprog ساخته شود.

## کدهای خطا

پاسخ خطا همیشه این شکلیه:

```json
{"error": "توضیح خطا"}
```

| HTTP | NATS error code | دلیل |
|---|---|---|
| `400` | `400` | JSON نامعتبر یا پارامتر ورودی ناقص |
| `401` | — (فقط HTTP) | کلید API غایب/نامعتبر |
| `404` | `404` | کلید/شناسه/نماد پیدا نشد |
| `429` | — (فقط HTTP) | از سقف نرخ رد شدی |
| `500` | `500` | خطای داخلی (مثلاً Redis/Mongo در دسترس نیست) |

---

## سرویس currency

قیمت دلار، طلا، سکه، و چند رمزارز مرجع — از سه منبع (tgju، Wallex،
Tabdeal) که روی یک cache مشترک (Redis) می‌نویسن. جزئیات معماری در
[README.md](README.md#سرویس-currency).

### `GET/POST /v1/currency/latest`

همه‌ی قیمت‌ها یا فقط کلیدهای درخواستی رو برمی‌گردونه.

**درخواست** (اختیاری):

```json
{"items": ["price_dollar_rl", "price_eur"]}
```

یا معادل رشته‌ای (برای query string):

```json
{"items": "price_dollar_rl,price_eur"}
```

بدون `items`، همه‌ی کلیدهای موجود برمی‌گردن.

`currency` هم اختیاریه (مثلاً `{"items": "price_dollar_rl", "currency": "USD"}`)
و روی **همه‌ی** quoteهای پاسخ اعمال می‌شه: هر کدوم که واحد پولش با اطمینان
معلوم باشه، زنده به `currency` (یا وقتی ندی، `CURRENCY_DEFAULT_CURRENCY`،
پیش‌فرض `IRT` — دقیقاً مثل `/item` و `/symbol`) تبدیل می‌شه؛ quoteای که واحدش
معلوم نیست دست‌نخورده برمی‌گرده. این تبدیل best-effort‌ـه: اگه نرخ یکی از
هزاران کلید موقتاً در دسترس نباشه، فقط همون یکی تبدیل‌نشده می‌مونه، کل
درخواست خطا نمی‌ده (برخلاف `/item` که تک‌کلیدیه و خطای تبدیل رو مستقیم
برمی‌گردونه).

**پاسخ** `200`:

```json
{
  "fetched_at": "2026-08-05T22:39:23+03:30",
  "count": 2,
  "quotes": {
    "price_dollar_rl": {
      "key": "price_dollar_rl",
      "price": 187995,
      "high": 189220,
      "low": 186680,
      "change": 4885,
      "change_pct": 2.6,
      "direction": "low",
      "updated_at": "2026-08-05 19:59:57",
      "currency": "IRT",
      "source": "tgju"
    }
  }
}
```

`direction` یکی از `"high"`, `"low"`, یا غایب (بدون تغییر جهت‌دار) هست.
منابع WebSocket (Wallex/Tabdeal) `high`/`low` رو پر نمی‌کنن (صفر می‌مونه)
— محدودیت داده‌ی خودِ اون feed هاست، نه باگ.

`source` می‌گه این quote از کدوم منبع اومده (`"tgju"`, `"wallex"`، یا
`"tabdeal"`) — جزئیات در [PROVIDERS.md](PROVIDERS.md). دو فیلدِ اضافیِ
دیگه هم روی هر `Quote`ای هست ولی `omitempty`ان و فقط وقتی مشکلی باشه
ظاهر می‌شن: `quality` (`"warning"` یا `"invalid"`) و `quality_reason` —
جزئیات کامل در [DATA_QUALITY.md](DATA_QUALITY.md).

`currency` واحد پول قیمته که quote توش برگشته — پیش‌فرض `IRT` (طبق بالا)، یا
هر واحدی که خواسته باشی، یا غایب اگه واحد اصلی اون کلید با اطمینان معلوم
نبوده باشه (هیچ‌وقت حدس زده نمی‌شه). جزئیات کامل در
[README.md](README.md#واحد-پول-هر-قیمت-currency-روی-quote).

مثال:

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/latest?items=price_dollar_rl,price_eur"
```

```sh
nats request svc.v1.currency.latest '{"items":"price_dollar_rl,price_eur"}'
```

### `GET/POST /v1/currency/item`

یک قیمت با کلید خام (نه نماد — برای اون [`/symbol`](#getpost-v1currencysymbol) رو ببین).

**درخواست**:

```json
{"key": "price_dollar_rl"}
```

`currency` اختیاریه — اگه بدی، قیمت زنده به اون واحد تبدیل می‌شه (مثلاً
`{"key": "price_dollar_rl", "currency": "USD"}`) با استفاده از نرخ ارز
زنده‌ی خود پلتفرم. اگه ندی، پیش‌فرض `CURRENCY_DEFAULT_CURRENCY`ـه (پیش‌فرضِ
خودِ اون هم `IRT`، دقیقاً مثل `/symbol`) — یعنی بدون `currency` هم قیمت
تبدیل‌شده برمی‌گرده، نه خام. فقط وقتی واحد اصلیِ کلید با اطمینان معلوم
نباشه (`currency` غایب توی پاسخ خام) تبدیلی انجام نمی‌شه، چون حدس‌زدنِ واحد
اصلی مجاز نیست.

**پاسخ** `200`: یک شیء `Quote` (همون شکل بالا، بدون wrapper) — `price` و
`currency` به واحد نهایی (خواسته‌شده یا پیش‌فرض) هستن.

**خطا**: `404` اگه کلید وجود نداشته باشه؛ `400` اگه `key` غایب باشه یا
`currency` خواسته‌شده (یا پیش‌فرض) قابل تشخیص نباشه (هیچ نمادی برای استخراج
نرخ تبدیلش نباشه).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/item?key=price_dollar_rl"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/item?key=price_dollar_rl&currency=IRT"
```

### `GET/POST /v1/currency/history`

تغییرات ثبت‌شده‌ی یک کلید خام را از MongoDB، از جدید به قدیم، برمی‌گرداند.
فقط تغییر واقعی قیمت در تاریخچه ثبت می‌شود؛ تکرار همان قیمت رکورد جدید نمی‌سازد.

**درخواست**:

```json
{"key": "price_dollar_rl", "limit": 100}
```

`limit` اختیاری است، مقدار پیش‌فرض 100 و سقف آن 1000 است.

**پاسخ** `200`:

```json
{
  "key": "price_dollar_rl",
  "count": 1,
  "history": [
    {
      "key": "price_dollar_rl",
      "price": 187995,
      "high": 189220,
      "low": 186680,
      "change_pct": 2.6,
      "direction": "low",
      "updated_at": "2026-08-05 19:59:57",
      "recorded_at": "2026-08-05T20:00:01Z"
    }
  ]
}
```

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/history?key=price_dollar_rl&limit=20"
nats request svc.v1.currency.history '{"key":"price_dollar_rl","limit":20}'
```

اگه MongoDB موقع راه‌اندازی در دسترس نباشه، ذخیره و خواندن تاریخچه غیرفعال
می‌شه و این endpoint خطای `500` برمی‌گردونه؛ endpointهای آخرین قیمت همچنان
از Redis عادی کار می‌کنن.

### `GET/POST /v1/currency/keys`

فهرست همه‌ی کلیدهای خامِ موجود (از هر سه منبع، با پیشوند خودشون —
`wallex_*`, `tabdeal_*`, یا بدون پیشوند برای tgju).

**درخواست**: ندارد.

**پاسخ** `200`:

```json
{"count": 970, "keys": ["price_dollar_rl", "wallex_btctmn", "..."]}
```

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/keys"
```

### `GET/POST /v1/currency/symbols`

فهرست نمادهای کاتالوگ (اسم منابع افشا نمی‌شه — فقط تعدادشون).

**درخواست**: ندارد.

**پاسخ** `200`:

```json
{
  "count": 178,
  "symbols": [
    {"symbol": "bitcoin", "label": "بیت‌کوین", "source_count": 3},
    {"symbol": "USD", "label": "دلار آمریکا", "source_count": 1}
  ]
}
```

### `GET/POST /v1/currency/symbol`

قیمتِ ترکیبی و تمیزِ یک نماد — بدون افشای این‌که از کدوم منبع اومده. واحد
پول این نماد **ثابت نیست**: هر منبعی که با واحد دیگه‌ای قیمت می‌ده (مثلاً
tgju به دلار، صرافی‌ها به تومان) اول با نرخ ارز زنده‌ی خودِ پلتفرم به واحد
درخواستی تبدیل می‌شه، بعد همه با هم ترکیب می‌شن (توضیح کامل در
[README.md](README.md#نمادها-یک-قیمت-تمیز-به-هر-واحدی-که-بخوای)).

**درخواست**:

```json
{"symbol": "bitcoin"}
```

`currency` اختیاریه (مثلاً `"USD"`, `"CNY"`, `"IRT"`, `"IRR"`) — اگه ندی، از
`default_currency` نماد (اگه در `config/currency-symbols.yaml` تعریف شده
باشه) یا در نهایت `CURRENCY_DEFAULT_CURRENCY` (پیش‌فرض `IRT`) استفاده می‌شه.
به‌جای `currency` می‌شه `country` هم داد (کد دوحرفیِ ISO، مثل `"TR"`) — به
واحد پولِ همون کشور تبدیل می‌شه (جدول ثابت در `country_currency.go`)؛
`currency` اگه با هم بیان، اولویت داره. کد کشورِ ناشناخته خطای bad request
می‌ده، نه یک واحدِ حدسی. همین دو پارامتر روی `item`/`latest` هم هست.

**پاسخ** `200`:

```json
{
  "symbol": "bitcoin",
  "label": "بیت‌کوین",
  "price": 12140588045.5,
  "currency": "IRT",
  "sample_size": 2,
  "updated_at": "2026-08-05 19:00:00",
  "min": 12057040133,
  "max": 12219675000,
  "median": 12074782086,
  "deviation": 68123456.7
}
```

`currency` واحد پولیه که ترکیب توش محاسبه شده — همون چیزی که درخواست شده
(یا پیش‌فرض تعیین‌شده در بالا). `sample_size` تعداد منابعی‌ست که واقعاً
تبدیل و ترکیب شدن (منبعی که هنوز داده نداره یا واحدش قابل تبدیل نیست
حساب نمی‌شه). نحوه‌ی ترکیب (میانگین، بیشینه، کمینه، یا `priority` — اولین
منبعِ فعال و سالم، طبق [PROVIDERS.md](PROVIDERS.md)) بعد از تبدیل واحد
انجام می‌شه، طبق `aggregate` تعریف‌شده برای اون نماد. `min`/`max`/`median`/
`deviation` پراکندگیِ بینِ منابعِ (از قبل تبدیل‌شده به `currency`) رو نشون
می‌دن — مستقل از اینکه `aggregate` کدوم روش رو برای `price` انتخاب کرده.

**خطا**: `404` اگه نماد در کاتالوگ نباشه یا هنوز هیچ داده‌ای براش نیومده
باشه؛ `400` اگه `currency` خواسته‌شده قابل تشخیص نباشه (این هیچوقت به‌جای
حدس زدن به یکی دیگه تبدیل نمی‌شه).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbol?symbol=bitcoin"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbol?symbol=bitcoin&currency=USD"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbol?symbol=bitcoin&currency=CNY"
```

178 نماد موجوده — تقریباً همه‌ی طلا/سکه/ارزهای tgju به‌علاوه 6 نماد کریپتوی
چندمنبعی (`bitcoin`, `ethereum`, `tether`, `tron`, `paxg`, `ounce`). فهرست کامل رو با
[`/symbols`](#getpost-v1currencysymbols) بگیر؛ جزئیات و منبع داده در
[README.md](README.md#نمادها-یک-قیمت-تمیز-به-هر-واحدی-که-بخوای).

### `GET/POST /v1/currency/providers`

فهرست منابعِ قیمت (رجیستری `config/currency-providers.yaml`) با وضعیتِ
سلامتِ زنده‌شون (`healthy`/`degraded`/`stale`/`offline`) — جزئیات کامل در
[PROVIDERS.md](PROVIDERS.md).

**درخواست** (اختیاری): `{}` برای همه، یا `{"id": "tgju"}` برای یکی.

**پاسخ** `200`:

```json
{
  "count": 3,
  "providers": [
    {
      "id": "tgju",
      "name": "TGJU",
      "kind": "poll",
      "enabled": true,
      "status": "healthy",
      "last_activity": "2026-09-10T17:53:44Z",
      "last_failure": "0001-01-01T00:00:00Z",
      "last_error": "",
      "latency_ms": 2688,
      "success_count": 1440,
      "error_count": 2
    }
  ]
}
```

**خطا**: `404` اگه `id` خواسته‌شده در رجیستری نباشه؛ `400` اگه JSON نامعتبر باشه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/providers"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/providers?id=wallex"
```

### `GET/POST /v1/currency/quality`

وضعیتِ کیفیتِ دادهٔ یک کلیدِ خام، یا تفکیکِ per-source برای یک نماد —
جزئیات کامل قوانین در [DATA_QUALITY.md](DATA_QUALITY.md).

**درخواست**: `{"key": "price_dollar_rl"}` یا `{"symbol": "bitcoin"}`.

**پاسخ** `200` (کلید خام):

```json
{"key": "price_dollar_rl", "quality": "", "quality_reason": "", "checked_at": "2026-09-10 16:59:57"}
```

**پاسخ** `200` (نماد):

```json
{
  "symbol": "bitcoin",
  "sources": [
    {"source": "tgju", "key": "crypto-bitcoin", "quality": ""},
    {"source": "wallex", "key": "wallex_btctmn", "quality": "invalid", "quality_reason": "no_data"}
  ]
}
```

`quality` یکی از `""` (بدون مشکل)، `"warning"`، یا `"invalid"`ه.
**خطا**: `404` کلید/نماد ناشناخته؛ `400` نه `key` نه `symbol` داده نشده.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/quality?key=price_dollar_rl"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/quality?symbol=bitcoin"
```

---

## سرویس news

آرشیو محلی خبرهای کشف‌شده از Google News، GDELT، RSSهای رسمی و providerهای
اختیاری. discovery در agent پس‌زمینه انجام می‌شود؛ endpointهای خواندن هیچ
درخواست خارجی اجرا نمی‌کنند. جزئیات policy در [README.md](README.md#سرویس-news).

### `GET/POST /v1/news/latest`

جدیدترین مقاله‌ها.

**درخواست** (اختیاری):

```json
{"limit": 5, "language": "en", "country": "US", "publisher": "Example", "has_content": true}
```

بدون `limit`، حداکثر 100 تا برمی‌گرده. پاسخ تا 10 ثانیه در Redis کش می‌شه.

**پاسخ** `200`:

```json
{
  "count": 1,
  "articles": [
    {
      "id": "<sha256-canonical-url>",
      "title": "Example headline",
      "url": "https://publisher.example/story",
      "source": "google-us-en",
      "publisher": "Example Publisher",
      "country": "US",
      "language": "en",
      "summary": "Short persisted summary",
      "extraction_status": "extracted",
      "published_at": "2026-08-05 18:52:54"
    }
  ]
}
```

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/latest?limit=5"
```

```sh
nats request svc.v1.news.latest '{"limit":5}'
```

### `GET/POST /v1/news/search`

جست‌وجوی local Mongo text index روی عنوان، ناشر، خلاصه و متن استخراج‌شده.
فیلترها: `q`، `language`، `country`، `publisher`، `status`، `from`، `to`،
`has_content`، `limit` و `skip`. `limit` حداکثر 200 است. پاسخ همان ساختار
summary در `latest` را دارد و متن کامل را برنمی‌گرداند.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/search?q=economy&language=en&has_content=true"
nats request svc.v1.news.search '{"q":"economy","language":"en","has_content":true}'
```

### `GET/POST /v1/news/item`

یک مقاله با شناسه.

**درخواست**:

```json
{"id": "<sha256-canonical-url>"}
```

**پاسخ** `200`: سند کامل Article شامل `content_text`، `content_html`،
`canonical_url`، وضعیت استخراج و metadata تصویر GridFS. باینری تصویر در این
نسخه از API stream نمی‌شود و `image.id` شناسه پایدار GridFS است.

**خطا**: `404` اگه شناسه وجود نداشته باشه؛ `400` اگه `id` غایب باشه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/item?id=49187256"
```

---

## رویدادهای NATS (push)

به‌جای poll کردن مداوم، می‌تونی مشترک تغییرات بشی — فقط قلم‌های واقعاً
تغییرکرده منتشر می‌شن، نه کل مجموعه:

| Subject | Payload | کِی منتشر می‌شه |
|---|---|---|
| `currency.symbol.price_changed.v1` | تغییر قیمت نماد کانونیک با سن قیمت | هر بار قیمت نماد کانونیک عوض بشه؛ جریان خام provider فقط داخلی است (`internal.currency.raw.*`) و مصرف‌کننده به آن دسترسی ندارد |
| `events.news.updated` | `map[string]ArticleSummary` (کلید = شناسه‌ی مقاله؛ بدون متن/HTML کامل) | هر بار مقاله‌ی جدید یا تغییریافته پیدا بشه |
| `events.movies.updated` | `map[int64]MovieSummary` (بدون overview/credits کامل) | هر چرخه TMDB که metadata یا وضعیت لیست تغییر کند |
| `events.music.updated` | `map[string]ReleaseSummary` (کلید = MBID release؛ بدون لیست کامل track) | هر چرخه MusicBrainz که release‌ای جدید/تغییریافته پیدا شود |
| `events.jokes.updated` | `map[string]Joke` (کلید = شناسه‌ی محتوایی SHA-256) | هر چرخه sync که جوک جدید/تغییریافته‌ی پذیرفته‌شده پیدا شود |
| `events.fortune.updated` | `map[string]Fortune` (کلید = شناسه‌ی غزل) | هر چرخه sync که محتوای دیوان واقعاً تغییر کند — نه انتخاب‌های `hafez`/`daily` کاربر |
| `events.dictionary.updated` | `map[string]Entry` (کلید = `source:language:word:pos`) | هر چرخه sync یا هر `lookup`/`related` درخواست‌محورِ تازه که محتوای معناییِ یک entry واقعاً تغییر کند |

```sh
nats subscribe currency.symbol.price_changed.v1
nats subscribe events.news.updated
nats subscribe events.movies.updated
nats subscribe events.music.updated
nats subscribe events.jokes.updated
nats subscribe events.fortune.updated
nats subscribe events.dictionary.updated
```

```go
sub, _ := nc.Subscribe("currency.symbol.price_changed.v1", func(m *nats.Msg) {
    var changed map[string]currency.Quote
    json.Unmarshal(m.Data, &changed)
})
```

## سرویس movies

کاتالوگ metadata فیلم با ingestion پس‌زمینه از TMDB. endpointهای خواندن و
جست‌وجو فقط MongoDB/Redis محلی را می‌خوانند و در زمان قطعی TMDB نیز کار می‌کنند.
`poster_url` و `backdrop_url` لینک provider هستند و باینری mirror نمی‌شود.
این محصول از TMDB API استفاده می‌کند اما توسط TMDB تأیید یا گواهی نشده است.

### endpointهای `latest`، `upcoming` و `trending`

درخواست اختیاری: `limit` (حداکثر 200)، `skip`، `language` و `region`؛ برای
`latest` همچنین `q`، `genre`، `person` و `year` قابل استفاده‌اند. `upcoming`
و `trending` پرچم local متناظر را فیلتر می‌کنند.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/movies/trending?region=US&limit=10"
nats request svc.v1.movies.upcoming '{"region":"US","limit":10}'
```

پاسخ summary شامل شناسه TMDB، عنوان‌ها، تاریخ انتشار، امتیازها، path/URL
تصویر، locale/region و source timestamp است؛ `overview` و credits در list
برنمی‌گردند.

### `GET/POST /v1/movies/search`

جست‌وجوی local text index روی title، original title، نام cast/crew و genre.
فیلترهای `q`، `language`، `region`، `genre`، `person`، `year` و pagination را
می‌پذیرد. این handler هرگز TMDB search API را صدا نمی‌زند.

### `GET/POST /v1/movies/item`

درخواست `{"id": 550}` و پاسخ full movie شامل overview، `genres_json` و
`credits_json`، وضعیت‌ها و attribution. شناسه نامعتبر `400` و فیلم ناشناخته
`404` است.

### `GET/POST /v1/movies/changes`

تاریخچه خلاصه تغییرات ingestion را با `limit`/`skip` برمی‌گرداند.

رویداد `events.movies.updated`، `map[int64]MovieSummary` است و overview/credits
کامل را منتشر نمی‌کند. TMDB token هرگز در پاسخ، event، فایل catalog یا log
نمی‌آید.

## سرویس music

کاتالوگ metadata موسیقی (release/track/artist) با ingestion پس‌زمینه از
MusicBrainz Web Service v2 و متادیتای کاور از Cover Art Archive. شناسه‌ها
MBID (UUID) استاندارد MusicBrainz هستند. تمام endpointهای خواندن و جست‌وجو
فقط MongoDB/Redis محلی را می‌خوانند و در زمان قطعی/کندی MusicBrainz هم کار
می‌کنند — هیچ handler‌ای در مسیر درخواست کاربر به provider خارجی وصل
نمی‌شود. هیچ صدا، متن ترانه یا باینری تصویر کاور ذخیره/پخش نمی‌شود؛ فقط
URL متادیتای کاور از Cover Art Archive نگه‌داری می‌شود.

> این محصول از MusicBrainz و Cover Art Archive استفاده می‌کند اما توسط
> آن‌ها تأیید یا گواهی نشده است.

### endpointهای `latest` و `search`

درخواست اختیاری: `q`/`title`/`album` (متن آزاد روی text index محلی)،
`artist`، `label`، `isrc`، `country` (کد دو‌حرفی)، `language`، `from`/`to`
(تاریخ `YYYY-MM-DD`/`YYYY-MM`/`YYYY`)، `limit` (حداکثر 200) و `skip`.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/music/latest?country=US&limit=10"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/music/search?artist=Fixture&isrc=USFX10000001"
nats request svc.v1.music.latest '{"country":"US","limit":10}'
```

پاسخ `{"count": N, "releases": [ReleaseSummary...]}` است — شامل عنوان،
هنرمندان، تاریخ، کشور، زبان، لیبل، URL کاور و source؛ لیست کامل track و
artist-credit خام در summary نمی‌آید.

### `GET/POST /v1/music/release`

درخواست `{"id": "<mbid>"}` و پاسخ `{"release": Release, "tracks": [Recording...]}`
شامل release کامل (از‌جمله لیست شناسه‌ی trackها) و رکورد کامل هر track. MBID
نامعتبر `400` و release ناشناخته `404` است.

### `GET/POST /v1/music/recording`

درخواست `{"id": "<mbid>"}` و پاسخ رکورد کامل Recording (عنوان، مدت،
ISRCها، هنرمندان، آلبوم). MBID نامعتبر `400` و recording ناشناخته `404`
است.

### `GET/POST /v1/music/artist`

درخواست `{"id": "<mbid>"}` و پاسخ رکورد کامل Artist (نام، sort-name، کشور،
نوع). MBID نامعتبر `400` و artist ناشناخته `404` است.

### `GET/POST /v1/music/changes`

تاریخچه خلاصه تغییرات ingestion (`ReleaseSummary` هر تغییر) را با
`limit`/`skip` برمی‌گرداند.

رویداد `events.music.updated`، `map[string]ReleaseSummary` (کلید = MBID) است
و فقط release‌های واقعاً تغییریافته‌ی هر چرخه را منتشر می‌کند — نه کل
مجموعه، و نه لیست کامل track. ingestion با نرخ مؤدبانه‌ی MusicBrainz (پیش‌فرض
1 درخواست بر ثانیه) و User-Agent توصیفی الزامی اجرا می‌شود و کاملاً افزایشی
(incremental) است، نه یک آینه‌ی کامل و لحظه‌ای کل کاتالوگ جهانی.

---

## سرویس jokes

جوک‌های چندزبانه (فارسی/انگلیسی) با مدیریت محتوا، شناسه‌ی پایدار (SHA-256
روی محتوای نرمال‌شده) و attribution منبع. یک corpus محلی فارسی
(`data/jokes/fa.json`، مجوز/provenance مشخص) به‌علاوه دو provider اختیاری
انگلیسی (JokeAPI، icanhazdadjoke) در agent پس‌زمینه sync می‌شوند و روی
شناسه‌ی محتوایی دیدوپ می‌کنند — همون جوک از دو provider یا دو چرخه‌ی
متفاوت یک رکورد می‌شه، نه تکراری. جزئیات معماری در
[README.md](README.md#سرویس-jokes).

> **نکته**: بر خلاف بقیه‌ی سرویس‌ها، `search` این سرویس روی Elasticsearch
> اجرا می‌شه (نه Mongo محلی) — منبع اصلی رکورد کامل هر جوک همچنان
> MongoDB‌ـه، ولی جست‌وجوی متنی از موتور Elasticsearch (تحلیل‌گر `persian`
> برای فارسی) می‌خونه. اگه Elasticsearch در دسترس نباشه، فقط `search` خطا
> می‌ده؛ `random`/`item`/`categories` که فقط Mongo می‌خونن دست‌نخورده کار
> می‌کنن.

محتوای ناامن (`safe:false`) پیش‌فرض قابل دسترس نیست — نه در `random`/
`search`/`categories`، نه با شناسه‌ی مستقیم در `item` — مگر
`JOKES_ALLOW_UNSAFE=true` صراحتاً تنظیم و در همون درخواست `safe:false`
خواسته بشه.

### `GET/POST /v1/jokes/random`

**درخواست** (همه اختیاری): `{"language":"en","category":"pun","safe":true,"count":3}`.
`language` نبود، پیش‌فرض `JOKES_DEFAULT_LANGUAGE` می‌شه؛ `count` سقفش 10 است
(پیش‌فرض 1).

**پاسخ** `200`: `{"count": N, "jokes": [Joke, ...]}`.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/random?language=en&count=3"
nats request svc.v1.jokes.random '{"language":"fa","count":1}'
```

### `GET/POST /v1/jokes/search`

**درخواست**: `{"q":"chicken","language":"en","category":"pun","safe":true,"limit":20,"skip":0}`
— همه‌ی فیلدها اختیاری؛ `q` متن آزاد روی Elasticsearch است (بدون آن، همه‌ی
نتایج مطابق بقیه‌ی فیلترها برمی‌گردن). `limit` سقفش 200 است.

**پاسخ** `200`: `{"count": N, "jokes": [Joke, ...]}`.

**خطا**: `400` اگه `limit`/`skip` منفی باشن؛ `500` اگه Elasticsearch در
دسترس نباشه یا خطای غیرمنتظره بده.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/search?q=chicken&language=en"
```

### `GET/POST /v1/jokes/item`

**درخواست**: `{"id": "<content-id>"}`.

**پاسخ** `200`: شیء `Joke` کامل (همون شکلی که در `random`/`search` می‌آد).

**خطا**: `400` اگه `id` غایب باشه؛ `404` اگه شناسه وجود نداشته باشه یا
(بدون `JOKES_ALLOW_UNSAFE=true`) روی یک جوک ناامن اشاره کنه — عمداً همون
خطای «پیدا نشد» است، نه یک خطای دسترسی جدا، تا وجود جوک ناامن هم لو نره.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/item?id=<content-id>"
```

### `GET/POST /v1/jokes/categories`

**درخواست** (اختیاری): `{"safe": true}` — همون معنای `safe` در `random`/`search`.

**پاسخ** `200`: `{"count": N, "categories": ["pun", "programming", ...]}`.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/categories"
```

### شکل `Joke`

```json
{
  "id": "a1b2c3...",
  "text": "Why do programmers prefer dark mode? Because light attracts bugs.",
  "language": "en",
  "category": "programming",
  "safe": true,
  "source": "icanhazdadjoke",
  "license": "CC BY 4.0",
  "updated_at": "2026-09-08T12:00:00Z"
}
```

جوک‌های دوبخشی (`setup`/`delivery`) به‌جای `text`، همین دو فیلد رو دارن؛
`text` و `setup`/`delivery` با `omitempty` هستن، هیچ‌وقت هر دو با هم نمی‌آن.

`random`/`search` به مدت کوتاهی (10 ثانیه، با هر ترکیب فیلتر در کلید کش)
در Redis کش می‌شن.

---

## سرویس fortune

فال حافظ — قابلیتی فرهنگی/سرگرمی، نه پیش‌بینی قطعی. کل دیوان حافظ از
Ganjoor یک‌بار sync و در MongoDB نگه داشته می‌شه؛ هر چهار endpoint فقط
Mongo/Redis محلی رو می‌خونن. جزئیات معماری در
[README.md](README.md#سرویس-fortune).

> هر پاسخِ حاویِ فال (`hafez`/`daily`/`item`) یک `disclaimer` ثابت داره —
> صرفاً جنبه‌ی فرهنگی/سرگرمی داره، نه توصیه‌ی پزشکی/مالی/حقوقی. حذف
> نمی‌شه.

### `GET/POST /v1/fortune/hafez`

یک غزل کاملاً تصادفی (بدون seed، بدون ذخیره/انتشار انتخاب).

**درخواست**: ندارد.

**پاسخ** `200`: شیء `Fortune` با `method:"random"`.

**خطا**: `404` اگه corpus هنوز خالیه (sync اولیه هنوز تموم نشده).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/hafez"
```

### `GET/POST /v1/fortune/daily`

برای یک جفت (`seed`، تاریخ تقویمِ تهران) همیشه همون غزل رو برمی‌گردونه.

**درخواست** (اختیاری): `{"seed": "my-anon-id"}` — `seed` حداکثر 128
کاراکتر؛ خالی/غایب هم معتبره (فال روزانه‌ی مشترک/عمومی).

**پاسخ** `200`: شیء `Fortune` با `method:"daily"` و `date` (تاریخ تقویم
تهران که این انتخاب روش حساب شده).

**خطا**: `400` اگه `seed` بیش از حد بلند یا JSON نامعتبر باشه؛ `404` اگه
corpus هنوز خالیه.

```sh
curl -H "X-API-Key: <your-api-key>" -d '{"seed":"my-anon-id"}' "localhost:8080/v1/fortune/daily"
nats request svc.v1.fortune.daily '{"seed":"my-anon-id"}'
```

### `GET/POST /v1/fortune/item`

یک غزل مشخص با شناسه.

**درخواست**: `{"id": "ganjoor-1"}`.

**پاسخ** `200`: شیء `Fortune` کامل (بدون `method`/`date` — فقط
`hafez`/`daily` این‌ها رو پر می‌کنن).

**خطا**: `400` اگه `id` غایب باشه؛ `404` اگه شناسه وجود نداشته باشه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/item?id=ganjoor-1"
```

### `GET/POST /v1/fortune/about`

اطلاعات ثابت: منبع، مجوز، تعداد غزل‌ها، روش‌های انتخاب، و دلیل نبودِ
تفسیر (`interpretation_note`).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/about"
```

### شکل `Fortune`

```json
{
  "id": "ganjoor-1",
  "poem_id": 1,
  "order": 1,
  "title": "الا یا ایها الساقی",
  "verses": ["الا یا ایها الساقی ادر کأسا و ناولها", "..."],
  "source": "ganjoor",
  "source_url": "https://ganjoor.net/hafez/ghazal/sh1",
  "license": "public domain",
  "disclaimer": "این فال حافظ صرفاً جنبهٔ فرهنگی و سرگرمی دارد؛ ...",
  "method": "random",
  "selected_at": "2026-09-09T10:00:00Z"
}
```

`interpretation` هیچ‌وقت پر نیست — Ganjoor فیلد تفسیر داره ولی مجوزش
روشن نیست، پس عمداً نادیده گرفته می‌شه (نه حذف بی‌مجوز، نه ذخیره‌ی
بی‌مجوز). `method`/`date`/`selected_at` فقط توی `hafez`/`daily` پر
می‌شن، نه `item`.

---

## سرویس weather

بدون ایجنت پس‌زمینه — هر endpoint مستقیم از Open-Meteo (رایگان، بدون
کلید) می‌خونه، فقط پاسخ کوتاه در Redis کش می‌شه. جزئیات معماری در
[README.md](README.md#سرویس-weather).

> `current`/`forecast`/`air-quality` همه یک `disclaimer` ثابت دارن: این
> داده‌ی پیش‌بینی/مدل Open-Meteo‌ست، نه رصد گواهی‌شده، و برای تصمیمات
> اضطراری/هوانوردی/دریایی مناسب نیست.

### `GET/POST /v1/weather/geocode`

**درخواست**: `{"name": "Tehran", "count": 10, "language": "en"}` — فقط
`name` اجباریه؛ `count` سقفش 50، `language` کد دو‌حرفی (پیش‌فرض `en`).

**پاسخ** `200`: `{"count": N, "locations": [Location, ...]}`.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/geocode?name=Tehran"
```

### `GET/POST /v1/weather/current`

**درخواست**: `{"lat": 35.7, "lon": 51.4}` یا `{"location_id": 112931}`
(از `geocode`) — دقیقاً یکی از این دو. واحدهای اختیاری:
`temperature_unit` (`celsius`|`fahrenheit`)، `wind_speed_unit`
(`kmh`|`mph`|`ms`|`kn`)، `precipitation_unit` (`mm`|`inch`)، `timezone`.

**پاسخ** `200`: `{"latitude","longitude","timezone","utc_offset_seconds","units","current":CurrentConditions,"disclaimer"}`.

**خطا**: `400` اگه نه `lat`/`lon` نه `location_id` داده بشه (یا هر دو با
هم)، مختصات خارج از بازه، یا واحد نامعتبر.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/current?lat=35.7&lon=51.4"
nats request svc.v1.weather.current '{"lat":35.7,"lon":51.4}'
```

### `GET/POST /v1/weather/forecast`

**درخواست**: مثل `current` به‌علاوه `days` (پیش‌فرض 7، سقف 16 — محدودیت
خودِ Open-Meteo)، `hourly`/`daily` (فهرست فیلدهای دلخواه، رشته‌ی
کاما-جدا از یک allow-list ثابت — فیلد ناشناخته `400` می‌ده).

**پاسخ** `200`: `{"latitude","longitude","timezone","utc_offset_seconds","units","days","hourly":HourlyForecast,"daily":DailyForecast,"disclaimer"}`
— `hourly`/`daily` هر کدوم آرایه‌های موازی هستن (اندیس مشترک `time`)،
فقط فیلدهای واقعاً درخواستی پر می‌شن.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/forecast?lat=35.7&lon=51.4&days=5"
```

### `GET/POST /v1/weather/air-quality`

فقط وقتی `WEATHER_ENABLE_AIR_QUALITY=true` باشه ثبت می‌شه — در غیر این
صورت این مسیر اصلاً وجود نداره (نه یک پاسخ غیرفعال).

**درخواست**: مثل `current` (`lat`/`lon` یا `location_id`).

**پاسخ** `200`: کیفیت هوای لحظه‌ای (شاخص‌های استاندارد + `disclaimer`).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/air-quality?lat=35.7&lon=51.4"
```

### کش

| Endpoint | TTL |
|---|---|
| `geocode` | 24 ساعت |
| `current` | 5 دقیقه |
| `forecast` | 15 دقیقه |

کلید کش شامل مختصات، واحدها، `timezone`، و (برای `forecast`) فیلدهای
درخواستی است. اگه Redis در دسترس نباشه، کش fail-open می‌شه — هر درخواست
مستقیم و تازه از Open-Meteo جواب می‌گیره، فقط کندتر؛ رفتار عادی نمی‌شکنه.

---

## سرویس dictionary

معنای واژه، چندزبانه — تعریف، مثال، تلفظ، واژه‌های مرتبط؛ نه ترجمه. منبع
اصلی MediaWiki REST API خودِ Wiktionary (`en.wiktionary.org`) است که هر
واژه رو در بلوک‌های جدا به‌ازای زبان برمی‌گردونه؛ فقط بلوکی که دقیقاً با
زبانِ درخواستی یکی باشه پذیرفته می‌شه — زبان بدون بلوک متناظر یعنی «پیدا
نشد»، هیچ‌وقت جایگزینی بی‌صدا با زبان دیگه. dictionaryapi.dev fallback
اختیاریِ فقط-انگلیسیه. جزئیات معماری در
[README.md](README.md#سرویس-dictionary).

> **sanitization**: تعریف/مثال‌ها از HTML واقعیِ Wiktionary میان و با
> `sanitizePlainText` پردازش می‌شن — این تابع فقط متنِ گره‌های متنیِ HTML
> رو نگه می‌داره و هر element (شامل `<script>`/`<style>` با کل محتواشون) رو
> کامل حذف می‌کنه، نه escape برای نمایش؛ یعنی هیچ تگ/attributeـی
> (`onerror=`, `javascript:`, ...) برای دورزدن یک مصرف‌کننده‌ی
> دست‌کم‌گرفته‌شده باقی نمی‌مونه.

### `GET/POST /v1/dictionary/lookup`

**درخواست**: `{"word": "cat", "language": "en", "provider": "mediawiki"}`
— `word`/`language` اجباری، `provider` اختیاری (`mediawiki` یا
`dictionaryapi`؛ نبودش یعنی هر provider پیکربندی‌شده به ترتیب امتحان
می‌شه). `word` حداکثر 64 کاراکتر، با NFC یونیکد نرمال می‌شه (فرم‌های
ترکیبی/غیرترکیبیِ فارسی/عربی به یک کلید می‌رسن). `language` باید یکی از
کدهای `languages` باشه.

**پاسخ** `200`: `{"word","language","count","entries":[Entry, ...]}` — هر
`Entry` یک حسِ معنایی (part of speech) از یک منبعه.

**خطا**: `400` اگه `word`/`language` غایب یا نامعتبر باشن، یا `provider`
ناشناخته باشه؛ `404` اگه هیچ منبعی برای این واژه/زبان چیزی نداشته باشه —
هیچ‌وقت حدس از یک زبان/معنای دیگه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/lookup" -d '{"word":"cat","language":"en"}'
nats request svc.v1.dictionary.lookup '{"word":"cat","language":"en"}'
```

### `GET/POST /v1/dictionary/related`

**درخواست**: مثل `lookup` (`word`/`language`/`provider`).

**پاسخ** `200`: `{"word","language","related":[...]}` — واژه‌های مرتبط
(مترادف/متضاد، هر جا منبع داشته باشه) از همه‌ی حس‌های واژه، دیدوپ‌شده.

**خطا**: `400` مثل `lookup`؛ `404` فقط وقتی خودِ واژه هیچ entryـی نداره —
واژه‌ی پیداشده بدون related، لیست خالی برمی‌گردونه، نه خطا.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/related" -d '{"word":"cat","language":"en"}'
```

### `GET/POST /v1/dictionary/search`

**درخواست**: `{"q": "cat", "limit": 10, "skip": 0}` — `q` اجباری، روی
action رسمی `list=search` خودِ MediaWiki (نه scraping صفحه)؛ `limit` سقفش
50، `skip` برای صفحه‌بندی (از `sroffset` خودِ MediaWiki). فقط عنوان واژه‌ها
رو برمی‌گردونه، نه تعریف کامل.

**پاسخ** `200`: `{"query","count","limit","skip","words":[...]}`.

**خطا**: `400` اگه `q` غایب باشه، `limit`/`skip` منفی باشن، یا provider
`mediawiki` غیرفعال باشه (`DICTIONARY_PROVIDERS`).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/search?q=cat&limit=10"
```

### `GET/POST /v1/dictionary/languages`

**پاسخ** `200`: `{"count","languages":[{"code","name"}, ...]}` — دقیقاً
همون مجموعه‌ای که `lookup`/`related` قبول می‌کنن (`DICTIONARY_LANGUAGES`).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/languages"
```

### شکل `Entry`

```json
{
  "id": "mediawiki:en:cat:noun",
  "word": "cat",
  "language": "en",
  "part_of_speech": "noun",
  "definitions": ["A mammal of the family Felidae."],
  "examples": ["civet cat"],
  "pronunciations": [{"text": "/kæt/", "audio": "https://..."}],
  "related": ["feline"],
  "source": "mediawiki",
  "source_url": "https://en.wiktionary.org/wiki/cat",
  "license": "CC BY-SA 4.0",
  "attribution": "Wiktionary contributors, https://en.wiktionary.org/wiki/cat (CC BY-SA 4.0)",
  "updated_at": "2026-09-08T12:00:00Z"
}
```

`pronunciations`/`examples`/`related`/`part_of_speech` با `omitempty`ـن.

### کش

پاسخ‌های موفق `lookup`/`related`/`search` به مدت کوتاهی (30 ثانیه) در
Redis کش می‌شن — کلید کش شامل نوع endpoint، زبان، واژه/query، و provider
است، پس یک `lookup` هیچ‌وقت با یک `related` یا یک provider دیگه قاطی
نمی‌شه. اگه Redis در دسترس نباشه، fail-open می‌شه — هر درخواست مستقیم و
تازه از provider جواب می‌گیره.

---

## سرویس translation

ترجمه‌ی متن، با حریم‌خصوصی به‌عنوان اصل طراحی. جزئیات کامل در
[README.md](README.md#سرویس-translation).

> بدون تنظیم صریح `TRANSLATION_LIBRETRANSLATE_URL` (یا کلید یک provider
> دیگه)، هیچ provider ای فعال نیست و `translate`/`detect` خطا می‌دن —
> این سرویس عمداً به یک instance عمومیِ حساب‌نشده پیش‌فرض نمی‌ره.
> هیچ‌جا متن درخواست/پاسخ لاگ یا (بدون override صریح) کش نمی‌شه.

### `GET/POST /v1/translation/translate`

**درخواست**: دقیقاً یکی از `text` یا `texts`:

```json
{"text": "Hello", "source": "en", "target": "fa"}
```

```json
{"texts": ["Hello", "Goodbye"], "target": "fa"}
```

`source` اختیاریه (خالی/`auto` یعنی provider خودش تشخیص بده)، `target`
اجباریه (BCP-47، و اگه `TRANSLATION_TARGET_ALLOWLIST` تنظیم شده باشه
باید داخلش باشه).

**پاسخ** `200` (حالت تکی):

```json
{
  "translated_text": "سلام",
  "source_language": "en",
  "target_language": "fa",
  "provider": "libretranslate",
  "request_id": "a1b2c3..."
}
```

حالت دسته‌ای همین شکل رو با `translated_texts` (آرایه) به‌جای
`translated_text` برمی‌گردونه. وقتی `source` خالی/`auto` بوده،
`detected_language`/`confidence` هم پر می‌شن.

**خطا**: `400` اگه نه `text` نه `texts` (یا هردو)، متن خالی، UTF-8
نامعتبر، تعداد قطعه بیش از `TRANSLATION_MAX_SEGMENTS`، حجم کل بیش از
`TRANSLATION_MAX_INPUT_BYTES`، `target` نامعتبر یا خارج از allowlist.
خطای provider هیچ‌وقت بدنه‌ی خام provider رو echo نمی‌کنه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/translate" -d '{"text":"Hello","source":"en","target":"fa"}'
nats request svc.v1.translation.translate '{"text":"Hello","target":"fa"}'
```

### `GET/POST /v1/translation/detect`

**درخواست**: `{"text": "Bonjour"}`.

**پاسخ** `200`: `{"language","confidence","provider","request_id"}`.

**خطا**: `400` اگه `text` خالی باشه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/detect" -d '{"text":"Bonjour"}'
```

### `GET/POST /v1/translation/languages`

فهرست زبان‌های پشتیبانی‌شده‌ی provider فعلی — metadata عمومی، نه متن
کاربر؛ با `TRANSLATION_LANGUAGES_TTL` در حافظه کش می‌شه (نه Redis).

**درخواست**: ندارد.

**پاسخ** `200`: `{"provider","languages":[{"code","name"},...]}`.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/languages"
```

این سرویس هیچ‌وقت رویدادی روی NATS منتشر نمی‌کنه — هیچ عملیات
پس‌زمینه‌ای نداره، و انتشار یعنی متن کاربر جایی سوار روی pub/sub بشه.

## سرویس chart

تصویر نمودار قیمت برای یک نماد، به‌صورت PNG میزبانی‌شده روی CDN همین
پلتفرم. مصرف‌کننده فقط نماد رو می‌فرسته و یک لینک دائمی می‌گیره — نه
قیمت می‌فرسته و نه خودش چیزی رندر می‌کنه.

قیمت‌ها کارِ خودِ این سرویسه: به `currency.symbol.price_changed.v1` گوش
می‌ده (که خودش هفت روز کندل OHLC همراه داره) و هر نمادی که هنوز روی این
جریان نیومده باشه رو مستقیم از `svc.v1.currency.symbol` و
`svc.v1.currency.history` می‌پرسه.

سه رفتاری که این سرویس رو از یک «رندرِ درخواستی» جدا می‌کنه:

- **کش یک‌دقیقه‌ای** (`chart.cache_ttl`). تا وقتی از آخرین رندر کمتر از
  این گذشته باشه، همون لینک قبلی بدون هیچ رندری برمی‌گرده. یک دقیقه‌ست نه
  15 ثانیه چون هر رندر URL تازه می‌سازه و تلگرام پیش‌نمایشِ لینکِ ندیده رو
  به‌موقع واکشی نمی‌کنه.
- **گرم نگه‌داشتن پرطرفدارها**. هر درخواست یک hit حساب می‌شه و agentِ
  `chart-refresher` هر `chart.refresh_interval` پرتقاضاترین
  `chart.hot_set_size` نماد رو دوباره بررسی می‌کنه. اگر قیمت تکون
  نخورده باشه **چیزی رندر و آپلود نمی‌شه** — فقط تاریخ کش تازه می‌شه؛
  این تنها دلیلیه که رفرشِ هر 15 ثانیه روی کل مجموعه ارزون درمیاد.
  رتبه‌بندی با گذشت زمان افت می‌کنه، پس «محبوبیت» یعنی تقاضای همین حالا،
  نه مجموع درخواست‌ها از زمان بالا آمدن پروسه.
- **اولویت**. درخواستِ یک نمادِ کش‌نشده از کل صفِ پس‌زمینه جلو می‌زنه و
  تماس دقیقاً بعد از همون یک رندر برمی‌گرده، نه بعد از هر چه گرم‌کردنی
  که اتفاقی در صف بوده.

هر بار که تصویر واقعاً عوض بشه رویداد `chart.image.updated.v1` منتشر
می‌شه و فایل قبلی **بعد از پنج دقیقه** از CDN حذف می‌شه (مگر
`chart.retain_on_replace`). این پنج دقیقه عمدیه: لینکی که همین الان
تحویل داده شده ممکنه هنوز fetch نشده باشه — تلگرام وقتی fetch می‌کنه که
کاربر نتیجه رو انتخاب کنه — پس لینکِ قدیمی تا مدتی بعد از جایگزین شدنش
هنوز کار می‌کنه.

### `GET/POST /v1/chart/get`

**درخواست**: `{"symbol": "usd"}` — `symbol` اجباری، بزرگی/کوچکیِ حروف
مهم نیست.

**پاسخ** `200`:

```json
{
  "symbol": "usd",
  "url": "https://cdn.ir404.site/f/<id>/usd-<ts>.png",
  "file_id": "<id>",
  "width": 800,
  "height": 450,
  "price": 98000,
  "currency": "IRT",
  "rendered_at": "2026-09-18T10:00:00Z",
  "cached": true
}
```

`price`/`currency` همون عددی‌ان که تصویر از روش کشیده شده — مصرف‌کننده‌ای
که می‌خواد قیمت رو کنار تصویر چاپ کنه به تماس دوم نیاز نداره.
`cached=false` یعنی همین حالا رندر شد.

**خطا**: `400` اگه `symbol` غایب باشه؛ `404` اگه نمادی با این نام قیمتی
نداشته باشه. اگر رندرِ تازه شکست بخوره ولی تصویر قبلی موجود باشه، همون
تصویر (با `cached=true`) برمی‌گرده — نموداری چند ثانیه قدیمی جوابِ به‌مراتب
بهتری از خطاست.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/chart/get" -d '{"symbol":"usd"}'
nats request svc.v1.chart.get '{"symbol":"usd"}'
```

### endpointهای داخلی (فقط NATS)

`svc.v1.chart.stats` وضعیت کش رو به‌ترتیب پرتقاضاترین برمی‌گردونه
(hot set دقیقاً `hot_set_size` سطر اولشه) و `svc.v1.chart.invalidate`
(`{"symbol":"usd"}`) کشِ یک نماد رو می‌ندازه و فایلش رو از CDN حذف
می‌کنه. مثل بقیه‌ی endpointهای `Internal`، هیچ مسیر HTTP ندارن.

### رویداد `chart.image.updated.v1`

فقط وقتی منتشر می‌شه که تصویر **واقعاً** عوض شده باشه — دریافتش همیشه
یعنی نمودار و قیمتِ تازه‌ای هست، نه «بررسی کردیم و چیزی نبود».

```json
{
  "event_id": "...", "schema_version": 1, "occurred_at": "...",
  "symbol": "usd", "label": "دلار آمریکا",
  "url": "https://cdn.ir404.site/f/<id>/usd-<ts>.png", "file_id": "<id>",
  "width": 800, "height": 450,
  "price": 98000, "previous_price": 97000, "currency": "IRT",
  "replaced_file_id": "<id قبلی>"
}
```

`replaced_file_id` فایلی رو نام می‌بره که همین رندر جایگزینش کرد. اون فایل
پنج دقیقه‌ی دیگه حذف می‌شه، نه همین حالا — پس مصرف‌کننده‌ای که لینک قبلی رو
نگه داشته هم فرصت داره و هم از همین‌جا می‌فهمه که باید URL جدید رو بگیره.

## موج 1 APIهای تازه (toolkit و validation و links و صف telegram)

ساخته‌شده محلی در 2027-01-01 و مستقرنشده (LAW-BASEPROG-API-06 و API-07 و API-08 و API-16). هویت و مالکیت فقط از کلید API است؛ سهمیه واحد روزانه هر سرویس جدا و fail-closed است و خطای آن `quota_exceeded` با 429 یا `quota_unavailable` با 503 است. مسیرهای حساس scope دقیق می‌خواهند: `validation/risk` و `links/create` و `links/disable` و `telegram/bot-register` و `telegram/send`.

| سرویس | endpointها (HTTP `/v1/...` و NATS `svc.v1...`) | قرارداد خلاصه |
|---|---|---|
| toolkit | `validate` و `calendar` و `normalize` و `number-words` | اعتبارسنجی آفلاین کد ملی و شبا و کارت و موبایل و کد پستی با `identity_verified: false`؛ تبدیل شمسی و میلادی و تعطیلات ثابت خورشیدی جدول خودمان و قمری و اوقات `unavailable_official_table_missing`؛ نرمال‌سازی فارسی و عدد به حروف |
| validation | `risk` و `appeal` و `appeal-status` | امتیاز 0 تا 100 با دلیل و تصمیم `allow` یا `review` یا `challenge` و `single_signal_block: false`؛ داده خام ذخیره نمی‌شود؛ اعتراض با `appeal_id` و وضعیت |
| links | `create` و `list` و `get` و `disable` و `stats` و `qr` و `report` و عمومی `GET /r/<code>` | مقصد فقط https امن؛ بدون دامنه پیکربندی‌شده `short_url: null` با دلیل؛ آمار تجمیعی روزانه؛ گزارش تخلف و قطع خودکار در آستانه؛ QR پویا SVG روی لینک کوتاه |
| telegram | `bot-register` و `bot-list` و `bot-delete` و `send` و `status` و `cancel` و `usage` | توکن بات فقط write-only و مهرشده؛ `send` با `idempotency_key` اجباری و اولویت `transactional` و `normal` و `broadcast` و `paid_broadcast` زیر سقف ستاره روزانه؛ وضعیت job با `job_id` |
