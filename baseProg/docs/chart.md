# chart داخل currency — راهنمای اتصال

chart سرویس جدا نیست؛ پکیج داخلی `internal/services/currency/chart`
داخل currency است (حکم C7 دادگاه) با credential باس محدود خودش
(فقط رویداد تصویر، subscribe رویداد قیمت و request خواندنی نماد و
تاریخچه currency) و توکن گرم‌کردن و حق حذف فایل cdn فقط داخل
همین پکیج.

- خواندن عمومی: `svc.v1.currency.chart` با `{"symbol":"usd"}` و
  اختیاری `currency` و `lang` (فقط fa و en) و `title` (حداکثر 80
  rune). پاسخ لینک تصویر، قیمت، `price_at` و `price_age_seconds` و
  `stale` و variant را دارد؛ قیمت کهنه‌تر از 5 دقیقه با برچسب
  stale می‌آید و هرگز مهر تازه نمی‌گیرد. تازگی از فیلدهای واقعی
  currency خوانده می‌شود (`effective_updated_at` و `age_seconds`
  و `stale`)، نه از `updated_at` ساعت دیواری بدون منطقه؛ قیمت
  آینده و تازگی نامعلوم stale صریح است. P2-16 کد مشترک تکراری
  بین بخش‌ها باز و چرخه بعد است و P2-17 مجوز و provenance آیکون
  و فونت و resvg باز صریح و سند عملیات مالک می‌خواهد.
- داخلی: `svc.v1.currency.chart-stats` و
  `svc.v1.currency.chart-invalidate` فقط پنل عملیات.
- رویداد `chart.image.updated.v1` فقط برای variant پیش‌فرض است و
  variant و `price_at` و `stale` را حمل می‌کند؛ رندر سفارشی مشتری
  رویداد پیش‌فرض نمی‌سازد.
- فایل variant پیش‌فرض مالک پلتفرم و variant سفارشی مالک
  درخواست‌کننده است؛ variant و رندر هم‌زمان سقف‌دار است و صف پر
  رد صریح می‌دهد، نه رندر inline بی‌سقف.
- آیکون فقط از safehttp با allowlist نوع تصویر می‌آید؛ مجوز و
  provenance آیکون و فونت و resvg هنوز سند عملیات باز است.
