# سرویس music — راهنمای اتصال NATS

کاتالوگ metadata موسیقی (release/track/artist)، ingestion پس‌زمینه از
MusicBrainz Web Service v2 + متادیتای کاور از Cover Art Archive. شناسه‌ها
MBID استاندارد MusicBrainz‌ن. جزئیات HTTP در
[../API.md](../API.md#سرویس-music).

> این محصول از MusicBrainz و Cover Art Archive استفاده می‌کنه ولی توسط
> اون‌ها تأیید/گواهی نشده. هیچ صدا/متن‌ترانه/باینری کاور ذخیره نمی‌شه.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.music.latest '{"country":"US","limit":10}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.music.{endpoint}`.

## Endpoint ها

### `svc.v1.music.latest` / `svc.v1.music.search`

```json
// درخواست (اختیاری)
{"q": "...", "artist": "...", "label": "...", "isrc": "...",
 "country": "US", "language": "en", "from": "2026-01", "to": "2026-12",
 "limit": 10, "skip": 0}
```

`q`/`title`/`album` متن آزاد روی text index محلی‌ن. `limit` سقفش ۲۰۰.

```json
// پاسخ
{"count": N, "releases": [{"id":"<mbid>","title":"...","artists":[...],
  "release_date":"...","country":"...","language":"...","label":"...",
  "cover_url":"...","source":"musicbrainz"}]}
```

لیست کامل track و artist-credit خام در summary نمی‌آد.

### `svc.v1.music.release`

```json
// درخواست
{"id": "<mbid>"}
```

پاسخ: `{"release": Release, "tracks": [Recording, ...]}` — release کامل
(شامل لیست شناسه‌ی track) + رکورد کامل هر track. خطا: `400` MBID
نامعتبر، `404` release ناشناخته.

### `svc.v1.music.recording`

```json
// درخواست
{"id": "<mbid>"}
```

پاسخ: رکورد کامل Recording (عنوان، مدت، ISRCها، هنرمندان، آلبوم).

### `svc.v1.music.artist`

```json
// درخواست
{"id": "<mbid>"}
```

پاسخ: رکورد کامل Artist (نام، sort-name، کشور، نوع).

### `svc.v1.music.changes`

```json
// درخواست (اختیاری)
{"limit": 50, "skip": 0}
```

تاریخچه‌ی خلاصه‌ی تغییرات ingestion (`ReleaseSummary` هر تغییر).

## رویدادها

```sh
nats subscribe events.music.updated --server $NATS_URL
```

payload: `map[string]ReleaseSummary` (کلید = MBID، بدون لیست کامل
track) — فقط release‌های واقعاً تغییریافته‌ی هر چرخه، نه کل کاتالوگ.
ingestion با نرخ مؤدبانه‌ی MusicBrainz (۱ درخواست/ثانیه پیش‌فرض) و
افزایشی (incremental) اجرا می‌شه.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | MBID نامعتبر یا JSON بد |
| `404` | release/recording/artist ناشناخته |
| `500` | خطای داخلی |

## متغیرهای env مرتبط

`MUSIC_PROVIDER`, `MUSICBRAINZ_BASE_URL`, `MUSIC_COVERART_BASE_URL`,
`MUSIC_USER_AGENT` (طبق قوانین MusicBrainz الزامی)،
`MUSIC_RELEASE_SCOPE`, `MUSIC_FETCH_INTERVAL`, `MUSIC_CYCLE_TIMEOUT`,
`MUSIC_DATE_OVERLAP`, `MUSIC_MAX_PAGES`, `MUSIC_HTTP_TIMEOUT`. لیست
کامل در [../README.md](../README.md).
