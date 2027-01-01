# سرویس weather — راهنمای اتصال NATS

بدون ایجنت پس‌زمینه — درخواست‌محور، هر endpoint مستقیم از Open-Meteo
(رایگان، بدون کلید) می‌خونه. جزئیات HTTP در
[../API.md](../API.md#سرویس-weather).

> `current`/`forecast`/`air-quality` یک `disclaimer` ثابت دارن: داده‌ی
> پیش‌بینی/مدل Open-Meteo‌ست، نه رصد گواهی‌شده، برای تصمیمات
> اضطراری/هوانوردی/دریایی مناسب نیست.

## اتصال

```sh
export NATS_URL=nats://127.0.0.1:4422
nats request svc.v1.weather.current '{"lat":35.7,"lon":51.4}' --server $NATS_URL
```

با هویت باس و کلید API، subject: `svc.v1.weather.{endpoint}`. **بدون ایجنت** — یعنی
هیچ رویدادی هم منتشر نمی‌شه (فقط request-reply، نه pub/sub).

## Endpoint ها

### `svc.v1.weather.geocode`

```json
// درخواست
{"name": "Tehran", "count": 10, "language": "en"}
```

فقط `name` اجباریه؛ `count` سقفش 50، `language` کد دو‌حرفی (پیش‌فرض
`en`).

```json
// پاسخ
{"count": N, "locations": [{"id":112931,"name":"Tehran","latitude":35.69,
  "longitude":51.42,"country":"Iran","country_code":"IR","timezone":"Asia/Tehran"}]}
```

`id` رو می‌شه به‌جای `lat`/`lon` مستقیم به `current`/`forecast` داد
(`location_id`).

### `svc.v1.weather.current`

```json
// درخواست
{"lat": 35.7, "lon": 51.4}
```

یا `{"location_id": 112931}` — دقیقاً یکی از این دو، نه هردو نه
هیچ‌کدوم. واحدهای اختیاری: `temperature_unit`
(`celsius`|`fahrenheit`)، `wind_speed_unit` (`kmh`|`mph`|`ms`|`kn`)،
`precipitation_unit` (`mm`|`inch`)، `timezone`.

```json
// پاسخ
{"latitude":35.7,"longitude":51.4,"timezone":"Asia/Tehran",
 "utc_offset_seconds":12600,"units":{...},
 "current":{"time":"...","temperature":20.7,"weather_code":2,"weather_text":"partly cloudy",...},
 "disclaimer":"..."}
```

خطا: `400` نه `lat`/`lon` نه `location_id` (یا هر دو)، مختصات خارج از
بازه، واحد نامعتبر.

### `svc.v1.weather.forecast`

مثل `current` + `days` (پیش‌فرض 7، سقف 16) + `hourly`/`daily` (رشته‌ی
کاما-جدا از فیلدهای دلخواه، از یک allow-list ثابت — فیلد ناشناخته
`400`).

```json
// درخواست
{"location_id": 112931, "days": 5, "hourly": "temperature,weather_code", "daily": "sunrise,sunset"}
```

پاسخ: `hourly`/`daily` هر کدوم آرایه‌های موازی (اندیس مشترک `time`)،
فقط فیلدهای درخواستی پر می‌شن.

### `svc.v1.weather.air-quality`

فقط وقتی `WEATHER_ENABLE_AIR_QUALITY=true` باشه ثبت می‌شه — روی NATS
هم اصلاً subject‌ای وجود نداره اگه خاموش باشه، نه فقط خطا. درخواست مثل
`current`.

## کش (نه رویداد — این سرویس هیچ رویدادی منتشر نمی‌کنه)

| Endpoint | TTL |
|---|---|
| `geocode` | 24 ساعت |
| `current` | 5 دقیقه |
| `forecast` | 15 دقیقه |

اگه Redis در دسترس نباشه، fail-open — هر درخواست مستقیم و تازه از
Open-Meteo جواب می‌گیره، فقط کندتر.

## کدهای خطا

| کد | دلیل |
|---|---|
| `400` | مختصات/واحد/فیلد نامعتبر، یا نه `lat/lon` نه `location_id` |
| `404` | `location_id` ناشناخته |
| `500` | خطای داخلی/provider |

## متغیرهای env مرتبط

`WEATHER_PROVIDER`, `OPEN_METEO_BASE_URL`, `OPEN_METEO_GEOCODING_URL`,
`OPEN_METEO_AIR_QUALITY_URL`, `WEATHER_HTTP_TIMEOUT`,
`WEATHER_ENABLE_AIR_QUALITY`. لیست کامل در
[../README.md](../README.md#سرویس-weather).
