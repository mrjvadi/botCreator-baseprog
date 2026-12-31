# رجیستری منابع قیمت (Providers)

این سند رجیستری منابع سرویس `currency` رو توضیح می‌ده: چیه، چطور
ویرایش می‌شه، و سلامت هر منبع چطور محاسبه می‌شه. برای معماری کلیِ
pipeline به [ARCHITECTURE.md](ARCHITECTURE.md) نگاه کن.

## چرا یک رجیستریِ جدا

قبل از این، اسمِ هر منبع (`"tgju"`, `"wallex"`, `"tabdeal"`) فقط یک
رشته‌ی پراکنده بود — توی `SymbolSource.Source` (در
`config/currency-symbols.yaml`)، توی اسمِ فیلدهای Redis، و توی کدِ خودِ
هر ایجنت. هیچ جای واحدی نبود که بگه این منبع اصلاً وجود داره، فعاله یا
نه، یا الان سالمه یا نه. `config/currency-providers.yaml` +
`internal/services/currency/provider.go` این خلأ رو پر می‌کنن — بدون
اینکه چیزی از رفتار فعلی رو بشکنن.

## `config/currency-providers.yaml`

مثل `config/currency-symbols.yaml`: قابل ویرایش دستی، فقط با ری‌استارت
سرویس اعمال می‌شه (`CURRENCY_PROVIDERS_CONFIG`، پیش‌فرض همون مسیر).

```yaml
providers:
  - id: tgju
    name: TGJU
    kind: poll
    enabled: true
    poll_interval: 1m
  - id: wallex
    name: Wallex
    kind: websocket
    enabled: true
    reconnect_delay: 5s
```

| فیلد | معنی |
|---|---|
| `id` | همون رشته‌ای که `SymbolSource.source` در `currency-symbols.yaml` استفاده می‌کنه |
| `name` | اسم نمایشی |
| `kind` | `poll` یا `websocket` — تعیین می‌کنه کدوم آستانه‌ی سلامت اعمال بشه |
| `enabled` | `false` یعنی این منبع اصلاً راه‌اندازی نمی‌شه — **بدون تغییر کد یا build** |
| `poll_interval` | فقط `kind: poll` — مرجع برای محاسبه‌ی آستانه‌ی سلامت؛ فاصله‌ی واقعیِ fetch همچنان از `FETCH_INTERVAL` میاد |
| `reconnect_delay` | فقط `kind: websocket` — همون، برای `WS_RECONNECT_DELAY` |

عمداً همین چندتا فیلد — نه `rate_limits`، نه `capabilities`، نه یک
پیکربندی عمومی: چیزی که این سرویس واقعاً مصرفش کنه نداره، اضافه نشده.

اگه یک `SymbolSource` توی `currency-symbols.yaml` یک `source` داشته باشه که
توی این رجیستری نیست، یک هشدار غیرفاتال لاگ می‌شه (نه خطا) — منبع همچنان
کار می‌کنه، فقط توی `/providers` نشون داده نمی‌شه.

## غیرفعال کردن یک منبع

```yaml
  - id: wallex
    enabled: false
```

+ ری‌استارت سرویس = ایجنت Wallex اصلاً ساخته نمی‌شه (`service.go`'s
`New()`). داده‌ی قبلیِ Wallex توی Redis دست‌نخورده می‌مونه (فقط دیگه
به‌روز نمی‌شه)، و نمادهایی که سورسشون Wallex بود صرفاً یک منبع کمتر
دارن، نه خطا.

## سلامت (Health)

هر ایجنت، هر بار موفق یا ناموفق (fetch/dial/read/upsert)، یک رویداد به
`internal/services/currency/health.go` می‌فرسته. ذخیره‌سازی **روی Redis
با یک اسکریپت Lua اتمیک**‌ـه (نه در حافظه‌ی پروسه) — چون این پلتفرم از
جداکردن ایجنت‌ها (`ROLE=worker`) از سرویس‌دهیِ HTTP/NATS (`ROLE=api`)
پشتیبانی می‌کنه؛ حالتِ درون‌حافظه‌ای بینِ این دو پروسه دیده نمی‌شه، Redis
از قبل storeِ مشترکیه که هر دو نقش بهش دسترسی دارن. یک هش Redis به‌ازای
هر منبع (`currency:health:{id}`) با فیلدهای `success_count`،
`error_count`، `last_activity`، `last_failure`، `last_error`،
`latency_ms`.

وضعیت (`healthy`/`degraded`/`stale`/`offline`) هر بار که خونده می‌شه
(نه هر بار که نوشته می‌شه) از روی این فیلدها محاسبه می‌شه، نسبت به
فاصله‌ی خودِ همون منبع (`poll_interval`/`reconnect_delay`):

| وضعیت | شرط |
|---|---|
| `healthy` | فعالیت اخیر (≤ فاصله × `CURRENCY_HEALTH_STALE_MULTIPLIER`، پیش‌فرض ۳) و بدون شکستِ جدیدتر از آخرین موفقیت |
| `degraded` | همون بازه، ولی یک شکست بعد از آخرین موفقیت ثبت شده |
| `stale` | فعالیت قدیمی‌تره (≤ فاصله × `CURRENCY_HEALTH_OFFLINE_MULTIPLIER`، پیش‌فرض ۱۰) |
| `offline` | هیچ‌وقت فعالیتی ثبت نشده، یا خیلی قدیمیه |

منبعی که توی رجیستری نیست (یا فاصله‌اش صفره) به‌جای همیشه-offline بودن
از `CURRENCY_HEALTH_DEFAULT_INTERVAL` (پیش‌فرض `1m`) استفاده می‌کنه.

### اندپوینت `providers`

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/providers"
curl -H "X-API-Key: <your-api-key>" -d '{"id":"tgju"}' "localhost:8080/v1/currency/providers"
```

جزئیات درخواست/پاسخ کامل در [API.md](API.md#getpost-v1currencyproviders).

### `currency.provider.status_changed.v1`

فقط وقتی وضعیت واقعاً عوض بشه منتشر می‌شه — نه یک heartbeat دوره‌ای.
جزئیات payload در [docs/currency.md](docs/currency.md).

## اولویت منبع (`aggregate: priority`)

نمادها می‌تونن به‌جای `average`/`max`/`min`، `aggregate: priority`
داشته باشن — به‌جای ترکیب همه‌ی منابع، اولین منبعِ **فعال و سالم** رو
(به ترتیبِ همون لیستِ `sources` در YAML — بدون فیلد اولویتِ جدا، تا از
لیست جدا نیفته) انتخاب می‌کنه؛ اگه هیچ‌کدوم سالم نبودن، به اولین منبعی
که اصلاً داده داره برمی‌گرده (همون رفتار سه حالت دیگه) — یک قطعیِ کاملِ
سلامت هیچ‌وقت یک جواب کار می‌کرد رو به ۴۰۴ تبدیل نمی‌کنه.
