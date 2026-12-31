# سرویس cdn — راهنمای اتصال

هاب متمرکز ذخیره‌سازی/CDN پلتفرم — مبدأ `cdn.ir404.site`. دو کاربرد در یک
سرویس: **آپلود مستقیم** (یک فایل می‌فرستی، یک لینک دائمی می‌گیری) و
**کش pull-through برای URLهای خارجی** (یک URL می‌دی، یک بار دانلود و
ذخیره می‌شه، از اون به بعد از کش سرو می‌شه). هر پروژه‌ی دیگه‌ای روی همین
پلتفرم (antispam، MarketRateBot، ...) که نیاز به هاست دائمیِ یک فایل
داره باید از همین سرویس استفاده کنه، نه اینکه storage خودشو بسازه.

**تفاوت مهم با بقیه‌ی سرویس‌ها**: این تنها سرویسیه که همه‌چیزش روی NATS
در دسترس نیست. عملیات روی metadata (`list`/`get`/`delete`/`fetch-external`)
دقیقاً مثل هر سرویس دیگه یک `core.Service` عادی‌ان — هم روی
`svc.v1.cdn.*` (NATS)، هم روی `/v1/cdn/*` (HTTP). ولی خودِ بایت‌های فایل
(آپلود و دانلود) از یک **listener HTTP خامِ جدا** رد می‌شن، چون transport
مشترکِ httpapi کل بدنه‌ی درخواست رو یک سند JSON کمتر از ۱MB فرض می‌کنه و
هر پاسخش `Content-Type: application/json`ـه — برای یک ویدیوی چند صد
مگابایتی یا دانلود با پشتیبانی از Range اصلاً کار نمی‌کنه. برای HTTP و
معماری کلی به [../API.md](../API.md) و [../README.md](../README.md) نگاه کن.

## اتصال (فقط برای list/get/delete/fetch-external)

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.cdn.list '{}' --server $NATS_URL
```

```go
import "github.com/nats-io/nats.go"

nc, err := nats.Connect("nats://127.0.0.1:4422", nats.Name("my-client"))
if err != nil { /* NATS اختیاریه؛ سرویس بدونش هم روی HTTP کار می‌کنه */ }
defer nc.Drain()

