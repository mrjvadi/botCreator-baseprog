# سرویس news — راهنمای اتصال NATS

آرشیو محلی خبر از Google News/GDELT/RSS/providerهای اختیاری. discovery
در agent پس‌زمینه انجام می‌شه؛ هیچ endpoint‌ی وسط درخواست کاربر بیرون
نمی‌ره. جزئیات HTTP/معماری در [../API.md](../API.md#سرویس-news) و
[../README.md](../README.md#سرویس-news).

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.news.latest '{"limit":5}' --server $NATS_URL
```

```go
resp, _ := nc.Request("svc.v1.news.latest", []byte(`{"limit":5}`), 2*time.Second)
```

با هویت باس و کلید API، الگوی subject `svc.v1.news.{endpoint}` — همون قوانین کلی
(نگاه کن به [docs/currency.md](currency.md#اتصال)).

## Endpoint ها

### `svc.v1.news.latest`

```json
// درخواست (اختیاری)
{"limit": 5, "language": "en", "country": "US", "publisher": "Example", "has_content": true}
```

بدون `limit`، حداکثر ۱۰۰ تا. پاسخ ۱۰ ثانیه در Redis کش می‌شه.

```json
// پاسخ
{"count": 1, "articles": [
  {"id": "<sha256-canonical-url>", "title": "Example headline",
   "url": "https://publisher.example/story", "source": "google-us-en",
   "publisher": "Example Publisher", "country": "US", "language": "en",
   "summary": "Short persisted summary", "extraction_status": "extracted",
   "published_at": "2026-08-05 18:52:54"}
]}
```

### `svc.v1.news.search`

جست‌وجوی local Mongo text index روی عنوان/ناشر/خلاصه/متن استخراج‌شده.

```json
// درخواست
{"q": "economy", "language": "en", "has_content": true, "limit": 20, "skip": 0}
```

فیلترهای بیشتر: `country`, `publisher`, `status`, `from`, `to`. `limit`
سقفش ۲۰۰. پاسخ همون شکل summary در `latest` است (متن کامل نمی‌آد).

### `svc.v1.news.item`

```json
// درخواست
{"id": "<sha256-canonical-url>"}
```

پاسخ: سند کامل `Article` شامل `content_text`, `content_html`,
`canonical_url`, وضعیت استخراج، و metadata تصویر GridFS (`image.id` —
باینری تصویر از این API stream نمی‌شه). خطا: `404` شناسه‌ی ناشناخته،
`400` شناسه‌ی غایب.

## رویدادها

```sh
nats subscribe events.news.updated --server $NATS_URL
```

payload: `map[string]ArticleSummary` (کلید = شناسه‌ی مقاله، بدون
متن/HTML کامل) — هر بار مقاله‌ی جدید/تغییریافته پیدا بشه.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | JSON نامعتبر یا `id` غایب |
| `404` | مقاله‌ی ناشناخته |
| `500` | خطای داخلی |

## متغیرهای env مرتبط

`NEWS_PROVIDERS`, `NEWS_FEEDS_FILE`, `NEWS_FETCH_INTERVAL`,
`NEWS_CYCLE_TIMEOUT`, `NEWS_MAX_ITEMS_PER_FEED`,
`NEWS_FETCH_CONCURRENCY`, `NEWS_HOST_DELAY`, `NEWS_HTTP_TIMEOUT`,
`NEWS_USER_AGENT`, و کلیدهای اختیاری provider
(`GUARDIAN_API_KEY`, `NEWSAPI_API_KEY`, `EVENT_REGISTRY_API_KEY`) —
هیچ‌کدوم روی خودِ NATS اثر نمی‌ذارن، فقط منبع داده رو کنترل می‌کنن.
`REDIS_URL`/`MONGO_URL` مثل همیشه لازمن. لیست کامل در
[../README.md](../README.md#سرویس-news).
