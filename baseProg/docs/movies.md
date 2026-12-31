# سرویس movies — راهنمای اتصال NATS

کاتالوگ metadata فیلم، ingestion پس‌زمینه از TMDB. تمام endpoint های
خواندن/جست‌وجو فقط MongoDB/Redis محلی رو می‌خونن و در قطعی TMDB هم کار
می‌کنن. جزئیات HTTP در [../API.md](../API.md#سرویس-movies).

> این محصول از TMDB API استفاده می‌کنه ولی توسط TMDB تأیید/گواهی نشده.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.movies.trending '{"region":"US","limit":10}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.movies.{endpoint}`.

## Endpoint ها

### `svc.v1.movies.latest` / `svc.v1.movies.upcoming` / `svc.v1.movies.trending`

```json
// درخواست (اختیاری)
{"limit": 10, "skip": 0, "language": "en-US", "region": "US"}
```

فقط `latest` این‌ها رو هم می‌پذیره: `q`, `genre`, `person`, `year`.
`limit` سقفش ۲۰۰. `upcoming`/`trending` پرچم local متناظر رو فیلتر
می‌کنن.

پاسخ: summary شامل شناسه‌ی TMDB، عنوان‌ها، تاریخ انتشار، امتیازها،
path/URL تصویر، locale/region، source timestamp — `overview`/credits در
لیست نمی‌آد.

### `svc.v1.movies.search`

جست‌وجوی local text index روی title/original-title/cast/crew/genre —
هیچ‌وقت TMDB search API رو صدا نمی‌زنه. همون فیلترهای `latest` رو
می‌پذیره.

### `svc.v1.movies.item`

```json
// درخواست
{"id": 550}
```

پاسخ: فیلم کامل شامل `overview`, `genres_json`, `credits_json`،
وضعیت‌ها، attribution. خطا: `400` شناسه‌ی نامعتبر، `404` فیلم ناشناخته.

### `svc.v1.movies.changes`

```json
// درخواست (اختیاری)
{"limit": 50, "skip": 0}
```

تاریخچه‌ی خلاصه‌ی تغییرات ingestion.

## رویدادها

```sh
nats subscribe events.movies.updated --server $NATS_URL
```

payload: `map[int64]MovieSummary` (کلید = TMDB ID، بدون overview/credits
کامل) — هر چرخه که TMDB metadata یا وضعیت لیست تغییر کنه. TMDB token
هیچ‌جا (پاسخ/رویداد/فایل/لاگ) نمی‌آد.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | شناسه‌ی نامعتبر یا JSON بد |
| `404` | فیلم ناشناخته |
| `500` | خطای داخلی |

## متغیرهای env مرتبط

`TMDB_READ_ACCESS_TOKEN` (خالی = ingestion خاموش، خواندن محلی دست‌نخورده
کار می‌کنه)، `TMDB_API_URL`, `MOVIES_REGION`, `MOVIES_LANGUAGE`,
`MOVIES_FETCH_INTERVAL`, `MOVIES_PAGE_LIMIT`, `MOVIES_CYCLE_TIMEOUT`,
`MOVIES_CHANGE_OVERLAP`, `MOVIES_HTTP_TIMEOUT`, `MOVIES_ENABLED_SOURCES`.
لیست کامل در [../README.md](../README.md).
