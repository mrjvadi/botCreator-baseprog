# راهنمای اتصال NATS — فهرست سرویس‌ها

این پوشه، برای هر سرویسِ پلتفرم، یک راهنمای مستقل و کامل برای **اتصال و
مصرف از طریق NATS** داره — subject ها، شکل دقیق درخواست/پاسخ هر
endpoint، رویدادها (pub/sub)، کدهای خطا، و متغیرهای env مرتبط. برای
HTTP و معماری کلی به [../API.md](../API.md) و [../README.md](../README.md) نگاه کن.

## قواعد مشترک همه‌ی سرویس‌ها

- **auth روی NATS** — HTTP gateway با هدر `X-API-Key` محافظت می‌شه و
  کلید مشتری فقط به شکل هش SHA-256 ذخیره می‌شه. اتصال NATS با
  `NATS_CREDS_FILE` هویت می‌گیره و subjectهای `admin.*` فقط وقتی
  `BASEPROG_ENABLE_ADMIN_NATS=1` و creds هر دو باشند subscribe می‌شوند؛
  روی باس بی‌هویت هیچ subject ادمینی باز نیست (LAW-NATS-03).
- **الگوی subject**: `svc.{version}.{service}.{endpoint}` —
  مثلاً `svc.v1.currency.latest`. همیشه request-reply (نه pub/sub) مگر
  رویدادها که زیر `events.{service}.updated` منتشر می‌شن.
- **بدنه‌ی درخواست**: همون JSON بدنه‌ی HTTP، با یک تفاوت مهم: روی HTTP
  GET، query-string خودکار به JSON تبدیل می‌شه (همه‌چیز رشته)؛ روی NATS
  query-string در کار نیست، پس مقادیر عددی/بولی باید با نوع درست
  فرستاده بشن (`{"limit":5}`، نه `{"limit":"5"}`).
- **پاسخ خطا**: همیشه `{"error": "..."}`. کدهای خطای مشترک:

  | کد | دلیل |
  |---|---|
  | `400` | JSON نامعتبر یا پارامتر ورودی ناقص |
  | `404` | کلید/شناسه/نماد پیدا نشد |
  | `500` | خطای داخلی (مثلاً Redis/Mongo/Elasticsearch در دسترس نیست) |

  (`401`/`429` مخصوص HTTP gatewayن؛ روی NATS هویت با creds و ACL سمت سرور است.)

- **مقیاس‌پذیری**: چند نمونه از یک سرویس (`ROLE=api`) که به یک NATS
  مشترک وصلن، خودکار پشت یک `queue group` (از `nats.go/micro`) بار رو
  بین خودشون پخش می‌کنن — نیازی به تنظیم اضافه نیست.
- **اتصال پایه** (همه‌ی مثال‌ها این رو فرض می‌کنن):

  ```sh
  export NATS_URL=nats://127.0.0.1:4422   # پورت docker-compose خودِ این پروژه، نه 4222 پیش‌فرض
  nats request svc.v1.<service>.<endpoint> '{...}' --server $NATS_URL
  ```

  ```go
  import "github.com/nats-io/nats.go"

  nc, err := nats.Connect("nats://127.0.0.1:4422", nats.Name("my-client"))
  if err != nil { /* NATS اختیاریه؛ سرویس‌ها بدونش هم روی HTTP کار می‌کنن */ }
  defer nc.Drain()

  resp, err := nc.Request("svc.v1.currency.latest", []byte(`{}`), 2*time.Second)
  ```

## سرویس‌ها

| سرویس | راهنما | منبع داده | ایجنت پس‌زمینه؟ | رویداد NATS |
|---|---|---|---|---|
| **currency** | [docs/currency.md](currency.md) | tgju + Alanchand (پول/طلای ایران) + Wallex/Tabdeal/Nobitex/Bitpin WS (کریپتوی ایران) + Binance/Kraken WS + CoinMarketCap (کریپتوی جهانی) | بله (۹ ایجنت) | `currency.symbol.price_changed.v1` (مصرف‌کننده) + `internal.currency.raw.*` (داخلی) |
| **cdn** | [docs/cdn.md](cdn.md) | آپلود مستقیم + کشِ pull-through از URL خارجی | **نه** (درخواست‌محور) | ندارد — به‌علاوه یک listener HTTP خامِ جدا برای آپلود/دانلودِ خودِ فایل (نه NATS) |
| **news** | [docs/news.md](news.md) | Google News/GDELT/RSS/... | بله | `events.news.updated` |
| **movies** | [docs/movies.md](movies.md) | TMDB | بله | `events.movies.updated` |
| **music** | [docs/music.md](music.md) | MusicBrainz + Cover Art Archive | بله | `events.music.updated` |
| **jokes** | [docs/jokes.md](jokes.md) | corpus محلی + JokeAPI + icanhazdadjoke | بله | `events.jokes.updated` |
| **fortune** | [docs/fortune.md](fortune.md) | Ganjoor (دیوان حافظ) | بله | `events.fortune.updated` |
| **weather** | [docs/weather.md](weather.md) | Open-Meteo | **نه** (درخواست‌محور) | ندارد |
| **dictionary** | [docs/dictionary.md](dictionary.md) | Wiktionary (MediaWiki) + dictionaryapi.dev | بله (اختیاری، فقط پیش‌گرم‌سازی) | `events.dictionary.updated` |
| **translation** | [docs/translation.md](translation.md) | LibreTranslate/Google/DeepL | **نه** (درخواست‌محور، بدون ذخیره) | **هیچ‌وقت** (طراحی حریم‌خصوصی) |

هر سرویس تازه که بعداً اضافه بشه، طبق همین الگو (`internal/services/<name>/`،
یک‌خط ثبت در `cmd/server/main.go`) خودکار روی `svc.v1.<name>.<endpoint>`
هم در دسترس می‌شه — جزئیاتش در [../README.md](../README.md#افزودن-سرویس-جدید).