resp, err := nc.Request("svc.v1.cdn.list", []byte(`{}`), 2*time.Second)
```

- **هویت باس و کلید API روی NATS** — هر کلاینتی که به همون NATS وصل بشه می‌تونه
  `list`/`get`/`delete`/`fetch-external` رو صدا بزنه، از جمله حذفِ فایلِ
  یک پروژه‌ی دیگه. دسترسیِ شبکه‌ای به NATS رو معادلِ دسترسیِ ادمین در نظر
  بگیر (همون قاعده‌ی کلیِ پلتفرم، [ARCHITECTURE.md](../ARCHITECTURE.md)).
- آپلود و دانلودِ واقعیِ فایل روی NATS **اصلاً در دسترس نیست** — بخش
  «آپلود/دانلود خام» پایین رو ببین.

## Endpoint های JSON (subject → درخواست → پاسخ)

هر پاسخ یک `metaResponse` (فیلدهای `Meta` + `url`) یا لیستی از اون‌هاست:

```json
{
  "id": "2bec7ec163b00b9327737d994bb2a451",
  "filename": "photo.jpg",
  "content_type": "image/jpeg",
  "size": 20480,
  "source_url": "",
  "uploaded_at": "2026-09-13T12:22:55.209560009Z",
  "url": "https://cdn.ir404.site/f/2bec7ec163b00b9327737d994bb2a451/photo.jpg"
}
```

`source_url` فقط برای نتیجه‌ی `fetch-external` پر می‌شه (URL مبدأ) — برای
آپلود مستقیم همیشه خالیه.

### `svc.v1.cdn.list`

بدون درخواست → `{"count": N, "files": [metaResponse, ...]}` (جدید به قدیم).

### `svc.v1.cdn.get`

```json
// درخواست
{"id": "2bec7ec163b00b9327737d994bb2a451"}
```

پاسخ: یک `metaResponse`. خطا: `400` بدون `id`، `404` شناسه‌ی ناشناخته.
فقط metadata برمی‌گرده، هیچ‌وقت بایت‌های فایل (برای اون به `/f/<id>/<filename>`
نگاه کن، بخش پایین).

### `svc.v1.cdn.delete`

```json
// درخواست
{"id": "2bec7ec163b00b9327737d994bb2a451"}
```

پاسخ: `{"deleted": true, "id": "..."}`. idempotent — حذفِ شناسه‌ای که
اصلاً وجود نداشته خطا نیست، همون پاسخ رو می‌ده.

### `svc.v1.cdn.fetch-external`

```json
// درخواست
{"url": "https://example.com/pic.png"}
```

پاسخ: یک `metaResponse` تازه (یا موجود، اگه این URL قبلاً کش شده بود —
پایین رو ببین). خطا: `400` بدون `url` یا URL نامعتبر، خطای شبکه اگه
مبدأ در دسترس نباشه یا کد غیر ۲۰۰ برگردونه، `400` اگه بدنه‌ی مبدأ از
سقفِ `CDN_MAX_UPLOAD_MB` بزرگ‌تر باشه یا خالی باشه.

**بدون دانلود تکراری**: قبل از هر فچ، `Store.FindBySourceURL` چک می‌کنه
این URL دقیقاً قبلاً کش شده یا نه — اگه بله، همون شناسه‌ی قبلی برمی‌گرده
بدون اینکه دوباره از مبدأ دانلود کنه. یعنی چند پروژه می‌تونن همزمان
`fetch-external` رو برای یک URL صدا بزنن و همه به یک فایلِ کش‌شده برسن.

Content-Type از هدر پاسخِ مبدأ خونده می‌شه؛ اگه مبدأ چیزی نفرسته، از روی
بایت‌های واقعی حدس زده می‌شه (`http.DetectContentType`). اسمِ فایل از
آخرین بخشِ مسیرِ URL میاد (`.../a/b/photo.jpg` → `photo.jpg`)، یا `"file"`
اگه URL هیچ بخشِ قابل‌استفاده‌ای نداشته باشه.

## آپلود/دانلود خام (HTTP-only، نه NATS، نه `/v1/cdn/*`)

این دو روی یک **listener HTTP کاملاً جدا** هستن — نه زیرِ gateway اصلی
(`/v1/...`)، نه روی NATS. آدرسش `CDN_RAW_ADDR` (پیش‌فرض `:8095`) روی
همون پروسه‌ی سرویسه؛ در تولید، Caddy مستقیم `cdn.ir404.site` رو به این
پورت proxy می‌کنه (نه به `/v1/cdn/*`).

### `POST /upload` — نیاز به `X-API-Key`

همون کلید/ذخیره‌ی API-keyِ کلِ پلتفرم (`internal/platform/apikeys`) —
کلید جدایی برای CDN لازم نیست. بدنه: `multipart/form-data` با فیلدِ
`file`.

```sh
curl -X POST \
  -H "X-API-Key: <your-api-key>" \
  -F "file=@/path/to/photo.jpg" \
  https://cdn.ir404.site/upload
```

```json
{
  "id": "2bec7ec163b00b9327737d994bb2a451",
  "filename": "photo.jpg",
  "content_type": "image/jpeg",
  "size": 20480,
  "uploaded_at": "2026-09-13T12:22:55.209560009Z",
  "url": "https://cdn.ir404.site/f/2bec7ec163b00b9327737d994bb2a451/photo.jpg"
}
```

- سقفِ حجم: `CDN_MAX_UPLOAD_MB` (پیش‌فرض ۵۰۰). عبور از سقف یا فرم نامعتبر
  → `400`. فایلِ خالی → `400`. بدون `X-API-Key` معتبر → `401`.
- `Content-Type` از روی **بایت‌های واقعیِ فایل** تشخیص داده می‌شه
  (`http.DetectContentType`)، نه از هدرِ کلاینت — چون این لینک مستقیم
  توی `<img>`/`<video>` استفاده می‌شه، اعتماد به Content-Type ادعاشده‌ی
  کلاینت یک ریسکِ واقعیِ MIME-sniffing بود.

### `GET /f/{id}/{filename}` — بدون auth، عمومی

عمداً بدون کلید: خودِ شناسه‌ی غیرقابل‌حدس (۳۲ کاراکتر hex، از ۱۶ بایتِ
تصادفی) تنها چیزیه که این لینک رو قابل‌استفاده به‌عنوان یک URL CDN
می‌کنه — مرورگر یا edge cacheِ Cloudflare نمی‌تونن هدر بفرستن.

```sh
curl https://cdn.ir404.site/f/2bec7ec163b00b9327737d994bb2a451/photo.jpg
```

- `Cache-Control: public, max-age=31536000, immutable` — یک شناسه هیچ‌وقت
  دوباره استفاده یا overwrite نمی‌شه، پس کش همیشگی امنه.
- `ETag` هم ست می‌شه (خودِ شناسه).
- از `http.ServeFile` استفاده می‌شه، پس `Range`/`If-Modified-Since` هم
  خودکار پشتیبانی می‌شن (پخش تکه‌ایِ ویدیو، seek، ...).
- شناسه‌ی ناشناخته یا فایلِ حذف‌شده → `404`.

### `GET /health` — بدون auth

فقط `"ok"` — برای health check زیرساخت (Caddy/مانیتورینگ)، جزو
API واقعیِ سرویس نیست.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | JSON/فرم نامعتبر، `id`/`url`/`file` غایب، فایل خالی، یا حجم بیش از سقف |
| `401` | فقط `/upload` — `X-API-Key` غایب یا نامعتبر |
| `404` | شناسه‌ی ناشناخته (`get`، `delete` روی `/v1/cdn/*` خطا نمی‌ده — idempotent) یا فایل حذف‌شده روی `/f/...` |
| `500` | خطای داخلی (مثلاً دیسکِ `CDN_DATA_DIR` در دسترس نیست) |

(روی `svc.v1.cdn.*`، کدها داخلِ فیلدِ استانداردِ `{"error": "..."}` میان،
دقیقاً مثلِ بقیه‌ی سرویس‌ها. `401` فقط مخصوصِ listener خامه — NATS و
`/v1/cdn/*` اصلاً auth ندارن، به‌جز اینکه `/v1/cdn/*` پشتِ همون
X-API-Key کلیِ HTTP gateway‌ـه، جدا از `/upload`.)

## متغیرهای env این سرویس

| متغیر | پیش‌فرض | معنی |
|---|---|---|
| `CDN_DATA_DIR` | `data/cdn` | مسیرِ ذخیره‌سازیِ فایل‌ها روی دیسک (شارد‌شده با دو کاراکترِ اولِ شناسه) |
| `CDN_RAW_ADDR` | `:8095` | آدرسِ listener خامِ آپلود/دانلود |
| `CDN_PUBLIC_BASE_URL` | `https://cdn.ir404.site` | مبنای لینک‌هایی که `list`/`get`/`fetch-external` برمی‌گردونن (نه `/upload`، که از هدرِ Host خودِ درخواست می‌سازه) |
| `CDN_MAX_UPLOAD_MB` | `500` | سقفِ حجمِ هم برای `/upload` هم برای `fetch-external` |
| `CDN_FETCH_TIMEOUT` | `30s` | timeout کلاینت HTTPِ داخلی برای `fetch-external` |

ذخیره‌سازی روی دیسکِ محلیه (نه MongoDB/Redis) — هر فایل یک مسیرِ خام +
یک `<id>.json` کنارش (metadata). اگه `CDN_DATA_DIR` در دسترس/قابل‌نوشتن
نباشه، سرویس اصلاً بالا نمیاد (همون قاعده‌ی «ذخیره‌سازیِ در دسترس نیست =
fatal»، مثلِ Redis برای currency).

## مالکیت و quota (موج 1)

هر فایل مالک credential دارد و `list` و `get` و `delete` فقط
فایل مالک خودشان را می‌بینند و حذف می‌کنند؛ کلید دیگر فایل مالک
را نه فهرست می‌کند نه می‌خواند نه حذف می‌کند و جعل owner در بدنه
اثر ندارد. فایل بی‌مالک legacy سطل پلتفرم است و فقط داخلی به آن
می‌رسد؛ سرنوشتش تصمیم مالک است و حذف خودکار انجام نمی‌شود.
quota ذخیره هر مالک `owner_quota_mb` با پیش‌فرض محافظه‌کارانه
1024 است. پاسخ مشتری owner و source_url خام (کوئری امضاشده)
ندارد. کش pull-through فقط همان مالک با TTL برابر 24 ساعت تا
تصمیم نگهداری است. حذف فقط origin را پاک می‌کند و کش immutable
لبه و مرورگر را پس نمی‌گیرد. سرو عمومی لینک غیرقابل‌حدس با
هدرهای امن nosniff و CSP sandbox و attachment است و ترافیک سرو
به مالک فایل نسبت داده می‌شود.

حذف حسابرسی fail-closed دارد: اگر `audit.log` برای append باز
نشود حذف با خطای صریح رد و فایل سالم می‌ماند. آپلود استریمی
قفل سراسری store را در کل copy نگه نمی‌دارد و list و get و
delete و ذخیره chart هنگام آپلود کند خواب نمی‌مانند؛ نقشه قفل
fetch مرجع‌شمار و سقف‌دار است.
