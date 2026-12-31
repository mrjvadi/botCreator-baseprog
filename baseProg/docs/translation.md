# سرویس translation — راهنمای اتصال NATS

ترجمه‌ی متن با حریم‌خصوصی به‌عنوان اصل طراحی. جزئیات HTTP در
[../API.md](../API.md#سرویس-translation).

> بدون تنظیم صریح `TRANSLATION_LIBRETRANSLATE_URL` (یا کلید یک provider
> دیگه)، هیچ provider ای فعال نیست و `translate`/`detect` خطا می‌دن —
> عمداً؛ این سرویس به یک instance عمومیِ حساب‌نشده پیش‌فرض نمی‌ره.
> **هیچ‌جا متن درخواست/پاسخ لاگ یا (بدون override صریح) کش نمی‌شه، و
> این سرویس هیچ‌وقت رویدادی روی NATS منتشر نمی‌کنه** — انتشار یعنی متن
> کاربر سوار روی pub/sub بشه.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.translation.translate '{"text":"Hello","target":"fa"}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.translation.{endpoint}`. توجه: چون NATS
با ACL سمت سرور بسته است، متنی که روی این subject می‌فرستی فقط سرویس مقصد می‌بیند و هیچ سرویس داخلی دیگری
که به همون NATS وصله می‌تونه (اگه گوش بده) ببینه — این سرویس فقط از متن
در برابر لاگ/کش/رویداد محافظت می‌کنه، نه در برابر شبکه‌ی داخلی خودتون.

## Endpoint ها

### `svc.v1.translation.translate`

```json
// درخواست — دقیقاً یکی از text یا texts
{"text": "Hello", "source": "en", "target": "fa"}
```

```json
{"texts": ["Hello", "Goodbye"], "target": "fa"}
```

`source` اختیاریه (خالی/`auto` یعنی provider خودش تشخیص بده)، `target`
اجباریه (BCP-47؛ اگه `TRANSLATION_TARGET_ALLOWLIST` تنظیم شده باید
داخلش باشه).

```json
// پاسخ (حالت تکی)
{
  "translated_text": "سلام", "source_language": "en",
  "target_language": "fa", "provider": "libretranslate",
  "request_id": "a1b2c3..."
}
```

حالت دسته‌ای همین شکل با `translated_texts` (آرایه) به‌جای
`translated_text`. وقتی `source` خالی/`auto` بوده، `detected_language`/
`confidence` هم پر می‌شن. `request_id` یک توکن تصادفیه، هیچ‌وقت از متن
مشتق نمی‌شه.

خطا: `400` نه `text` نه `texts` (یا هردو)، متن خالی، UTF-8 نامعتبر
(حتی چیزی که `encoding/json` با `U+FFFD` جایگزین کرده)، تعداد قطعه بیش
از `TRANSLATION_MAX_SEGMENTS`، حجم کل بیش از
`TRANSLATION_MAX_INPUT_BYTES`، `target` نامعتبر/خارج از allowlist.
خطای provider هیچ‌وقت بدنه‌ی خام provider رو echo نمی‌کنه — نه در پاسخ،
نه در لاگ.

### `svc.v1.translation.detect`

```json
// درخواست
{"text": "Bonjour"}
```

```json
// پاسخ
{"language": "fr", "confidence": 0.9, "provider": "libretranslate", "request_id": "..."}
```

خطا: `400` `text` خالی.

### `svc.v1.translation.languages`

بدون درخواست → `{"provider":"libretranslate","languages":[{"code","name"}, ...]}`
— metadata عمومی (نه متن کاربر)، با `TRANSLATION_LANGUAGES_TTL` در
حافظه (نه Redis) کش می‌شه.

## رویدادها

**ندارد.** `Config.Publish` این سرویس هیچ‌وقت صدا زده نمی‌شه — طراحی
عمدیه، نه نقص.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | ورودی نامعتبر (شکل/حجم/UTF-8/زبان) |
| `500` | provider تنظیم نشده، یا خطای provider (redact‌شده) |

## متغیرهای env مرتبط

`TRANSLATION_PROVIDER` (پیش‌فرض `libretranslate`)،
`TRANSLATION_LIBRETRANSLATE_URL` (خالی = provider غیرفعال؛ عمداً بدون
پیش‌فرض عمومی)، `TRANSLATION_LIBRETRANSLATE_API_KEY`,
`GOOGLE_TRANSLATE_API_KEY`, `DEEPL_API_KEY`, `DEEPL_API_TIER`,
`TRANSLATION_HTTP_TIMEOUT`, `TRANSLATION_MAX_RETRIES`,
`TRANSLATION_MAX_INPUT_BYTES`, `TRANSLATION_MAX_SEGMENTS`,
`TRANSLATION_TARGET_ALLOWLIST`, `TRANSLATION_LANGUAGES_TTL`,
`TRANSLATION_CACHE_SENSITIVE` (پیش‌فرض `true` = کش خاموش)،
`TRANSLATION_CACHE_TTL`. لیست کامل در
[../README.md](../README.md#سرویس-translation).
