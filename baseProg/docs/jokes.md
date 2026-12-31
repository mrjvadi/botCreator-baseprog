# سرویس jokes — راهنمای اتصال NATS

جوک چندزبانه (فارسی/انگلیسی) با مدیریت محتوا، شناسه‌ی پایدار (SHA-256
روی محتوای نرمال‌شده)، attribution منبع. corpus محلی فارسی +
JokeAPI/icanhazdadjoke اختیاری. جزئیات HTTP در
[../API.md](../API.md#سرویس-jokes).

> **نکته‌ی مهم**: بر خلاف بقیه‌ی سرویس‌ها، `search` این سرویس روی
> **Elasticsearch** اجرا می‌شه (index `jokes`، آنالایزر `persian`)، نه
> Mongo. Mongo همچنان منبع اصلی/کامل رکورد برای `random`/`item`/
> `categories` است. اگه Elasticsearch در دسترس نباشه، فقط `search` خطا
> می‌ده؛ بقیه دست‌نخورده کار می‌کنن.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.jokes.random '{"language":"fa","count":1}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.jokes.{endpoint}`.

## Endpoint ها

### `svc.v1.jokes.random`

```json
// درخواست (همه اختیاری)
{"language": "en", "category": "pun", "safe": true, "count": 3}
```

`language` نبود → پیش‌فرض `JOKES_DEFAULT_LANGUAGE`؛ `count` سقفش ۱۰
(پیش‌فرض ۱).

```json
// پاسخ
{"count": N, "jokes": [Joke, ...]}
```

### `svc.v1.jokes.search`

```json
// درخواست
{"q": "chicken", "language": "en", "category": "pun", "safe": true, "limit": 20, "skip": 0}
```

همه‌ی فیلدها اختیاری؛ `q` متن آزاد روی Elasticsearch. `limit` سقفش ۲۰۰.
خطا: `400` `limit`/`skip` منفی؛ `500` Elasticsearch در دسترس نیست.

### `svc.v1.jokes.item`

```json
// درخواست
{"id": "<content-id>"}
```

پاسخ: یک `Joke` کامل. خطا: `400` `id` غایب؛ `404` شناسه‌ی ناشناخته یا
(بدون `JOKES_ALLOW_UNSAFE=true`) جوک ناامن — عمداً همون خطای «پیدا
نشد»، نه یک خطای دسترسی جدا.

### `svc.v1.jokes.categories`

```json
// درخواست (اختیاری)
{"safe": true}
```

پاسخ: `{"count": N, "categories": [...]}`.

### شکل `Joke`

```json
{
  "id": "a1b2c3...", "text": "Why do programmers prefer dark mode? Because light attracts bugs.",
  "language": "en", "category": "programming", "safe": true,
  "source": "icanhazdadjoke", "license": "CC BY 4.0",
  "updated_at": "2026-09-08T12:00:00Z"
}
```

جوک دوبخشی به‌جای `text`، `setup`/`delivery` داره.

## رویدادها

```sh
nats subscribe events.jokes.updated --server $NATS_URL
```

payload: `map[string]Joke` (کلید = شناسه‌ی محتوایی SHA-256) — هر چرخه
sync که جوک جدید/تغییریافته‌ی پذیرفته‌شده پیدا بشه.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | JSON نامعتبر یا `id` غایب |
| `404` | جوک ناشناخته یا ناامن (بدون اجازه) |
| `500` | خطای داخلی (شامل Elasticsearch در `search`) |

## متغیرهای env مرتبط

`JOKES_PROVIDERS`, `JOKES_CORPUS_FILE`, `JOKES_DEFAULT_LANGUAGE`,
`JOKES_ALLOW_UNSAFE`, `JOKES_FETCH_INTERVAL`, `JOKES_CYCLE_TIMEOUT`,
`JOKES_HTTP_TIMEOUT`, `JOKES_USER_AGENT`, `JOKEAPI_URL`,
`JOKES_JOKEAPI_LANGUAGES`, `JOKES_JOKEAPI_AMOUNT`,
`ICANHAZDADJOKE_URL`, `JOKES_DADJOKE_PAGES`, و `ELASTICSEARCH_URL`
(برای `search`). لیست کامل در [../README.md](../README.md#سرویس-jokes).
