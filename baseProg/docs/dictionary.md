# سرویس dictionary — راهنمای اتصال NATS

معنای واژه‌ی چندزبانه — تعریف/مثال/تلفظ/واژه‌های مرتبط؛ نه ترجمه. منبع
اصلی MediaWiki REST API خودِ Wiktionary. جزئیات HTTP در
[../API.md](../API.md#سرویس-dictionary).

> **sanitization**: تعریف/مثال‌ها از HTML واقعیِ Wiktionary میان و فقط
> متنِ گره‌های متنی نگه داشته می‌شه — هر element (شامل `<script>`/
> `<style>`) کامل حذف می‌شه، نه escape. تست‌های `sanitize_test.go` این
> رو مستقیماً با payload واقعی (`<script>`, `onerror=`, `javascript:`)
> اثبات می‌کنن.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.dictionary.lookup '{"word":"cat","language":"en"}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.dictionary.{endpoint}`.

## Endpoint ها

### `svc.v1.dictionary.lookup`

```json
// درخواست
{"word": "cat", "language": "en", "provider": "mediawiki"}
```

`word`/`language` اجباری، `provider` اختیاری (`mediawiki` یا
`dictionaryapi`؛ نبودش یعنی هر provider پیکربندی‌شده به ترتیب امتحان
می‌شه). `word` حداکثر 64 کاراکتر، با NFC یونیکد نرمال می‌شه. `language`
باید یکی از کدهای `languages` باشه.

```json
// پاسخ
{"word":"cat","language":"en","count":4,"entries":[Entry, ...]}
```

خطا: `400` `word`/`language` غایب/نامعتبر یا `provider` ناشناخته؛ `404`
هیچ منبعی چیزی برای این واژه/زبان نداره — **هیچ‌وقت** جایگزینی بی‌صدا با
یک زبان دیگه.

### `svc.v1.dictionary.related`

مثل `lookup` (`word`/`language`/`provider`).

```json
// پاسخ
{"word":"cat","language":"en","related":["feline", "..."]}
```

خطا: `404` فقط وقتی خودِ واژه هیچ entryـی نداره — واژه‌ی پیداشده بدون
related، لیست خالی می‌ده، نه خطا.

### `svc.v1.dictionary.search`

```json
// درخواست
{"q": "cat", "limit": 10, "skip": 0}
```

روی action رسمی `list=search` خودِ MediaWiki (نه scraping)؛ `limit`
سقفش 50. فقط عنوان واژه‌ها، نه تعریف کامل.

```json
// پاسخ
{"query":"cat","count":5,"limit":5,"skip":0,"words":["catabolizar", "..."]}
```

خطا: `400` `q` غایب، `limit`/`skip` منفی، یا provider `mediawiki`
غیرفعال.

### `svc.v1.dictionary.languages`

بدون درخواست →
`{"count":N,"languages":[{"code":"en","name":"English"}, ...]}` — دقیقاً
همون مجموعه‌ای که `lookup`/`related` قبول می‌کنن (`DICTIONARY_LANGUAGES`).

### شکل `Entry`

```json
{
  "id": "mediawiki:en:cat:noun", "word": "cat", "language": "en",
  "part_of_speech": "noun", "definitions": ["A mammal of the family Felidae."],
  "examples": ["civet cat"], "pronunciations": [{"text":"/kæt/","audio":"https://..."}],
  "related": ["feline"], "source": "mediawiki",
  "source_url": "https://en.wiktionary.org/wiki/cat",
  "license": "CC BY-SA 4.0",
  "attribution": "Wiktionary contributors, https://en.wiktionary.org/wiki/cat (CC BY-SA 4.0)",
  "updated_at": "2026-09-08T12:00:00Z"
}
```

## رویدادها

```sh
nats subscribe events.dictionary.updated --server $NATS_URL
```

payload: `map[string]Entry` (کلید = `source:language:word:pos`) — هر
چرخه sync یا هر `lookup`/`related` تازه که محتوای معناییِ یک entry
واقعاً تغییر کنه.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | واژه/زبان نامعتبر، provider ناشناخته |
| `404` | هیچ منبعی برای این واژه/زبان نداره |
| `500` | خطای داخلی |

## متغیرهای env مرتبط

`DICTIONARY_PROVIDERS`, `DICTIONARY_LANGUAGES`,
`DICTIONARY_USER_AGENT`, `DICTIONARY_HTTP_TIMEOUT`,
`MEDIAWIKI_BASE_URL`, `DICTIONARYAPI_BASE_URL`,
`DICTIONARY_SYNC_WORDS` (خالی = sync خاموش)،
`DICTIONARY_SYNC_LANGUAGES`, `DICTIONARY_FETCH_INTERVAL`,
`DICTIONARY_CYCLE_TIMEOUT`. لیست کامل در
[../README.md](../README.md#سرویس-dictionary).
