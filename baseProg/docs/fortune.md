# سرویس fortune — راهنمای اتصال NATS

فال حافظ — قابلیت فرهنگی/سرگرمی، نه پیش‌بینی. کل دیوان حافظ از Ganjoor
یک‌بار sync و در MongoDB نگه داشته می‌شه؛ هر endpoint فقط Mongo/Redis
محلی رو می‌خونه. جزئیات HTTP در [../API.md](../API.md#سرویس-fortune).

> هر پاسخِ حاویِ فال (`hafez`/`daily`/`item`) یک `disclaimer` ثابت
> داره — صرفاً فرهنگی/سرگرمیه، نه توصیه‌ی پزشکی/مالی/حقوقی. حذف نمی‌شه.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.fortune.hafez '{}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.fortune.{endpoint}`.

## Endpoint ها

### `svc.v1.fortune.hafez`

بدون درخواست → یک غزل کاملاً تصادفی (`crypto/rand`، بدون seed، بدون
ذخیره/انتشار انتخاب). خطا: `404` اگه corpus هنوز خالیه (sync اولیه هنوز
تموم نشده).

### `svc.v1.fortune.daily`

```json
// درخواست (اختیاری)
{"seed": "my-anon-id"}
```

برای یک جفت (`seed`، تاریخ تقویمِ تهران) همیشه همون غزل رو برمی‌گردونه —
دترمینیستیک. `seed` حداکثر 128 کاراکتر، هیچ‌جا ذخیره نمی‌شه؛ خالی/غایب
یعنی فال روزانه‌ی مشترک/عمومی. خطا: `400` seed بیش‌ازحد بلند؛ `404`
corpus خالی.

### `svc.v1.fortune.item`

```json
// درخواست
{"id": "ganjoor-1"}
```

یک غزل مشخص (بدون `method`/`date` — فقط `hafez`/`daily` این‌ها رو پر
می‌کنن). خطا: `400` `id` غایب؛ `404` شناسه‌ی ناشناخته.

### `svc.v1.fortune.about`

بدون درخواست → اطلاعات ثابت: منبع، مجوز، تعداد غزل‌ها، روش‌های انتخاب،
دلیل نبودِ تفسیر (`interpretation_note`).

### شکل `Fortune`

```json
{
  "id": "ganjoor-1", "poem_id": 1, "order": 1,
  "title": "الا یا ایها الساقی",
  "verses": ["الا یا ایها الساقی ادر کأسا و ناولها", "..."],
  "source": "ganjoor", "source_url": "https://ganjoor.net/hafez/ghazal/sh1",
  "license": "public domain",
  "disclaimer": "این فال حافظ صرفاً جنبهٔ فرهنگی و سرگرمی دارد؛ ...",
  "method": "random", "selected_at": "2026-09-09T10:00:00Z"
}
```

`interpretation` هیچ‌وقت پر نیست — Ganjoor فیلد تفسیر داره ولی مجوزش
روشن نیست، پس عمداً نادیده گرفته می‌شه.

## رویدادها

```sh
nats subscribe events.fortune.updated --server $NATS_URL
```

payload: `map[string]Fortune` (کلید = شناسه‌ی غزل) — فقط وقتی محتوای
دیوان واقعاً تغییر کنه (نه انتخاب‌های `hafez`/`daily` کاربر، که هیچ‌وقت
منتشر نمی‌شن).

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | `id` غایب، seed بیش‌ازحد بلند، JSON نامعتبر |
| `404` | غزل/corpus ناشناخته یا خالی |
| `500` | خطای داخلی |

## متغیرهای env مرتبط

`FORTUNE_SOURCE_URL`, `FORTUNE_TIMEZONE`, `FORTUNE_SYNC_INTERVAL`,
`FORTUNE_SYNC_TIMEOUT`, `FORTUNE_SYNC_CONCURRENCY`,
`FORTUNE_HTTP_TIMEOUT`. لیست کامل در
[../README.md](../README.md#سرویس-fortune).
