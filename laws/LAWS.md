# رجیستری قوانین baseprog — نسخه 1

## پروفایل پروژه
- نام پروژه: baseprog (botCreator-baseprog) — خانه مشترک سرویس‌های همه پروژه‌های مالک
- مدل: پروژه کامل چندبخشی؛ 14 سرویس (12 سرویس فعلی به‌علاوه stt مرکزی ساخته‌شده محلی و مستقرنشده و nil ایجنت مشترک منتقل‌شده محلی داخل baseprog) و پنل عملیات جدا baseprog-admin
- زبان گزارش: فارسی؛ قالب رقم: 123 (انگلیسی)
- مخزن و مبنا: commit 4045039؛ قانون‌ها از کد استخراج و در دادگاه‌ها تصویب شدند، نه از سندها
- شمار قوانین خاص این رجیستری: 322 قانون؛ 290 approved و 32 draft. قوانین عمومی حاکم RulesSkill نسخه 1.1.0 جدا از این شمارش 56 قانون است (بخش «قوانین عمومی حاکم» همین سند) و جمع قوانین حاکم پروژه 378 قانون می‌شود؛ قانون عمومی جای قانون خاص را نمی‌گیرد. قانون دوگانه دادگاه تخصصی (approved در هنجار و draft در سازوکار) وضعیت اصلی‌اش approved است و دوگانگی‌اش در مدخل نوشته شده
- تصمیم‌های فقط مالک: در laws/reports/owner-decisions.md

## ترتیب خواندن
0. rules-skill/laws/ — قوانین عمومی حاکم (GENERAL-LAWS.md و SECURITY-LAWS.md و DATABASE-SECURITY-LAWS.md و FILE-PACKAGE-LAWS.md و PANEL-UIUX-LAWS.md) پیش از قانون خاص خوانده می‌شوند
1. laws/PROJECT.md — برگه پروژه و وضعیت واقعی 14 سرویس
2. laws/USAGE.md — سند رسمی قرارداد استفاده و قوانین نسخه 1
3. همین رجیستری laws/LAWS.md — متن حاکم هر قانون
4. laws/PROPAGATION.md — وضعیت اعمال نسخه 1 در هر گیرنده
5. laws/reports/ — گزارش منشی‌ها و دادگاه‌ها و تصمیم‌های مالک و نقص‌ها
6. گراف laws/GRAPH.md و laws/GRAPH.json — پرس‌وجوی fa/en پیش از هر کار

## قوانین عمومی حاکم (RulesSkill نسخه 1.1.0)

این بخش ثبت قوانین عمومی در baseprog است. متن حاکم هر قانون عمومی در فایل خودش در rules-skill/laws/ است و اینجا کپی نمی‌شود؛ مصرف‌کننده به قانون ارجاع می‌دهد و آن را کپی نمی‌کند (LAW-BASEPROG-USE-08). قوانین عمومی از بسته رسمی محلی RulesSkill نسخه 1.1.0 گرفته شدند: 56 قانون در 5 فایل، که 42 قانون آن تازه است (LAW-GEN-15 و LAW-GEN-16 و LAW-SEC-01 تا LAW-SEC-02 و LAW-EXTCONN-01 تا LAW-EXTCONN-03 و LAW-DBSEC-01 تا LAW-DBSEC-06 و LAW-FILEPKG-01 تا LAW-FILEPKG-04 و LAW-PANELGEN-01 تا LAW-PANELGEN-25) و 14 قانون LAW-GEN-01 تا LAW-GEN-14 اصلاح‌شده‌اند (عنوان دوزبانه و کلیدواژه فارسی و انگلیسی و Rule و Explanation انگلیسی و Scope و Exception و Test صریح؛ ارجاع تازه LAW-GEN-04 به FILE-PACKAGE-LAWS.md و LAW-GEN-09 به PANEL-UIUX-LAWS.md و LAW-GEN-12 به SECURITY-LAWS.md و DATABASE-SECURITY-LAWS.md و قید زبان گزارش در LAW-GEN-14) و هیچ قانون عمومی حذف نشده است. نسخه vendored قبلی فقط GENERAL-LAWS.md با 14 قانون از commit 6660b44 بود. بسته رسمی محلی مخزن git نیست و مدرکی از جلو یا عقب بودن آن از remote در دست نیست؛ مبنای این مرحله همان بسته محلی است و دانلود انبوه انجام نشد.

### فایل rules-skill/laws/GENERAL-LAWS.md (16 قانون)
- LAW-GEN-01 — اول قانون، بعد کار — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-02 — یک قانون مشترک برای همه بخش‌ها — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-03 — بدون گپ — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-04 — فایل و ماژول مشترک — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-05 — منشی قبل از دادگاه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-06 — دادگاه و اعمال همان چرخه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-07 — بازرس بعد از هر بخش — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-08 — گراف مرکزی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-09 — دامنه هر بخش — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-10 — مثال قانون نیست — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-11 — مدرک، نه ادعا — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-12 — امنیت و داده — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-13 — نمونه دیگران — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-14 — گزارش مرحله‌ای — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-15 — قوانین و توضیحات انگلیسی، گزارش به زبان کاربر — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-GEN-16 — سطح مرکزی دو بخش: قوانین و کد — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه

### فایل rules-skill/laws/SECURITY-LAWS.md (5 قانون)
- LAW-SEC-01 — هکر دفاعی همیشه حاضر — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-SEC-02 — تست منفی امنیتی و دروازه P0 — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-EXTCONN-01 — امنیت اتصال خارجی، هر گونه بدون استثنا — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-EXTCONN-02 — وب‌هوک و SSRF و احراز اتصال — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-EXTCONN-03 — قطع و خطا و سقف اتصال خارجی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه

### فایل rules-skill/laws/DATABASE-SECURITY-LAWS.md (6 قانون)
- LAW-DBSEC-01 — بررسی امنیتی دیتابیس قبل از تحویل — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-DBSEC-02 — تزریق SQL و جدایی مستاجر — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-DBSEC-03 — کمترین دسترسی و جدا بودن نقش‌ها — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-DBSEC-04 — secret و رمزنگاری و ماسک داده — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-DBSEC-05 — درستی داده، پول و سهمیه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-DBSEC-06 — migration و backup و عملکرد امن — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه

### فایل rules-skill/laws/FILE-PACKAGE-LAWS.md (4 قانون)
- LAW-FILEPKG-01 — استاندارد فایل و package، کل کد در یک فایل نه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-FILEPKG-02 — کد تکراری ممنوع، بخش مشترک package مشترک — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-FILEPKG-03 — وابستگی یک‌طرفه و مرز روشن package — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-FILEPKG-04 — تست کنار همان بخش و کامنت لازم — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه

### فایل rules-skill/laws/PANEL-UIUX-LAWS.md (25 قانون)
- LAW-PANELGEN-01 — کامپوننت واقعی، نه لایه نام‌گذاری — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-02 — انیمیشن با Motion برای همه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-03 — صفحه کامل نه پاپ‌آپ — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-04 — بدون رفرش و پرش اسکرول — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-05 — کلیک فضای خالی ناوبری ندارد — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-06 — برچسب کامل و تک‌خطی، بدون بریدگی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-07 — کارت جادار و دکمه هم‌اندازه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-08 — منوی کناری دسته‌بندی‌شده درختی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-09 — آیکون و فونت داخلی و پایدار — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-10 — جستجو و فیلتر چسبان و قابل سوایپ — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-11 — اکشن ردیف در منوی سه‌نقطه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-12 — جدول دسکتاپ واقعی و کارت موبایل — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-13 — چیدمان واقعی هر اندازه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-14 — راست‌چین و چپ‌چین، رقم انگلیسی، چندزبانه — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-15 — توکن معنایی روشن و تیره — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-16 — حالت‌های کامل با راه بازیابی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-17 — تایید پیامد و دکمه قدیمی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-18 — ماسک داده حساس — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-19 — داده نمایشی وارد حالت عادی نمی‌شود — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-20 — سطح شناور و پاپ‌آپ روی محتوا نمی‌نشیند — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-21 — داشبورد مرکز تصمیم — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-22 — دامنه جدا، زبان دیداری یکی — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-23 — سیستم طراحی مشترک یک بار — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-24 — دسترس‌پذیری، عملکرد و سفر کامل — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه
- LAW-PANELGEN-25 — نشست و امنیت مرورگر پنل — approved (بسته)؛ اعمال کدی در بررسی کد و دادگاه

### تناقض‌های C1 تا C9 — حکم دادگاه 2026-12-31

حکم کامل در laws/reports/court-review2-2026-12-31.md است؛ خلاصه حاکم اینجاست و هیچ تناقضی حل‌شده فرض نشده مگر با همین حکم:

- C1 زبان قانون: قانون عمومی LAW-GEN-15 برای قانون تازه و اصلاحیه حاکم است (Rule و Explanation انگلیسی، عنوان و کلیدواژه دوزبانه)؛ 292 قانون خاص فارسی موجود تا ترجمه بخش‌به‌بخش تصویب‌شده متن حاکم خودشان می‌مانند. اصلاحیه در LAW-BASEPROG-USE-12.
- C2 قانون بر کد: LAW-GEN-16 و LAW-GEN-06 حاکم‌اند؛ مدخل خاص ثبت‌کننده رفتار ناقص «ثبت نقص» است نه هنجار مجاز و در چرخه اصلاح بخشش بازنویسی می‌شود.
- C3 پنل عملیات: LAW-PANELGEN-01 تا 25 حاکم است و ADMIN-17 در تعارض کنار می‌رود؛ نشست امن P0 همین چرخه و بازنویسی پنل چرخه بعد. اصلاحیه در LAW-BASEPROG-ADMIN-19.
- C4 دیتابیس: LAW-DBSEC حاکم با معادل اثبات‌شده برای Mongo و Redis و Elasticsearch و دیسک cdn. اصلاحیه در LAW-BASEPROG-INTERNAL-11.
- C5 اتصال خارجی: LAW-EXTCONN حاکم با رجیستری اتصال و استثنای امضای قالب‌دار برای منبع عمومی و URL کاربر. اصلاحیه در LAW-BASEPROG-USE-13.
- C6 هکر دفاعی و دروازه P0: LAW-SEC-01 و LAW-SEC-02 و LAW-GEN-07 حاکم‌اند؛ با P0 باز تحویل و فروش و انتشار و بخش تازه بسته است و dissent پاک نمی‌شود.
- C7 فایل و package و استثنا و chart: LAW-FILEPKG حاکم و استثنای بی‌قالب نامعتبر است؛ دستور مالک رفتن chart داخل currency پابرجاست و پیشنهاد جدا ماندن رد شد، با قید package داخلی جدا و credential محدود و سقف رندر. برگرداندن دستور فقط با تصمیم صریح مالک است.
- C8 دامنه پنل: baseprog-admin پنل عملیات سطح بالاتر مالک است و مدیریت کلید مشتری و کاتالوگ در دامنه خودش است؛ کنسول مشتری در baseprog ساخته نمی‌شود و جدایی با نقش و ماسک و audit اعمال می‌شود. اصلاحیه در LAW-BASEPROG-ADMIN-19.
- C9 نسخه بسته و قرارداد: اصلاحیه داخل نسخه 1 تأیید شد؛ نسخه تازه قرارداد لازم نیست چون مسیر مصرف‌کننده عوض نشده و انتشار به گیرنده‌ها pending یا blocked می‌ماند.

## فهرست قوانین خاص
- LAW-BASEPROG-CORE-01 — قرارداد سرویس و endpoint یکسان برای هر دو transport — approved
- LAW-BASEPROG-CORE-02 — endpoint داخلی فقط NATS است و روی HTTP اصلاً route ندارد — approved
- LAW-BASEPROG-CORE-03 — خطای sentinel تنها قرارداد نگاشت وضعیت است — approved
- LAW-BASEPROG-CORE-04 — نقش پروسه: all/worker/api — approved
- LAW-BASEPROG-CORE-07 — corpus جوک فارسی با مجوز و provenance صریح — approved
- LAW-BASEPROG-AGENT-01 — ایجنت بلافاصله یک بار، بعد روی interval خودش — approved
- LAW-BASEPROG-AGENT-02 — trigger دستی غیرمسدودکننده و حداکثر یک اجرای معلق — approved
- LAW-BASEPROG-AGENT-03 — pause فقط اجرای بعدی را رد می‌کند، اجرای جاری را قطع نمی‌کند — approved
- LAW-BASEPROG-HTTP-01 — الگوی مسیر و healthz عمومی — approved
- LAW-BASEPROG-HTTP-02 — بدنه بر query مقدم است و سقف بدنه 1 مگابایت است — approved
- LAW-BASEPROG-HTTP-03 — شکل پاسخ و خطای HTTP — approved
- LAW-BASEPROG-HTTP-04 — ترتیب middleware: auth، بعد ratelimit، بعد metering — approved
- LAW-BASEPROG-NATS-01 — الگوی subject و نسخه — approved
- LAW-BASEPROG-NATS-02 — دسترسی NATS فقط اعتماد داخلی است؛ هویت هرگز از بدنه خوانده نمی‌شود — approved
- LAW-BASEPROG-NATS-03 — اتصال NATS اختیاری و هویت آن از فایل creds — approved
- LAW-BASEPROG-NATS-04 — رجیستری مرکزی رویداد و یال و ACL سمت سرور | central event and edge registry, server-side ACL — approved
- LAW-BASEPROG-AUTH-01 — credential فقط در هدر و پاسخ 401 یکسان — approved
- LAW-BASEPROG-AUTH-02 — scope و مالک و plan معتبر هر کلید؛ plan ناشناخته رد می‌شود — approved
- LAW-BASEPROG-AUTH-03 — کلید خام هرگز ذخیره/فهرست/لاگ نمی‌شود؛ شناسه هش SHA-256 است — approved
- LAW-BASEPROG-AUTH-04 — ترتیب حل کلید: Redis، بعد fallback استاتیک، با fail-closed روی خطا و revoke — approved
- LAW-BASEPROG-AUTH-05 — ساخت و لغو کلید runtime و اتمیک با Lua؛ کلید فقط تولید سروری server-generated key only — approved
- LAW-BASEPROG-AUTH-06 — مهاجرت کلید قدیمی به رکورد نسخه 2 بدون قطعی و بستن مسیر قدیمی — approved
- LAW-BASEPROG-AUTH-07 — لغو کلید فوری در HTTP و NATS و داخلی؛ کش و نشست لغوشده را قبول نمی‌کند — approved
- LAW-BASEPROG-AUTH-08 — کلید نمونه و پیش‌فرض ناامن هرگز کلید واقعی نمی‌شود | sample and unsafe default keys never become real keys — approved
- LAW-BASEPROG-QUOTA-01 — سقف نرخ بر اساس plan: free برابر 30 و pro برابر 600 در دقیقه — approved
- LAW-BASEPROG-QUOTA-02 — plan ناشناخته رد و سهمیه نامحدود ممنوع؛ خطای Redis fail-closed — approved
- LAW-BASEPROG-QUOTA-03 — metering روزانه به‌ازای کلید و endpoint، بدون TTL و بدون اثر بر پاسخ — approved
- LAW-BASEPROG-ADMIN-01 — مرز پنل با baseProg فقط NATS است — approved
- LAW-BASEPROG-ADMIN-02 — دو فضای کلید جدا؛ کلید پنل با کلید مشتری قاطی نمی‌شود — approved
- LAW-BASEPROG-ADMIN-03 — احراز هویت پنل fail-closed است و پلن در آن نقشی ندارد — approved
- LAW-BASEPROG-ADMIN-04 — probe وضعیت باید سلامت واقعی را از پاسخ خطا جدا کند — draft
- LAW-BASEPROG-ADMIN-05 — تاریخچه وضعیت فقط در حافظه و سقف‌دار است — approved
- LAW-BASEPROG-ADMIN-06 — فید رویداد فهرست ثابت subjectها با preview بریده است — approved
- LAW-BASEPROG-ADMIN-07 — trigger و pause و resume انتشار آتش‌وفراموش‌اند، نه تأیید اجرا — approved
- LAW-BASEPROG-ADMIN-08 — ساخت و لغو کلید مشتری request-reply با پاسخ واقعی است — approved
- LAW-BASEPROG-ADMIN-09 — نمایش admin فقط ماسک‌شده با مالک و scope و سهمیه و وضعیت؛ مقدار کامل کلید هرگز برنمی‌گردد — approved
- LAW-BASEPROG-ADMIN-10 — تنظیمات سرویس فقط‌خواندنی و عکس لحظه استارت است — approved
- LAW-BASEPROG-ADMIN-11 — کاتالوگ نماد currency از پنل زنده و بدون restart عوض می‌شود — approved
- LAW-BASEPROG-ADMIN-12 — دو شکل خطای NATS از هم جداست و قاطی نمی‌شود — approved
- LAW-BASEPROG-ADMIN-13 — subjectهای admin بسته پیش‌فرض‌اند و پنل باید هویت NATS خودش را داشته باشد — approved
- LAW-BASEPROG-ADMIN-14 — عملیات ادمین audit log ماندگار با هویت اپراتور دارد — approved
- LAW-BASEPROG-ADMIN-15 — فهرست‌های سخت‌کد پنل preset هستند، نه منبع حقیقت و نه اجرا — approved
- LAW-BASEPROG-ADMIN-16 — استقرار پنل secret را هرگز جابه‌جا نمی‌کند — approved
- LAW-BASEPROG-ADMIN-17 — صفحه پنل فارسی RTL و تک‌فایل embed شده است — approved
- LAW-BASEPROG-ADMIN-18 — قرارداد ریشه مخزن: دو ماژول، env جدا، secret بیرون از گیت — approved
- LAW-BASEPROG-ADMIN-19 — نشست امن و دامنه پنل عملیات سطح بالاتر — approved
- LAW-BASEPROG-ADMIN-20 — استقرار اتمیک و سلامت و backup و دانلود checksumدار | atomic deploy, health, backup and checksummed downloads — approved
- LAW-BASEPROG-ADMIN-21 — اعتبارسنجی سرور پنل و خطای عمومی و روش صریح هر مسیر | panel server validation, generic errors and explicit methods — approved
- LAW-BASEPROG-SAFEHTTP-01 — تنها فچر مجاز URL کاربر، با سیاست ثابت — approved
- LAW-BASEPROG-SAFEHTTP-02 — آدرس خصوصی/رزروشده هم هنگام validate هم هنگام dial بسته است — approved
- LAW-BASEPROG-SAFEHTTP-03 — سقف حجم و وضعیت پاسخ فچر — approved
- LAW-BASEPROG-SAFEHTTP-04 — پرچم تست AllowPrivate و AllowAnyPort نباید در تولید قابل فعال‌سازی باشد — approved
- LAW-BASEPROG-CONFIG-01 — لایه‌بندی کانفیگ و اولویت env — approved
- LAW-BASEPROG-CONFIG-02 — خطای پارس کانفیگ باید بلند و مانع شروع گمراه‌کننده باشد — approved
- LAW-BASEPROG-CONFIG-03 — اعتبارسنجی مرکزی فقط 4 URL است؛ بقیه مال خود سرویس — approved
- LAW-BASEPROG-CONFIG-04 — کلاینت‌های مشترک یک بار ساخته می‌شوند و fatal یا degrade تصمیم هر سرویس است — approved
- LAW-BASEPROG-CONFIG-05 — secret در کانفیگ با ارجاع *_Env است، با یک استثنای مقدار مستقیم — approved
- LAW-BASEPROG-CONFIG-06 — پیش‌فرض‌های زیرساخت و سرویس‌ها در یک جا و enabled بودن پیش‌فرض — approved
- LAW-BASEPROG-CONFIG-07 — مقدار نامعتبر env نباید بی‌صدا پیش‌فرض شود — approved
- LAW-BASEPROG-CONFIG-08 — شکل کانفیگ سرویس و provider با composition — approved
- LAW-BASEPROG-CONFIG-09 — فایل‌های داده کانفیگ هرکدام قرارداد خودشان را دارند و با ری‌استارت اعمال می‌شوند — approved
- LAW-BASEPROG-DEPLOY-01 — ایمیج دو مرحله‌ای، باینری استاتیک، کاربر nonroot — approved
- LAW-BASEPROG-DEPLOY-02 — همه پورت‌های compose فقط روی localhost و سقف منابع هر سرویس — approved
- LAW-BASEPROG-DEPLOY-03 — روی سرور مشترک، NATS و elasticsearch خود پروژه بالا نمی‌آیند — approved
- LAW-BASEPROG-DEPLOY-04 — دیپلوی هرگز .env را sync نمی‌کند و تنظیم اجباری را پیش از build چک می‌کند | deploy never syncs env and validates required configuration before build — approved
- LAW-BASEPROG-DEPLOY-05 — secret از git و docker و tar بیرون است — approved
- LAW-BASEPROG-CURRENCY-01 — دو سطح مجزا: مصرف‌کننده فقط نماد کانونیک — approved
- LAW-BASEPROG-CURRENCY-02 — هویت منبع هرگز به مصرف‌کننده نمی‌رسد — approved
- LAW-BASEPROG-CURRENCY-03 — کاتالوگ نمادها در Redis است، نه فایل YAML — approved
- LAW-BASEPROG-CURRENCY-04 — شکل نماد کانونیک و ترتیب منابع — approved
- LAW-BASEPROG-CURRENCY-05 — تجمیع: اول تبدیل واحد، بعد ترکیب — approved
- LAW-BASEPROG-CURRENCY-06 — حالت priority و بازگشت fail-open — approved
- LAW-BASEPROG-CURRENCY-07 — تبدیل واحد از هاب IRT با نرخ زنده خود پلتفرم — approved
- LAW-BASEPROG-CURRENCY-08 — واحد نامعلوم حدس زده نمی‌شود — approved
- LAW-BASEPROG-CURRENCY-09 — قیمت تومان/ریال در خروجی تجمیعی عدد صحیح است — approved
- LAW-BASEPROG-CURRENCY-10 — رجیستری منابع و خاموش/روشن کردن با config — approved
- LAW-BASEPROG-CURRENCY-11 — ایجنت‌های دریافت: snapshot دوره‌ای و WebSocket زنده — approved
- LAW-BASEPROG-CURRENCY-12 — نرمال‌سازی واحد در لحظه ورود، per-source — approved
- LAW-BASEPROG-CURRENCY-13 — کیفیت داده: حذف صفر/منفی، پرچم بقیه — approved
- LAW-BASEPROG-CURRENCY-14 — زمان quote باید منطقه زمانی و معنای یکسان داشته باشد — draft
- LAW-BASEPROG-CURRENCY-15 — سلامت منبع از فعالیت واقعی، با آستانه ضریبی — approved
- LAW-BASEPROG-CURRENCY-16 — store ردیس: نوشتن اتمیک، بدون TTL، کلیدها برای همیشه — approved
- LAW-BASEPROG-CURRENCY-17 — تاریخچه Mongo بهترین‌تلاش است و فقط تغییر ثبت می‌شود — approved
- LAW-BASEPROG-CURRENCY-18 — کندل‌ها: شکاف، شکاف می‌ماند — approved
- LAW-BASEPROG-CURRENCY-19 — نگهداری تاریخچه پلکانی و rollup ضدکرش — approved
- LAW-BASEPROG-CURRENCY-20 — رویداد price_changed فقط روی تغییر واقعی قیمت تجمیعی — approved
- LAW-BASEPROG-CURRENCY-21 — رویدادهای خام فقط داخلی‌اند و فقط تغییر را حمل می‌کنند — approved
- LAW-BASEPROG-CURRENCY-22 — نرخ‌های مشتق‌شده: peg تتر و وارون‌سازی فیات، بدون حدس — approved
- LAW-BASEPROG-CURRENCY-23 — کاتالوگ خودکار کریپتو و بازار: فقط ساختن، دست‌نزدن به curated — approved
- LAW-BASEPROG-CURRENCY-24 — قیمت محصول‌های خودمان از لنگر TON مشتق می‌شود — approved
- LAW-BASEPROG-CURRENCY-25 — خواندن عمومی گیت تازگی ندارد؛ مسیر پولی تابع USE-07 است — approved
- LAW-BASEPROG-CURRENCY-26 — نماد gram: منبع، واحد و تازگی — draft
- LAW-BASEPROG-CURRENCY-27 — خطاها صریح‌اند و جایگزین حدسی ندارند — approved
- LAW-BASEPROG-CURRENCY-28 — کلید منبع بیرونی فقط از env و نبودش تنزل آرام است — approved
- LAW-BASEPROG-CURRENCY-29 — نوشتن کاتالوگ فقط داخلی است و بلافاصله اثر می‌کند — approved
- LAW-BASEPROG-CURRENCY-30 — ذخیره قیمت بهینه: کندل دقیقه‌ای، پلکان نگهداری، ایندکس و TTL — approved
- LAW-BASEPROG-CURRENCY-31 — نرخ TON و سن واقعی: گیت تازگی مسیر پولی در خود currency — approved
- LAW-BASEPROG-CURRENCY-32 — تازه‌سازی ظاهری گیت پول را دور نمی‌زند — approved
- LAW-BASEPROG-CDN-01 — دو مسیر جدا: metadata روی JSON، بایت روی listener خام — approved
- LAW-BASEPROG-CDN-02 — آپلود فقط با کلید مجاز، سرو عمومی با شناسه غیرقابل‌حدس — approved
- LAW-BASEPROG-CDN-03 — سقف حجم و رد فایل خالی در آپلود و fetch — approved
- LAW-BASEPROG-CDN-04 — Content-Type آپلود از بایت واقعی، نه ادعای کلاینت — approved
- LAW-BASEPROG-CDN-05 — سرو امن عمومی: nosniff و CSP sandbox و attachment و کش immutable — approved
- LAW-BASEPROG-CDN-06 — ضد traversal: فقط شناسه 32 hex به فایل‌سیستم می‌رسد — approved
- LAW-BASEPROG-CDN-07 — کش pull-through با کلید URL دقیق و بدون دانلود تکراری — approved
- LAW-BASEPROG-CDN-08 — fetch خارجی فقط از کلاینت SSRF-safe مشترک — approved
- LAW-BASEPROG-CDN-09 — مالکیت فایل CDN باید پیش از مصرف چندپروژه‌ای وجود داشته باشد — approved
- LAW-BASEPROG-CDN-10 — ذخیره محلی دیسکی و fatal بودن نبود ذخیره — approved
- LAW-BASEPROG-CHART-01 — مصرف‌کننده فقط نماد می‌دهد، قیمت کار خود سرویس است — approved
- LAW-BASEPROG-CHART-02 — کش کوتاه و تک‌رندری هم‌زمان (singleflight) — approved
- LAW-BASEPROG-CHART-03 — variant جدا برای ارز/زبان/عنوان؛ فقط پیش‌فرض گرم نگه داشته می‌شود — approved
- LAW-BASEPROG-CHART-04 — اولویت درخواست زنده بر گرم‌کردن پس‌زمینه و سقف worker — approved
- LAW-BASEPROG-CHART-05 — قیمت ثابت یعنی بدون رستر، بدون رویداد — approved
- LAW-BASEPROG-CHART-06 — تصویر روی CDN مشترک، نه ذخیره خودش؛ نام فایل یکتا — approved
- LAW-BASEPROG-CHART-07 — مهلت حذف فایل جایگزین و بی‌کار و سقف صف حذف — approved
- LAW-BASEPROG-CHART-08 — مجموعه داغ بر اساس تقاضای اخیر — approved
- LAW-BASEPROG-CHART-09 — رندر SVG به PNG با resvg، بدون جا ماندن فایل، متن escape‌شده — approved
- LAW-BASEPROG-CHART-10 — آیکون best-effort، یک بار fetch، سقف 256KB، داخل SVG — approved
- LAW-BASEPROG-CHART-11 — گرم‌کردن پیش‌نمایش تلگرام قبل از تحویل، best-effort — approved
- LAW-BASEPROG-CHART-12 — سطح عملیاتی داخلی و تاریخ/عدد بومی کارت — approved
- LAW-BASEPROG-TELEGRAM-02 — نوتیفایر قیمت تک‌چت، بدون API خودش — approved
- LAW-BASEPROG-TELEGRAM-03 — خاموشی بی‌خطا در نبود پیکربندی — approved
- LAW-BASEPROG-TELEGRAM-04 — فقط نماد زیر نظر، رویداد خراب اشتراک را نمی‌کشد — approved
- LAW-BASEPROG-TELEGRAM-05 — ارسال فقط sendMessage با توکن در URL و پاسخ محدود — approved
- LAW-BASEPROG-TELEGRAM-06 — قالب پیام: برچسب و واحد و بازه روزانه و وقت تهران — approved
- LAW-BASEPROG-TELEGRAM-07 — اشتراک ماندگار رویدادی، نه poll — approved
- LAW-BASEPROG-TELEGRAM-08 — بدون ذخیره‌سازی و بدون وضعیت بین رویدادها — approved
- LAW-BASEPROG-NEWS-01 — کشف فقط در پس‌زمینه، خواندن فقط محلی — approved
- LAW-BASEPROG-NEWS-02 — انتخاب منبع و بازگشت به Hacker News — approved
- LAW-BASEPROG-NEWS-03 — فید فقط با enabled و انتخاب provider — approved
- LAW-BASEPROG-NEWS-04 — provider مجوزدار بدون کلید رد می‌شود — approved
- LAW-BASEPROG-NEWS-05 — سقف هر فید و شکل candidate — approved
- LAW-BASEPROG-NEWS-06 — Google News همان RSS است — approved
- LAW-BASEPROG-NEWS-07 — هویت مقاله از URL نرمال‌شده — approved
- LAW-BASEPROG-NEWS-08 — شکست جزئی provider چرخه را نمی‌کشد — approved
- LAW-BASEPROG-NEWS-09 — استخراج متن کامل با robots و ادب میزبان — approved
- LAW-BASEPROG-NEWS-10 — آستانه متن و دیوار پرداخت — approved
- LAW-BASEPROG-NEWS-11 — HTML ذخیره‌شده allowlist است — approved
- LAW-BASEPROG-NEWS-12 — همه گرفتن‌های خارجی از safehttp مشترک — approved
- LAW-BASEPROG-NEWS-13 — عکس فقط og:image و فقط برای extracted — approved
- LAW-BASEPROG-NEWS-14 — عکس با هش محتوا یکی می‌شود و کوچک می‌شود — approved
- LAW-BASEPROG-NEWS-15 — نگهداری عکس روزانه و جدا از متن — approved
- LAW-BASEPROG-NEWS-16 — ذخیره اتمیک و تشخیص تغییر — approved
- LAW-BASEPROG-NEWS-17 — فیلتر زبان و کشور و ناشر و وضعیت و تاریخ — approved
- LAW-BASEPROG-NEWS-18 — کش خواندن 10 ثانیه‌ای — approved
- LAW-BASEPROG-NEWS-19 — رویداد فقط summary تغییرکرده — approved
- LAW-BASEPROG-NEWS-20 — Hacker News فقط metadata — approved
- LAW-BASEPROG-NEWS-21 — خطای استخراج به مشتری نمی‌رسد — approved
- LAW-BASEPROG-NEWS-22 — ماتریس اجرای مجوز بازنشر خبر — approved
- LAW-BASEPROG-TRANSLATION-01 — یک provider در هر استقرار، پیش‌فرض LibreTranslate — approved
- LAW-BASEPROG-TRANSLATION-02 — بدون تنظیم صریح، fail-closed — approved
- LAW-BASEPROG-TRANSLATION-03 — هیچ ذخیره پیش‌فرض و هیچ رویداد — approved
- LAW-BASEPROG-TRANSLATION-04 — متن و کلید در log و خطا و رویداد ممنوع — approved
- LAW-BASEPROG-TRANSLATION-05 — کش متن فقط با override صریح — approved
- LAW-BASEPROG-TRANSLATION-06 — شکل درخواست: دقیقاً یکی از text و texts — approved
- LAW-BASEPROG-TRANSLATION-07 — سقف اندازه و قطعه و UTF-8 قبل از provider — approved
- LAW-BASEPROG-TRANSLATION-08 — زبان مبدأ و مقصد — approved
- LAW-BASEPROG-TRANSLATION-09 — تشخیص زبان فقط از provider — approved
- LAW-BASEPROG-TRANSLATION-10 — DeepL تشخیص را با ترجمه به EN می‌گیرد — approved
- LAW-BASEPROG-TRANSLATION-11 — کلید google در query و دفاع در خطا — approved
- LAW-BASEPROG-TRANSLATION-12 — تلاش دوباره محدود و سقف پاسخ — approved
- LAW-BASEPROG-TRANSLATION-13 — فهرست زبان‌ها در حافظه کش می‌شود — approved
- LAW-BASEPROG-TRANSLATION-14 — پاسخ خالی provider یعنی پاسخ بد، جز LibreTranslate — approved
- LAW-BASEPROG-DICTIONARY-01 — منبع اصلی MediaWiki، fallback فقط انگلیسی — approved
- LAW-BASEPROG-DICTIONARY-02 — هرگز جایگزینی زبان دیگر — approved
- LAW-BASEPROG-DICTIONARY-03 — زبان‌ها از ثبت ثابت و فهرست استقرار — approved
- LAW-BASEPROG-DICTIONARY-04 — نرمال‌سازی واژه NFC و سقف 64 — approved
- LAW-BASEPROG-DICTIONARY-05 — هویت entry از منبع و زبان و واژه و نقش — approved
- LAW-BASEPROG-DICTIONARY-06 — فقط متن ساده، بدون هیچ markup — approved
- LAW-BASEPROG-DICTIONARY-07 — مجوز و انتساب همراه مدخل — approved
- LAW-BASEPROG-DICTIONARY-08 — اول کش، بعد انبار، بعد provider زنده — approved
- LAW-BASEPROG-DICTIONARY-09 — کلید کش جدا برای نوع و زبان و provider — approved
- LAW-BASEPROG-DICTIONARY-10 — پیش‌گرم‌سازی فقط واژه‌های تنظیم‌شده — approved
- LAW-BASEPROG-DICTIONARY-11 — رویداد مدخل کاملِ تغییرکرده — approved
- LAW-BASEPROG-DICTIONARY-12 — جست‌وجو فقط عنوان و فقط mediawiki — approved
- LAW-BASEPROG-DICTIONARY-13 — related خالی خطا نیست، واژه ناشناخته 404 است — approved
- LAW-BASEPROG-DICTIONARY-14 — گرفتن provider محدود و تلاش دوباره — approved
- LAW-BASEPROG-DICTIONARY-15 — انبار Mongo با ایندکس واژه و زبان — approved
- LAW-BASEPROG-MOVIES-01 — منبع و شکل ingestion از TMDB — approved
- LAW-BASEPROG-MOVIES-02 — کلید TMDB و نبودنش — approved
- LAW-BASEPROG-MOVIES-03 — چرخه ایجنت، cursor و overlap — approved
- LAW-BASEPROG-MOVIES-04 — endpointها و شکل پاسخ — approved
- LAW-BASEPROG-MOVIES-05 — فیلتر و صفحه‌بندی list — approved
- LAW-BASEPROG-MOVIES-06 — جست‌وجو فقط محلی — approved
- LAW-BASEPROG-MOVIES-07 — کش لیست — approved
- LAW-BASEPROG-MOVIES-08 — تشخیص تغییر و رویداد — approved
- LAW-BASEPROG-MOVIES-09 — نرمال‌سازی و attribution — approved
- LAW-BASEPROG-MOVIES-10 — retry و سقف پاسخ TMDB — approved
- LAW-BASEPROG-MUSIC-01 — منبع و پنجره افزایشی — approved
- LAW-BASEPROG-MUSIC-02 — فعال‌سازی و User-Agent الزامی — approved
- LAW-BASEPROG-MUSIC-03 — cursor و overlap — approved
- LAW-BASEPROG-MUSIC-04 — endpointها و شکل پاسخ — approved
- LAW-BASEPROG-MUSIC-05 — شناسه MBID — approved
- LAW-BASEPROG-MUSIC-06 — فیلتر list — approved
- LAW-BASEPROG-MUSIC-07 — کاور فقط URL — approved
- LAW-BASEPROG-MUSIC-08 — کش و رویداد — approved
- LAW-BASEPROG-MUSIC-09 — نرمال‌سازی رکوردها — approved
- LAW-BASEPROG-MUSIC-10 — retry و سقف پاسخ MusicBrainz — approved
- LAW-BASEPROG-JOKES-01 — سه منبع، بدون کلید — approved
- LAW-BASEPROG-JOKES-02 — داده محلی corpus — approved
- LAW-BASEPROG-JOKES-03 — JokeAPI — approved
- LAW-BASEPROG-JOKES-04 — icanhazdadjoke — approved
- LAW-BASEPROG-JOKES-05 — شناسه محتوایی و دیدوپ — approved
- LAW-BASEPROG-JOKES-06 — دروازه ایمنی و پذیرش — approved
- LAW-BASEPROG-JOKES-07 — endpointها و شکل پاسخ — approved
- LAW-BASEPROG-JOKES-08 — search روی Elasticsearch، بقیه روی Mongo — approved
- LAW-BASEPROG-JOKES-09 — چرخه sync و رویداد — approved
- LAW-BASEPROG-JOKES-10 — کش random/search — approved
- LAW-BASEPROG-FORTUNE-01 — منبع گنجور، بدون کلید و بدون داده محلی — approved
- LAW-BASEPROG-FORTUNE-02 — فقط متن اصیل، بدون تفسیر — approved
- LAW-BASEPROG-FORTUNE-03 — disclaimer اجباری — approved
- LAW-BASEPROG-FORTUNE-04 — endpointها و شکل پاسخ — approved
- LAW-BASEPROG-FORTUNE-05 — انتخاب تصادفی بی‌طرف — approved
- LAW-BASEPROG-FORTUNE-06 — انتخاب روزانه دترمینیستیک تهران — approved
- LAW-BASEPROG-FORTUNE-07 — چرخه sync و بودجه زمانی جدا — approved
- LAW-BASEPROG-FORTUNE-08 — تشخیص تغییر، کش و رویداد — approved
- LAW-BASEPROG-FORTUNE-09 — یکتایی order و poem_id — approved
- LAW-BASEPROG-WEATHER-01 — درخواست‌محور، بدون ایجنت و رویداد و Mongo — approved
- LAW-BASEPROG-WEATHER-02 — منبع بدون کلید — approved
- LAW-BASEPROG-WEATHER-03 — endpointها و ثبت مشروط air-quality — approved
- LAW-BASEPROG-WEATHER-04 — geocode — approved
- LAW-BASEPROG-WEATHER-05 — تعیین مکان — approved
- LAW-BASEPROG-WEATHER-06 — واحدها و timezone صریح — approved
- LAW-BASEPROG-WEATHER-07 — شکل پاسخ current/forecast/air-quality و disclaimer — approved
- LAW-BASEPROG-WEATHER-08 — سقف forecast و allow-list فیلدها — approved
- LAW-BASEPROG-WEATHER-09 — کش fail-open با TTL ثابت — approved
- LAW-BASEPROG-WEATHER-10 — retry و نگاشت خطای provider — approved
- LAW-BASEPROG-USE-01 — baseprog خانه مشترک همه پروژه‌های مالک است؛ نیاز مشترک یک بار آنجا ساخته می‌شود — approved
- LAW-BASEPROG-USE-02 — استفاده فقط طبق قرارداد مصوب: هر سرویس و پروژه از baseprog فقط از مسیر مجاز استفاده می‌کند — approved
- LAW-BASEPROG-USE-03 — قرارداد مصرف‌کننده نسخه‌دار است و این چرخه روی نسخه 1 قفل است — approved
- LAW-BASEPROG-USE-04 — هویت مصرف‌کننده فقط از credential خودش می‌آید، هرگز از بدنه درخواست — approved
- LAW-BASEPROG-USE-05 — سهمیه و scope هر مصرف‌کننده جدا، صریح و پیش‌فرض بسته است — draft
- LAW-BASEPROG-USE-06 — کلید API مصرف‌کننده: فقط هدر، فقط هش در ذخیره، ساخت و لغو حسابرسی‌پذیر — approved
- LAW-BASEPROG-USE-07 — نرخ TON در مسیر پولی با کهنگی بیش از 5 دقیقه fail-closed است — approved
- LAW-BASEPROG-USE-08 — دور زدن baseprog ممنوع: نه Redis و Mongo و منبع بیرونی مستقیم، نه کپی قانون در مصرف‌کننده — approved
- LAW-BASEPROG-USE-09 — مصرف‌کننده تازه اول سند استفاده و قوانین نسخه و رجیستری انتشار را می‌خواند — approved
- LAW-BASEPROG-USE-10 — انتشار قانون: هر قانون مصوب به همه پروژه‌های استفاده‌کننده داده و در آن‌ها اعمال می‌شود — approved
- LAW-BASEPROG-USE-11 — قوانین نسخه 1 جدا نگه داشته می‌شوند و تاریخچه هیچ نسخه‌ای پاک نمی‌شود — approved
- LAW-BASEPROG-USE-12 — تقدم قانون عمومی و گذار زبان قانون — approved
- LAW-BASEPROG-USE-13 — رجیستری اتصال خارجی و استثنای امضای قالب‌دار — approved
- LAW-BASEPROG-TELEGRAM-09 — بخش اکانت‌های تلگرامی داخل baseprog است و مصرف‌کننده فقط نتیجه مجاز می‌گیرد — approved
- LAW-BASEPROG-TELEGRAM-10 — credential و session اکانت هرگز متن ساده و هرگز بیرون مسیر مجاز baseprog نمی‌رود — approved
- LAW-BASEPROG-TELEGRAM-11 — اجاره اختصاصی اکانت: یک سرویس تا آزادسازی مالک یا همان سرویس مالک اجاره است — draft
- LAW-BASEPROG-TELEGRAM-12 — اجاره مدت‌دار اکانت شروع و پایان دارد و در پایان خودکار آزاد می‌شود — draft
- LAW-BASEPROG-TELEGRAM-13 — واگذاری هم‌زمان یک اکانت ممنوع است؛ درخواست دوم رد یا صف می‌شود — draft
- LAW-BASEPROG-TELEGRAM-14 — چرخه اجاره: رزرو، تحویل، تمدید پیش از انقضا، لغو، انقضا و قطع گیرنده قبلی — draft
- LAW-BASEPROG-TELEGRAM-15 — تحویل امن اکانت: امن‌سازی نشست پیش از واگذاری بعدی و هویت گیرنده از credential خودش — draft
- LAW-BASEPROG-TELEGRAM-16 — سابقه حسابرسی اکانت و اجاره کامل و دست‌نخورده می‌ماند — draft
- LAW-BASEPROG-TRAFFIC-01 — مصرف ترافیک هر پروژه جدا، دانلود و آپلود جدا — approved
- LAW-BASEPROG-TRAFFIC-02 — بایت شمرده‌شده payload واقعی هر leg است؛ سربار پروتکل شمرده نمی‌شود — approved
- LAW-BASEPROG-TRAFFIC-03 — دانلود بیرونی و تحویل به پروژه دو leg جدا هستند و هر leg فقط یک بار شمرده می‌شود — approved
- LAW-BASEPROG-TRAFFIC-04 — نسبت دادن فقط از هویت credential است، نه ادعای بدنه — approved
- LAW-BASEPROG-TRAFFIC-05 — هویت پروژه و instance در credential و context هر دو transport و مالک فایل CDN — draft
- LAW-BASEPROG-TRAFFIC-06 — اندازه‌گیری بایت در همه مسیرها: HTTP و NATS و CDN خام و فچ و آپلود بیرونی — draft
- LAW-BASEPROG-TRAFFIC-07 — سابقه حسابرسی هر عملیات و گزارش تجمیعی با شناسه یکتا — draft
- LAW-BASEPROG-TRAFFIC-08 — پروژه فقط مصرف خودش را می‌بیند و گزارش مصرف حق اوست — approved
- LAW-BASEPROG-TRAFFIC-09 — قرارداد رسمی خواندن مصرف و گزارش دوره‌ای — draft
- LAW-BASEPROG-TRAFFIC-10 — یک مصرف، یک بار و یک جا کسر می‌شود: موجودی مشترک CreatorBot — approved
- LAW-BASEPROG-TRAFFIC-11 — ارسال گزارش با outbox ماندگار، تأیید و تطبیق — draft
- LAW-BASEPROG-TRAFFIC-12 — موجودی ناکافی fail-closed است: رزرو پیش از مصرف و قطع در سقف — approved
- LAW-BASEPROG-TRAFFIC-13 — قانون ترافیک در نسخه جاری قرارداد استفاده و تابع انتشار است — approved
- LAW-BASEPROG-TRAFFIC-14 — قرارداد ارسال گزارش مصرف دانلود و آپلود به پروژه درخواست‌کننده — approved
- LAW-BASEPROG-TRAFFIC-15 — پیوند reservation و report و کسر یک‌باره — approved
- LAW-BASEPROG-STT-01 — تبدیل صدا به متن (speech to text) با TinyASR، سرویس مرکزی سیزدهم baseprog است — approved
- LAW-BASEPROG-STT-02 — موتور پیش‌فرض فارسی TinyASR مدل fa است؛ faster-whisper-small پیش‌فرض فارسی نیست — approved
- LAW-BASEPROG-STT-03 — مجوز GPL بایندینگ پایتون: فقط سرویس مرکزی، هرگز کانتینر مشتری — approved
- LAW-BASEPROG-STT-04 — حریم خصوصی ویس: فقط همان درخواست، بعد حذف؛ روی سرور مشتری نمی‌نشیند — approved
- LAW-BASEPROG-STT-05 — موازی‌سازی با worker جدا: threads=1 و تعداد worker برابر هسته واقعی — approved
- LAW-BASEPROG-STT-06 — سهمیه و هویت و کسر اتمیک پیش از تبدیل، fail-closed — approved
- LAW-BASEPROG-STT-07 — قرارداد رسمی NATS و شکل پاسخ و خطا و timeout — draft
- LAW-BASEPROG-STT-08 — فرایند worker و صف محدود و حذف اثبات‌پذیر ویس — draft
- LAW-BASEPROG-STT-09 — مدل با هش pinشده و نسخه و سند مجوز هر جزء — draft
- LAW-BASEPROG-STT-10 — سازوکار سهمیه و رزرو و گزارش ترافیک تبدیل — draft
- LAW-BASEPROG-STT-11 — تست فارسی و معیار پذیرش و بازرس پیش از روشن‌شدن — draft
- LAW-BASEPROG-STT-12 — ورود به گراف و سند استفاده و نسخه جاری و انتشار به مصرف‌کننده‌ها — approved
- LAW-BASEPROG-INTERNAL-01 — ارتباط داخلی سرویس‌ها مجاز و لازم است؛ فقط روی نقشه یال‌های مجاز (internal service communication, music to stt) — approved
- LAW-BASEPROG-INTERNAL-02 — مسیر داخلی از مصرف‌کننده بیرونی جداست؛ subject و endpoint داخلی برای بیرونی باز نیست — approved
- LAW-BASEPROG-INTERNAL-03 — هویت داخلی واقعی با creds هر سرویس و ACL سمت سرور؛ پرچم Internal و ادعای بدنه هویت نیست — approved
- LAW-BASEPROG-INTERNAL-04 — کمترین اجازه روی هر یال: جهت و عمل مشخص، پیش‌فرض بسته — approved
- LAW-BASEPROG-INTERNAL-05 — زنجیره داخلی راه دور زدن مجوز و سهمیه و ترافیک نیست؛ مصرف نهایی یک بار به آغازگر نسبت داده می‌شود — approved
- LAW-BASEPROG-INTERNAL-06 — هویت پروژه در زنجیره با زمینه واگذاری امضاشده حفظ می‌شود، بدون دادن credential پروژه — approved
- LAW-BASEPROG-INTERNAL-07 — خطا و تازگی در زنجیره: عدد حدسی ممنوع، خطا طبق قرارداد، مسیر پولی fail-closed — approved
- LAW-BASEPROG-INTERNAL-08 — یال داخل‌پروسه‌ای هم یال است: closure مستقیم جای قرارداد و چک را نمی‌گیرد — approved
- LAW-BASEPROG-INTERNAL-09 — یال تازه اول قانون و گراف، بعد کد؛ نقشه و ACL و تست منفی با هم حرکت می‌کنند — approved
- LAW-BASEPROG-INTERNAL-10 — یال موزیک به تبدیل صدا از حالا قانون دارد و تا ساخته‌شدن سرویس، زنده فرض نمی‌شود — approved
- LAW-BASEPROG-INTERNAL-11 — معادل اثبات‌شده جدایی مستاجر در دیتابیس غیر SQL — approved
- LAW-BASEPROG-INTERNAL-12 — هویت داخلی هر سرویس و پنل و ایجنت، ACL سمت سرور و زمینه واگذاری امضاشده | internal identity per service panel and agent, server-side ACL, signed delegation — approved
- LAW-BASEPROG-API-01 — ارکستر OTP با کلید مشتری و جایگزینی کانال — draft
- LAW-BASEPROG-API-02 — ایمیل تراکنشی مشترک با دامنه تأییدشده و سرکوب آدرس بد — draft
- LAW-BASEPROG-API-03 — درگاه هوش مصنوعی متنی با مدل پیش‌فرض ارزان و سقف سخت هزینه — draft
- LAW-BASEPROG-API-04 — متن به گفتار فارسی با صدای مجاز و سهمیه نویسه — draft
- LAW-BASEPROG-API-05 — OCR متصل به فایل cdn با سهمیه واحد و حذف روشن — draft
- LAW-BASEPROG-API-06 — امتیاز ریسک ثبت‌نام از ایمیل و شماره و IP، بدون مسدودسازی تک‌نشانه — approved
- LAW-BASEPROG-API-07 — جعبه‌ابزار قطعی ایرانی و تقویم شمسی داخل اشتراک پایه — approved
- LAW-BASEPROG-API-08 — لینک کوتاه و QR پویا روی دامنه خود مالک با ضد فیشینگ — approved
- LAW-BASEPROG-API-09 — تبدیل فایل و رسانه و PDF و اسکرین‌شات با موتور خود baseprog — draft
- LAW-BASEPROG-API-10 — داده ورزشی زنده با کش مشترک و بدون odds — draft
- LAW-BASEPROG-API-11 — API امتیاز آنتی‌اسپم گروه تلگرام با دلیل و راه اعتراض — draft
- LAW-BASEPROG-API-12 — نقشه و آدرس خودمیزبان و ایرانی با کلید مشتری، در باندل داده محلی — draft
- LAW-BASEPROG-API-13 — ارتقای currency و chart: تاریخچه تمیز و هشدار و وب‌هوک با زمان و منبع هر قیمت — draft
- LAW-BASEPROG-API-14 — ارتقای news: جست‌وجو و دسته‌بندی و خلاصه و ترجمه با تیتر و پیوند منبع — draft
- LAW-BASEPROG-API-15 — ارتقای weather: هشدار و پیش‌بینی کوتاه و محیط داخل همان weather — draft
- LAW-BASEPROG-API-16 — صف ارسال مشترک telegram با اولویت تراکنشی و سقف ستاره — approved

- LAW-BASEPROG-NIL-01 — نیل ایجنت سرویس مشترک چهاردهم baseprog است و مرز پلتفرم ربات جدا می‌ماند | nil agent is the fourteenth shared baseprog service and the bot-platform boundary stays separate — approved
- LAW-BASEPROG-NIL-02 — قرارداد رسمی svc.v1.nil با chat و status و usage و policy و settings | official svc.v1.nil contract with chat status usage policy and settings — approved
- LAW-BASEPROG-NIL-03 — هویت فقط از credential و envelope امضاشده و یال busid و ACL | identity only from credential with signed envelope busid edges and ACL — approved
- LAW-BASEPROG-NIL-04 — جداسازی پروژه و داده و حافظه و دانش با project_id و RLS و قرنطینه دانش قدیمی | project data memory and knowledge isolation with project_id RLS and legacy knowledge quarantine — approved
- LAW-BASEPROG-NIL-05 — قوانین سه بخش مالک فقط با خروجی نسخه‌دار زنده منتقل می‌شود و بند حذف‌شده هرگز برنمی‌گردد | owner three-section policy moves only by versioned live export and the deleted clause never returns — approved
- LAW-BASEPROG-NIL-06 — کلید ارائه‌دهنده مهرشده و write-only و هرگز به مصرف‌کننده نمی‌رسد | provider key sealed write-only and never reaches the consumer — approved
- LAW-BASEPROG-NIL-07 — سهمیه و سقف هزینه هر پروژه و رزرو و تسویه و ترافیک و کسر یک جا با report_id | per-project quota and cost cap with reserve settle traffic and single deduction by report_id — approved
- LAW-BASEPROG-NIL-08 — ابزار و دستور و پروژه تازه فقط از manifest و رجیستری و دروازه دادگاه | new tool command and project only through manifest registry and court gate — approved
- LAW-BASEPROG-NIL-09 — کاتالوگ بسته دستور و سطح ریسک و فهرست هرگز و تأیید حساس و audit هر دستور | closed command catalog risk levels never list sensitive confirmation and audit of every command — approved
- LAW-BASEPROG-NIL-10 — زمینه واگذاری امضاشده جای Owner در بدنه nilops را می‌گیرد | signed delegation context replaces the Owner field in the nilops body — approved
- LAW-BASEPROG-NIL-11 — کانال تلگرام عمومی با توکن هر پروژه و زمینه پروژه و متن بدون بریدگی | general Telegram channel with per-project token project context and untruncated text — approved
- LAW-BASEPROG-NIL-12 — مانیتورینگ نیل فقط خواندنی از بروکر هر پروژه است و منبع حقیقت پروژه می‌ماند | nil monitoring is read-only through each project broker and the project stays source of truth — approved
- LAW-BASEPROG-NIL-13 — CRM مشترک فقط اشتراک مالک و در این انتقال فقط اسکلت با داده جعلی | shared CRM sells only the owner subscription and this transfer builds only a fake-data skeleton — approved
- LAW-BASEPROG-NIL-14 — API مدیریت عمومی نیل در baseprog-admin و پنل پلتفرم فقط آداپتور قرارداد رسمی | general nil management API in baseprog-admin and platform panel only as official-contract adapter — approved
- LAW-BASEPROG-NIL-15 — شبیه‌ساز و دروازه تست هر قابلیت و بررسی چندنفره و skip قرمز است | simulator and test gate for every capability with multi-role review and red skip — approved
- LAW-BASEPROG-NIL-16 — شرایط P0 استفاده واقعی در برابر انتقال محلی با داده جعلی | P0 conditions for real use versus local transfer with fake data — approved
- LAW-BASEPROG-NIL-17 — عملیات نیل واحد منطقی و چند پروسه اعتماد جدا و برش بدون دو منطق زنده | nil operations as one logical unit with separate trust processes and cutover without two live logics — approved
- LAW-BASEPROG-NIL-18 — قانون نیل اول در گراف و سند استفاده و انتشار و dissent حذف نمی‌شود | nil law first in graph usage and propagation and dissent is never deleted — approved

- LAW-BASEPROG-DISK-01 — سقف دیسک هر سرویس 2 GB، اندازه‌گیری و هشدار و نوشتن fail-closed | per-service 2 GB disk cap with measurement warning and fail-closed writes — approved

## مدخل قوانین

## بخش CORE

### LAW-BASEPROG-CORE-01 — قرارداد سرویس و endpoint یکسان برای هر دو transport
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هسته و ثبت سرویس و transportهای baseProg و همه سرویس‌های ثبت‌شده در آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سرویس `Name/Version/Endpoints/Agents` می‌دهد؛ handler فقط JSON خام می‌گیرد و JSON خام برمی‌گرداند و همان handler هم HTTP هم NATS را سرو می‌کند. افزودن سرویس یک `Register` است و transportها از Registry ساخته می‌شوند؛ در `main` دقیقاً 12 سرویس ثبت می‌شود: currency, news, movies, music, jokes, fortune, weather, dictionary, translation, telegram, cdn, chart.
- جای زندگی: `baseProg/internal/core/service.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: غیرمستقیم در `baseProg/internal/core/agent_test.go:23-31` و `baseProg/internal/core/transport/httpapi/internal_endpoints_test.go:12-17`؛ تست ثبت 12 سرویس و یکتایی نام/نسخه/endpoint وجود ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ثبت سرویس، رجیستری | service registry, handler, transport-agnostic

### LAW-BASEPROG-CORE-02 — endpoint داخلی فقط NATS است و روی HTTP اصلاً route ندارد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هسته و ثبت سرویس و transportهای baseProg و همه سرویس‌های ثبت‌شده در آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Endpoint.Internal=true` یعنی روی NATS با subject عمومی ثبت می‌شود ولی هیچ route HTTP نمی‌گیرد؛ دارنده API key تحت هیچ credentialی از HTTP به آن نمی‌رسد. دلیل اعلام‌شده در کد: افشای کلید خام provider و نام منبع قیمت.
- جای زندگی: `baseProg/internal/core/service.go`، `baseProg/internal/core/transport/httpapi/server.go`، `baseProg/internal/core/transport/natsapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/core/transport/httpapi/internal_endpoints_test.go:26-53` (404 برای داخلی، route برای عمومی).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: داخلی، فقط ناتس | internal endpoint, NATS-only, no HTTP route

### LAW-BASEPROG-CORE-03 — خطای sentinel تنها قرارداد نگاشت وضعیت است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هسته و ثبت سرویس و transportهای baseProg و همه سرویس‌های ثبت‌شده در آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): Only the sentinel mapping crosses the transport boundary: ErrNotFound is 404, ErrBadRequest is 400, everything else is 500 (HTTP status or the same code as a NATS string). The customer never receives the raw internal error text, a provider name, a URL, or a credential; the response carries a generic message plus a correlation id, and the raw error stays in server logs under that id. Audit entries record the error code/class, never the raw error text. اصلاحیه موج 1 هسته (A2-P1-04): متن خام خطا در پاسخ و audit ممنوع شد.
- جای زندگی: `baseProg/internal/core/service.go`، `baseProg/internal/core/transport/httpapi/server.go`، `baseProg/internal/core/transport/natsapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست منفی موج 1: خطای handler با متن داخلی و credential ساختگی در پاسخ HTTP و NATS و audit دیده نمی‌شود و فقط پیام عمومی و شناسه پیگیری برمی‌گردد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کد خطا، نگاشت وضعیت | sentinel error, status mapping

### LAW-BASEPROG-CORE-04 — نقش پروسه: all/worker/api
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هسته و ثبت سرویس و transportهای baseProg و همه سرویس‌های ثبت‌شده در آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `ROLE=all` ایجنت+transport، `worker` فقط ایجنت، `api` فقط transport؛ مقدار نامعتبر `log.Fatalf`. همه سرویس‌ها در هر نقشی Register می‌شوند و نقش فقط اجرا را کنترل می‌کند. worker-only بعد از شروع ایجنت‌ها روی ctx می‌ایستد و هیچ listenerی ندارد.
- جای زندگی: `baseProg/internal/platform/config/config.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: جزئی — `baseProg/internal/platform/config/config_test.go:5-16` فقط parseRole معتبرها؛ رفتار نقش و مقدار نامعتبر تست ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: خاموش‌کردن تمیز مهلت جدا هر سرور و گزارش خطا و صبر پایان ایجنت و بستن کلاینت‌های Redis و Mongo و Elasticsearch دارد و خطای listener پروسه را با log.Fatalf نمی‌خواباند (A2-P2-16). کلیدواژه موج 2: خاموشی تمیز SIGTERM | wave2 graceful shutdown closes clients
- کلیدواژه: نقش، ورکر، ای‌پی‌آی | role, worker, api, all

### LAW-BASEPROG-CORE-07 — corpus جوک فارسی با مجوز و provenance صریح
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هسته و ثبت سرویس و transportهای baseProg و همه سرویس‌های ثبت‌شده در آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `data/jokes/fa.json` دارای language و license برابر CC0-1.0 و متن attribution و 16 جوک با category است؛ قاعده ثبت‌شده در خود فایل: ورودی جدید یا اصل باشد یا منبع و مجوزش همان‌جا نام برده شود. مسیر پیش‌فرض corpus همین فایل است ولی در ایمیج docker کپی نمی‌شود (DEPLOY-01).
- جای زندگی: `baseProg/data/jokes/fa.json`، `baseProg/internal/platform/config/defaults.go`، `baseProg/Dockerfile`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد در این بخش.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: corpus جوک فارسی با مجوزش داخل ایمیج یا مسیر config است و نبودش در شروع روشن گزارش می‌شود (A2-P1-20). کلیدواژه موج 2: corpus داخل ایمیج | wave2 jokes corpus inside image
- کلیدواژه: پیکره جوک، مجوز | jokes corpus, CC0, provenance

## بخش AGENT

### LAW-BASEPROG-AGENT-01 — ایجنت بلافاصله یک بار، بعد روی interval خودش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ایجنت‌های پس‌زمینه همه سرویس‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر ایجنت یک goroutine دارد؛ اول فوری اجرا می‌شود، بعد با ticker روی `Interval()`؛ خطای Run فقط لاگ می‌شود و حلقه ادامه دارد؛ لغو ctx حلقه را می‌بندد. اجرای یک ایجنت با خودش هم‌پوشان نمی‌شود چون حلقه ترتیبی است و اجرای طولانی tick بعدی را عقب می‌اندازد.
- جای زندگی: `baseProg/internal/core/agent.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد برای اجرای فوری — `baseProg/internal/core/agent_test.go:33-49`؛ خطا/لغو/interval صفر تست ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: interval نامثبت در ثبت رد می‌شود، panic ایجنت recover و ثبت می‌شود و پروسه و ایجنت دیگر نمی‌خوابد، هر اجرا مهلت و jitter شروع و backoff خطا دارد (A2-P1-08). کلیدواژه موج 2: panic ایجنت پروسه را نمی‌خواباند | wave2 agent panic recover backoff jitter timeout
- کلیدواژه: ایجنت پس‌زمینه، فاصله اجرا | agent, scheduler, interval, ticker

### LAW-BASEPROG-AGENT-02 — trigger دستی غیرمسدودکننده و حداکثر یک اجرای معلق
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ایجنت‌های پس‌زمینه همه سرویس‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Trigger(service, agent)` اجرای فوری می‌خواهد؛ کانال buffered با ظرفیت 1 است، پس trigger وسط اجرا یک بار به یاد می‌ماند و انباشته نمی‌شود؛ trigger دستی تایمر را reset می‌کند تا tick عادی بلافاصله بعدش نیاید؛ نام ناشناخته `false` برمی‌گرداند.
- جای زندگی: `baseProg/internal/core/agent.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/core/agent_test.go:51-103`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اجرای دستی، تریگر | trigger, run now, non-blocking

### LAW-BASEPROG-AGENT-03 — pause فقط اجرای بعدی را رد می‌کند، اجرای جاری را قطع نمی‌کند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ایجنت‌های پس‌زمینه همه سرویس‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Pause/Resume` با کلید `service/agent`؛ ایجنت paused همچنان goroutine و ticker دارد ولی `run` را رد می‌کند؛ trigger در حالت pause پذیرفته و بی‌اثر می‌شود؛ نام ناشناخته `false`.
- جای زندگی: `baseProg/internal/core/agent.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/core/agent_test.go:105-144`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: توقف موقت ایجنت | pause, resume agent

## بخش HTTP

### LAW-BASEPROG-HTTP-01 — الگوی مسیر و healthz عمومی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سطح HTTP مصرف‌کننده و همه endpointهای عمومی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): Every public endpoint is `/{version}/{service}/{endpoint}`. Liveness (`GET /healthz`) only proves the process is up; readiness (`GET /readyz`) additionally requires the shared Redis client to answer, and returns 503 while it does not, so a process that started without Redis never reports ready and recovers without restart when Redis returns. The default bind is loopback; a wider bind is an explicit operator choice behind TLS termination. اصلاحیه موج 1 هسته (A2-P1-03 و A2-P1-14): آمادگی readiness جدا از liveness و bind پیش‌فرض لوکال است.
- جای زندگی: `baseProg/internal/core/transport/httpapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: جزئی — route عمومی/داخلی در internal_endpoints_test؛ healthz و متدها تست ندارند.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: آمادگی، readiness، سلامت، مسیر | readiness, آمادگی, healthz, readyz, liveness, HTTP route

### LAW-BASEPROG-HTTP-02 — بدنه بر query مقدم است و سقف بدنه 1 مگابایت است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سطح HTTP مصرف‌کننده و همه endpointهای عمومی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر بدنه غیرخالی باشد همان JSON خام handler می‌شود و query نادیده گرفته می‌شود؛ اگر بدنه خالی باشد query به شیء JSON تخت رشته‌ای تبدیل می‌شود و از هر کلید فقط مقدار اول می‌ماند؛ نه بدنه نه query یعنی `nil`. بدنه با `MaxBytesReader` سقف `1<<20` بایت دارد و خطای خواندن 400 می‌شود.
- جای زندگی: `baseProg/internal/core/transport/httpapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: بدنه درخواست، کوئری، سقف حجم | request body, query folding, max bytes

### LAW-BASEPROG-HTTP-03 — شکل پاسخ و خطای HTTP
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سطح HTTP مصرف‌کننده و همه endpointهای عمومی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): A successful response is the handler bytes as JSON without an envelope; an error is a generic message with a correlation id, never the raw internal error (CORE-03). The server sets header, read, write and idle timeouts, every handler runs under a deadline context on both transports, and a handler panic is recovered into a generic 500 while traffic recording still runs with a detached deadline context. اصلاحیه موج 1 هسته (A2-P1-14 و A2-P1-15).
- جای زندگی: `baseProg/internal/core/transport/httpapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شکل پاسخ، پاکت خطا | response shape, error envelope

### LAW-BASEPROG-HTTP-04 — ترتیب middleware: auth، بعد ratelimit، بعد metering
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سطح HTTP مصرف‌کننده و همه endpointهای عمومی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: زنجیره از بیرون به درون Auth سپس RateLimit سپس Metering سپس handler است؛ پس درخواست بی‌کلید یا ردشده با 429 اصلاً metering نمی‌شود و metering فقط درخواست عبورکرده از auth و ratelimit را می‌شمارد (حتی اگر handler خطا بدهد).
- جای زندگی: `baseProg/internal/core/transport/httpapi/server.go`، `baseProg/internal/core/transport/httpapi/metering.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (هر middleware جدا تست شده، ترتیب نه).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: میان‌افزار، ترتیب | middleware order

## بخش NATS

### LAW-BASEPROG-NATS-01 — الگوی subject و نسخه
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سطح NATS و subjectهای svc.v1 و رویدادها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر endpoint (عمومی و داخلی) روی `svc.{version}.{service}.{endpoint}` با request-reply و micro API ثبت می‌شود؛ عملاً `svc.v1.<service>.<endpoint>`. نام micro service همان نام سرویس و نسخه semverشده است (`v1` به `1.0.0`) و metadata فقط `platform=baseProg` دارد. چند نمونه با queue group بار را پخش می‌کنند.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (پوشه natsapi فایل تست ندارد).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سابجکت ناتس، نسخه یک | NATS subject, svc.v1, micro service

### LAW-BASEPROG-NATS-02 — دسترسی NATS فقط اعتماد داخلی است؛ هویت هرگز از بدنه خوانده نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه موج 0 مرز باس و هویت داخلی.
- دامنه: سطح NATS و subjectهای svc.v1 و رویدادها.
- قانون (Rule): Every svc.v1 request carries a signed envelope from an identity with a registered edge to that exact subject. The named consumer project on a public endpoint must additionally present the same X-API-Key identity, plan, scope, revocation check, shared quota, and traffic attribution as HTTP; its bus credential alone never bypasses them, and an unsigned API key is rejected. A signed internal chain is authorized by its edge alone. An internal endpoint admits only a signed admin-panel delegation with operator, admin/readonly role, and scope equal to the subject; writes require admin. There is no shared internal or admin token, identity never comes from the body, and an identity field in an effectful body is rejected (LAW-BASEPROG-INTERNAL-12).
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/internal/platform/busid/`
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص یکتای P0 مرز باس.
- استثنا: ندارد.
- تست و مدرک: تست منفی کلید مشتری و credential سرویس دیگر و توکن قدیمی و جعل اپراتور در بدنه روی endpoint داخلی.
- اشتباه نیازمند اصلاح: ساخت credential روی سرور واقعی عملیات مالک است.
- کلیدواژه: هویت ناتس، هویت داخلی، scope | NATS identity, internal identity, scope

### LAW-BASEPROG-NATS-03 — اتصال NATS اختیاری و هویت آن از فایل creds
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه موج 0 مرز باس و هویت داخلی.
- دامنه: سطح NATS و اتصال هر هویت.
- قانون (Rule): Without BASEPROG_BUS_IDENTITY_DIR the bus is disabled and only HTTP serves; with it, the app mounts only the app identity bundle (platform, traffic, and the 12 services; never the admin-panel or consumer seed), every service plus platform and traffic loads its own NKey seed, connects over TLS with a pinned CA, and startup fails closed if the bundle is inexact, any identity is missing, or any connection fails. The panel likewise mounts only its admin-panel bundle and rejects any other seed. Anonymous connection is forbidden and plaintext is loopback-development only with an explicit override. Services never see *nats.Conn; they receive publish/subscribe/request closures bound to their own identity and edge-checked in main.
- جای زندگی: `baseProg/cmd/server/bus.go`، `baseProg/internal/platform/busid/`
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص یکتای P0 مرز باس.
- استثنا: فقط plaintext روی loopback با پرچم صریح توسعه.
- تست و مدرک: تست منفی اتصال بی‌هویت و credential ثبت‌نشده روی NATS واقعی و plaintext غیر loopback.
- اشتباه نیازمند اصلاح: ساخت credential و گواهی روی سرور واقعی عملیات مالک است.
- کلیدواژه: اتصال ناتس، هویت داخلی، TLS باس | NATS connection, internal identity, bus TLS

### LAW-BASEPROG-NATS-04 — رجیستری مرکزی رویداد و یال و ACL سمت سرور | central event and edge registry, server-side ACL
- وضعیت: approved — تاریخ: 2026-12-31؛ موج 0 مرز باس، از draft به approved چون رجیستری و ACL ساخته و روی NATS واقعی تست شد.
- دامنه: رویدادها و فراخوانی بین‌سرویسی و subjectهای admin و ترافیک.
- قانون (Rule): Every publish, subscribe, and request subject lives in the central edge registry with direction, action, risk, and limit; the NATS server authorization block is generated from that registry and the public-key registry, default deny, with no wildcard except the request inbox. An endpoint or subject missing from the registry fails startup or is dropped, never served by drift.
- جای زندگی: `baseProg/internal/platform/busid/edges.go`، `baseProg/cmd/busacl/`
- چرا و منبع: حکم دادگاه بررسی کل کد و LAW-BASEPROG-INTERNAL-09 و INTERNAL-12.
- استثنا: ندارد؛ یال تازه اول قانون و رجیستری و ACL و تست منفی.
- تست و مدرک: تست منفی publish و subscribe بیرون ACL روی NATS واقعی محلی.
- اشتباه نیازمند اصلاح: اعمال کانفیگ تولیدشده روی سرور واقعی عملیات مالک است.
- کلیدواژه: رجیستری رویداد، نقشه یال، ACL سمت سرور | event registry, edge map, server-side ACL

## بخش AUTH

### LAW-BASEPROG-AUTH-01 — credential فقط در هدر و پاسخ 401 یکسان
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: احراز هویت و کلید مصرف‌کننده در همه مسیرها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): Identity comes only from the credential header, never the body or query; an empty or unknown key gets the same 401 message. Repeated failed authentication is braked per presented-key hash, and per real client source only where the transport carries one (HTTP/cdn client IP), on HTTP, public NATS and cdn upload: after the configured failure budget in the window, further attempts on that key (or from that source) get 429 until the window passes, and a successful authentication clears the pair count. A shared bus identity (for example the named consumer project credential) is never a brake source: scattered failures with different keys through one shared identity must never lock out another customer's valid key, while guessing against one presented key is still braked on every transport. The brake never reveals whether a key exists. اصلاحیه دور 2 موج 1 هسته (A2-P1-02): جداسازی منبع ترمز و منع قفل بین‌مستاجری. اصلاحیه دور 3 (A2-P1-02): گیت کلید دستی AUTH-05 راه‌رفتن با گام ثابت هر اندازه و زیر‌دنباله‌های درهم‌تنیده و فرد/زوج و جابه‌جایی بلوک را هم رد می‌کند؛ ترمز و پنل دور 2 دست نخورده می‌مانند. اصلاحیه دور 4 (A2-P1-02): کلید دستی فقط در قالب تصادفی واقعی AUTH-05 پذیرفته می‌شود و کلید موجود ذخیره‌شده هنگام حل با قالب تازه رد نمی‌شود؛ ترمز و تولید سروری و نمایش یک‌باره دست نخورده می‌مانند. اصلاحیه دور 5 (A2-P1-02): کلید مشتری فقط تولید سروری است و دستی ممنوع است؛ هر ورودی کلید دستی در ساخت و چرخش و مقصد مهاجرت در هر مسیر با خطای صریح «کلید فقط سروری تولید می‌شود» رد می‌شود و رکوردی ساخته نمی‌شود؛ کلید موجود ذخیره‌شده و legacy هنگام حل و مبدأ مهاجرت تا مهلت و بسته‌شدن legacy همچنان کار می‌کند؛ ترمز و هویت از credential دست نخورده می‌مانند.
- جای زندگی: `baseProg/internal/core/transport/httpapi/auth.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/core/transport/httpapi/auth_test.go:17-52`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید ضعیف، ترمز، ترمز تلاش ناموفق، قفل مشتری دیگر، هدر credential، احراز هویت، گام ثابت کلید، قالب کلید دستی، کلید فقط تولید سروری، دستی ممنوع | weak key, brake, failed auth brake, cross-tenant lockout, credential header, 401, fixed-step key, manual key format, server-generated key only, manual key forbidden

### LAW-BASEPROG-AUTH-02 — scope و مالک و plan معتبر هر کلید؛ plan ناشناخته رد می‌شود
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه چرخه مهاجرت کلید: scope و مالک ساخته و اعمال شد.
- دامنه: احراز هویت و کلید مصرف‌کننده در همه مسیرها.
- قانون: رکورد نسخه 2 کلید در Redis با کلید `apikeys:<sha256-hex>` فیلدهای `version=2` و `owner` و `scopes` و `plan` و `quota_per_minute` و `enabled` و `status` و `created_at` و `last_used_at` دارد؛ کلید خام هیچ‌جا ذخیره نمی‌شود. plan فقط `free` (30 در دقیقه) یا `pro` (600 در دقیقه) است و plan ناشناخته هنگام ساخت و هنگام حل کلید و در ratelimit رد می‌شود و سهمیه نامحدود وجود ندارد. scope فهرست صریح `service` یا `service/endpoint` است (مثل `currency` یا `currency/symbol`) و در HTTP و NATS عمومی و آپلود cdn اعمال می‌شود؛ scope خالی یا `internal` یا `admin` برای کلید مشتری ممنوع است و `*` فقط برای کلید قدیمی در پنجره مهاجرت قانون AUTH-06 است، نه ساخت تازه. اصلاحیه موج 1 هسته (A2-P1-01 و A2-P1-11 و A2-P2-13): مالک رزروشده داخلی (platform و legacy و مانند آن) و مالک دارای جداکننده هنگام ساخت و چرخش و مهاجرت و هنگام حل رکورد دستی رد می‌شود؛ حل کلید همان اعتبارسنجی ساخت را اعمال می‌کند (enabled و status سازگار، scope معتبر غیرستاره، مالک معتبر) و رکورد لغوشده یا ناقص هرگز هویت نمی‌شود؛ سهمیه نمایش‌داده‌شده همیشه سهمیه plan اجراشده است و مقدار ذخیره‌شده ناسازگار نمایش یا اجرا نمی‌شود.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/auth.go`، `baseProg/internal/core/transport/natsapi/server.go`
- چرا و منبع: دستور مالک 2026-12-31 «مهاجرت مقصد کلیدهای قدیمی» و «پلتفرم API»؛ نقص plan ناشناخته و نبود scope از برگه A.
- استثنا: کلید قدیمی تا مهلت مهاجرت یا بستن مسیر قدیمی طبق AUTH-06.
- تست و مدرک: تست plan ناشناخته و scope در apikeys و httpapi و natsapi همین چرخه.
- اشتباه نیازمند اصلاح: رکوردهای قدیمی بدون مالک و scope تا مهاجرت یا بستن مسیر قدیمی در فهرست admin با وضعیت legacy دیده می‌شوند.
- کلیدواژه: دامنه دسترسی، مالک کلید، پلن معتبر | scope, key owner, valid plan, unknown plan rejected

### LAW-BASEPROG-AUTH-03 — کلید خام هرگز ذخیره/فهرست/لاگ نمی‌شود؛ شناسه هش SHA-256 است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: احراز هویت و کلید مصرف‌کننده در همه مسیرها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در Redis فقط `apikeys:<sha256-hex>` و ایندکس `apikeys:index` با همان هش هست؛ List فقط `key_id` هش‌شده برمی‌گرداند؛ شمارنده‌های usage و ratelimit هم با `HashID` ساخته می‌شوند. استثنا: fallback استاتیک `API_KEYS` کلید خام را در env و در حافظه پروسه نگه می‌دارد.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/metering.go`، `baseProg/internal/core/transport/httpapi/ratelimit.go`، `baseProg/internal/core/transport/httpapi/auth.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنا: fallback استاتیک `API_KEYS` کلید خام را در env و در حافظه پروسه نگه می‌دارد.
- تست و مدرک: دارد — `baseProg/internal/platform/apikeys/store_test.go:115-144`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: هش کلید، کلید خام | hashed key, SHA-256, raw key never stored

### LAW-BASEPROG-AUTH-04 — ترتیب حل کلید: Redis، بعد fallback استاتیک، با fail-closed روی خطا و revoke
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: احراز هویت و کلید مصرف‌کننده در همه مسیرها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر Redis رکورد دارد همان تصمیم است و `enabled=0` یعنی رد قطعی بدون رفتن سراغ fallback؛ اگر Redis رکورد ندارد fallback `API_KEYS` (`key:plan` کاما-جدا) چک می‌شود؛ اگر Redis خطا بدهد Lookup رد می‌کند و fallback را زنده نمی‌کند؛ اگر Redis از اول nil باشد (در شروع وصل نشده) فقط fallback کار می‌کند. کلید بدون `:plan` در `API_KEYS` بی‌صدا نادیده گرفته می‌شود و `API_KEYS` خالی یعنی همه 401.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/auth.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/platform/apikeys/store_test.go:36-71`، `baseProg/internal/platform/apikeys/store_test.go:146-171`، `baseProg/internal/core/transport/httpapi/auth_test.go:54-66`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فال‌بک کلید، لغو کلید | fallback, revoke, fail-closed

### LAW-BASEPROG-AUTH-05 — ساخت و لغو کلید runtime و اتمیک با Lua؛ کلید فقط تولید سروری server-generated key only
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: احراز هویت و کلید مصرف‌کننده در همه مسیرها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): کلید فقط تولید سروری، دستی ممنوع — server-generated key only, manual key forbidden (اصلاحیه دور 5 موج 1 هسته، A2-P1-02): a customer key for create, rotate, or the migration destination is always generated by the server from crypto/rand with at least 32 bytes in the bp_ format; a manually supplied customer key is never accepted in any format or strength, on any path (signed admin API, panel, or any internal caller), and is rejected with the explicit error «کلید فقط سروری تولید می‌شود» (the key is generated by the server only) without creating any record and without echoing the supplied value. The panel has no manual-key field and no manual rotate prompt. اصلاحیه دور 6 (A2-P1-02): در API داخلی admin هر دو فیلد key و new_key و گونه‌های case/underscore آن‌ها در هر 3 عمل ساخت و چرخش و مهاجرت — نه فقط فیلد اصلی هر عمل — پیش از هر ساخت/چرخش/مهاجرت و پیش از audit با همان خطای صریح رد می‌شود، رکوردی ساخته نمی‌شود و کلید موجود و legacy دست نمی‌خورد و مقدار در خطا نمی‌آید؛ بدنه این 3 عمل سخت‌گیرانه decode می‌شود (فیلد ناشناخته بی‌صدا نادیده گرفته نمی‌شود) و مسیرهای دیگر admin و بدنه معتبر پنل سازگار می‌مانند. نمایش یک‌باره کلید تولیدی در پنل بیرون از ظرف فهرست و در ظرف ثابت جدا می‌ماند تا بارگذاری ناهم‌زمان فهرست آن را پاک نکند و فقط با بستن صریح اپراتور پاک می‌شود و در storage نمی‌ماند (ADMIN-08). The generated value is delivered exactly once in the signed admin reply and shown once in the panel, and is never stored in plaintext, listed, logged, or audited (only its hash is); rotation revokes the previous key immediately. An already-stored key and a legacy key at resolution and as the migration source keep working until the migration deadline and legacy close; format and strength gates no longer apply to a new manual key because there is no manual new key. Operator and infrastructure config credentials keep their own strength gate (AUTH-08) unchanged. Create is atomic create-if-absent and never overwrites an existing record; revoke writes a tombstone. Because server-generated keys are high-entropy, the SHA-256 hash id is the storage form.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست منفی همه پروب‌های دورهای 1 تا 4 از مسیر ساخت و چرخش و مهاجرت (قابل‌حدس 12 نویسه، گام 2 و 3، درهم‌تنیده، فرد/زوج، درهم‌تنیده 7 رشته‌ای، چرخه گام 1 تا 7 و 1 تا 13، ضرب پیمانه‌ای و سر دست‌کاری‌شده و بایت آفین bp_، correct-horse کوچک و بزرگ و underscore و بدون جداکننده و بلند، ترتیبی هگز و bp_ ترتیبی) با رد و نساختن رکورد، و تست مثبت ساخت و چرخش و مهاجرت تولیدی با تحویل یک‌باره و نبود در فهرست و audit و لاگ و لغو فوری قبلی در چرخش و کارکرد legacy تا مهلت و بسته‌شدن بعد از آن و حل کلید موجود، و سنجش تولید سروری 2000 نمونه قالب و یکتایی و آنتروپی بایت در apikeys (دور 5 موج 1)؛ و تست منفی دور 6 فیلد جایگزین دستی در API داخلی admin (new_key در ساخت، key در چرخش و مهاجرت، هر دو فیلد، گونه‌های case/underscore و تکراری) با ثابت‌ماندن شمار رکورد و کلید موجود و legacy و نبود audit و تست سفر پنل با فهرست دیررس و ماندن نمایش یک‌باره تا بستن اپراتور.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید ضعیف، ترمز، آنتروپی کلید، کلید قابل‌حدس، گام ثابت، درهم‌تنیده، فرد زوج، تولید سروری کلید، ساخت کلید، لغو، قالب کلید دستی، کلید تصادفی واقعی، قالب bp_ و base64url و هگز، کلید فقط تولید سروری، دستی ممنوع، فیلد جایگزین دستی، نمایش یک‌باره ثابت | alternate manual key field, one-time display stays, weak key, brake, key entropy, predictable key, fixed step, interleaved subsequence, odd even key, server-generated key, server-generated key only, manual key forbidden, create key, revoke, Lua atomic, manual key format, real random key format, bp_ base64url hex key

### LAW-BASEPROG-AUTH-06 — مهاجرت کلید قدیمی به رکورد نسخه 2 بدون قطعی و بستن مسیر قدیمی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: مهاجرت کلیدهای قدیمی پلتفرم API؛ هر دو مبدأ قدیمی و مقصد نسخه 2.
- قانون: کلید قدیمی دو مبدأ دارد: (1) رکورد Redis قدیمی `apikeys:<sha256-hex>` فقط با `plan/enabled/created_at` و بدون مالک و scope و (2) fallback ثابت `API_KEYS` با قالب `key:plan` در env و حافظه پروسه. مقصد مهاجرت رکورد نسخه 2 همان Redis است: کلید تازه جدا و متفاوت از مقدار قدیمی (مهاجرت با همان مقدار رد می‌شود تا مقدار قدیمی به‌صورت نسخه 2 زنده نماند) با هش SHA-256 و مالک و scope صریح و plan معتبر و سهمیه و وضعیت active و پیوند `migrated_from` به هش کلید قدیمی؛ مقدار کامل کلید تازه فقط تولید سروری است و دستی ممنوع است (اصلاحیه دور 5، A2-P1-02) و فقط یک بار در همان پاسخ مهاجرت تحویل می‌شود و ورودی دستی مقصد با خطای صریح «کلید فقط سروری تولید می‌شود» رد می‌شود و هیچ کلیدی متن ساده ذخیره یا لاگ یا audit یا نمایش داده نمی‌شود؛ مبدأ legacy موجود تا مهلت و بسته‌شدن legacy کار می‌کند. مهاجرت بدون قطعی و اتمیک است (ساخت مقصد و مهر legacy در یک اسکریپت؛ شکست وسط کار حالت نیمه‌کاره نمی‌گذارد و لغو هم‌زمان کلید لغوشده را زنده نمی‌کند) و مهلت مهاجرت حداکثر 30 روز است: کلید قدیمی تا `legacy_until` مشخص (مهلت داده‌شده هنگام مهاجرت) کار می‌کند و کلید مهاجرت‌کرده همان لحظه با هویت و scope و سهمیه درست کار می‌کند؛ بعد از مهلت کلید قدیمی رد می‌شود. پس از مهاجرت و تایید اپراتور، `admin.keys.close-legacy` مسیر قدیمی را می‌بندد: پرچم ماندگار `apikeys:legacy_closed` در Redis ست و همه رکوردهای قدیمی غیرفعال می‌شوند و fallback ثابت `API_KEYS` هم رد می‌شود؛ پرچم در خود حل کلید برای هر رکورد غیر نسخه 2 چک می‌شود، پس رکورد قدیمی بیرون `apikeys:index` یا نوشته‌شده پس از بستن هم با هیچ scopeای کار نمی‌کند و کلید قدیمی پس از آن در HTTP و NATS و آپلود cdn رد است و فقط کلید نسخه 2 می‌ماند. اگر Redis در شروع نباشد، بستن مسیر قدیمی با env برابر `BASEPROG_LEGACY_KEYS_CLOSED=1` اعلام می‌شود و حذف `API_KEYS` از env کار اپراتور پس از تایید است.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/cmd/server/main.go`، `baseprog-admin/internal/admin/keys.go`
- چرا و منبع: دستور مالک 2026-12-31 «خب مهاجرت مقصد کلیدهای قدیمی» و «پلتفرم API» و «هماهنگی نمایش و لغو کلیدها داخل admin».
- استثنا: مهلت مهاجرت را اپراتور صریح می‌دهد؛ بدون مهلت مهاجرت انجام نمی‌شود.
- تست و مدرک: تست کلید مهاجرت‌کرده و کارکرد قدیمی پیش از مهلت و رد قدیمی پس از مهلت و پس از بستن مسیر قدیمی و رکورد قدیمی بیرون ایندکس و نوشته‌شده پس از بستن و رد مهاجرت با همان مقدار در apikeys (اصلاح checkpoint 13).
- اشتباه نیازمند اصلاح: تا وقتی اپراتور مسیر قدیمی را نبسته، کلید قدیمی با scope ضمنی همه عمومی‌ها زنده است؛ این پنجره باید کوتاه و با مهلت باشد.
- کلیدواژه: مهاجرت کلید، کلید قدیمی، مقصد مهاجرت، بستن مسیر قدیمی | key migration, legacy key, migration destination, close legacy

### LAW-BASEPROG-AUTH-07 — لغو کلید فوری در HTTP و NATS و داخلی؛ کش و نشست لغوشده را قبول نمی‌کند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: لغو و چرخش کلید مصرف‌کننده در همه transportها.
- قانون: لغو با `key_id` هش‌شده رکورد را `enabled=0` و `status=revoked` می‌کند و پاک نمی‌کند تا fallback ثابت زنده‌اش نکند؛ حل کلید در هر درخواست HTTP و هر درخواست NATS عمومی و داخلی از Redis خوانده می‌شود و هیچ کش یا نشست یا اتصال بازی تصمیم لغو را دور نمی‌زند، پس کلید لغوشده همان لحظه همه‌جا رد است. چرخش یعنی کلید تازه نسخه 2 با همان مالک و scope و plan و لغو فوری کلید قبلی در همان عمل اتمیک؛ چرخش کلید لغوشده یا غیرفعال رد می‌شود و آن را زنده نمی‌کند و شکست وسط چرخش هر دو کلید را زنده نمی‌گذارد (A2-P1-12). ساخت و لغو و چرخش و مهاجرت و بستن مسیر قدیمی از admin فقط با envelope امضاشده هویت admin-panel و زمینه واگذاری اپراتور غیر readonly انجام و در audit ماندگار ثبت می‌شود؛ پاسخ admin مقدار کامل کلید داده‌شده را هرگز ندارد و تنها استثنا کلید تولیدشده سروری است که دقیقاً یک بار در همان پاسخ ساخت/چرخش/مهاجرت تحویل می‌شود (ADMIN-09).
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/auth.go`، `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: دستور مالک 2026-12-31 درباره هماهنگی نمایش و لغو کلیدها داخل admin.
- استثنا: ندارد.
- تست و مدرک: تست لغو و کلید نامعتبر در HTTP و NATS و تست منفی نمایش admin همین چرخه.
- اشتباه نیازمند اصلاح: ACL سمت سرور NATS و هویت per-service رویدادها کار باز P0 جداست.
- کلیدواژه: لغو کلید، لغو فوری، چرخش کلید | key revocation, immediate revoke, key rotation

### LAW-BASEPROG-AUTH-08 — کلید نمونه و پیش‌فرض ناامن هرگز کلید واقعی نمی‌شود | sample and unsafe default keys never become real keys
- وضعیت: approved — تاریخ: 2026-12-31؛ موج 0 اصلاح حکم دادگاه بررسی کل کد.
- دامنه: کلید legacy ثابت `API_KEYS` و کلید اپراتور پنل `ADMIN_API_KEYS` و رمزهای زیرساخت compose در مثال تنظیم، سند، شروع سرویس و deploy؛ توکن مشترک admin/internal حذف شده و ست‌کردنش شروع را رد می‌کند (LAW-BASEPROG-INTERNAL-12).
- قانون (Rule): Example configuration and documentation must never carry a usable credential value; they show an empty value or a value-less placeholder only. Process startup and deploy must reject a retired sample value, a placeholder-looking value, and any of these credentials shorter than 32 characters, before serving or building. Required credentials for the deployed operation must be present and strong, so a deploy cannot report success while panel or admin operations are guaranteed to fail closed. No real secret value is written in the repository, law, or report; only its location and severity are recorded, and rotation of any credential that may have been seeded from a sample is an owner operation.
- توضیح (Explanation): Copying an example file must not mint a full-scope legacy key or an operator key. The retired sample values are recognised by hash, not stored as values, and the minimum length rejects short operator-chosen values for these bootstrap credentials. Customer keys created at runtime keep their own law (AUTH-02, AUTH-05, AUTH-06); this law governs bootstrap and operator credentials.
- جای زندگی: `baseProg/.env.example`، `baseprog-admin/.env.example`، `baseProg/internal/platform/apikeys/`، `baseProg/cmd/server/main.go`، `baseprog-admin/internal/admin/auth.go`، هر دو `scripts/deploy.sh`
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص یکتای P0 کلید نمونه legacy و اپراتور (A2-P0-03 و F2-P0-02) و F2-P1-01 برای تنظیم اجباری ناقص در همین فایل‌ها.
- استثنا: ندارد؛ مقدار نمونه و پیش‌فرض ناامن استثنا ندارد.
- تست و مدرک: تست منفی شروع و deploy با مقدار نمونه و کوتاه و placeholder، اسکن مخزن و سندها برای مقدار نمونه، و شروع سالم با کلید تصادفی بلند.
- اشتباه نیازمند اصلاح: چرخش هر کلیدی که ممکن است در محیط واقعی از مقدار نمونه ساخته شده باشد عملیات مالک است و از این مخزن اثبات نمی‌شود.
- کلیدواژه: کلید نمونه، پیش‌فرض ناامن، کلید اپراتور، تنظیم اجباری | sample key, unsafe default key, operator key, required configuration

## بخش QUOTA

### LAW-BASEPROG-QUOTA-01 — سقف نرخ بر اساس plan: free برابر 30 و pro برابر 600 در دقیقه
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سهمیه و محدودیت نرخ مصرف‌کننده. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سقف‌ها در کاتالوگ واحد `apikeys.PlanQuotas` هستند و env ندارند؛ پنجره لغزان یک‌دقیقه‌ای به‌ازای هر کلید (هش‌شده) در Redis است (دو پنجره ثابت متوالی با وزن خطی زمان سپری‌شده، معادل اثبات‌شده پنجره لغزان؛ مرز دقیقه دو برابر سقف نمی‌دهد) و همین یک شمارنده مشترک در هر 3 مسیر مشتری شارژ می‌شود (HTTP جی‌سان و NATS عمومی و آپلود cdn) و عوض‌کردن transport سقف را دور نمی‌زند؛ رد شدن از سقف 429 با Retry-After واقعی تا آزادشدن سهمیه است (اصلاحیه دور 2 موج 1، A2-P2-03).
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/ratelimit.go`، `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/internal/services/cdn/rawserver.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست سقف free روی NATS و تست منفی دور زدن با عوض‌کردن transport میان HTTP و NATS و آپلود cdn با بودجه مشترک 30 (اصلاح checkpoint 13).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سقف نرخ، پنجره لغزان سهمیه، پلن رایگان و حرفه‌ای | rate limit, sliding window quota, free 30, pro 600

### LAW-BASEPROG-QUOTA-02 — plan ناشناخته رد و سهمیه نامحدود ممنوع؛ خطای Redis fail-closed
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه چرخه مهاجرت کلید.
- دامنه: سهمیه و محدودیت نرخ مصرف‌کننده.
- قانون: plan ناشناخته هنگام ساخت کلید خطاست، هنگام حل کلید رد است و در ratelimit پاسخ 403 می‌گیرد؛ هیچ planای نامحدود عبور نمی‌کند. خطای Redis وسط درخواست سهمیه در هر 3 مسیر fail-closed با 503 است. اصلاحیه موج 1 هسته (A2-P1-03): یک کلاینت Redis مشترک از main به هر دو transport و recorder تزریق می‌شود و کلاینت دوم و recorder سایه دوم وجود ندارد؛ کلاینت در شروع بدون ping موفق هم ساخته می‌شود تا با برگشت Redis بدون ری‌استارت وصل شود، ولی تا آن زمان readiness آماده نیست و سهمیه و حل کلید نسخه 2 fail-closed می‌مانند و enforce بدون recorder درخواست پروژه را رد می‌کند؛ fail-open شروع حذف شد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/ratelimit.go`، `baseProg/internal/platform/apikeys/store.go`
- چرا و منبع: نقص P0 برگه A و دستور مالک چرخه مهاجرت کلید.
- استثنا: ندارد؛ fallback قدیمی فقط طبق AUTH-06 و تا بستن مسیر قدیمی است و نبود Redis آن را گسترش نمی‌دهد.
- تست و مدرک: تست plan ناشناخته در ratelimit و apikeys همین چرخه.
- اشتباه نیازمند اصلاح: ندارد.
- کلیدواژه: سهمیه، پلن ناشناخته، نامحدود ممنوع | quota, unknown plan rejected, no unlimited

### LAW-BASEPROG-QUOTA-03 — metering روزانه به‌ازای کلید و endpoint، بدون TTL و بدون اثر بر پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سهمیه و محدودیت نرخ مصرف‌کننده. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: بعد از پاسخ، شمارنده `usage:<hash>:<service>/<endpoint>:<YYYY-MM-DD>` یک واحد زیاد می‌شود؛ نسخه در کلید نیست؛ اصلاحیه موج 1 هسته: شمارنده روزانه TTL دارد (400 روز) و خطای ثبت آن لاگ می‌شود؛ ثبت با context جدا و مهلت‌دار پس از پاسخ انجام می‌شود تا قطع مشتری یا panic آن را گم نکند (A2-P1-15).
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/core/transport/httpapi/metering_test.go:12-52`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: نگهداری سقف‌دار است؛ گزارش مسموم ترافیک با backoff و dead-letter راه بقیه را نمی‌بندد، گزارش acked و شمارنده مصرف و audit قاعده نگهداری و سقف دارند و خطای Update گزارش می‌شود (A2-P1-16). حذف خودکار داده موجود تا تصمیم مالک درباره مدت نگهداری انجام نمی‌شود و فقط سقف و عبور از مسموم اعمال می‌شود. کلیدواژه موج 2: صف مسموم ترافیک dead letter | wave2 poison traffic queue dead letter retention cap
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (checkpoint 92 نقص A-3): گزارش enforce بی‌رزرو هم هر تلاشش شمرده می‌شود و همان backoff و dead-letter سقف 20 تلاش را دارد؛ رکورد dead می‌ماند و بی‌صدا حذف نمی‌شود و Pending از گزارش‌های مسموم در backoff عبور می‌کند تا گزارش سالم بعدی برسد؛ مسیر عادی ارسال و ack حفظ می‌شود. کلیدواژه موج 2: گزارش بی‌رزرو صف مسموم dead letter | wave2 round2 unreserved report poison queue dead letter backoff
- کلیدواژه: متر مصرف، شمارنده روزانه، صف مسموم ترافیک dead letter، گزارش بی‌رزرو | metering, usage counter, poison traffic queue dead letter, unreserved report backoff

## بخش ADMIN

### LAW-BASEPROG-ADMIN-01 — مرز پنل با baseProg فقط NATS است
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه موج 0 مرز باس و هویت داخلی.
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg.
- قانون (Rule): The panel reaches baseProg only over the bus as the admin-panel identity. Admin subjects are subscribed by the platform identity only when the bus is configured with per-identity credentials; every admin message needs a signed delegation envelope from admin-panel with operator and role, the server ACL allows admin.* publish only to admin-panel, and agent control additionally requires a registered service/agent pair and the worker/all role. There is no enable flag and no shared token.
- جای زندگی: `baseProg/cmd/server/main.go`، `baseprog-admin/internal/admin/bus.go`
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص یکتای P0 مرز باس.
- استثنا: ندارد.
- تست و مدرک: تست منفی publish بیرون ACL و جعل اپراتور و ایجنت ناشناخته.
- اشتباه نیازمند اصلاح: ساخت credential روی سرور واقعی عملیات مالک است.
- کلیدواژه: مرز پنل، هویت داخلی پنل | panel boundary, panel internal identity

### LAW-BASEPROG-ADMIN-02 — دو فضای کلید جدا؛ کلید پنل با کلید مشتری قاطی نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سه fire-and-forget با بدنه `{"service":..,"agent":..}` (کلیدهای JSON عملاً case-insensitive خوانده می‌شوند چون struct تگ ندارد) و بدون پاسخ؛ فقط در نقش دارای ایجنت ثبت می‌شوند؛ payload خراب یا ایجنت ناشناخته فقط لاگ می‌شود و صدا‌زننده هیچ بازخوردی نمی‌گیرد.
- جای زندگی: `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (خود Scheduler تست دارد، سیم‌کشی admin نه).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کنترل ایجنت ادمین | admin.trigger, admin.pause, admin.resume

- اصلاحیه موج 1 پنل (Rule): Operator credentials (ADMIN_API_KEYS, key:operator[:readonly]) and customer gateway keys are separate keyspaces; neither is ever accepted in the other's place, a customer plan never grants panel access, and the panel shows customer keys masked only (ADMIN-09). Agent control semantics live in ADMIN-07, not here.
### LAW-BASEPROG-ADMIN-03 — احراز هویت پنل fail-closed است و پلن در آن نقشی ندارد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: احراز هویت پنل fail-closed است: بدون نشست سروری معتبر هیچ مسیر `/api/` پنل پاسخ نمی‌گیرد و plan مشتری در آن نقشی ندارد؛ سازوکار نشست و کوکی و CSRF و قفل ورود در LAW-BASEPROG-ADMIN-19 است و کلید اپراتور نمونه یا کوتاه طبق LAW-BASEPROG-AUTH-08 شروع را رد می‌کند.
- جای زندگی: `baseprog-admin/internal/admin/auth.go`، `baseprog-admin/internal/admin/handlers.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: احراز هویت پنل، fail-closed | panel authentication, fail closed

### LAW-BASEPROG-ADMIN-04 — probe وضعیت باید سلامت واقعی را از پاسخ خطا جدا کند
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the degraded state renders with its own degraded pill class, never the red down class; a chart probe never looks up an empty symbol (it probes a cheap registered endpoint or is not a probe). کلیدواژه: probe degraded chart | probe degraded pill chart probe
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): panel coverage includes cdn, chart and telegram from the live server registry; probe state is up only on a healthy reply, degraded on an error reply and down with no responder, and detail stays masked to the fields the browser needs. کلیدواژه موج 2: پوشش پنل cdn chart telegram probe سلامت | wave2 panel coverage cdn chart telegram probe health registry
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: معنای probe فعلی (هر پاسخ یعنی بالا) برای عملیات قابل اتکا نیست؛ قرارداد سلامت باید اصلاح و تست شود.
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: snapshot کانفیگ لودشده 10 سرویس (currency, news, movies, music, weather, jokes, fortune, dictionary, translation, telegram) را برمی‌گرداند؛ cdn و chart در map نیستند و `unknown service` می‌گیرند. فیلدهایی که نامشان APIKey/Token/Secret/Password/Seed/PrivateKey دارد و به Env ختم نمی‌شود `[redacted]` می‌شوند؛ ارجاع‌های `*_Env` دیده می‌شوند. Duration به رشته انسانی و structهای embedded تخت می‌شوند.
- جای زندگی: `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد برای redaction — `baseProg/cmd/server/main_test.go:10-28`؛ نبود cdn/chart و خود subject تست ندارد.
- اشتباه نیازمند اصلاح: معنای probe فعلی (هر پاسخ یعنی بالا) برای عملیات قابل اتکا نیست؛ قرارداد سلامت باید اصلاح و تست شود.
- کلیدواژه: کانفیگ ادمین، پنهان‌کردن راز | admin.config.get, redaction

- اصلاحیه موج 1 پنل (Rule): A probe reply that is a business or transport error is not proof of health for display: the panel distinguishes up, degraded (reachable with an error reply) and down (no responder), never forwards a raw service reply body to the browser beyond the masked provider-health fields, and history is labelled in-memory and temporary in the page. Until a dedicated health endpoint per service exists this degraded meaning is the contract, not any-reply-means-up.
### LAW-BASEPROG-ADMIN-05 — تاریخچه وضعیت فقط در حافظه و سقف‌دار است
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): history file loading is capped in service keys as well as samples per service (at most 64 services, oldest samples trimmed); Persisted is true only after a write actually succeeded, and a failed write is reported as not persisted; recording a sample does not rewrite the whole file on every record (writes are coalesced). کلیدواژه: تاریخچه فایل سقف Persisted | history file cap persisted write failure coalesced
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): status history is persisted when ADMIN_HISTORY_FILE is configured and its in-memory-only mode is stated explicitly in the page when it is not; history is capped either way. کلیدواژه موج 2: تاریخچه وضعیت پنل ماندگار | wave2 panel status history persisted capped
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پنل مستقل از باز بودن داشبورد هر 30 ثانیه probe می‌گیرد و برای هر سرویس حداکثر 200 نمونه نگه می‌دارد (حدود 100 دقیقه)؛ با restart پاک می‌شود و عمداً Redis ندارد. Snapshot کپی برمی‌گرداند تا encoder بدون قفل کار کند. فقط 9 سرویس probed تاریخچه دارند.
- جای زندگی: `baseprog-admin/internal/admin/history.go`، `baseprog-admin/cmd/admin/main.go`، `baseprog-admin/internal/admin/handlers.go`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: 250 نمونه ثبت کن و 200 تای آخر بماند؛ Snapshot را تغییر بده و بافر اصلی عوض نشود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تاریخچه وضعیت، حافظه، نمونه | status history in memory

### LAW-BASEPROG-ADMIN-06 — فید رویداد فهرست ثابت subjectها با preview بریده است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پنل دقیقاً به 10 subject گوش می‌دهد: `internal.currency.raw.updated`، `internal.currency.raw.quote.updated.v1`، `currency.symbol.price_changed.v1`، `currency.provider.status_changed.v1` و `events.{news,movies,music,jokes,fortune,dictionary}.updated`. telegram و translation عمداً رویداد ندارند؛ `chart.image.updated.v1` که در کد chart هست در فید نیست (اختلاف D-05). هر رویداد به subject و زمان و اندازه و preview حداکثر 240 بایت تبدیل و با SSE به همه داشبوردها پخش می‌شود؛ صف هر مشتری 32 تایی است و مشتری کند رویداد را بی‌صدا از دست می‌دهد تا پخش‌کننده برای بقیه نایستد. keep-alive هر 25 ثانیه است؛ replay و شناسه رویداد و ازسرگیری وجود ندارد. جریان خام داخلی currency با کلیدهای providerنما در فید اپراتور دیده می‌شود و عمداً بیرون از namespace مصرف‌کننده نگه داشته شده.
- جای زندگی: `baseprog-admin/internal/admin/events.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: پیام بزرگ‌تر از 240 بایت بریده شود؛ مشتری کند پخش را نبندد؛ قطع SSE اشتراک را پاک کند.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فید رویداد، جریان زنده، پیش‌نمایش | event feed subject list

- اصلاحیه موج 1 پنل (Rule): The feed preview is cut on a rune boundary and masked (no raw provider keys, tokens or full payloads), a slow client sees an explicit dropped-event marker instead of silent loss, SSE connections are capped, and chart.image.updated.v1 is in the fixed subject list with its publisher identity checked like every other subject.
- اصلاحیه دور 2 موج 1 پنل (Rule): Every feed subject has a registered publisher identity in the panel (chart.image.updated.v1 is published by chart); a subject without a registered publisher is a defect, a correctly signed chart event is delivered, and a forged one is dropped. Preview masking covers every sensitive key family (authorization, credential, seed, cookie, session, private, token, secret, password, api key and key) at any depth, and a non-JSON payload is never shown raw: only a fixed non-JSON marker with its size is previewed.
### LAW-BASEPROG-ADMIN-07 — trigger و pause و resume انتشار آتش‌وفراموش‌اند، نه تأیید اجرا
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): one agent control performs exactly one live-registry validation; the handler and the client never each re-validate and re-fetch the registry for the same command, and a status poll fetches the registry once. کلیدواژه: کنترل ایجنت رجیستری یک بار | agent control single registry validation poll
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): agent trigger, pause and resume are request-reply with a real ack carrying the resulting paused state; the service/agent pair must be in the live registry allowlist, pause requires confirm and a non-blank reason, and a stale page or unknown agent is refused and audited. کلیدواژه موج 2: کنترل ایجنت ack وضعیت paused دلیل | wave2 agent control ack paused state reason allowlist
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سه عملیات با `POST /api/trigger|pause|resume` و بدنه `{service, agent}` روی subjectهای `admin.trigger`، `admin.pause`، `admin.resume` publish می‌شوند؛ پاسخ HTTP فقط یعنی انتشار موفق بوده، نه اینکه ایجنتی شنیده یا اجرا/متوقف شده. نام سرویس و ایجنت در پنل اعتبارسنجی یا allowlist ندارد و فرم آزاد صفحه هم همین را می‌فرستد؛ ایجنت ناشناخته سمت baseProg فقط لاگ می‌شود. «غیرفعال کردن provider» currency همان pause ایجنت متناظرش است و سازوکار دومی وجود ندارد. وضعیت paused هیچ‌جا در پنل خوانده یا نشان داده نمی‌شود؛ تأیید فرود عملیات فقط از فید رویداد و poll بعدی حدس زده می‌شود.
- جای زندگی: `baseprog-admin/internal/admin/status.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی F؛ حکم نهایی در A+F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: publish موفق بدون هیچ subscriber پاسخ موفق بدهد و تست این معنا را قفل کند؛ بدنه ناقص 400 و متد غیر POST پاسخ 405 بدهد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اجرا توقف ازسرگیری ایجنت، آتش و فراموش | agent trigger pause resume

### LAW-BASEPROG-ADMIN-08 — ساخت و لغو کلید مشتری request-reply با پاسخ واقعی است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: برخلاف کنترل ایجنت، فهرست/ساخت/لغو کلید مشتری روی `admin.keys.list`، `admin.keys.create`، `admin.keys.revoke` با request-reply و timeout 4 ثانیه انجام می‌شود چون اپراتور باید بداند موفق شد یا نه. خطای سمت مقابل در بدنه به شکل `{"error":"..."}` برمی‌گردد و به خطای Go و بعد HTTP 502 تبدیل می‌شود. اصلاحیه دور 2 موج 1 هسته (A2-P1-02 و A2-P1-13): ساخت و چرخش و مقصد مهاجرت فقط تولید سروری است و دستی ممنوع است (اصلاحیه دور 5، A2-P1-02): فیلد کلید دستی از UI پنل و prompt چرخش حذف است و هر ورودی دستی در API و پنل و هر مسیر داخلی با خطای صریح «کلید فقط سروری تولید می‌شود» رد می‌شود و رکوردی ساخته نمی‌شود؛ کلید تولیدی فقط یک بار با هشدار ذخیره در همان پاسخ امضاشده admin و پنل نشان داده می‌شود و در storage مرورگر و لاگ و audit و فهرست نمی‌ماند. هر عمل admin اول احراز envelope و بعد parse با سقف بدنه 64KiB و مهلت context انجام می‌شود و هدف audit فقط key_idای است که رکوردش در ایندکس موجود باشد؛ هر مقدار دیگر، از جمله رشته 64 نویسه هگز که رکورد ندارد و ممکن است کلید خام باشد، پیش از audit هش می‌شود و کلید خام هرگز در audit نمی‌نشیند (اصلاحیه دور 3، A2-P1-13). لغو از راه `DELETE /api/keys?key_id=` است. اصلاحیه دور 6 (A2-P1-02): API داخلی admin در ساخت و چرخش و مهاجرت هر فیلد کلید دستی با نام key یا new_key یا گونه case/underscore آن را پیش از عمل و audit صریح رد می‌کند و بدنه این 3 عمل سخت‌گیرانه است؛ نمایش یک‌باره کلید تولیدی در ظرف ثابت جدا بیرون از ظرف فهرست کلیدها قرار می‌گیرد تا loadKeys ناهم‌زمان آن را جایگزین نکند، تا بستن یا کپی اپراتور می‌ماند، با بستن پاک می‌شود و در storage مرورگر نمی‌نشیند.
- جای زندگی: `baseprog-admin/internal/admin/keys.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`
- چرا و منبع: برگه منشی F؛ حکم نهایی در A+F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست سفر پنل تولید پیش‌فرض و نمایش یک‌باره و نبود کلید در storage و لاگ، و تست هدف audit (دور 2 موج 1)؛ تست دور 6 فیلد جایگزین دستی API داخلی و سفر ساخت/چرخش/مهاجرت پنل با پاسخ فهرست دیررس و ماندن کلید پس از loadKeys و پاک‌شدن پس از بستن.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ساخت کلید مشتری، تولید سروری کلید، نمایش یک‌باره کلید، لغو کلید، کلید فقط تولید سروری، دستی ممنوع، فیلد جایگزین دستی، نمایش یک‌باره ثابت | alternate manual key field, one-time display stays, create customer key, server-generated key, server-generated key only, manual key forbidden, one-time key display, revoke

### LAW-BASEPROG-ADMIN-09 — نمایش admin فقط ماسک‌شده با مالک و scope و سهمیه و وضعیت؛ مقدار کامل کلید هرگز برنمی‌گردد
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه چرخه مهاجرت کلید: ناهماهنگی key و key_id بسته شد.
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg.
- قانون: فهرست و پاسخ ساخت و لغو و چرخش و مهاجرت در admin فقط `masked` (مشتق از هش، مثل `bp_••••abcd1234`) و `key_id` هش‌شده و مالک و scope و plan و سهمیه در دقیقه و تاریخ ساخت و آخرین استفاده و وضعیت (active یا revoked یا legacy یا legacy_closed یا migrated) را دارد؛ پاسخ admin مقدار کامل کلید داده‌شده اپراتور را هرگز برنمی‌گرداند؛ تنها استثنا کلید تولیدشده سروری است که دقیقاً یک بار در همان پاسخ ساخت/چرخش/مهاجرت تحویل می‌شود و در فهرست و لاگ و audit و ذخیره نیست (AUTH-05). لغو و چرخش از صفحه با `key_id` انجام می‌شود نه با مقدار برگشتی فهرست؛ مقدار 64 هگز بدون رکورد در ایندکس key_id فرض نمی‌شود و در audit هش می‌شود تا کلید خام هگز اشتباهی در audit ننشیند (دور 3). فهرست کلید سقف و صفحه‌بندی دارد و اسکن بستن legacy با SCAN محدود و سقف انجام می‌شود و فهرست یا اسکن بی‌سقف ممنوع است (A2-P2-14، دور 2). کلیدهای ثابت `API_KEYS` که هنوز مهاجرت نکرده‌اند در فهرست دیده نمی‌شوند چون مقدارشان فقط در env پروسه گیت‌وی است؛ پس از مهاجرت یا بستن مسیر قدیمی رد می‌شوند و این محدودیت نمایش صریح است.
- جای زندگی: `baseprog-admin/internal/admin/keys.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`، `baseProg/internal/platform/apikeys/store.go`
- چرا و منبع: دستور مالک 2026-12-31 «هماهنگی نمایش و لغو کلیدها داخل admin»؛ نقص F-P1-01 برگه F.
- استثنا: ندارد.
- تست و مدرک: تست منفی نمایش admin که مقدار کامل کلید در پاسخ نیست، در پنل و apikeys همین چرخه.
- اشتباه نیازمند اصلاح: نمایش کلید ثابت مهاجرت‌نکرده ممکن نیست؛ کار باز اپراتور مهاجرت یا بستن مسیر قدیمی است.
- کلیدواژه: نمایش ماسک‌شده، ماسک کلید، وضعیت کلید | masked key display, key status, admin key list

### LAW-BASEPROG-ADMIN-10 — تنظیمات سرویس فقط‌خواندنی و عکس لحظه استارت است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `GET /api/config?service=` از راه `admin.config.get` همان config بارگذاری‌شده هنگام استارت سرویس را برمی‌گرداند؛ SetConfig وجود ندارد و تغییر تنظیم نیازمند ویرایش env/YAML و restart است. ماسک secret در عکس config بازگشتی و همه نوع‌هاست: فیلد secret غیررشته‌ای و slice و map تو در تو و شناسه چت هم ماسک می‌شود و فقط نام env مرجع دیده می‌شود (A2-P2-04، دور 2). نام سرویس در پنل اعتبارسنجی نمی‌شود و سمت مقابل برای نام ناشناخته خطا می‌دهد. فهرست سرویس‌های صفحه (`AllServices`) 10 تاست و cdn و chart در آن نیستند؛ نقشه config سمت baseProg هم همان 10 تاست.
- جای زندگی: `baseprog-admin/internal/admin/status.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی F؛ حکم نهایی در A+F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: سرویس ناشناخته خطای 502 بدهد؛ نبود پارامتر service پاسخ 400 بدهد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تنظیمات فقط خواندنی، عکس لحظه استارت | read-only settings snapshot

- اصلاحیه موج 1 پنل (Rule): The service name is validated in the panel against the closed service list before any bus call; unknown names are rejected locally, config values stay masked including nested and non-string secrets, and cdn/chart/telegram/nil coverage gaps are explicit in the page rather than silently absent.
- اصلاحیه دور 2 موج 1 پنل (Rule): The panel config list includes every service the downstream config map serves (including cdn and chart); nil has no config snapshot and the page states that coverage gap explicitly instead of silently omitting it. Full cdn/chart/telegram/nil management coverage stays wave 2 (F2-P1-07) and is not claimed closed.
### LAW-BASEPROG-ADMIN-11 — کاتالوگ نماد currency از پنل زنده و بدون restart عوض می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: CRUD نمادها روی subjectهای داخلی خود currency است (`svc.v1.currency.symbols`، `symbol-get`، `symbol-create`، `symbol-update`، `symbol-delete`)، نه `admin.*`، چون endpoint نوشتنی یک سرویس مشخص است. خطای این مسیر از هدر `Nats-Service-Error` خوانده می‌شود، نه بدنه JSON. در صفحه شناسه نماد بعد از ساخت قفل است، حذف تأیید می‌خواهد، و تغییر بلافاصله فعال و در Redis ذخیره می‌شود. اعتبارسنجی پنل فقط غیرخالی بودن symbol است؛ الزام حداقل یک source و یک alias فقط در صفحه است و از API مستقیم دور زده می‌شود.
- جای زندگی: `baseprog-admin/internal/admin/symbols.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: پاسخ با هدر خطا به 502 برسد؛ ساخت بدون symbol پاسخ 400 بدهد؛ حذف بدون پارامتر 400 بدهد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کاتالوگ نماد، ویرایش زنده، خطای هدر | currency symbol catalog live edit

- اصلاحیه موج 1 پنل (Rule): Symbol writes are validated on the panel server before the bus: symbol id shape, at least one source with source and key, at least one alias with language and labels, aggregate from the closed set, body size cap, unknown fields rejected, reason and explicit confirm required, and change_to is carried through, never dropped. Direct API calls cannot bypass page-only rules.
### LAW-BASEPROG-ADMIN-12 — دو شکل خطای NATS از هم جداست و قاطی نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: subjectهای `admin.*` خطا را در بدنه `{"error":"..."}` می‌دهند؛ endpointهای `svc.v1.*` از transport میکروی NATS می‌گذرند و خطا را با هدر `Nats-Service-Error` و کد `Nats-Service-Error-Code` (400/404/500) گزارش می‌کنند و بدنه خطا ندارند. پنل هر دو را می‌شناسد: keys/config شکل بدنه‌ای و symbols شکل هدری را می‌خواند. هر مصرف‌کننده تازه باید بداند با کدام سطح حرف می‌زند؛ اسناد docs این را برعکس نوشته‌اند (اختلاف D-03).
- جای زندگی: `baseprog-admin/internal/admin/symbols.go`، `baseprog-admin/internal/admin/keys.go`، `baseprog-admin/internal/admin/status.go`، `baseProg/internal/core/transport/natsapi/server.go`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: برای هر دو شکل خطا تست قرارداد جدا.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شکل خطا، هدر خطا، بدنه خطا | nats error shapes

### LAW-BASEPROG-ADMIN-13 — subjectهای admin بسته پیش‌فرض‌اند و پنل باید هویت NATS خودش را داشته باشد
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه موج 0 مرز باس و هویت داخلی.
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg.
- قانون (Rule): The panel connects only as the admin-panel NKey identity over TLS; admin.* and internal endpoints are default-deny in the generated server ACL for every other identity, and the platform additionally verifies the signed delegation envelope, operator, and role on every admin message. A readonly operator is rejected for every write on the server side, not only in the page.
- جای زندگی: `baseprog-admin/cmd/admin/main.go`، `baseprog-admin/internal/admin/bus.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص F2-P0-04.
- استثنا: ندارد.
- تست و مدرک: تست منفی هویت اشتباه و بی‌هویت و readonly روی admin و endpoint داخلی.
- اشتباه نیازمند اصلاح: ساخت credential روی سرور واقعی عملیات مالک است.
- کلیدواژه: هویت NATS پنل، هویت داخلی، بسته پیش‌فرض ادمین | panel NATS identity, internal identity, default-deny admin

### LAW-BASEPROG-ADMIN-14 — عملیات ادمین audit log ماندگار با هویت اپراتور دارد
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه چرخه مهاجرت کلید: audit ساخته شد.
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg.
- قانون: هر عمل نوشتنی admin (ساخت و لغو و چرخش و مهاجرت و بستن مسیر قدیمی کلید، trigger و pause و resume ایجنت، خواندن config و نوشتن نماد از پنل) پیش از اجرا و پس از نتیجه در جریان ماندگار Redis با کلید `admin:audit` ثبت می‌شود: زمان و هویت اپراتور (از credential پنل `ADMIN_API_KEYS` با قالب `key:operator`، نه از بدنه) و عمل و هدف با شناسه هش‌شده و نتیجه؛ کلید خام هرگز در audit نیست: هدف فقط وقتی عیناً key_id می‌ماند که رکورد آن در ایندکس کلیدها موجود باشد و نگهبان ذخیره audit هم هر هدف را مستقل از فاصله و قالب (از جمله قالب دارای شناسه عملیات) دوباره بررسی و مقدار خام یا بدون رکورد را هش می‌کند؛ رشته 64 هگز به‌تنهایی اثبات key_id بودن نیست (اصلاحیه دور 3، A2-P1-13). هر هدف کاربرکنترل‌شده بدون رکورد ایندکس‌شده، با هر طولی از جمله نام امن کوتاه زیر 32 نویسه، هش می‌شود و فقط نام‌های ثابت داخلی از پیش تعریف‌شده عیناً می‌مانند (اصلاحیه دور 4، مشاهده P2 دور 3). audit پیش و پس شناسه یکتای عملیات و key_id واقعی ساخته‌شده/هدف را دارد؛ audit پس از عمل با context جدا و مهلت مستقل از درخواست انجام می‌شود تا انقضای context درخواست کلید ساخته‌شده را گم نکند، و اگر audit پس باز هم شکست خورد پاسخ صریح خطای قابل‌بازیابی با همان شناسه عملیات و key_id برمی‌گردد تا کلید ساخته‌شده بی‌رد گم نشود و اپراتور بتواند آن را لغو یا بازیابی کند (اصلاحیه دور 2 موج 1، A2-P1-13). اگر ثبت audit پیش از عمل شکست بخورد عمل انجام نمی‌شود. نوشتن نماد و هر نوشتن داخلی بدون زمینه واگذاری امضاشده اپراتور اصلاً انجام نمی‌شود و خواندن config هم بدون آن و audit پیش و پس پاسخ نمی‌گیرد. هویت اپراتور روی باس فقط داخل envelope امضاشده هویت admin-panel می‌آید و ACL سمت سرور admin.* را فقط به همان هویت می‌دهد (LAW-BASEPROG-INTERNAL-12)؛ حذف نماد و rollup واقعی دلیل اجباری دارند و rollup سقف پیش‌فرض دارد. اصلاحیه دور 5 (A2-P1-02): کلید فقط تولید سروری است و دستی ممنوع؛ رد ورودی دستی و کلید تولیدی هیچ‌کدام مقدار خام را در audit و لاگ نمی‌نشانند و کلید تولیدی فقط یک بار در پاسخ امضاشده admin و پنل می‌آید.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/cmd/server/main.go`، `baseprog-admin/internal/admin/auth.go`
- چرا و منبع: نقص F-P1-03 برگه F و دستور مالک چرخه مهاجرت کلید.
- استثنا: فقط probe وضعیت audit نمی‌شود؛ اصلاحیه موج 1 هسته (A2-P1-13): خواندن فهرست کلید خواندن حساس است و audit پیش و پس با هویت اپراتور دارد، هر subject admin سقف بدنه و مهلت دارد و احراز پیش از parse است و نتیجه audit فقط کد خطاست نه متن خام (A2-P1-04).
- تست و مدرک: تست audit ساخت و لغو با هویت اپراتور و نبود کلید خام و تست منفی نوشتن نماد بدون اپراتور و بدون audit و audit پیش/پس config و شکست audit پس از عمل (اصلاح checkpoint 13).
- اشتباه نیازمند اصلاح: نگهداری و چرخش جریان audit و ACL سرور NATS کار باز است.
- کلیدواژه: ثبت حسابرسی، هدف audit، کلید خام در audit، کلید هگز در audit، key_id بدون رکورد، نام کوتاه در audit، ردپای عملیات، هویت اپراتور، کلید فقط تولید سروری، دستی ممنوع | admin audit log, audit target, raw key in audit, raw hex key audit, nonexistent key_id hashed, short name audit hashed, operator identity, audit trail, server-generated key only, manual key forbidden

### LAW-BASEPROG-ADMIN-15 — فهرست‌های سخت‌کد پنل preset هستند، نه منبع حقیقت و نه اجرا
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): live registry panel allowlist: the live server registry (admin.registry) is the only source of the panel service list, agent list with paused state, and provider list; no hard-coded all_services union, no preset triggerable list and no preset provider map is shown or accepted when the registry is missing, empty or in error. An admin.registry error reply or an empty registry is an explicit error, never a successful empty list. ValidAgentPair accepts only a pair present in the live registry; a preset pair without a live registry is refused. On the server, agent control accepts only an agent present in the live scheduler registry; a static KnownAgent list alone never authorizes control of an agent that is not actually registered and running. کلیدواژه: رجیستری زنده پنل رجیستری زنده allowlist ایجنت زنده فهرست پنل | live registry panel live registry allowlist agent registry preset refused
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): the panel service, agent and provider lists come from the live server registry, not a hard-coded page list; a new service appears without editing the panel, and any remaining preset is labelled as a preset. کلیدواژه موج 2: رجیستری زنده پنل سرویس ایجنت provider | wave2 live registry panel service agent provider list
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `probes` (9)، `TriggerableAgents` (15)، `ProviderAgents` (7) و `AllServices` (10) در کد پنل سخت‌کدند و با تغییر سرویس‌ها دستی باید به‌روز شوند؛ هیچ‌کدام در سمت مقابل enforce نمی‌شوند. صفحه حتی `triggerable_agents` برگشتی از `/api/status` را نمی‌خواند و فهرست ایجنت خودش را سخت‌کد کرده (currency فقط 3 ایجنت از 9 تای فهرست سرور). drift فعلی در نقص F-P1-05 و اختلاف D-06 آمده.
- جای زندگی: `baseprog-admin/internal/admin/status.go`، `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: تست قرارداد که هر ایجنت و provider فهرست پنل را با رجیستری واقعی baseProg مقابله کند.
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: فهرست سخت‌کد، پیش‌تنظیم، رانش، رجیستری زنده پنل، رجیستری زنده، allowlist ایجنت زنده | hardcoded preset lists, live registry panel, live registry allowlist, agent registry

- اصلاحیه موج 1 پنل (Rule): The page renders agents and providers from the server-returned registry lists, not from a second hard-coded page list; the free-form agent field is removed and agent control accepts only a registered service/agent pair, validated on the panel server. Full registry-driven discovery of new services remains wave 2 (F2-P1-07) and is not claimed closed here.
### LAW-BASEPROG-ADMIN-16 — استقرار پنل secret را هرگز جابه‌جا نمی‌کند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اسکریپت deploy فایل‌ها را با حذف `.env` و `.env.*` و `*.pem` و `*.key` و `id_rsa*` می‌فرستد، روی سرور هم هنگام استخراج `.env` را دوباره حذف می‌کند، و پیش از build بودن و غیرخالی بودن `NATS_URL` و `ADMIN_API_KEYS` در `.env` سرور را چک و در نبودشان abort می‌کند؛ seed کردن `.env` عمداً کار اسکریپت نیست. build و up یک دستور ترکیبی با حداکثر 3 تلاش است. در compose تولید پنل به شبکه خارجی مشترک baseProg می‌پیوندد و به NATS با نام کانتینر تولید وصل می‌شود؛ پورت پنل روی میزبان فقط `127.0.0.1:8091` است و رسیدن به آن با SSH tunnel یا reverse proxy TLS است، نه اینترنت مستقیم. ایمیج نهایی distroless و nonroot است و سقف منابع 256 مگابایت و 0.5 CPU دارد.
- جای زندگی: `baseProg/scripts/deploy.sh`، `baseProg/docker-compose.yml`، `baseProg/docker-compose.server.yml`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: اجرای خشک deploy با `.env` جعلی و ثابت کردن نبود آن در tar؛ abort وقتی کلید لازم در env سرور نیست.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: استقرار، حذف secret، محیط سرور

- اصلاحیه موج 1 پنل: متن قدیمی شبکه مشترک و چک فقط 2 کلید منسوخ است؛ قرارداد جاری در LAW-BASEPROG-ADMIN-20 است (شبکه اختصاصی باس، env اجباری کامل، استقرار اتمیک، سلامت و rollback و backup).
### LAW-BASEPROG-ADMIN-17 — صفحه پنل فارسی RTL و تک‌فایل embed شده است
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the fa/en switch translates the whole panel surface (navigation, page titles, section headings, buttons, labels, placeholders and toasts), not only navigation; direction and lang follow the switch. کلیدواژه: fa en چندزبانه پنل | fa en panel i18n full translation
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): the panel uses one design-token system with component classes, Motion-style transitions that respect prefers-reduced-motion, a fa/en language switch, mobile cards instead of horizontal table scroll, visible labels, 44px touch targets, keyboard focus and aria-live regions; poll updates in place and never destroys an editor, filter, selection, draft or scroll position. A full React shadcn rewrite is not claimed until it exists in the repo with the mobile and desktop journey proven. کلیدواژه موج 2: بازنویسی پنل motion چندزبانه موبایل دسترس پذیری poll | wave2 panel motion i18n mobile accessibility poll preserve draft
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کل رابط یک `index.html` است که با `//go:embed` داخل باینری می‌رود و از `/` سرو می‌شود؛ build فرانت جدا وجود ندارد. زبان صفحه فارسی و جهت RTL است، نام سرویس و ایجنت و کلید LTR و مونو نمایش داده می‌شوند. ورود با کلید عملیاتی، ذخیره آن فقط در sessionStorage همان تب (نه localStorage) و escape همه داده برگشتی پیش از innerHTML و نبود handler درون‌خطی با داده درون‌یابی‌شده تا زنجیره XSS تا دزدی کلید اپراتور بسته باشد، 4 صفحه نمای‌کلی/سرویس‌ها/کلیدها/رویدادها و تازه‌سازی 15 ثانیه‌ای سفر ثابت صفحه است (بخش 1.4). وابستگی بیرونی صفحه فقط فونت Google است.
- جای زندگی: `baseprog-admin/internal/admin/handlers.go`، `baseprog-admin/internal/admin/static/index.html`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد. پیشنهادی: تست دود مرورگر برای ورود، هر 4 صفحه و خروج در اندازه موبایل و دسکتاپ.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: صفحه فارسی، راست‌چین، تک فایل | persian rtl embedded page

- اصلاحیه موج 1 پنل: ذخیره کلید در sessionStorage و فونت بیرونی منسوخ است؛ نشست در ADMIN-19 است و صفحه هیچ درخواست بیرونی ندارد (فونت سیستم و CSP بدون unsafe-inline برای script با hash و بدون منبع بیرونی). تک‌فایل embed تا بازنویسی چرخه بعد (C3) فقط با این کنترل‌های جبرانی می‌ماند و استثنای دائمی نیست.
### LAW-BASEPROG-ADMIN-18 — قرارداد ریشه مخزن: دو ماژول، env جدا، secret بیرون از گیت
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل عملیات baseprog-admin و سطح admin سمت baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ریشه مخزن دو ماژول مستقل دارد (`baseProg` و `baseprog-admin`) که هرکدام جدا build و test می‌شوند و env جدا دارند؛ Go هر دو 1.25.7 است. `.gitignore` ریشه `.env` و `.env.*` (جز `.env.example`) و `*.pem` و `*.key` و `*.log` را در همه سطوح می‌بندد. `.gitignore` خود پنل فقط `.env` را می‌بندد و برای وقتی که پنل مخزن جدا شود `.env.*` و `*.pem` و `*.key` و `*.log` را ندارد (نقص F-P2-06).
- جای زندگی: `README.md`، `baseprog-admin/.gitignore`، `baseprog-admin/go.mod`
- چرا و منبع: برگه منشی F؛ حکم نهایی در F و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (و در پنل اصلاً تستی نیست). پیشنهادی: بررسی CI برای نبود فایل env واقعی در گیت و اجرای test هر دو ماژول.
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: ریشه مخزن، دو ماژول، بیرون از گیت | repository root contract modules

- اصلاحیه موج 1 پنل (Rule): Every module ignore file closes .env and .env.* except .env.example, keys, seeds, logs and bus-secrets, and never hides documentation (*.md is not ignored); the panel has its own .dockerignore so .env never enters the build context.
## بخش SAFEHTTP

### LAW-BASEPROG-SAFEHTTP-01 — تنها فچر مجاز URL کاربر، با سیاست ثابت
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه گرفتن‌های خارجی سرویس‌ها از مسیر مشترک. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کامنت پکیج می‌گوید این تنها فچر SSRF-safe برای URL کاربر است و news و cdn هر دو از همین استفاده می‌کنند و کپی دوم نباید باشد. سیاست: فقط http/https، بدون credential در URL، فقط پورت استاندارد 80/443، حداکثر 5 redirect با اعتبارسنجی مجدد هر redirect و رد downgrade از https به http، بدون proxy، timeout پیش‌فرض 15 ثانیه و سقف سخت حجم داخل خود پکیج که صدا‌زننده نمی‌تواند از آن بزرگ‌تر بدهد (A2-P1-05). سطح تولید هیچ تزریق Resolver یا Dialer یا DialContext ندارد؛ تزریق فقط داخل تست‌های خود پکیج است و اسکن تولید آن را ممنوع می‌کند (اصلاحیه دور 2).
- جای زندگی: `baseProg/internal/platform/safehttp/safehttp.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست جدول بازه رزروشده و rebinding و redirect خصوصی و اسکن سطح تولید در safehttp (دور 2 موج 1).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فچ امن، اس‌اس‌آر‌اف، تزریق dialer، loopback | safehttp, SSRF, redirect validation, dialer injection, loopback blocked

### LAW-BASEPROG-SAFEHTTP-02 — آدرس خصوصی/رزروشده هم هنگام validate هم هنگام dial بسته است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه گرفتن‌های خارجی سرویس‌ها از مسیر مشترک. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: همه IPهای resolveشده چک می‌شوند و اگر یکی blocked باشد کل URL رد می‌شود؛ هنگام dial دوباره resolve و فقط به IP مجاز و به‌صورت مستقیم (pin شده) وصل می‌شود تا DNS rebinding بین validate و dial اثر نکند. blocked یعنی loopback/private/unspecified/multicast/link-local به‌علاوه جدول CIDR ویژه IANA شامل 100.64.0.0/10 و 192.0.0.0/24 و 192.88.99.0/24 و مستندات و 198.97.38.0/24 و 240.0.0.0/4 و NAT64 و 6to4 و Teredo و ORCHID و site-local و benchmarking و discard و documentation IPv6 و IPv4-mapped و IPv4-compatible (مثل ::127.0.0.1) خصوصی؛ بازه‌های anycast ویژه IANA هم با اینکه در رجیستری Globally Reachable برابر True هستند بسته‌اند، چون فچر URL کاربر نیازی به زیرساخت DNS و PCP/TURN و AMT و AS112 ندارد و سیاست fail-closed است: 192.175.48.0/24 و 2001::/23 (شامل 2001:1::1 و 2001:3::/32 و 2001:4:112::/48) و 2620:4f:8000::/48 و 100:0:0:1::/64 (اصلاحیه دور 3)؛ ادعای جدول دقیقاً همین جدول کد و تست آن است، نه هر آدرس عمومی آینده؛ IP برگشتی DNS هم هنگام validate و هم هنگام dial دوباره چک و فقط IP مجاز سنجاق می‌شود تا rebinding اثر نکند؛ جدول تست کامل این بازه‌ها و rebinding و redirect به خصوصی را پوشش می‌دهد (A2-P1-05، اصلاحیه دور 2).
- جای زندگی: `baseProg/internal/platform/safehttp/safehttp.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست جدول بازه‌های رزروشده و anycast ویژه IANA و rebinding و redirect خصوصی در safehttp (دور 3 موج 1).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: آدرس خصوصی، بازبندی دی‌ان‌اس، anycast ویژه، جدول رزروشده | private IP blocked, DNS rebinding, dial pinning, IANA anycast blocked, special purpose table

### LAW-BASEPROG-SAFEHTTP-03 — سقف حجم و وضعیت پاسخ فچر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه گرفتن‌های خارجی سرویس‌ها از مسیر مشترک. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Get` فقط وضعیت 200 تا 299 را قبول می‌کند، بدنه را تا `limit+1` می‌خواند و بزرگ‌تر از limit را خطا می‌دهد؛ limit نامثبت یعنی پیش‌فرض 5 مگابایت (`MaxDocumentBytes`) و limit بزرگ‌تر از سقف سخت پکیج (25 مگابایت) به همان سقف بریده می‌شود. `Resolve` با HEAD است و 405 را «همان URL اصلی» برمی‌گرداند. هیچ هدر احراز هویتی فوروارد نمی‌شود؛ فقط User-Agent و Accept ثابت می‌رود.
- جای زندگی: `baseProg/internal/platform/safehttp/safehttp.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سقف حجم پاسخ | response size limit, HEAD resolve

### LAW-BASEPROG-SAFEHTTP-04 — پرچم تست AllowPrivate و AllowAnyPort نباید در تولید قابل فعال‌سازی باشد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه گرفتن‌های خارجی سرویس‌ها از مسیر مشترک. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون (Rule): The test-only relaxations and test seams are not part of the production constructor surface: the production Config carries only timeout and user agent, with no Resolver, Dialer or DialContext injection; production code builds the client through the strict constructor, and the relaxed constructor and injection seams exist only inside the package's own tests and are never wired from configuration or environment. A production call site using them is a defect caught by test scan, and a production-API loopback probe must fail. اصلاحیه دور 2 موج 1 هسته (A2-P1-05).
- جای زندگی: `baseProg/internal/platform/safehttp/safehttp.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اجازه آدرس خصوصی، سطح تولید safehttp، تزریق dialer | AllowPrivate, test-only flag, safehttp production surface, dialer injection

## بخش CONFIG

### LAW-BASEPROG-CONFIG-01 — لایه‌بندی کانفیگ و اولویت env
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ترتیب از کم به زیاد: پیش‌فرض کد `Defaults()`، بعد YAMLهای `config/`، بعد `.env`، بعد env واقعی. `.env` فقط متغیر ست‌نشده را پر می‌کند و نبودش خطا نیست. کانفیگ یک بار در main لود و به سرویس‌ها تزریق می‌شود؛ secretها و connection stringها قرار است فقط از env بیایند نه YAML.
- جای زندگی: `baseProg/internal/platform/config/loader.go`، `baseProg/internal/platform/config/config.go`، `baseProg/config/application.yaml`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: جزئی — override chart در `baseProg/internal/platform/config/chart_test.go:45-72`؛ اولویت لایه‌ها و `.env` تست ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: لایه‌بندی کانفیگ، اولویت محیط | config layering, env precedence

### LAW-BASEPROG-CONFIG-02 — خطای پارس کانفیگ باید بلند و مانع شروع گمراه‌کننده باشد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: نبود هر فایل `config/application.yaml` و `config/services/<name>.yaml` (12 سرویس) و `config/providers/<name>/providers.yaml` (news/jokes/dictionary) یعنی پیش‌فرض؛ خطای خواندن و خطای unmarshal هر دو بی‌صدا رد می‌شوند و فیلد ناشناخته در YAML هم خطا نمی‌دهد (KnownFields فعال نیست). فقط `config/services/currency.yaml` و `config/services/chart.yaml` در مخزن هستند.
- جای زندگی: `baseProg/internal/platform/config/loader.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: کانفیگ و env خراب هرگز بی‌صدا پیش‌فرض نمی‌شود؛ خطای parse و فیلد ناشناخته و مقدار نامعتبر env با نام متغیر مانع شروع است و مسیر کانفیگ از مبنای صریح می‌آید نه cwd (A2-P1-06 و A2-P2-15). کلیدواژه موج 2: کانفیگ خراب شروع را می‌بندد | wave2 invalid config fails startup loudly
- کلیدواژه: یمل اختیاری، خطای بی‌صدا | optional YAML, silent parse error

### LAW-BASEPROG-CONFIG-03 — اعتبارسنجی مرکزی فقط 4 URL است؛ بقیه مال خود سرویس
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Validate` فقط parseشدن `NATS_URL` (اختیاری/خالی مجاز)، `REDIS_URL`، `MONGO_URL` و در صورت enabled بودن Elasticsearch را چک می‌کند و روی خطا `log.Fatalf` می‌زند؛ scheme و دسترس‌پذیری چک نمی‌شود. هیچ اعتبارسنجی روی HTTP_ADDR، timeoutها، بازه عددها یا plan نیست. نقش نامعتبر جدا fatal است.
- جای زندگی: `baseProg/internal/platform/config/validation.go`، `baseProg/internal/platform/config/config.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد برای Validate.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اعتبارسنجی کانفیگ | config validation, fatal URL

### LAW-BASEPROG-CONFIG-04 — کلاینت‌های مشترک یک بار ساخته می‌شوند و fatal یا degrade تصمیم هر سرویس است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: main یک Redis و یک Mongo و یک Elasticsearch مشترک می‌سازد و تزریق می‌کند؛ ساخت هرکدام non-fatal است و شکست یعنی nil + لاگ؛ اینکه سرویس با nil بمیرد یا degrade کند تصمیم خود سرویس است. نام دیتابیس Mongo از path همان `MONGO_URL` می‌آید و پیش‌فرض `baseprog` است؛ همه سرویس‌ها یک دیتابیس و collection جدا دارند.
- جای زندگی: `baseProg/internal/platform/config/clients.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: جزئی — `baseProg/internal/platform/config/clients_test.go:5-15` فقط نام دیتابیس.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلاینت مشترک، تنزل تدریجی | shared client, degrade, fatal

### LAW-BASEPROG-CONFIG-05 — secret در کانفیگ با ارجاع *_Env است، با یک استثنای مقدار مستقیم
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: الگو این است که struct فقط نام متغیر env راز را نگه می‌دارد (مثل TMDBTokenEnv و BotTokenEnv و WarmBotTokenEnv) و مقدار از env خوانده می‌شود؛ استثنا `CoinMarketCapAPIKey` است که مقدارش مستقیم از `COINMARKETCAP_API_KEY` داخل struct می‌نشیند و `yaml:"-"` دارد تا از YAML نیاید. پیش‌فرض هیچ رازی ست نیست.
- جای زندگی: `baseProg/internal/platform/config/services.go`، `baseProg/internal/platform/config/defaults.go`، `baseProg/internal/platform/config/loader.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنا `CoinMarketCapAPIKey` است که مقدارش مستقیم از `COINMARKETCAP_API_KEY` داخل struct می‌نشیند و `yaml:"-"` دارد تا از YAML نیاید.
- تست و مدرک: جزئی — redaction در main_test؛ خود الگوی *_Env تست ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ارجاع راز، متغیر محیطی | secret env reference

### LAW-BASEPROG-CONFIG-06 — پیش‌فرض‌های زیرساخت و سرویس‌ها در یک جا و enabled بودن پیش‌فرض
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پیش‌فرض HTTP روی `:8080`، نقش all، NATS روی `nats://127.0.0.1:4222`، Redis روی `redis://127.0.0.1:6379/0`، Mongo روی `mongodb://127.0.0.1:27017/baseprog` و Elasticsearch enabled روی `http://127.0.0.1:9200` است. همه سرویس‌ها به‌جز telegram پیش‌فرض enabledاند؛ telegram فقط وقتی enabled می‌شود که توکن و chat id هر دو باشند. اما در main/transport هیچ چک `Enabled` نیست: هر 12 سرویس همیشه Register می‌شوند و خاموش‌کردن با کانفیگ در این لایه اثری ندارد (اگر اثری هست داخل خود سرویس است، خارج این بخش).
- جای زندگی: `baseProg/internal/platform/config/defaults.go`، `baseProg/internal/platform/config/loader.go`، `baseProg/cmd/server/main.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: جزئی — پیش‌فرض chart در chart_test؛ enabled و telegram مشتق‌شده تست ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: enabled هر سرویس یک معنا دارد؛ سرویس خاموش route و subject و ایجنت ندارد و worker بدون CDN خاموش بالا می‌آید و enabled تلگرام فقط از credential مشتق است (A2-P1-07). کلیدواژه موج 2: سرویس خاموش endpoint ندارد | wave2 disabled service has no endpoint agent
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (checkpoint 92 نقص A-1 و A-2): سازنده سرویس خاموش اصلاً اجرا نمی‌شود؛ نه ساخت، نه نوشتن seed و backfill و ensureGram، نه fatal از Redis یا رجیستری خراب. chart خاموش با currency روشن هیچ route و subject و ایجنت chart ندارد؛ currency خاموش و chart روشن فقط سطح chart با همان subject قبلی svc.v1.currency.chart ثبت می‌شود و هیچ endpoint یا ایجنت currency ندارد؛ cdn خاموش و chart روشن store chart را می‌سازد و ذخیره فایل بدون store خطای صریح است نه panic؛ هر ترکیب currency و chart و cdn بدون panic و بدون route یا ایجنت اضافی است. کلیدواژه موج 2: سازنده سرویس خاموش اجرا نمی‌شود ترکیب currency chart cdn | wave2 round2 disabled constructor never runs currency chart cdn combination
- کلیدواژه: پیش‌فرض، فعال بودن سرویس، سرویس خاموش endpoint ندارد، سازنده خاموش اجرا نمی‌شود | defaults, service enabled, disabled service has no endpoint agent, disabled constructor never runs

### LAW-BASEPROG-CONFIG-07 — مقدار نامعتبر env نباید بی‌صدا پیش‌فرض شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `env.String/Duration/Int/Bool`؛ Duration و Int فقط مقدار مثبت قبول می‌کنند و نامعتبر/صفر/منفی بی‌صدا به پیش‌فرض برمی‌گردد؛ Bool هر شکل ParseBool را قبول می‌کند و نامعتبر یعنی پیش‌فرض. در loader همین الگو برای float و عدد نامنفی هم هست. هیچ لاگی برای مقدار خراب env نیست.
- جای زندگی: `baseProg/internal/platform/env/env.go`، `baseProg/internal/platform/config/loader.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: دارد — `baseProg/internal/platform/env/env_test.go:9-75` و envNonNegInt در config_test.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خواندن محیط، مقدار نامعتبر | env helper, silent fallback

### LAW-BASEPROG-CONFIG-08 — شکل کانفیگ سرویس و provider با composition
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سرویس `ServiceConfig{Enabled, Timeout, Retry, Cache}` را embed می‌کند و فیلد خاص خودش را اضافه می‌کند؛ providerها `ProviderConfig` و گونه HTTP/WebSocket دارند؛ retry صفر یعنی بدون retry و cache هر سرویس شکل یکسان دارد. رجیستری provider فقط برای news/jokes/dictionary هست، نه همه.
- جای زندگی: `baseProg/internal/platform/config/types.go`، `baseProg/internal/platform/config/services.go`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ترکیب کانفیگ | config composition, retry, cache

### LAW-BASEPROG-CONFIG-09 — فایل‌های داده کانفیگ هرکدام قرارداد خودشان را دارند و با ری‌استارت اعمال می‌شوند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پیکربندی و env و شروع پروسه baseProg. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `currency-providers.yaml` رجیستری 10 منبع است (tgju, wallex, tabdeal, binance, kraken, nobitex, biquote, bitpin, alanchand, coinmarketcap) با kind و enabled و فاصله مرجع سلامت؛ فاصله واقعی از env می‌آید نه از این فایل. `market-symbols.yaml` نماد کالا/شاخص با واحد و `quote_in` و منابع اولویت‌دار است. `service-products.yaml` قیمت داخلی 3 محصول VPN با لنگر TON/USD است و نماد نرخ زنده `gram` است. `news-feeds.json` 11 فید با license_mode است و 3 فید لایسنس‌دار disabledاند. `chart.yaml` کش 1 دقیقه، hot set برابر 20، workers برابر 2 و گرم‌کردن پیش‌نمایش تلگرام دارد (شناسه چت در فایل هست؛ مقدارش این‌جا نیامده).
- جای زندگی: `baseProg/config/currency-providers.yaml`، `baseProg/config/market-symbols.yaml`، `baseProg/config/service-products.yaml`، `baseProg/config/services/chart.yaml`، `baseProg/config/services/currency.yaml`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد برای این فایل‌ها در این بخش.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: رجیستری منبع، نماد بازار | provider registry, market symbols, service products

## بخش DEPLOY

### LAW-BASEPROG-DEPLOY-01 — ایمیج دو مرحله‌ای، باینری استاتیک، کاربر nonroot
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: استقرار و ایمیج و زیرساخت baseProg و پنل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: build با `golang:1.25-alpine` و `GOFLAGS=-p=2` و `CGO_ENABLED=0`؛ runtime روی `alpine:3.20` با ca-certificates و tzdata و resvg و فونت؛ فقط باینری و `config/` کپی می‌شود (نه `data/`)؛ کاربر `10001:10001` و `USER` همان است؛ پورت‌های expose برابر 8090 و 8095 است. فونت و resvg هنگام build از اینترنت با curl گرفته می‌شوند و checksum ندارند.
- جای زندگی: `baseProg/Dockerfile`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 1 پنل: متن ثبت‌کننده رفتار ناقص بالا (بدون checksum، تگ latest، شبکه مشترک، بدون health و rollback، ignore سند) منسوخ است و قرارداد هنجاری در LAW-BASEPROG-ADMIN-20 است.
- کلیدواژه: ایمیج، کاربر غیرروت | Docker image, nonroot, multi-stage

### LAW-BASEPROG-DEPLOY-02 — همه پورت‌های compose فقط روی localhost و سقف منابع هر سرویس
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: استقرار و ایمیج و زیرساخت baseProg و پنل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: nats و dragonfly و mongo و elasticsearch و app (8090 و 8095) همه `127.0.0.1` bind شده‌اند؛ app از `.env` می‌خواند و آدرس‌های داخلی compose را override می‌کند (`HTTP_ADDR=:8090` و NATS/Redis/Mongo/ES داخلی)؛ هر سرویس mem_limit و cpus دارد؛ elasticsearch با security خاموش و single-node است و mongo/redis/nats در compose هیچ authی ندارند؛ ایمیج dragonfly با تگ `latest` است.
- جای زندگی: `baseProg/docker-compose.yml`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 0 مرز باس (Rule): Mongo, Dragonfly, and Elasticsearch run only on the private internal infra network with required authentication secrets and no published host ports; NATS runs only on the bus network with TLS and generated per-identity ACL and publishes only on loopback locally; the app mounts only the app identity bundle read-only (LAW-BASEPROG-INTERNAL-12).
- اصلاحیه موج 1 پنل: متن ثبت‌کننده رفتار ناقص بالا (بدون checksum، تگ latest، شبکه مشترک، بدون health و rollback، ignore سند) منسوخ است و قرارداد هنجاری در LAW-BASEPROG-ADMIN-20 است.
- کلیدواژه: کامپوز، فقط لوکال‌هاست | compose, localhost bind, resource limit

### LAW-BASEPROG-DEPLOY-03 — روی سرور مشترک، NATS و elasticsearch خود پروژه بالا نمی‌آیند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: استقرار و ایمیج و زیرساخت baseProg و پنل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: override سرور app را به شبکه خارجی `antispam_default` وصل می‌کند و NATS مشترک پروژه دیگر را با نام کامل کانتینر می‌گیرد؛ Redis/Mongo خود پروژه هم با نام کامل کانتینر صدا زده می‌شوند تا alias کوتاه با پروژه دیگر قاطی نشود؛ elasticsearch عمداً شروع نمی‌شود و URL آن به کانتینر خاموش اشاره می‌کند.
- جای زندگی: `baseProg/docker-compose.server.yml`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 0 مرز باس (Rule): The production override never joins another project's shared network. The app joins only the dedicated external baseprog_bus network (TLS bus endpoint and named identities) and baseprog_edge (reverse proxy for CDN), plus private infra for Mongo/Dragonfly; Elasticsearch is not started. Creating the networks, credentials, certificates, and bus server on the real server is an explicit owner operation and publication stays closed until proven there.
- اصلاحیه موج 1 پنل: متن ثبت‌کننده رفتار ناقص بالا (بدون checksum، تگ latest، شبکه مشترک، بدون health و rollback، ignore سند) منسوخ است و قرارداد هنجاری در LAW-BASEPROG-ADMIN-20 است.
- کلیدواژه: سرور مشترک، ناتس مشترک | shared server, shared NATS

### LAW-BASEPROG-DEPLOY-04 — دیپلوی هرگز .env را sync نمی‌کند و تنظیم اجباری را پیش از build چک می‌کند | deploy never syncs env and validates required configuration before build
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: استقرار و ایمیج و زیرساخت baseProg و پنل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `deploy.sh` با tar و excludeهای secret (`.env*` و `*.pem` و `*.key` و `id_rsa*` و session) هم هنگام پک هم هنگام extract روی سرور، `.env` سرور را دست نمی‌زند؛ قبل از build فقط غیرخالی‌بودن `API_KEYS` در `.env` سرور را چک و در نبودش abort می‌کند؛ stack را با فهرست صریح `dragonfly mongo app` و `--no-deps` بالا می‌آورد و build/up را تا 3 بار retry می‌کند؛ بعد از up هیچ health check یا rollback ندارد.
- جای زندگی: `baseProg/scripts/deploy.sh`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: اعتبارسنج deploy با env جعلی نمونه و کوتاه و placeholder رد و با تنظیم کامل قوی قبول شد (موج 0).
- اشتباه نیازمند اصلاح: health check و rollback بعد از up کار موج deploy جداست (F2-P1-02).
- اصلاحیه موج 0 (Rule): Before packing, transferring, or building, each deploy validates the server's existing .env on the server without printing values: required credentials must be present, at least 32 characters, and not sample/placeholder values, and mandatory operation settings must be set (LAW-BASEPROG-AUTH-08); the bus URL must be tls:// without embedded credentials, the exact owned identity bundle must exist on the server with no unexpected seed and no group/world-accessible seed, and removed shared tokens and the plaintext override must be absent (LAW-BASEPROG-INTERNAL-12). A failed check aborts the deploy; the .env is still never synced or written by the script.
- اصلاحیه موج 1 پنل: متن ثبت‌کننده رفتار ناقص بالا (بدون checksum، تگ latest، شبکه مشترک، بدون health و rollback، ignore سند) منسوخ است و قرارداد هنجاری در LAW-BASEPROG-ADMIN-20 است.
- کلیدواژه: دیپلوی، دست‌نخوردن راز، تنظیم اجباری | deploy, never sync env, required configuration

### LAW-BASEPROG-DEPLOY-05 — secret از git و docker و tar بیرون است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: استقرار و ایمیج و زیرساخت baseProg و پنل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `.gitignore` و `.dockerignore` هر دو `.env` و `.env.*` را دارند و dockerignore علاوه بر آن pem/key/session را دارد؛ `.gitignore` در خط آخر `*.md` هم دارد و `/data/` را ignore می‌کند (فایل‌های tracked فعلی اثر نمی‌گیرند ولی فایل جدید md/data بی‌صدا ignore می‌شود).
- جای زندگی: `baseProg/.gitignore`، `baseProg/.dockerignore`
- چرا و منبع: برگه منشی A؛ حکم نهایی در A و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 1 پنل: متن ثبت‌کننده رفتار ناقص بالا (بدون checksum، تگ latest، شبکه مشترک، بدون health و rollback، ignore سند) منسوخ است و قرارداد هنجاری در LAW-BASEPROG-ADMIN-20 است.
- کلیدواژه: نادیده‌گرفتن راز | gitignore, dockerignore, secrets excluded

## بخش CURRENCY

### LAW-BASEPROG-CURRENCY-01 — دو سطح مجزا: مصرف‌کننده فقط نماد کانونیک
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سطح مصرف‌کننده فقط 3 endpoint دارد: `symbols`، `symbol`، `history`. بقیه (`latest`، `item`، `keys`، `history-raw`، `history-rollup`، `providers`، `quality`، `symbol-create/update/delete/get`) با `Internal: true` علامت خورده‌اند چون کلید خامشان پیشوند منبع دارد یا نگاشت منبع را تعریف می‌کنند. مصرف‌کننده فقط با نماد کانونیک خود پلتفرم (`usd`، `bitcoin`، `gram`) کار می‌کند، نه اسم منبع و نه کلید خام.
- جای زندگی: `baseProg/internal/services/currency/service.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد برای خود فهرست endpointها و پرچم Internal (تست‌ها handlerها را مستقیم صدا می‌زنند؛ `endpoint_test.go`، `symbol_test.go`). اجرای پرچم Internal بیرون از این بخش است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سطح مصرف‌کننده، نماد کانونیک، داخلی | consumer surface, canonical symbol, internal endpoint

### LAW-BASEPROG-CURRENCY-02 — هویت منبع هرگز به مصرف‌کننده نمی‌رسد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Quote.Source` با `json:"-"` است: نه در Redis، نه در پاسخ API، نه در رویداد سریالایز نمی‌شود. رویداد مصرف‌کننده `currency.symbol.price_changed.v1` هیچ نام منبعی ندارد. هویت منبع فقط در سطح داخلی دیده می‌شود (`providers`، `quality`، کاتالوگ، کلیدهای خام). استثنای موجود در کد: رویداد سلامت `currency.provider.status_changed.v1` اسم منبع را دارد و subject آن `internal.*` نیست (نقص D-07).
- جای زندگی: `baseProg/internal/services/currency/tgju.go`، `baseProg/internal/services/currency/events.go`، `baseProg/internal/services/currency/health.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای موجود در کد: رویداد سلامت `currency.provider.status_changed.v1` اسم منبع را دارد و subject آن `internal.*` نیست (نقص D-07).
- تست و مدرک: `source_privacy_test.go` هر 3 تست (ولی تست رویداد خام فقط `"tabdeal"` با کوتیشن را چک می‌کند و کلید `tabdeal_btcirt` از آن رد می‌شود؛ آن رویداد داخلی است و این نشت عمدیِ سطح داخلی است).
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: پنهان‌سازی منبع، نشت منبع | source privacy, provider identity leak

### LAW-BASEPROG-CURRENCY-03 — کاتالوگ نمادها در Redis است، نه فایل YAML
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: منبع حقیقت کاتالوگ Redis است (`currency:catalog:{symbol}` + ست `currency:catalog:index`)؛ `config/currency-symbols.yaml` در runtime خوانده نمی‌شود و فقط ابزار مهاجرت یک‌باره آن را می‌خواند. ایندکس حافظه‌ای با `atomic.Pointer` نگه داشته می‌شود: بعد از هر نوشتن محلی هم‌زمان بازسازی می‌شود و ایجنت `catalog-refresh` هر 60 ثانیه برای تغییرات پروسه دیگر بازخوانی می‌کند. اگر کاتالوگ در شروع در دسترس نباشد سرویس بالا می‌آید ولی نمادی گزارش نمی‌شود.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/symbolstore.go`، `baseProg/internal/services/currency/catalog_refresh_agent.go`، `baseProg/internal/services/currency/symbol_crud.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `symbolstore_test.go` (9 تست)، `symbol_crud_test.go:TestCatalogRefreshAgentReloadsFromRedis`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کاتالوگ، منبع حقیقت | symbol catalog, Redis source of truth

### LAW-BASEPROG-CURRENCY-04 — شکل نماد کانونیک و ترتیب منابع
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: شناسه نماد slug کوچک است (`^[a-z0-9_-]+$`، ورودی به lowercase نرمال می‌شود). هر نماد حداقل 1 منبع و 1 alias لازم دارد؛ هر منبع `source`/`key`/`currency` دارد. ترتیب فهرست `sources` خودش ترتیب اولویت است و فیلد priority جدا وجود ندارد. `aggregate` یکی از `average` (پیش‌فرض) / `max` / `min` / `priority` است. `default_currency` فقط وقتی درخواست واحد ندهد استفاده می‌شود. اعتبارسنجی موجود ضعیف است: خالی بودن `source`، نامعتبر بودن `currency`/`default_currency`، منبع تکراری و label خالی چک نمی‌شود (نقص D-10).
- جای زندگی: `baseProg/internal/services/currency/policy.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `policy_test.go` (16 تست)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه 2026-12-31 (موج 1 currency، فقط commit محلی و بدون push؛ Rule): Catalog writes are bounded and validated (1..16 sources, 1..8 alias groups, non-empty bounded source/key/label, valid currency codes, no duplicate source or key inside a record, and no raw key claimed by another symbol through the admin write path). Create is atomic in Redis and update is version-checked (compare-and-swap): a concurrent admin edit is never silently overwritten by a sync agent, and a conflict is an explicit error. Records carry an explicit owner (admin, crypto-sync, market-sync, seed); sync agents only rewrite records they own, with the pre-owner shape treated as legacy only until its first admin edit stamps ownership. Corrupt catalog records are counted and logged on load, never silently dropped. Catalog refresh is serialized so two refreshes cannot install indexes out of order.
- اصلاحیه 2026-12-31 (دور 2 موج 1 currency، فقط commit محلی و بدون push؛ Rule): Raw-key ownership is an atomic Redis claim, not a memory snapshot check: creating or updating a catalog record claims each raw source key for exactly one symbol in the same Lua step as the record write (reverse index raw key to symbol), so two concurrent creates sharing one raw key yield exactly one winner and the loser gets an explicit conflict and writes nothing. Changing a record's keys releases its old claims and deleting a record releases all its claims in the same atomic step; a failed create or update leaves no claim behind. Pre-existing (carry-over) records are backfilled into the claim index without stealing a key already claimed by another symbol, and an existing record may keep a key it already had even if the backfill claimed it for another legacy sharer, but it may not newly claim another symbol's key. Update version is mandatory for a versioned record: an update carrying no version (0) or a stale version against a stored record with version above 0 is an explicit conflict and the stored record is untouched; only a legacy stored record with version 0 may be updated without a version, and it becomes versioned. The admin panel carries the version it read; internal sync and seed paths carry the version of the record they read. A stale claim whose owner record is gone or no longer uses the key (for example resurrected by a backfill from a pre-delete snapshot) never blocks a new claim and is overwritten in the same atomic step; a live claim always blocks.
- اصلاحیه 2026-12-31 (دور 3 موج 1 currency، فقط commit محلی و بدون push؛ Rule): The admin panel edit journey itself carries the version, not only the Go struct: the panel JS keeps the version of the record openSymbolEditor read and sends it in the edit payload; a fresh create sends no version and a legacy record sends version 0 once and becomes versioned. After a successful save the panel re-reads the record and keeps the fresh version, so a second consecutive edit succeeds, while an edit carrying a stale version gets the explicit concurrent-change conflict and leaves the record untouched. A panel edit journey test with the exact JS payload shape (read, edit, re-read, second edit, stale conflict, legacy zero) proves this journey.
- اصلاحیه موج 2 دادگاه 2027-01-01: کاتالوگ خودکار سقف تعداد و قرنطینه slug حساس و منع گرفتن id عمومی و مالکیت صریح دارد و پل نام با مدرک چندنشانه است نه first-wins (B2-P1-10 و B2-P2-03). کلیدواژه موج 2: قرنطینه slug کاتالوگ خودکار پل نام چندنشانه | wave2 auto catalog quarantine multi signal name bridge
- کلیدواژه: اسلاگ، ترتیب اولویت، اعتبارسنجی نماد، ادعای اتمیک کلید خام، نسخه اجباری، سفر ویرایش پنل، حمل نسخه پنل | slug, source order, symbol validation, atomic raw key claim, mandatory version, panel edit journey, panel carries version

### LAW-BASEPROG-CURRENCY-05 — تجمیع: اول تبدیل واحد، بعد ترکیب
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در `aggregate` قیمت هر منبع اول به واحد درخواستی تبدیل می‌شود تا واحدهای ناهمگون بی‌صدا میانگین نشوند؛ منبعی که داده ندارد یا واحدش قابل تبدیل نیست رد می‌شود و در `sample_size` حساب نمی‌شود. خروجی علاوه بر قیمت، `min/max/median/deviation` (انحراف معیار جمعیتی) روی منابع تبدیل‌شده می‌دهد. اگر هیچ منبعی نماند خطای «no data yet» با `ErrNotFound` برمی‌گردد. واحد مقصد نامعتبر قبل از حلقه منابع چک می‌شود تا به‌اشتباه «داده نیست» گزارش نشود.
- جای زندگی: `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/service.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `convert_test.go:TestAggregateComputesMinMaxMedianStdDev` و تست‌های aggregate همان فایل، `symbol_test.go:TestSymbolHandlerConvertsAndAggregates`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): A quote flagged quality=invalid never contributes to any aggregate or conversion rate, public or money. Warning quality and stale/offline health never price money (fail-closed until owner decision 5); on the public path they may still answer only with explicit quality/degraded labeling in the response, never silently. The owner options remain: (a) exclude warning/stale from both paths, or (b) exclude only from money and label on public; this amendment does not decide that policy.
- کلیدواژه: تجمیع، میانگین، پراکندگی | aggregate, average, sample_size, deviation

### LAW-BASEPROG-CURRENCY-06 — حالت priority و بازگشت fail-open
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در `priority` اولین منبع فهرست که providerش فعال و سالم (`healthy`/`degraded`) باشد برنده است. منبع مشتق‌شده بدون ورودی رجیستری با تازگی خود quote سنجیده می‌شود (حداکثر 5 دقیقه، `prioritySourceMaxAge`). اگر هیچ منبعی سالم/تازه نباشد، اولین مقدار موجود برگردانده می‌شود؛ یعنی قطعی کامل سلامت جواب را به خطا تبدیل نمی‌کند (fail-open عمدی). برای منبع رجیستری‌دار، زمان quote ملاک کهنگی نیست چون زمان tgju زمان آخرین تغییر قیمت است نه آخرین دریافت.
- جای زندگی: `baseProg/internal/services/currency/convert.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `convert_test.go` تست‌های `TestAggregatePriority*` (7 تست) و `TestQuoteAge`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): The priority fallback to the first available value is public-path only and is labeled degraded; on the money path there is no fail-open fallback at all. Health that cannot be read is not health proven in either path's ranking.
- کلیدواژه: اولویت منبع، منبع سالم، بازگشت به اولین داده | priority aggregate, fail-open, healthy source

### LAW-BASEPROG-CURRENCY-07 — تبدیل واحد از هاب IRT با نرخ زنده خود پلتفرم
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تبدیل هر جفت واحد از هاب تومان (IRT) می‌گذرد: `amount * rate(from→IRT) / rate(to→IRT)`. نرخ هر واحد از نماد کانونیک خودش خوانده می‌شود و فقط منابع واقعاً تومان‌ناتیو (IRT) آن نماد میانگین گرفته می‌شوند؛ منبع با واحد دیگر برای نرخ پایه استفاده نمی‌شود. IRR استثنای نسبت ثابت است (1 ریال = 0.1 تومان). هیچ ضریب ثابت دستی برای بقیه واحدها نیست؛ نرخ، داده زنده خود سرویس است. در `rateToIRT` هیچ چک تازگی یا کیفیت روی منابع نرخ نیست (نقص D-01).
- جای زندگی: `baseProg/internal/services/currency/convert.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: IRR استثنای نسبت ثابت است (1 ریال = 0.1 تومان).
- تست و مدرک: `convert_test.go:TestRateToIRT*` (5 تست)، `TestConvertIRRToIRT`، `TestConvertThroughLiveWorldCurrencyRate`
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: تبدیل واحد، هاب تومان، نرخ مشتق‌شده | currency conversion, IRT hub, exchange rate

### LAW-BASEPROG-CURRENCY-08 — واحد نامعلوم حدس زده نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر واحد quote با اطمینان معلوم نباشد (`currency` خالی) تبدیل انجام نمی‌شود و همان‌طور برگردانده می‌شود؛ کشور ناشناخته و واحد ناشناخته خطای درخواست (`ErrBadRequest`) است نه fallback حدسی. در `item` (تک‌کلید) خطای تبدیل منتشر می‌شود (strict) ولی در `latest` (گروهی) تبدیل best-effort است و quote تبدیل‌نشده می‌ماند. استثنای نقض‌کننده در کد: در `aggregate` اگر واحد منبع خالی باشد `rateToIRT("")` مقدار 1 می‌دهد و عملاً تومان فرض می‌شود (نقص D-05)؛ در `latest` واحد مقصد نامعتبر هم بی‌صدا همه را تبدیل‌نشده برمی‌گرداند.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/country_currency.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای نقض‌کننده در کد: در `aggregate` اگر واحد منبع خالی باشد `rateToIRT("")` مقدار 1 می‌دهد و عملاً تومان فرض می‌شود (نقص D-05)؛
- تست و مدرک: `country_currency_test.go` (2 تست)، `convert_test.go:TestConvertUnknownTargetIsBadRequest`، `symbol_test.go:TestItemHandlerOptionalCurrencyConversion`، `TestLatestHandlerCountryResolution`
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): An empty unit is never rate 1 and never assumed Toman: aggregate sources with unknown unit are skipped, conversion of an unknown-unit quote is refused or left explicitly unconverted only on the raw item/latest surface, and an unknown target currency is an explicit request error on every surface including latest.
- اصلاحیه 2026-12-31 (دور 2 موج 1 currency؛ Rule): An invalid target currency is an explicit request error on every surface (item and latest alike) even when the quote's own unit is unknown: target validation happens before the unknown-unit unconverted return, never after it. The quote conversion factor is derived directly from the conversion rates (rate of source unit over rate of target unit), never from converted price over original price, so a zero or non-positive price cannot zero out high, low and change; those fields convert by the same rate factor and stay intact.
- کلیدواژه: حدس نزدن واحد، کشور به واحد، مقصد نامعتبر، ضریب تبدیل از نرخ | never guess unit, unknown currency, country currency, invalid target currency, conversion factor from rates

### LAW-BASEPROG-CURRENCY-09 — قیمت تومان/ریال در خروجی تجمیعی عدد صحیح است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در `aggregate` اگر واحد مقصد IRT یا IRR باشد قیمت و min/max/median/deviation با `math.Round` گرد می‌شوند؛ بقیه واحدها اعشار واقعی نگه می‌دارند. این گرد کردن فقط در مسیر تجمیع نماد است؛ تبدیل `item`/`latest` گرد نمی‌کند و فقط `price` را تبدیل می‌کند و `high/low/change` با واحد بومی می‌مانند در حالی که برچسب `currency` عوض می‌شود (نقص D-04).
- جای زندگی: `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/service.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد تست مستقیم گرد کردن IRT در فهرست تست‌ها دیده نشد.
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): Converting a quote converts every monetary field together (price, high, low, change) by the same factor; change_pct is unitless and unchanged. A response never relabels currency while leaving fields in the old unit.
- اصلاحیه 2026-12-31 (دور 2 موج 1 currency؛ Rule): See CURRENCY-08 round 2 amendment: the shared factor comes from the rates themselves, so price, high, low and change keep their relation even when price is 0.
- کلیدواژه: گرد کردن تومان، عدد صحیح | whole number currency, rounding

### LAW-BASEPROG-CURRENCY-10 — رجیستری منابع و خاموش/روشن کردن با config
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 10 provider در رجیستری `config/currency-providers.yaml` هست: tgju، wallex، tabdeal، binance، kraken، nobitex، biquote، bitpin، alanchand، coinmarketcap. ایجنت هر منبع فقط وقتی ساخته می‌شود که در رجیستری فعال باشد؛ منبعی که در رجیستری نیست «فعال» فرض می‌شود و فایل رجیستری خراب/گمشده به رجیستری خالی تنزل می‌کند (همه منابع روشن، `/providers` خالی) نه به توقف سرویس. `poll_interval`/`reconnect_delay` رجیستری فقط مرجع سلامت‌اند؛ آهنگ واقعی ایجنت از config سرویس می‌آید و این دو می‌توانند از هم drift کنند.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/provider.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `provider_test.go` (9 تست، از جمله خواندن فایل واقعی config)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): A configured provider registry that is missing or malformed is a fatal, explicit startup error, never an empty registry with every source silently enabled; a source absent from a successfully loaded registry is disabled, not enabled. Dead config is removed or wired: the symbols seed path seeds an empty catalog (including gram, still draft until live proof), health multipliers come from typed config (yaml and env override the same fields), and malformed or typo'd currency yaml is a fatal explicit error. External inputs are bounded: websocket message size and silent-connection read deadline, HTTP body size, item/key counts, symbol/key shape, and subscription allowlists; unsubscribed or malformed upstream symbols are dropped, never stored. Connection registry for currency lives in laws/EXTERNAL-CONNECTIONS.md.
- اصلاحیه 2026-12-31 (دور 2 موج 1 currency؛ Rule): When the catalog is empty and a seed path is configured, a missing, malformed or empty (no symbols declared) seed file is a fatal explicit startup error, never a log line with an empty catalog; a non-empty catalog still never reads the seed. Strict currency yaml decoding reads the whole file: a second yaml document after the first is a fatal explicit error, not silently ignored. Provider health future activity: activity more than 5 minutes in the future is degraded (not proof of health); activity up to 5 minutes in the future (for example +1 minute of clock skew) is within tolerance and may still be healthy. Currency source destination URLs from config are scheme-validated at startup (https/wss, plaintext http/ws only to a private or loopback host); the coinmarketcap cost and quota cap with automatic stop (part of B2-P1-12) remains explicitly open for the next cycle and is not claimed closed.
- اصلاحیه موج 2 دادگاه 2027-01-01: گذار سلامت اتمیک است و موفقیت فقط با داده سالم ثبت می‌شود و فعالیت آینده بیش از 5 دقیقه degraded است و تا 5 دقیقه تلرانس ساعت است و می‌تواند healthy بماند؛ سهمیه و هزینه provider سقف و شمارش credit و circuit breaker دارد و منبع scraping سقف نرخ اختصاصی دارد (B2-P2-01 و بخش quota و cost از B2-P1-12). کلیدواژه موج 2: گذار اتمیک سلامت سقف هزینه provider | wave2 atomic health transition provider cost quota circuit breaker
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (checkpoint 92 نقص B-3): سقف credit ماهانه coinmarketcap ماندگار در Redis است و با restart پروسه صفر نمی‌شود و رزرو credit اتمیک است؛ circuit breaker سهمیه و 429 حفظ و ماندگار است؛ مقدار نامعتبر CURRENCY_CMC_MONTHLY_CREDIT_CAP با نام متغیر و بدون مقدار fatal یا رد صریح است و هرگز بی‌صدا پیش‌فرض 12000 نمی‌شود. کلیدواژه موج 2: سقف credit ماندگار restart env نامعتبر | wave2 round2 durable credit cap restart invalid env fatal
- کلیدواژه: رجیستری منبع، غیرفعال کردن منبع، seed خراب، seed گمشده، سند دوم yaml، اعتبارسنجی scheme منبع، سقف هزینه quota، سقف credit ماندگار | provider registry, disable source, fatal seed, missing seed, second yaml document, source scheme validation, quota cap, durable credit cap

### LAW-BASEPROG-CURRENCY-11 — ایجنت‌های دریافت: snapshot دوره‌ای و WebSocket زنده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: منابع poll (tgju، bitpin، alanchand، coinmarketcap) با `snapshotAgent` دوره‌ای fetch می‌شوند (timeout پیش‌فرض 30 ثانیه؛ coinmarketcap استثنا 90 ثانیه). منابع WebSocket (wallex، tabdeal، binance، kraken، nobitex، biquote) اتصال دائمی دارند و با قطع شدن، scheduler بعد از reconnect delay دوباره وصلشان می‌کند. درخواست مصرف‌کننده هرگز مستقیم به منبع نمی‌رود؛ همه از store مشترک Redis می‌خوانند. coinmarketcap رویداد خام منتشر نمی‌کند (`noPublish`) چون یک fetch تا 5000 کلید عوض می‌کند و از سقف payload ناتس رد می‌شود؛ نوشتن Redis/Mongo انجام می‌شود ولی نمادهای فقط-coinmarketcap از این راه رویداد `price_changed` و نقطه تاریخچه نمی‌گیرند (نقص D-08).
- جای زندگی: `baseProg/internal/services/currency/agent.go`، `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/store.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: coinmarketcap استثنا 90 ثانیه).
- تست و مدرک: `agent_test.go` (2 تست)، تست handle هر منبع (`wallex_ws_test.go`، `tabdeal_ws_test.go`، `binance_ws_test.go`، `kraken_ws_test.go`، `nobitex_ws_test.go`، `biquote_ws_test.go`)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه موج 2 دادگاه 2027-01-01: رویداد قیمت سن و stale و effective time و variant واحد دارد، baseline فقط پس از publish موفق جابه‌جا می‌شود، حرکت فقط-تبدیل‌واحد و coinmarketcap هم رویداد می‌سازد و اولین مشاهده در تاریخچه ثبت می‌شود و fingerprint فقط قیمت خام نیست (B2-P1-03). کلیدواژه موج 2: baseline پس از publish موفق رویداد قیمت | wave2 price event baseline after successful publish
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (checkpoint 92 نقص B-1): قیمت خود رویداد پیش از خواندن history و daily range در تاریخچه ثبت می‌شود تا کندل تازه رویداد همان قیمت رویداد را داشته باشد؛ baseline فقط پس از publish موفق جابه‌جا می‌شود و publish شکست‌خورده retry می‌شود و اولین مشاهده بدون اعلام change baseline و در تاریخچه ثبت می‌شود. کلیدواژه موج 2: تاریخچه رویداد قیمت خود رویداد | wave2 round2 price event history includes own price
- کلیدواژه: ایجنت دریافت، فید زنده، پول دوره‌ای، تاریخچه رویداد قیمت خود رویداد، baseline پس از publish موفق | ingestion agent, snapshot, websocket feed, price event history own price, baseline after successful publish

### LAW-BASEPROG-CURRENCY-12 — نرمال‌سازی واحد در لحظه ورود، per-source
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: واحد هر quote در منبع خودش تعیین می‌شود، نه حدس مرکزی: tgju کلیدهای IRR را بر 10 تقسیم و IRT می‌کند (تشخیص از کاتالوگ زنده، وگرنه الگوی نام: پسوند `-irr`/`_irr` و پیشوند `price_` یعنی ریال، `crypto-` یعنی دلار، بقیه نامعلوم)؛ nobitex قیمت خام ریالی را بر 10 تقسیم می‌کند؛ alanchand برچسب IRR صفحه را به تومان تبدیل می‌کند؛ bitpin واحد را از پسوند جفت می‌خواند و USDT را USD حساب می‌کند؛ binance جفت‌های USDT را USD و 10 جفت `USDT<FIAT>` را با واحد همان فیات برچسب می‌زند؛ biquote واحد را از 3 حرف آخر نام 6حرفی می‌خواند و بقیه را USD فرض می‌کند. قرارداد ضمنی کل سرویس: «قیمت جفت USDT یعنی دلار» و انحراف peg تتر فقط در ایجنت مشتق‌ساز اصلاح می‌شود. برچسب‌گذاری اشتباه برای جفت‌های غیرتومانی wallex/tabdeal/nobitex و غیر USDT بایننس/کراکن نقص D-03 است.
- جای زندگی: `baseProg/internal/services/currency/tgju.go`، `baseProg/internal/services/currency/nobitex_ws.go`، `baseProg/internal/services/currency/alanchand.go`، `baseProg/internal/services/currency/bitpin.go`، `baseProg/internal/services/currency/binance_ws.go`، `baseProg/internal/services/currency/biquote_ws.go`، `baseProg/internal/services/currency/wallex_ws.go`، `baseProg/internal/services/currency/tabdeal_ws.go`، `baseProg/internal/services/currency/kraken_ws.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `tgju_test.go:TestNormalizeRialToToman`، `TestFetchAllReReadsKeyCurrencyOnEveryCall`، `bitpin_test.go:TestBitpinKeyAndCurrency`، `binance_ws_test.go:TestBinanceCurrencyForSymbol`، `TestBinanceHandleMessageTagsUSDTTRYAsTRYNotUSD`، `biquote_ws_test.go:TestBiquoteCurrencyForSymbol`
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): Unit labels come only from the actual pair/quote asset through an allowlist, never from a blanket assumption: wallex/tabdeal/nobitex IRT pairs are Toman (nobitex raw Rial divided by 10), their USDT pairs are USD, binance USDT-quoted pairs are USD and the verified USDT-fiat list keeps its fiat unit, kraken uses its explicit quote asset, biquote uses a known FX quote or a known dollar commodity, and anything else is unknown-unit or dropped, never mislabeled USD or IRT.
- کلیدواژه: نرمال‌سازی ریال به تومان، واحد بومی | unit normalization, Rial to Toman, USDT as USD

### LAW-BASEPROG-CURRENCY-13 — کیفیت داده: حذف صفر/منفی، پرچم بقیه
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `applyQuality` روی هر quote ورودی همه منابع یکسان اجرا می‌شود و `Source` را همان‌جا می‌زند: قیمت صفر/منفی کامل حذف می‌شود؛ زمان گمشده/ناخوانا/بیش از حد آینده (skew پیش‌فرض config نمونه 5 دقیقه) پرچم `quality=invalid` می‌گیرد ولی قیمت نگه داشته می‌شود؛ جهش بیش از آستانه (نمونه config: 20 درصد) نسبت به قیمت قبلی ذخیره‌شده پرچم `warning` می‌گیرد و نگه داشته می‌شود؛ `invalid` از `warning` قوی‌تر است و بازنویسی نمی‌شود. کیفیت هیچ‌وقت جلوی ذخیره یا تجمیع را نمی‌گیرد (نقص D-02). ایجنت‌های مشتق‌ساز و قیمت محصول از `applyQuality` رد نمی‌شوند.
- جای زندگی: `baseProg/internal/services/currency/quality.go`، `baseProg/internal/services/currency/usdt_peg_agent.go`، `baseProg/internal/services/currency/fiat_rate_agent.go`، `baseProg/internal/services/currency/product_price_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `quality_test.go` (10 تست)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- اصلاحیه 2026-12-31 (موج 1 currency؛ Rule): NaN and positive/negative Inf in price, high, low, change or change_pct are rejected at ingestion, quality and store boundaries; one corrupt quote never drops a healthy batch. Invalid quality is excluded from aggregation and conversion (see CURRENCY-05 amendment); warning remains labeled on public reads and fail-closed on money until owner decision 5. Float64 precision and change tolerance remain owner decision 6: options are float64 with explicit tolerance or decimal at the money boundary; no silent change is made here.
- کلیدواژه: کیفیت داده، جهش قیمت، قیمت نامعتبر | data quality, jump threshold, invalid quote

### LAW-BASEPROG-CURRENCY-14 — زمان quote باید منطقه زمانی و معنای یکسان داشته باشد
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: زمان quote بدون منطقه زمانی و با معنای per-source است؛ اصلاح قرارداد زمان و اثبات زنده لازم است.
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `updated_at` رشته `2006-01-02 15:04:05` بدون offset است. زمان tgju ساعت دیواری تهران و زمان «آخرین تغییر قیمت» است؛ بقیه منابع زمان رسیدن پیام در منطقه زمانی پروسه‌اند؛ bitpin زمان UTC را بدون offset می‌نویسد؛ coinmarketcap و alanchand زمان ISO منبع را به ساعت دیواری همان offset تبدیل می‌کنند (alanchand از `priceValidUntil` که زمان انقضاست، نه زمان قیمت). در `aggregate` مقدار `updated_at` خروجی «قدیمی‌ترین» رشته بین منابع است (مقایسه رشته‌ای، بدون توجه به منطقه زمانی و معنای متفاوت) — برای نمادی با منبع زنده و منبع ساعتی، خروجی همیشه زمان منبع کهنه است (نقص D-01).
- جای زندگی: `baseProg/internal/services/currency/quality.go`، `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/bitpin.go`، `baseProg/internal/services/currency/coinmarketcap.go`، `baseProg/internal/services/currency/alanchand.go`، `baseProg/internal/services/currency/biquote_ws.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `quality_test.go:TestApplyQualityHandlesTgjuTehranTimestampCorrectlyOnAUTCHost`، `TestApplyQualityNonTgjuSourceUsesProcessLocationNotTehran`، `convert_test.go:TestAggregateSourceWithEmptyTimestampDoesNotBlankOutTheRest`، `TestQuoteAge`
- اشتباه نیازمند اصلاح: زمان quote بدون منطقه زمانی و با معنای per-source است؛ اصلاح قرارداد زمان و اثبات زنده لازم است.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): معنای سن مؤثر با LAW-BASEPROG-CURRENCY-31 کامل شد؛ `updated_at` خروجی تجمیع دیگر قدیمی‌ترین رشته بین همه منابع نیست، زمان منبع(های) واقعاً مشارکت‌کننده در قیمت است و سن واقعی در `age_seconds` و زمان مؤثر در `effective_updated_at` (RFC3339 UTC) می‌آید. این قانون تا اثبات زنده منطقه زمانی همه منابع draft می‌ماند.
- اصلاحیه موج 2 دادگاه 2027-01-01: معنای timestamp هر منبع در رجیستری اتصال ثبت است، زمان انقضا از زمان قیمت جداست و منبع بی‌timestamp زمان رسیدن را با برچسب صریح می‌نویسد؛ اثبات زنده منطقه زمانی همه منبع‌ها باز صریح می‌ماند و draft بودن قانون برداشته نمی‌شود (B2-P1-06). کلیدواژه موج 2: معنای زمان هر منبع | wave2 per source timestamp semantics registry
- کلیدواژه: تازگی داده، منطقه زمانی، زمان به‌روزرسانی | freshness, updated_at, timezone

### LAW-BASEPROG-CURRENCY-15 — سلامت منبع از فعالیت واقعی، با آستانه ضریبی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سلامت هر provider در Redis ثبت می‌شود (موفقیت/شکست، آخرین فعالیت، تأخیر، شمارنده‌ها) تا بین پروسه api و worker مشترک باشد. وضعیت از سن آخرین فعالیت نسبت به interval رجیستری ساخته می‌شود: تا 3 برابر سالم (اگر شکست تازه‌تر از موفقیت باشد `degraded`)، تا 10 برابر `stale`، بعد از آن `offline`؛ ضریب‌ها از env خوانده می‌شوند. رویداد `currency.provider.status_changed.v1` فقط روی گذار واقعی وضعیت منتشر می‌شود، نه heartbeat. ثبت سلامت هرگز مسیر دریافت را نمی‌شکند (خطا فقط لاگ).
- جای زندگی: `baseProg/internal/services/currency/health.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `health_test.go` (7 تست)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سلامت منبع، کهنه، آفلاین | provider health, stale, offline, degraded

### LAW-BASEPROG-CURRENCY-16 — store ردیس: نوشتن اتمیک، بدون TTL، کلیدها برای همیشه
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: همه quoteها در Redis hash هستند؛ منابع یک نماد کانونیک در یک hash مشترک (`currency:{category}:{symbol}` با فیلد per-source) و بقیه کلیدهای خام هر کدام hash خودشان. `UpsertAll` با اسکریپت Lua اتمیک مقایسه و می‌نویسد و فقط کلیدهای واقعاً تغییرکرده (قیمت متفاوت یا تازه) را برمی‌گرداند؛ همان مجموعه تغییرکرده مبنای رویداد خام و تاریخچه است. هیچ TTLای روی quoteها، ست کلیدها (`currency:keys`)، سلامت یا کاتالوگ نیست: داده کهنه تا ابد می‌ماند و خوانده می‌شود مگر مصرف‌کننده خودش تازگی را چک کند. `currency:fetched_at` یک نشانگر سراسری آخرین نوشتن هر منبعی است، نه تازگی هر کلید.
- جای زندگی: `baseProg/internal/services/currency/store.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `store_test.go:TestUpsertAll`، `TestUpsertAllAtomicNoRace`، `TestStoreKeysAndSome`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): بخش «بدون TTL، کلیدها برای همیشه» با LAW-BASEPROG-CURRENCY-30 جایگزین شد؛ hash قیمت TTL برابر 30 روز دارد که با هر دریافت تازه می‌شود و قیمت بدون تغییر فقط نشان دریافت را تازه می‌کند، نه کل JSON را.
- کلیدواژه: کش ردیس، نوشتن اتمیک، بدون انقضا | Redis store, atomic upsert, no TTL

### LAW-BASEPROG-CURRENCY-17 — تاریخچه Mongo بهترین‌تلاش است و فقط تغییر ثبت می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تاریخچه در کالکشن `price_history` مانگوست و اختیاری است: نبود مانگو در شروع، سرویس را نمی‌اندازد و فقط تاریخچه را خاموش می‌کند؛ خطای درج فقط لاگ می‌شود و مسیر قیمت را نمی‌شکند. برای هر کلید خام فقط وقتی قیمتش واقعاً عوض شود یک نقطه ثبت می‌شود؛ برای نماد کانونیک، ایجنت تغییر نماد روی هر تغییر واقعی قیمت تجمیعی یک نقطه `kind=symbol` ثبت می‌کند. خواندن تاریخچه خام و نمادی با `kind` از هم جدا هستند. نبود تاریخچه با خطای صریح `price history is unavailable` جواب داده می‌شود، نه تاریخچه خالی گمراه‌کننده.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/store.go`، `baseProg/internal/services/currency/symbol_change_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `store_test.go:TestRecordHistory`، `TestRecordSymbolPriceAndDailyRange`، `TestHistoryUnavailable`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): «فقط تغییر ثبت می‌شود» با LAW-BASEPROG-CURRENCY-30 دقیق شد؛ تغییرهای یک دقیقه در یک کندل دقیقه‌ای OHLC تجمیع می‌شوند و سند تکراری per-tick ساخته نمی‌شود.
- کلیدواژه: تاریخچه قیمت، مانگو، بهترین تلاش | price history, MongoDB, best effort

### LAW-BASEPROG-CURRENCY-18 — کندل‌ها: شکاف، شکاف می‌ماند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `history` مصرف‌کننده بازه زمانی + تعداد کندل می‌گیرد (پیش‌فرض 7 روز و 24 کندل؛ سقف 365 روز و 500 کندل؛ `hours` بر `days` برنده است ولی سقف ندارد). کندل OHLC واقعی در خود مانگو تجمیع می‌شود؛ باکت بدون قیمت حذف می‌شود و کندل صاف جعلی ساخته نمی‌شود، پس `count` می‌تواند از `candles` کمتر باشد. نقطه‌های rollupشده از open/high/low/close خودشان خوانده می‌شوند و کندل باریک‌تر از باکت rollup درشت‌تر از درخواست می‌شود.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/store.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `store_test.go:TestCandles`، `TestCandlesWithoutMongoIsUnavailable`، `symbol_test.go:TestHistoryHandlerValidation`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کندل، شکاف داده، بازه زمانی | candles, OHLC, gap

### LAW-BASEPROG-CURRENCY-19 — نگهداری تاریخچه پلکانی و rollup ضدکرش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: نقطه خام 12 ساعت و نقطه نمادی 24 ساعت با وضوح کامل می‌مانند، تا 7 روز ساعتی و بعد از آن روزانه می‌شوند؛ rollup رکورد OHLC واقعی با `_id` قطعی و `$setOnInsert` است، اول rollup نوشته و بعد اصل‌ها حذف می‌شوند تا کرش وسط کار داده را دو بار تا نکند یا گم نکند. endpoint داخلی `history-rollup` پیش‌فرض dry-run است؛ ایجنت روزانه فقط با فعال‌سازی صریح config روشن می‌شود و با نشانگر Redis از اجرای دوباره بعد از ری‌استارت جلوگیری می‌کند.
- جای زندگی: `baseProg/internal/services/currency/history_rollup.go`، `baseProg/internal/services/currency/service.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `history_rollup_test.go` (16 تست، از جمله کرش بین نوشتن و حذف)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): پلکان با LAW-BASEPROG-CURRENCY-30 کامل شد؛ دقیقه‌ای 24 ساعت، ساعتی تا 30 روز، روزانه تا سقف TTL برابر 400 روز، با همان rollup ضدکرش.
- اصلاحیه 2026-12-31 (اصلاح حکم REJECT بازرس سرویس 1): نشان لایه منبع (`merged_srcs` با مقدار tick یا 1m یا 1h) روی همان نوشتن اول سند rollup ثبت می‌شود، نه فقط هنگام ادغام بعدی؛ اجرای دوباره بعد از کرش بین نوشتن rollup و حذف اصل‌ها برای همان لایه no-op واقعی است (فقط اصل‌های باقی‌مانده حذف می‌شوند) و count دقیق می‌ماند. لایه منبع متفاوت همان باکت (تیک قدیمی و کندل دقیقه‌ای در ساعت انتقالی) فقط یک بار ادغام می‌شود و نشانش به همان سند اضافه می‌شود.
- کلیدواژه: رول‌آپ تاریخچه، نگهداری داده | history rollup, retention, dry run

### LAW-BASEPROG-CURRENCY-20 — رویداد price_changed فقط روی تغییر واقعی قیمت تجمیعی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `currency.symbol.price_changed.v1` به‌ازای هر نماد متأثر حداکثر یک رویداد می‌دهد، فقط وقتی قیمت تجمیعی (همان محاسبه `symbol` با واحد پیش‌فرض نماد) با آخرین قیمت منتشرشده فرق کند؛ اولین مشاهده baseline بی‌صداست و `direction` همیشه `up` یا `down` است. `daily_min/daily_max` (24 ساعت) و `history` (7 روز، 49 کندل) افزودنی‌اند و وقتی داده نیست حذف می‌شوند، نه صفر. ایجنت `symbol-reconciler` هر 5 دقیقه (پیش‌فرض) نمادهایی را که منبعشان از آخرین پاس حرکت کرده دوباره از همان مسیر emit می‌کند تا رویداد گمشده ترمیم شود. محدودیت: حرکت فقط-تبدیل‌واحد (مثلاً دلار تکان بخورد و قیمت تومانی gram عوض شود ولی منبع خودش ثابت باشد) رویداد نمی‌سازد (نقص D-08).
- جای زندگی: `baseProg/internal/services/currency/events.go`، `baseProg/internal/services/currency/symbol_change_agent.go`، `baseProg/internal/services/currency/symbol_reconcile_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `symbol_change_agent_test.go` (5 تست)، `symbol_reconcile_agent_test.go` (2 تست)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: رویداد تغییر قیمت، جهت حرکت | price_changed event, direction, reconciler

### LAW-BASEPROG-CURRENCY-21 — رویدادهای خام فقط داخلی‌اند و فقط تغییر را حمل می‌کنند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: دو subject خام `internal.currency.raw.updated` (map کلید خام به Quote) و `internal.currency.raw.quote.updated.v1` (همان داخل envelope نسخه‌دار با event_id/schema_version/occurred_at) فقط quoteهای واقعاً تغییرکرده را می‌فرستند و مصرف‌کننده‌شان ایجنت‌های خود سرویس و داشبورد ادمین‌اند. ایجنت‌های مشتق‌ساز فقط subject خام بدون نسخه را منتشر می‌کنند، نه نسخه‌دار را.
- جای زندگی: `baseProg/internal/services/currency/events.go`، `baseProg/internal/services/currency/agent.go`، `baseProg/internal/services/currency/usdt_peg_agent.go`، `baseProg/internal/services/currency/fiat_rate_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `agent_test.go:TestSnapshotAgentPublishesByDefault`، `TestSnapshotAgentNoPublishSuppressesEvents`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: پیام batch بزرگ chunk می‌شود، خطای publish قابل مشاهده و شمرده می‌شود و ایندکس معکوس کلید به نماد خواندن را از اسکن کل کاتالوگ درمی‌آورد (B2-P1-13). کلیدواژه موج 2: chunk پیام batch خطای publish | wave2 chunked batch publish error reverse index
- کلیدواژه: رویداد خام داخلی | internal raw event, changed quotes

### LAW-BASEPROG-CURRENCY-22 — نرخ‌های مشتق‌شده: peg تتر و وارون‌سازی فیات، بدون حدس
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `usdt-peg-adjuster` قیمت تتر-تومان منابع کاتالوگ‌شده نماد `tether` را بر نرخ زنده `kraken_usdtusd` تقسیم می‌کند و `<key>_usdadj` می‌سازد؛ بدون نرخ peg زنده هیچ عددی ساخته نمی‌شود و 1.0 فرض نمی‌شود. `fiat-rate-adjuster` هر جفت `USDT<FIAT>` بایننس را وارونه می‌کند (`binance_<fiat>_usd`) و انحراف peg تتر در آن اصلاح نمی‌شود. هر دو فقط داده تولید می‌کنند؛ اضافه‌کردنشان به‌عنوان منبع یک نماد ویرایش دستی کاتالوگ است. هیچ‌کدام تازگی یا کیفیت ورودی را چک نمی‌کنند و خروجی را با زمان «الان» مهر می‌زنند (تازه‌سازی ظاهری داده کهنه، نقص D-06).
- جای زندگی: `baseProg/internal/services/currency/usdt_peg_agent.go`، `baseProg/internal/services/currency/fiat_rate_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `usdt_peg_agent_test.go` (3 تست)، `fiat_rate_agent_test.go` (6 تست)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: نرخ مشتق‌شده، پگ تتر، وارون‌سازی | derived rate, USDT peg, fiat inversion

### LAW-BASEPROG-CURRENCY-23 — کاتالوگ خودکار کریپتو و بازار: فقط ساختن، دست‌نزدن به curated
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ایجنت کریپتو از هر کلید `coinmarketcap_<slug>` یک نماد می‌سازد (منبع coinmarketcap با واحد USD)، اسم فارسی را از فهرست bitpin پل می‌زند و اگر جفت USDT همان کوین در بایننس زنده باشد آن را به‌عنوان منبع اول با `aggregate=priority` جلو می‌گذارد؛ نماد موجود هرگز بازنویسی نمی‌شود تا رکوردهای دستی (bitcoin و مانند آن) خراب نشوند، مگر backfill محدود اسم فارسی/منبع بایننس روی رکوردهای ساخته خود ایجنت. ایجنت بازار نمادهای دستی `config/market-symbols.yaml` (کالا/شاخص/محصول‌های خودمان) را می‌سازد، فقط وقتی کلید خامش قیمت داشته باشد، و در تعارض شناسه با اسلاگ کریپتو، ورودی دستی برنده است. واحد هر ابزار بازار دستی و صریح در config است و چیزی که واحدش قطعی نبود وارد نشده.
- جای زندگی: `baseProg/internal/services/currency/crypto_catalog_agent.go`، `baseProg/internal/services/currency/crypto_names.go`، `baseProg/internal/services/currency/crypto_binance.go`، `baseProg/internal/services/currency/market_catalog_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `crypto_catalog_agent_test.go` (16 تست)، `market_catalog_agent_test.go` (13 تست)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کاتالوگ خودکار، نماد curated | crypto catalog sync, market symbols, curated wins

### LAW-BASEPROG-CURRENCY-24 — قیمت محصول‌های خودمان از لنگر TON مشتق می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: محصول‌های خود پلتفرم مثل quote عادی در store نوشته می‌شوند (`internal_<symbol>`، واحد IRT) تا جستجو/تبدیل/تاریخچه رویشان کار کند. مقدار ثابت هر محصول مقدار TON آن است که از نرخ‌های لنگر زمان قیمت‌گذاری (دلار-تومان و TON-دلار در config محصول) درمی‌آید؛ قیمت زنده = آن مقدار × نرخ امروز نماد TON (پیش‌فرض `gram`) به تومان. اگر نرخ TON نباشد قیمت قبلی دست‌نخورده می‌ماند. تازگی نرخ TON چک نمی‌شود و خروجی با زمان الان مهر می‌خورد (نقص D-06).
- جای زندگی: `baseProg/internal/services/currency/product_price_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `market_catalog_agent_test.go:TestProductConfig_DerivesTheTONQuantity`، `TestProductPriceAgent_PublishesOnBothSubjects`
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: قیمت محصول، لنگر TON | product pricing, TON anchor

### LAW-BASEPROG-CURRENCY-25 — خواندن عمومی گیت تازگی ندارد؛ مسیر پولی تابع USE-07 است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: به‌جز انتخاب منبع در `priority`، هیچ گیت تازگی در خواندن نیست: `symbol`/`aggregate` و `rateToIRT` داده با هر سنی و هر پرچم کیفیتی را برمی‌گردانند، حتی اگر همه منابع روزها مرده باشند، و هیچ فیلد `stale` یا سن داده در پاسخ مصرف‌کننده نیست. تنها نشانه تازگی برای مصرف‌کننده `updated_at` (قدیمی‌ترین رشته بین منابع، قانون 14) و `sample_size` است. نبود کامل داده خطای `ErrNotFound` است، ولی داده کهنه خطا نیست.
- جای زندگی: `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/store.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد؛ هیچ تستی رفتار داده کهنه در aggregate را قفل نمی‌کند (تست‌های priority فقط انتخاب منبع را پوشش می‌دهند).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): خواندن عمومی همچنان خطای کهنگی نمی‌دهد ولی سن و پرچم کهنگی صریح دارد؛ درخواست مسیر پولی با `max_age_seconds` در خود currency fail-closed است (LAW-BASEPROG-CURRENCY-31).
- کلیدواژه: داده کهنه، گیت تازگی، مسئولیت مصرف‌کننده | stale data, freshness gate, fail-closed

### LAW-BASEPROG-CURRENCY-26 — نماد gram: منبع، واحد و تازگی
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: وجود زنده gram و منابعش از مخزن به‌تنهایی ثابت نمی‌شود؛ اثبات روی کاتالوگ زنده لازم است.
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `gram` در هیچ فایل config داخل مخزن تعریف نشده (نه `currency-symbols.yaml`، نه `market-symbols.yaml`)؛ این نماد به‌صورت پویا ساخته می‌شود: coinmarketcap کوین را با اسلاگ `gram` (نام جدید Toncoin) به‌صورت کلید خام `coinmarketcap_gram` با واحد USD می‌آورد، ایجنت کاتالوگ کریپتو از آن نماد `gram` می‌سازد و اگر پل bitpin (عنوان «Gram (prev. Toncoin)» → اسلاگ `gram`، کد `GRAM`) جفت زنده `binance_gramusdt` را پیدا کند، آن را منبع اول با `aggregate=priority` می‌گذارد. پس منابع محتمل gram به ترتیب: 1) `binance_gramusdt` واحد USD (زنده، ثانیه‌ای، اگر پل و فید all-market بایننس برقرار باشد) 2) `coinmarketcap_gram` واحد USD (poll ساعتی، نیازمند کلید API پولی coinmarketcap؛ بدون کلید اصلاً ایجنتش ساخته نمی‌شود). `default_currency` نماد خالی است، پس درخواست بدون واحد با پیش‌فرض پلتفرم IRT جواب می‌گیرد: قیمت دلاری منبع با نرخ زنده نماد `usd` به تومان تبدیل و گرد می‌شود. تازگی از `updated_at` پاسخ معلوم می‌شود ولی آن مقدار قدیمی‌ترین زمان بین منابع است (با هر دو منبع، عملاً زمان coinmarketcap ساعتی، حتی وقتی بایننس تازه است) و هیچ گیت کهنگی در خود سرویس نیست. اگر coinmarketcap خاموش باشد و نماد gram قبلاً ساخته نشده باشد، نماد اصلاً وجود ندارد و خطای نماد ناشناخته می‌آید؛ اگر ساخته شده باشد ولی هر دو فید بمیرند، آخرین قیمت برای همیشه برگردانده می‌شود. وضعیت واقعی کاتالوگ زنده Redis از داخل مخزن قابل اثبات نیست و باید روی محیط زنده چک شود.
- جای زندگی: `baseProg/internal/services/currency/crypto_catalog_agent.go`، `baseProg/internal/services/currency/crypto_names.go`، `baseProg/internal/services/currency/crypto_binance.go`، `baseProg/internal/services/currency/coinmarketcap.go`، `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/product_price_agent.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `crypto_catalog_agent_test.go:TestTitleKeys_MatchesRenamedCoins`، `TestToPersianNames_ReachesARenamedCoinByItsSlug`، `TestSlugToBinanceKey_ReachesARenamedCoin` (با `binance_gramusdt`)
- اشتباه نیازمند اصلاح: وجود زنده gram و منابعش از مخزن به‌تنهایی ثابت نمی‌شود؛ اثبات روی کاتالوگ زنده لازم است.
- اصلاحیه 2026-12-31 (ساخت سرویس 1): گیت تازگی gram و سن واقعی با LAW-BASEPROG-CURRENCY-31 ساخته شد؛ وجود زنده gram و منابعش در کاتالوگ تولید همچنان اثبات‌نشده و این قانون draft می‌ماند.
- کلیدواژه: نرخ تون، گرام، تون‌کوین | gram symbol, gram symbol, Toncoin
- اصلاحیه 2026-12-31 (موج 0 اصلاح): نماد `gram` اگر در کاتالوگ نباشد هنگام شروع با رکورد curated ساخته می‌شود (binance_gramusdt اولویت اول و coinmarketcap_gram پشتیبان، aggregate برابر priority) و در seed `config/currency-symbols.yaml` و نمادهای پیش‌فرض binance هم هست؛ کاتالوگ خودکار کریپتو شناسه‌های حساس از جمله gram و کدهای ارزی را قرنطینه می‌کند و در هر گذر حداکثر 500 نماد می‌سازد. رکورد موجود اشتباه خودکار بازنویسی نمی‌شود و اصلاحش ویرایش admin با actor و reason و confirm است. اثبات زنده gram در کاتالوگ تولید همچنان کار باز است و این قانون draft می‌ماند.

### LAW-BASEPROG-CURRENCY-27 — خطاها صریح‌اند و جایگزین حدسی ندارند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: نماد/کلید/منبع ناشناخته و «هنوز داده‌ای نیست» `ErrNotFound`، ورودی خراب/ناقص/واحد یا کشور ناشناخته `ErrBadRequest`، نبود مانگو خطای صریح تاریخچه است. هیچ مسیر خواندنی عدد جایگزین، قیمت قبلیِ برچسب‌خورده به‌عنوان تازه، یا واحد حدسی تولید نمی‌کند؛ تنها «ماندن روی مقدار قبلی» در ایجنت قیمت محصول و store بدون TTL است که هر دو بی‌صدا هستند.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/store.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `endpoint_test.go` تست‌های NotFound/BadRequest، `symbol_test.go:TestHistoryHandlerValidation`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خطای صریح، بدون جایگزین | explicit error, not found, no fallback value

### LAW-BASEPROG-CURRENCY-28 — کلید منبع بیرونی فقط از env و نبودش تنزل آرام است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: coinmarketcap تنها منبع نیازمند credential است؛ کلیدش (نوع: API key پولی، مسیر: env با نام `COINMARKETCAP_API_KEY`، در YAML نیست) اگر خالی باشد ایجنت ساخته نمی‌شود و فقط یک لاگ می‌خورد، بقیه سرویس عادی کار می‌کند. بقیه منابع بدون کلیدند. در این بخش هیچ secret دیگری نیست؛ توکن negotiate بای‌کوت کوتاه‌عمر و در URL سوکت است.
- جای زندگی: `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/coinmarketcap.go`، `baseProg/internal/services/currency/biquote_ws.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `coinmarketcap_test.go:TestCoinmarketcapFetchAll`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید منبع، تنزل آرام | provider key from env, graceful degradation

### LAW-BASEPROG-CURRENCY-29 — نوشتن کاتالوگ فقط داخلی است و بلافاصله اثر می‌کند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `symbol-create/update/delete/get` سطح داخلی‌اند؛ هر نوشتن اول اعتبارسنجی، بعد نوشتن Redis و بعد بازسازی هم‌زمان ایندکس زنده است تا درخواست بعدی بدون ری‌استارت ببیندش. خود این بخش هیچ احراز هویتی ندارد؛ مرز اعتماد «دسترسی به NATS یعنی ادمین» بیرون از این بخش تعریف شده و اگر مصرف‌کننده‌ای به باس دسترسی داشته باشد، جداسازی subjectها باید بیرون از currency اعمال شود (نقص D-07).
- جای زندگی: `baseProg/internal/services/currency/symbol_crud.go`، `baseProg/internal/services/currency/service.go`
- چرا و منبع: برگه منشی B؛ حکم نهایی در B و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `symbol_crud_test.go` (10 تست)
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: ویرایش کاتالوگ، ادمین | catalog CRUD, admin only
- اصلاحیه 2026-12-31 (موج 0 اصلاح): هنجار این است که نوشتن کاتالوگ و rollup واقعی فقط با actor از credential اپراتور و delegation امضاشده و audit ماندگار پیش و پس (LAW-BASEPROG-INTERNAL-12) و `reason` و `confirm:true` صریح و سقف انجام می‌شود؛ رکورد کاتالوگ سقف‌دار اعتبارسنجی می‌شود (حداکثر 16 منبع و 8 alias و بدون منبع یا کلید تکراری و واحد معتبر) و rollup سقف پیش‌فرض و سخت و timeout دارد. متن قبلی ثبت نقص D-07 بود، نه هنجار مجاز (حکم C2).

### LAW-BASEPROG-CURRENCY-30 — ذخیره قیمت بهینه: کندل دقیقه‌ای، پلکان نگهداری، ایندکس و TTL
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ذخیره قیمت فقط روی تغییر واقعی قیمت انجام می‌شود. در Redis قیمت و متادیتای بدون تغییر کل JSON را بازنویسی نمی‌کند و فقط نشان دریافت (`seen`) را تازه می‌کند؛ استثنای صریح: تغییر متادیتا (timestamp یا کیفیت) در قیمت ثابت JSON ذخیره‌شده را به‌روز می‌کند تا مثلاً کیفیت invalid برسد، ولی تغییر قیمت حساب نمی‌شود و تاریخچه و رویداد نمی‌سازد؛ hash قیمت TTL برابر 30 روز دارد که با هر دریافت تازه می‌شود تا quote مرده برای همیشه خوانده نشود. در Mongo تغییرهای قیمت خام و نمادی داخل یک دقیقه در یک سند کندل دقیقه‌ای (`granularity=1m` با شناسه قطعی و OHLC و count دقیق) تجمیع می‌شوند، نه یک سند per-tick؛ سقف سند به ازای هر کلید یا نماد 1440 سند در روز است. پلکان نگهداری: دقیقه‌ای 24 ساعت، بعد ساعتی (`1h`) تا 30 روز، بعد روزانه (`1d`) تا سقف 400 روز؛ rollup اول سند درشت‌تر را با نشان لایه منبع (`merged_srcs`) روی همان نوشتن اول می‌نویسد و بعد اصل‌ها را حذف می‌کند تا اجرای دوباره بعد از کرش همان fold را دوباره نشمارد و count دقیق بماند (ضدکرش، قانون 19). هر سند تازه `expires_at` برابر 400 روز بعد از شروع باکت دارد و ایندکس TTL مانگو روی آن است؛ ایندکس خواندن `{symbol, kind, recorded_at}` است. دقت قیمت و OHLC و count کم نمی‌شود و قرارداد کندل مصرف‌کننده (قانون 18) عوض نمی‌شود؛ وضوح زیر دقیقه‌ای تاریخچه دیگر قول داده نمی‌شود و این تغییر قرارداد در سند استفاده نسخه 1 ثبت شده است.
- جای زندگی: `baseProg/internal/services/currency/store.go`، `baseProg/internal/services/currency/history_rollup.go`، `baseProg/internal/services/currency/service.go`
- چرا و منبع: دستور مالک در چرخه ساخت محلی 2026-12-31 (سرویس 1 currency: بازنویسی ذخیره و گیت تازگی gram) و اندازه‌گیری قبل و بعد در گزارش چرخه ساخت؛ approved یعنی هنجار از همین حالا حاکم است.
- استثنا: سندهای قدیمی بدون `expires_at` با TTL پاک نمی‌شوند و فقط با rollup پلکانی جمع می‌شوند؛ حذف یک‌باره آن‌ها بدون dry-run مجاز نیست.
- تست و مدرک: تست‌های store و history_rollup و freshness در همین چرخه؛ نتیجه واقعی در گزارش چرخه ساخت ثبت است.
- اشتباه نیازمند اصلاح: ایجنت rollup روزانه هنوز فقط با فعال‌سازی صریح config روشن می‌شود؛ تا روشن‌شدن در تولید، پلکان روی داده زنده اثبات نشده است.
- اصلاحیه 2026-12-31 (اصلاح حکم REJECT بازرس سرویس 1): نشان `merged_srcs` روی نوشتن اول rollup، استثنای تغییر متادیتا در قیمت ثابت، TTL ردیس از ثابت واحد `quoteHashTTL` (نه عدد ثابت جدا در Lua) و ثبت کلید در ست کلیدها روی هر تحویل (حتی بدون تغییر قیمت) صریح شد.
- اصلاحیه موج 2 دادگاه 2027-01-01: ست کلیدهای Redis pruning و fetched_at و health TTL دارند، خواندن latest و keys و symbols سقف و صفحه‌بندی کامل با total و has_more و hours سقف دارد و latest بدون items از ایندکس مرتب صفحه می‌خواند نه اسکن همه کلیدها و blob خراب فقط همان منبع را می‌اندازد؛ OHLC با ترتیب timestamp و سقف batch و maxTimeMS و قفل rollup توزیع‌شده یا اثبات تک‌replica است (B2-P1-11 و B2-P2-06). کلیدواژه موج 2: pruning ست کلید صفحه‌بندی خواندن | wave2 redis key pruning pagination hours cap ohlc order
- کلیدواژه: ذخیره قیمت، کندل دقیقه‌ای، نگهداری پلکانی، حذف داده تکراری، ایندکس، انقضا | price storage, price storage, price storage, minute candle, tiered retention, deduplication, index, TTL

### LAW-BASEPROG-CURRENCY-31 — نرخ TON و سن واقعی: گیت تازگی مسیر پولی در خود currency
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و مصرف‌کننده‌های نماد و نرخ آن، به‌ویژه نرخ TON نماد gram در مسیر پولی (LAW-BASEPROG-USE-07). بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: store روی هر دریافت quote، حتی با قیمت بدون تغییر، زمان تأیید دریافت را ثبت می‌کند (`seen`، ثانیه Unix)؛ این زمان یعنی منبع در آن لحظه همان قیمت را تأیید کرده است. سن مؤثر قیمت تجمیعی سن قدیمی‌ترین تأیید بین منبع(های) واقعاً مشارکت‌کننده در قیمت و نرخ‌های تبدیل واحد به‌کاررفته است، نه قدیمی‌ترین رشته `updated_at` بین همه منابع؛ در حالت priority فقط منبع برگزیده شمرده می‌شود تا منبع ساعتی کنار منبع زنده نرخ تازه را کهنه نشان ندهد. پاسخ `symbol` همیشه `age_seconds` (یا null وقتی سن معلوم نیست)، `stale` و `effective_updated_at` (RFC3339 UTC) دارد و `updated_at` زمان منبع مشارکت‌کننده است. درخواست با `max_age_seconds` مثبت (مسیر پولی، برای TON برابر 300) fail-closed است: نبود نرخ، سن نامعلوم، سن بیش از سقف، timestamp گمشده یا ناخوانا یا آینده بیش از skew مجاز، و کیفیت `invalid` هرکدام خطای صریح می‌دهند و هیچ قیمت کهنه یا حدسی برگردانده نمی‌شود؛ در این حالت منبع نامعتبر یا کهنه در تجمیع شرکت نمی‌کند و اگر منبع معتبر تازه‌ای نماند خطا برمی‌گردد. خواندن عمومی بدون `max_age_seconds` رفتار قبلی را نگه می‌دارد ولی کهنگی را با `stale` و سن صریح نشان می‌دهد.
- جای زندگی: `baseProg/internal/services/currency/convert.go`، `baseProg/internal/services/currency/store.go`، `baseProg/internal/services/currency/service.go`، `baseProg/internal/services/currency/quality.go`
- چرا و منبع: دستور مالک در چرخه ساخت محلی 2026-12-31 و LAW-BASEPROG-USE-07؛ کهنگی 5 دقیقه باید معنای واقعی داشته باشد و نرخ کهنه در مسیر پولی بی‌صدا برنگردد.
- استثنا: استثنای صریحی ثبت نشده است؛ سکوت یعنی استثنا نیست. اثبات زنده gram در کاتالوگ تولید همچنان کار باز قانون 26 است.
- تست و مدرک: تست‌های منفی freshness (کهنه، نبود نرخ، آینده، نامعتبر، تبدیل کهنه) و تست priority با منبع ساعتی کنار منبع زنده در همین چرخه؛ نتیجه واقعی در گزارش چرخه ساخت ثبت است.
- اشتباه نیازمند اصلاح: quoteهای ذخیره‌شده پیش از این قانون نشان دریافت ندارند و در مسیر پولی تا دریافت بعدی fail-closed رد می‌شوند؛ این رفتار عمدی است، نه نقص.
- اصلاحیه 2026-12-31 (اصلاح حکم REJECT بازرس سرویس 1): `max_age_seconds` آن‌قدر بزرگ که در تبدیل به مدت سرریز شود خطای صریح درخواست است و گیت را بی‌صدا خاموش نمی‌کند؛ سن نامعلوم یا نشان دریافت آینده هر منبع مشارکت‌کننده یا نرخ تبدیل، سن مؤثر را نامعلوم می‌کند (در خواندن عمومی `age_seconds` برابر null و `stale` درست، نه سن صفر) و در مسیر پولی آن منبع حذف و در نبود منبع معتبر خطای fail-closed داده می‌شود.
- کلیدواژه: نرخ TON، تازگی نرخ، سن واقعی، مسیر پولی، توقف امن، گرام | ton rate, rate freshness, real age, money path, fail closed, gram, max_age_seconds

## بخش CDN

### LAW-BASEPROG-CDN-01 — دو مسیر جدا: metadata روی JSON، بایت روی listener خام
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `list/get/delete/fetch-external` endpointهای JSON معمولی روی NATS و HTTP هستند؛ آپلود و دانلود بایت خام روی یک HTTP listener جدا (`RawServer`) چون transport مشترک JSON سقف 1MB دارد و پاسخش همیشه JSON است. بایت فایل هرگز از مسیر JSON/NATS نمی‌گذرد و `get` فقط metadata برمی‌گرداند.
- جای زندگی: `baseProg/internal/services/cdn/service.go`، `baseProg/internal/services/cdn/rawserver.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestServiceIdentity`، `TestGetRequiresID`، `TestRawUploadThenServe`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: listener خام، آپلود، دانلود، raw server, upload, download, metadata

### LAW-BASEPROG-CDN-02 — آپلود فقط با کلید مجاز، سرو عمومی با شناسه غیرقابل‌حدس
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `POST /upload` پشت همان `AuthMiddleware` و ذخیره API key کل پلتفرم است (کلید جدا برای cdn نیست)؛ `GET /f/{id}/{filename}` و `GET /health` عمداً بدون auth هستند و امنیت لینک فقط به شناسه 32 کاراکتر hex از 16 بایت `crypto/rand` است. شناسه هرگز بازاستفاده یا overwrite نمی‌شود.
- جای زندگی: `baseProg/internal/services/cdn/rawserver.go`، `baseProg/internal/services/cdn/store.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRawUploadRequiresAPIKey`، `TestRawHealthNeedsNoAPIKey`، `TestTwoUploadsGetDistinctIDs`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: احراز هویت آپلود، لینک عمومی، شناسه تصادفی، provider key, public link, unguessable id
- اصلاحیه موج 1 cdn/chart/telegram (فقط commit محلی و بدون push): سرو عمومی لینک غیرقابل‌حدس می‌ماند ولی list و get و delete فقط مالک credential خودشان را می‌بینند و حذف می‌کنند؛ فایل بی‌مالک legacy سطل پلتفرم است و فقط صدا‌زننده پلتفرم/داخلی به آن می‌رسد و مشتری دیگر نه فهرستش می‌کند نه می‌خواند نه حذف می‌کند. Owner و source_url خام در پاسخ مشتری نمی‌آید و کوئری source_url ماسک است؛ حذف حسابرسی append-only با هویت حذف‌کننده دارد. تست منفی دو کلید: کلید دیگر خواندن و فهرست و حذف فایل مالک را نتواند و جعل owner در بدنه اثر نکند.

### LAW-BASEPROG-CDN-03 — سقف حجم و رد فایل خالی در آپلود و fetch
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: بدنه آپلود با `MaxBytesReader` به سقف پیکربندی‌شده محدود است، فیلد `file` اجباری و فایل خالی رد می‌شود؛ در fetch-external هم سقف حجم (همان سقف آپلود) و رد بدنه خالی اعمال می‌شود.
- جای زندگی: `baseProg/internal/services/cdn/rawserver.go`، `baseProg/internal/services/cdn/service.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRawUploadEmptyFileIsRejected`، `TestFetchExternalRequiresURL`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سقف حجم، فایل خالی، max upload, empty file, size cap
- اصلاحیه موج 1: quota ذخیره هر مالک صریح و محافظه‌کارانه پیش‌فرض بسته است (owner_quota_mb در config، پیش‌فرض 1024) و پیش از نوشتن با قفل store چک می‌شود؛ عبور یعنی رد بدون نوشتن فایل. نگهداری و سرنوشت فایل بی‌مالک legacy تصمیم مالک 3 دادگاه است و حدس زده نمی‌شود: تا تصمیم حذف خودکار و انتقال مالکیت انجام نمی‌شود و فقط quota و بسته‌بودن بین‌پروژه‌ای اعمال می‌شود. list صفحه‌بندی سقف‌دار دارد و ایندکس source_url به‌ازای مالک است.

### LAW-BASEPROG-CDN-04 — Content-Type آپلود از بایت واقعی، نه ادعای کلاینت
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: نوع محتوای آپلود با `http.DetectContentType` از خود بایت‌ها تشخیص داده می‌شود، نه هدر multipart کلاینت، تا لینک جاسازی‌شده در img/video قربانی MIME-sniffing نشود.
- جای زندگی: `baseProg/internal/services/cdn/rawserver.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRawUploadThenServe`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تشخیص نوع محتوا، اسنیف، content type sniffing, mime

### LAW-BASEPROG-CDN-05 — سرو امن عمومی: nosniff و CSP sandbox و attachment و کش immutable
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پاسخ دانلود همیشه `X-Content-Type-Options: nosniff`، `Content-Security-Policy: default-src 'none'; sandbox`، `Content-Disposition: attachment`، `Cache-Control: public, max-age=31536000, immutable` و `ETag` برابر شناسه دارد و با `http.ServeFile` سرو می‌شود (Range و If-Modified-Since). محتوای فعال هرگز در این origin اجرا یا inline رندر نمی‌شود.
- جای زندگی: `baseProg/internal/services/cdn/rawserver.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRawUploadThenServe`، `TestRawServeUnknownIDIs404`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سرو امن، دانلود اجباری، کش همیشگی، nosniff, csp sandbox, immutable cache, range
- اصلاحیه موج 1: حذف فایل، کش immutable لبه و مرورگر را پس نمی‌گیرد؛ معنای حذف فقط origin است و این محدودیت صریح در قرارداد مصرف‌کننده است، نه تضمین ناپدیدشدن از کش. نام فایل در Content-Disposition و URL escape می‌شود و لینک آپلود از PublicBaseURL پیکربندی‌شده می‌آید نه Host درخواست.

### LAW-BASEPROG-CDN-06 — ضد traversal: فقط شناسه 32 hex به فایل‌سیستم می‌رسد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر شناسه ورودی (get/delete/serve) باید دقیقاً 32 کاراکتر hex کوچک باشد؛ `../`، اسلش و مسیر مطلق قبل از هر دسترسی فایل‌سیستمی رد می‌شود. نام فایل کاربر هرگز مسیر ذخیره نیست؛ مسیر فقط `dir/<2 حرف اول>/<id>` و sidecar `<id>.json` است.
- جای زندگی: `baseProg/internal/services/cdn/store.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestStoreRejectsTraversalIDs`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پیمایش مسیر، شناسه معتبر، path traversal, valid id, shard

### LAW-BASEPROG-CDN-07 — کش pull-through با کلید URL دقیق و بدون دانلود تکراری
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `fetch-external` اول با `FindBySourceURL` دنبال کپی موجود همان URL دقیق می‌گردد و اگر بود همان را برمی‌گرداند؛ فقط در نبودن، دانلود و ذخیره می‌کند و `source_url` را در metadata نگه می‌دارد. آپلود مستقیم `source_url` خالی دارد. نام فایل از آخرین بخش مسیر URL می‌آید یا `file`.
- جای زندگی: `baseProg/internal/services/cdn/service.go`، `baseProg/internal/services/cdn/store.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchExternalDownloadsAndCaches`، `TestFindBySourceURL`، `TestFilenameFromURL`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش کششی، دانلود یک‌باره، pull-through cache, source url, dedup
- اصلاحیه موج 1: کش pull-through فقط برای همان مالک hit می‌شود و URL نرمال‌شده (scheme و host کوچک، پورت پیش‌فرض و fragment حذف) کلید است؛ fetch هم‌زمان همان مالک و URL تک‌رندری و یک فایل می‌سازد. TTL کش 24 ساعت پیش‌فرض صریح محافظه‌کارانه تا تصمیم نگهداری مالک است و پس از آن fetch تازه فایل تازه می‌سازد. نوع محتوای fetch از بایت sniff می‌شود نه ادعای مبدأ و خطای fetch URL و کوئری حساس را برنمی‌گرداند. رزرو ترافیک fetch تکه‌ای است نه سقف کامل.

### LAW-BASEPROG-CDN-08 — fetch خارجی فقط از کلاینت SSRF-safe مشترک
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: دانلود URL خارجی فقط از `safehttp` مشترک پلتفرم می‌گذرد که هدف خصوصی/رزرو، credential در URL، پورت غیراستاندارد و redirect ناامن را می‌بندد و سقف حجم را اعمال می‌کند؛ cdn کلاینت HTTP خام خودش را برای URL کاربر نمی‌سازد.
- جای زندگی: `baseProg/internal/services/cdn/service.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchExternalRejectsPrivateTargets` (127.0.0.1، 169.254.169.254، user:pass، file://)، `TestFetchExternalRejectsNon200`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: SSRF، هدف خصوصی، safehttp, private target, metadata endpoint

### LAW-BASEPROG-CDN-09 — مالکیت فایل CDN باید پیش از مصرف چندپروژه‌ای وجود داشته باشد
- وضعیت: approved — تاریخ: 2026-12-31؛ موج 1 cdn/chart/telegram مالکیت را اعمال کرد (اصلاحیه پایین) و فایل بی‌مالک legacy سطل پلتفرم با تصمیم سرنوشت مالک می‌ماند.
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: حذف شناسه ناموجود خطا نیست؛ `list` همه فایل‌ها را جدیدبه‌قدیم با لینک دائمی برمی‌گرداند. در مدل داده هیچ فیلد مالک/مستأجر/پروژه‌ای نیست (`Meta` فقط id/filename/content_type/size/source_url/uploaded_at) — یعنی هر صدا‌زننده‌ای که به endpointها برسد همه را می‌بیند و هر فایلی را حذف می‌کند؛ جداسازی فقط به مرز شبکه/کلید وابسته است.
- جای زندگی: `baseProg/internal/services/cdn/service.go`، `baseProg/internal/services/cdn/store.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestDeleteIsIdempotent`، `TestDeleteUnknownIDIsNotAnError`، `TestListReflectsSavedFiles`، `TestListReturnsNewestFirst`.
- اشتباه نیازمند اصلاح: مالکیت/مستأجر فایل در مدل داده نیست؛ پیش از مصرف چندپروژه‌ای باید ساخته شود.
- کلیدواژه: مالکیت فایل cdn، حذف فقط مالک، quota ذخیره مالک، فایل بی‌مالک legacy، حسابرسی حذف، حذف fail-closed | cdn file ownership, owner only delete list get, storage quota per owner, legacy unowned file, delete audit, fail-closed delete
- اصلاحیه موج 1: مالکیت اعمال شد و این قانون از draft به هنجار اجراشده رسید: مالک فقط از credential، list و get و delete فقط مالک، کش hit فقط همان مالک، فایل chart پیش‌فرض پلتفرم و variant سفارشی درخواست‌کننده، و تست دو مستاجر منفی و مثبت. فایل بی‌مالک legacy سطل پلتفرم و تصمیم سرنوشتش مالک است.
- اصلاحیه دور 2 موج 1: حسابرسی حذف fail-closed است؛ audit.log پیش از حذف برای append باز می‌شود و اگر باز نشود حذف با خطای صریح رد و فایل سالم می‌ماند و خطای نوشتن audit هم صریح برمی‌گردد، حذف بی‌حسابرسی بی‌صدا وجود ندارد. قفل store خرد است: copy آپلود استریمی و اسکن دایرکتوری بیرون قفل سراسری است و quota با رزرو اتمیک درون‌حافظه‌ای و شمارنده نسل اعمال می‌شود تا آپلود کند list و get و delete و ذخیره chart را نخواباند؛ نقشه قفل fetch مرجع‌شمار و سقف‌دار است و بعد از آزادسازی پاک می‌شود و عبور از سقف رد صریح است.

### LAW-BASEPROG-CDN-10 — ذخیره محلی دیسکی و fatal بودن نبود ذخیره
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس cdn و فایل‌های آن و مصرف‌کننده‌های فایل. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ذخیره روی دیسک محلی است (نه Redis/Mongo)؛ اگر دایرکتوری ذخیره ساخته/نوشته نشود سرویس panic می‌کند و بالا نمی‌آید، به‌جای کارکرد تنزل‌یافته. لینک پاسخ‌های JSON از `PublicBaseURL` پیکربندی‌شده ساخته می‌شود ولی لینک پاسخ آپلود خام از scheme و Host خود درخواست.
- جای زندگی: `baseProg/internal/services/cdn/service.go`، `baseProg/internal/services/cdn/store.go`، `baseProg/internal/services/cdn/rawserver.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestSaveOpenDelete`، `TestOpenUnknownIDIsErrNotFound`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ذخیره دیسکی، لینک دائمی، local disk, public base url, fatal storage

## بخش CHART
- اصلاحیه موج 1: یک Store واحد تزریق‌شده بین endpoint و listener خام و chart مشترک است؛ نوشتن اتمیک با فایل موقت و rename و مجوز 0600 و دایرکتوری 0700، ساخت شناسه انحصاری و تطابق meta.ID با شناسه خواسته‌شده، sidecar دست‌کاری‌شده سرو نمی‌شود، یتیم داده یا sidecar کهنه جاروب می‌شود و خرابی sidecar در list بی‌صدا گم نمی‌شود. آپلود استریم به دیسک با سقف هم‌زمانی است و listener خام timeout خواندن و نوشتن و بیکار دارد.

### LAW-BASEPROG-CHART-01 — مصرف‌کننده فقط نماد می‌دهد، قیمت کار خود سرویس است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `get` فقط `symbol` (و اختیاری currency/lang/title) می‌گیرد و URL تصویر به‌همراه قیمتی که تصویر از آن کشیده شده برمی‌گرداند؛ قیمت هرگز از مصرف‌کننده گرفته نمی‌شود. قیمت از رویداد `currency.symbol.price_changed.v1` و در نبودش از پرس‌وجوی مستقیم `svc.v1.currency.symbol` و `svc.v1.currency.history` می‌آید. هیچ سرویسی پکیج سرویس دیگر را import نمی‌کند؛ قرارداد فقط شکل JSON روی سیم است.
- جای زندگی: `baseProg/internal/services/currency/chart/model.go`، `baseProg/internal/services/currency/chart/service.go`، `baseProg/internal/services/currency/chart/prices.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGet_ResponseCarriesThePriceItWasDrawnFrom`، `TestFeed_LearnsPricesFromTheEventStream`، `TestFeed_FallsBackToQueryingCurrency`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: chart داخل currency، نمودار داخل ارز، پکیج داخلی جدا، credential محدود نمودار | chart inside currency, internal chart package, limited chart credential, chart consumer contract
- اصلاحیه موج 1 طبق حکم C7 دادگاه: chart داخل currency است و سرویس جدا نیست؛ پکیج داخلی جدا baseProg/internal/services/currency/chart با مرز روشن داخل currency زندگی می‌کند و currency مالک آن است. قرارداد مصرف‌کننده نسخه 1: svc.v1.currency.chart (خواندن عمومی) و svc.v1.currency.chart-stats و svc.v1.currency.chart-invalidate (داخلی) و رویداد chart.image.updated.v1 با variant و سن قیمت؛ subject قدیمی svc.v1.chart.* دیگر مسیر مجاز نیست و اعمال گیرنده‌ها در PROPAGATION pending است. credential chart محدود است: هویت باس chart فقط publish رویداد تصویر و subscribe رویداد قیمت و request خواندنی نماد و تاریخچه currency را دارد و توکن گرم‌کردن و حق حذف فایل cdn فقط داخل همین پکیج است؛ خرابی یا کندی رندر مسیر قیمت و گیت پول currency را نمی‌خواباند (worker و timeout جدا).

### LAW-BASEPROG-CHART-02 — کش کوتاه و تک‌رندری هم‌زمان (singleflight)
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تصویر تازه داخل TTL کش (پیش‌فرض 15 ثانیه) بدون رندر برگردانده می‌شود؛ برای هر variant حداکثر یک رندر در جریان است و درخواست‌های هم‌زمان روی همان منتظر می‌مانند، نه رندر تکراری. اگر رندر شکست بخورد ولی تصویر کهنه‌ای هست، همان کهنه با `cached=true` برگردانده می‌شود؛ خطا فقط وقتی است که هیچ تصویری نیست.
- جای زندگی: `baseProg/internal/services/currency/chart/registry.go`، `baseProg/internal/services/currency/chart/worker.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestImage_SecondRequestIsServedFromCache`، `TestImage_ConcurrentRequestsRenderOnce`، `TestImage_UploadFailureFallsBackToTheStaleImage`، `TestImage_UnknownSymbolIsNotFound`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، تک‌رندر، تصویر کهنه، قیمت کهنه chart، تازگی واقعی قیمت، سن قیمت | cache ttl, singleflight, stale fallback, stale price chart, price freshness, effective_updated_at, age_seconds
- اصلاحیه موج 1: قیمت کهنه مهر تازه نمی‌گیرد؛ پاسخ و رویداد price_at و price_age_seconds و stale صریح دارند و قیمت کهنه‌تر از 5 دقیقه restamp نمی‌شود و با برچسب stale برگردانده می‌شود، هرگز به‌عنوان تازه. کش قیمت و رجیستری variant سقف‌دار و اخراج بی‌کار مستقل از agent گرم‌کردن است.
- اصلاحیه دور 2 موج 1 (C-P1-05): chart تازگی واقعی currency را می‌خواند، یعنی effective_updated_at و age_seconds و stale در پاسخ svc.v1.currency.symbol و رویداد قیمت؛ updated_at ساعت دیواری بدون منطقه هرگز مبنای تازگی نیست و occurred_at رویداد هم قیمت کهنه را تازه نمی‌کند. قیمت تازه price_at و price_age_seconds درست دارد و از کش برمی‌گردد؛ قیمت آینده و سن منفی و تازگی نامعلوم یا ناسازگار stale صریح است و سن ساخته نمی‌شود. تست این مسیر با شکل واقعی پاسخ currency است، نه updated_at جعلی RFC3339. خطای رندر بعد از invalidate ورودی را در رجیستری زنده نمی‌کند (P2-13).

### LAW-BASEPROG-CHART-03 — variant جدا برای ارز/زبان/عنوان؛ فقط پیش‌فرض گرم نگه داشته می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کلید کش ترکیب symbol+currency+lang+title است تا کارت تومانی فارسی با کارت دلاری انگلیسی قاطی نشود؛ `fa` همان کارت پیش‌فرض است و دوباره کش نمی‌شود. فقط variant پیش‌فرض در پس‌زمینه گرم می‌شود و عنوان سفارشی هرگز وارد ورودی مشترک پیش‌فرض نمی‌شود. خوراک رویدادی فقط variant پیش‌فرض را پر می‌کند.
- جای زندگی: `baseProg/internal/services/currency/chart/registry.go`، `baseProg/internal/services/currency/chart/service.go`، `baseProg/internal/services/currency/chart/prices.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestVariantKey`، `TestVariantTitleNeverCollapsesToTheDefault`، `TestHotSetSkipsNonDefaultVariants`، `TestFetchTitleOverride`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: گونه کارت، ارز و زبان، variant, currency, lang, title override
- اصلاحیه موج 1: variant سقف دارد: symbol حداکثر 64 نویسه مجاز، currency حداکثر 8 حرف، lang فقط fa و en یا خالی، title حداکثر 80 rune بدون نویسه کنترلی؛ رجیستری حداکثر 512 ورودی و ورودی تازه با اخراج سردترین یا رد صریح است. variant سفارشی مالک درخواست‌کننده دارد و در کلید کش مالک هم هست تا فایل و ترافیک مشتری دیگر قاطی نشود؛ فقط پیش‌فرض پلتفرم گرم می‌شود.

### LAW-BASEPROG-CHART-04 — اولویت درخواست زنده بر گرم‌کردن پس‌زمینه و سقف worker
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: رندر درخواستی صف پس‌زمینه را دور می‌زند؛ workerها اول صف اولویت را خالی می‌کنند. تعداد worker پیکربندی‌شده سقف رندر هم‌زمان resvg است، ولی وقتی صف اولویت (128) پر شود رندر inline در گوروتین صدا‌زننده اجرا می‌شود و عمداً از سقف worker عبور می‌کند. صف پس‌زمینه پر یعنی گرم‌کردن آن دور انداخته می‌شود، نه صف‌بندی بی‌پایان.
- جای زندگی: `baseProg/internal/services/currency/chart/worker.go`، `baseProg/internal/services/currency/chart/service.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestImage_OnDemandJumpsTheBackgroundQueue`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اولویت، صف رندر، priority queue, worker pool, inline render
- اصلاحیه موج 1: رندر inline بیرون سقف worker حذف شد؛ صف اولویت پر یعنی رد صریح سقف رندر، نه اجرای بی‌سقف در گوروتین صدا‌زننده. سقف هم‌زمانی resvg همان workers پیکربندی‌شده با سقف کانفیگ است و timeout رندر جدا از مسیر قیمت می‌ماند.

### LAW-BASEPROG-CHART-05 — قیمت ثابت یعنی بدون رستر، بدون رویداد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر قیمت و ارز تصویر کش‌شده با قیمت فعلی یکی است فقط مهر زمانی تازه می‌شود؛ نه PNG تازه، نه آپلود، نه رویداد. رویداد `chart.image.updated.v1` فقط وقتی منتشر می‌شود که تصویر واقعاً عوض شده و قیمت، لینک و شناسه فایل جایگزین‌شده را حمل می‌کند؛ نبود publisher یا خطای marshal هرگز رندر را شکست نمی‌دهد.
- جای زندگی: `baseProg/internal/services/currency/chart/worker.go`، `baseProg/internal/services/currency/chart/events.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRender_UnchangedPriceSkipsRasterizing`، `TestRender_PublishesAnEventOnlyWhenTheImageActuallyChanged`، `TestRefreshAgent_UnchangedPricesCostNothing`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: بدون تغییر قیمت، رویداد به‌روزرسانی، restamp, image updated event
- اصلاحیه موج 1: رویداد chart.image.updated.v1 فقط برای variant پیش‌فرض منتشر می‌شود و variant کامل (currency و lang و default) و price_at و stale را حمل می‌کند؛ رندر عنوان سفارشی مشتری رویداد پیش‌فرض نمی‌سازد و عنوان سفارشی در رویداد و stats و لاگ نمی‌آید.

### LAW-BASEPROG-CHART-06 — تصویر روی CDN مشترک، نه ذخیره خودش؛ نام فایل یکتا
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: chart فایل را خودش نمی‌نویسد؛ از تابع تزریق‌شده `SaveFile/DeleteFile` به CDN می‌رسد (دومین ذخیره ساخته نمی‌شود). نام هر فایل timestamp نانوثانیه دارد تا URL جایگزین هرگز URL قبلی نباشد. نبود `SaveFile` یعنی هر رندر خطای صریح «CDN پیکربندی نشده» می‌دهد؛ نبود `DeleteFile` یعنی فایل‌های جایگزین جا می‌مانند.
- جای زندگی: `baseProg/internal/services/currency/chart/service.go`، `baseProg/internal/services/currency/chart/worker.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRender_MovedPriceReplacesAndDeletesTheOldFile`، `TestRender_RetainOnReplaceKeepsTheOldFile`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ذخیره مشترک، آپلود CDN، file saver, unique filename
- اصلاحیه موج 1 طبق پیشنهاد دادگاه و تا تصمیم مالک 4: فایل مجموعه داغ و variant پیش‌فرض مالک پلتفرم و فایل variant سفارشی مالک درخواست‌کننده credential است؛ حذف chart فقط فایل خودش با همان مالک را حذف می‌کند و سرو فایل سفارشی به مالک نسبت داده و در اجرا گیت می‌شود. leg آیکون (external_download) و گرم‌کردن (external_upload) سطل پلتفرم با report_id یکتا ثبت می‌شود.
- اصلاحیه دور 2 موج 1: leg آیکون و گرم‌کردن در شکست هم ثبت می‌شود (بایت رسیده آیکون نامعتبر و هر دو leg آپلود و دانلود پاسخ گرم‌کردن)؛ خطای ثبت ترافیک صریح لاگ می‌شود بدون secret و رفتار مشخص است: chart و آیکون و گرم‌کردن best-effort می‌مانند و خطای ثبت نتیجه chart را عوض نمی‌کند، ولی بی‌صدا گم نمی‌شود.

### LAW-BASEPROG-CHART-07 — مهلت حذف فایل جایگزین و بی‌کار و سقف صف حذف
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فایل جایگزین‌شده فوری حذف نمی‌شود؛ 5 دقیقه قابل دریافت می‌ماند (مصرف‌کننده/تلگرام لینک را دیر fetch می‌کند)، ورودی بی‌درخواست بعد از 10 دقیقه از کش می‌افتد و فایلش بازنشسته می‌شود، و صف حذف معلق سقف 2000 دارد که با عبور، قدیمی‌ترین‌ها زودتر حذف می‌شوند. `RetainOnReplace` حذف را کامل خاموش می‌کند.
- جای زندگی: `baseProg/internal/services/currency/chart/agent.go`، `baseProg/internal/services/currency/chart/worker.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRetire_ReplacedFileStaysFetchableDuringTheGracePeriod`، `TestSweepRetired_CapForcesTheOldestOut`، `TestSweepRetired_RetainOnReplaceQueuesNothing`، `TestEvictIdle_ReleasesColdEntriesAndTheirFiles`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: مهلت حذف، اخراج بی‌کار، grace period, idle eviction, pending deletes
- اصلاحیه موج 1: شکست حذف فایل chart با تلاش دوباره سقف‌دار صف می‌شود و یتیم همیشگی نمی‌سازد؛ invalidate حین رندر تصویر در حال ساخت را زنده نمی‌کند و فایلش بازنشسته می‌شود.

### LAW-BASEPROG-CHART-08 — مجموعه داغ بر اساس تقاضای اخیر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر `get` یک hit حساب می‌شود (نه هر رندر)؛ رتبه‌بندی با decay سه‌چهارم در هر دور تازه‌سازی، تقاضای اخیر را می‌سنجد نه مجموع از شروع پروسه. agent تازه‌ساز پرتقاضاترین‌ها را در پس‌زمینه رندر و منتظر پایان دسته می‌ماند؛ `HotSetSize<=0` یعنی گرم‌کردن خاموش و رندر فقط درخواستی.
- جای زندگی: `baseProg/internal/services/currency/chart/registry.go`، `baseProg/internal/services/currency/chart/agent.go`، `baseProg/internal/services/currency/chart/service.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestHotSet_RanksByRequestCount`، `TestDecay_MakesPopularityMeanRecentDemand`، `TestRefreshAgent_RerendersTheHotSetWithNewPrices`، `TestAgents_DisabledWhenHotSetIsZero`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: مجموعه داغ، محبوبیت، hot set, decay, refresher agent

### LAW-BASEPROG-CHART-09 — رندر SVG به PNG با resvg، بدون جا ماندن فایل، متن escape‌شده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کارت اول SVG ساخته و با باینری خارجی resvg (مسیر پیکربندی‌شده، با timeout رندر) به PNG تبدیل می‌شود؛ فایل‌های موقت SVG/PNG همیشه حذف می‌شوند و خروجی خالی خطاست. همه متن‌های برچسب/قیمت/برند از XML escape می‌گذرند. نمودار بدون تاریخچه کافی هم رندر می‌شود (قیمت بدون خط) و سری تخت تقسیم بر صفر نمی‌کند. درصد تغییر همیشه مبنای یک روز اخیر از تاریخچه است، نه تیک قبلی و نه هفته.
- جای زندگی: `baseProg/internal/services/currency/chart/render.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRenderPNG_RealRasterizer`، `TestRenderPNG_LeavesNothingOnDisk`، `TestRenderPNG_EmptyOutputIsAnError`، `TestBuildSVG_IsWellFormedAndEscapesLabels`، `TestBuildSVG_NoHistoryStillRenders`، `TestPlot_FlatSeriesDoesNotDivideByZero`، `TestChangePercent_IsAlwaysTheSamePeriod`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: رندر، رستر، resvg, svg to png, escape, change percent

### LAW-BASEPROG-CHART-10 — آیکون best-effort، یک بار fetch، سقف 256KB، داخل SVG
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: آیکون نماد از جدول YAML مسیر پیکربندی‌شده خوانده، یک بار fetch و به‌صورت data URI داخل SVG جاسازی می‌شود (resvg شبکه نمی‌رود) و برای همیشه کش می‌شود؛ شکست هم به‌خاطر سپرده می‌شود و دوباره تلاش نمی‌شود. نبود/خرابی جدول یا آیکون هرگز رندر را شکست نمی‌دهد، فقط کارت بی‌آیکون می‌شود. سقف آیکون 256KB و نوعش از هدر image/* یا sniff بایت (شامل SVG دستی) است.
- جای زندگی: `baseProg/internal/services/currency/chart/icons.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestIconStore_FetchesOnceAndCaches`، `TestIconStore_EveryFailureIsJustNoIcon`، `TestIconStore_RemembersFailures`، `TestIconStore_MissingOrMalformedTableIsNotFatal`، `TestIconStore_SniffsSVGServedWithoutAType`، `TestIconStore_ConcurrentLookupsAreSafe`، `TestIconTable_CoversTheSymbolsThatMatter`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: P2-16 کد مشترک تکراری در این موج بسته می‌شود: کلاینت تلگرام و وقت تهران و قالب عدد و نوع سیم در package مشترک platform است و نسخه موازی در chart و telegram و currency نمی‌ماند. P2-17 مجوز و provenance آیکون و فونت و resvg در سند provenance ثبت می‌شود و هر دسته بی‌سند مجوز باز صریح مالک می‌ماند و مجاز فرض نمی‌شود. کلیدواژه موج 2: کد مشترک تلگرام وقت تهران قالب عدد provenance | wave2 shared telegram client tehran time number format provenance licence
- کلیدواژه: آیکون نماد، جاسازی، icon store, data uri, best effort
- اصلاحیه موج 1: fetch آیکون فقط از safehttp مشترک است (redirect به مقصد خصوصی رد) و جدول آیکون فقط https؛ نوع محتوا allowlist صریح image/png و jpeg و gif و webp و svg+xml است و href در SVG escape می‌شود؛ شکست آیکون TTL دارد و دوباره تلاش محدود می‌شود و کش آیکون سقف‌دار است. مجوز و provenance آیکون و فونت و resvg تصمیم و سند مالک/عملیات است و از کد اثبات نمی‌شود.
- اصلاحیه دور 2 موج 1: P2-17 باز صریح می‌ماند؛ مجوز و provenance آیکون و فونت و resvg هنوز سند عملیات مالک می‌خواهد و تا آن سند، موجود یا مجاز فرض نمی‌شود.

### LAW-BASEPROG-CHART-11 — گرم‌کردن پیش‌نمایش تلگرام قبل از تحویل، best-effort
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر تصویر تازه قبل از آماده اعلام شدن با `sendPhoto` به‌صورت URL (نه بایت) به یک چت آرشیو فرستاده می‌شود تا تلگرام خودش از CDN fetch و پیش‌نمایش را کش کند؛ شکست گرم‌کردن فقط لاگ می‌شود و هرگز به صدا‌زننده نمی‌رسد. نبود توکن/چت یعنی گرم‌کردن خاموش. توکن بات گرم‌کردن هرگز در خطای برگشتی نمی‌آید.
- جای زندگی: `baseProg/internal/services/currency/chart/warm.go`، `baseProg/internal/services/currency/chart/worker.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestWarmer_PostsTheImageURLToTheArchiveChat`، `TestWarmer_UnconfiguredIsOff`، `TestWarmer_FailuresNeverReachTheCaller`، `TestService_WarmsEveryNewImageExactlyOnce`، `TestWarmer_TokenIsNeverInAnError`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: گرم‌کردن پیش‌نمایش، چت آرشیو، telegram preview warm, sendPhoto
- اصلاحیه موج 1: گرم‌کردن فقط variant پیش‌فرض، با مهلت جدا و کوتاه، سقف پاسخ و سقف نرخ است و رندر را تا timeout خودش نگه نمی‌دارد؛ base URL گرم‌کردن https است جز استثنای صریح شبکه داخلی تک‌برچسب یا loopback ثبت‌شده در رجیستری اتصال.
- اصلاحیه دور 2 موج 1: توکن گرم‌کننده در همه خطاهای chart ماسک است، از جمله خطای ساخت درخواست و خطای شبکه و description؛ متن خام خطای حاوی URL توکن‌دار هرگز برنمی‌گردد و لاگ نمی‌شود.

### LAW-BASEPROG-CHART-12 — سطح عملیاتی داخلی و تاریخ/عدد بومی کارت
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس chart و تصویرهای نمودار آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `stats` و `invalidate` endpoint داخلی‌اند (Internal) و نباید پشت کلید مشتری باشند؛ invalidate همه variantهای نماد را می‌اندازد و idempotent است. کارت فارسی مهر جلالی به وقت تهران با رقم انگلیسی (123) دارد و کارت غیرفارسی ISO/UTC؛ جهت متن از خود برچسب تشخیص داده می‌شود ولی محور زمان نمودار هرگز آینه نمی‌شود. زمان دیواری بدون منطقه از currency حدس زده نمی‌شود و صفر می‌ماند.
- جای زندگی: `baseProg/internal/services/currency/chart/service.go`، `baseProg/internal/services/currency/chart/time.go`، `baseProg/internal/services/currency/chart/render.go`، `baseProg/internal/services/currency/chart/prices.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestStats_ReportsTheCacheMostRequestedFirst`، `TestInvalidate_DropsTheCacheAndTheFile`، `TestForgetDropsEveryVariant`، `TestToJalali`، `TestFormatStamp_FollowsTheLabelsLanguage`، `TestBuildSVG_MirrorsForRTL`، `TestParseQuoteTime`، `TestFeed_WallClockUpdatedAtDoesNotFailTheLookup`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: آمار داخلی، باطل‌کردن، تاریخ جلالی، stats, invalidate, jalali, rtl

## بخش TELEGRAM
- اصلاحیه موج 1: stats عنوان سفارشی و خطای خام حاوی آن را نشان نمی‌دهد؛ کانفیگ chart سقف بالا دارد و مقدار غول‌پیکر شروع را با خطای صریح رد می‌کند؛ ابعاد پاسخ از PNG واقعی خوانده می‌شود نه ادعای کانفیگ؛ خوراک قیمت اعتبارسنجی و سقف برچسب و کندل دارد و رویداد خراب کش را مسموم نمی‌کند.
- ثبت صریح دور 2 موج 1: P2-16 کد مشترک تکراری بین بخش‌ها (ارسال تلگرام و وقت تهران و قالب عدد) باز است و به چرخه بعد می‌رود، چون یکپارچه‌سازی آن در این دور currency و نیل APPROVEشده و بقیه بخش‌ها را به خطر رگرسیون می‌اندازد؛ در این دور هیچ نسخه موازی تازه‌ای ساخته نشد و تکراری موجود مجاز فرض نمی‌شود.

### LAW-BASEPROG-TELEGRAM-02 — نوتیفایر قیمت تک‌چت، بدون API خودش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس هیچ endpoint HTTP/NATS ندارد و چیزی به مصرف‌کننده نمی‌دهد؛ فقط agent آن روی `currency.symbol.price_changed.v1` گوش می‌دهد و برای نمادهای پیکربندی‌شده به یک چت ثابت پیام می‌فرستد. قیمت، برچسب، جهت و بازه روزانه آماده از رویداد می‌آید و این پکیج تبدیل واحد یا نرخ‌گیری نمی‌کند و پکیج currency را import نمی‌کند.
- جای زندگی: `baseProg/internal/services/telegram/model.go`، `baseProg/internal/services/telegram/service.go`، `baseProg/internal/services/telegram/agent.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestNewEnabledWithTokenChatIDAndSubscribe` (Endpoints nil)، `TestAgentSubscribesToSymbolPriceChangedOnce`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نوتیفایر قیمت، بدون endpoint، price notifier, fixed chat

### LAW-BASEPROG-TELEGRAM-03 — خاموشی بی‌خطا در نبود پیکربندی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: نبود توکن/چت، نبود NATS یا نبود نماد یعنی سرویس بدون agent و فقط با یک لاگ خاموش است، نه خطای راه‌اندازی. نمادهای زیر نظر trim و lowercase می‌شوند.
- جای زندگی: `baseProg/internal/services/telegram/service.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestNewDisabledWithoutTokenOrChatID`، `TestNewDisabledWithoutSubscribe`، `TestNewDisabledWithoutSymbols`، `TestNewWatchesConfiguredSymbolsCaseInsensitively`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خاموش در نبود تنظیم، disabled when unconfigured, symbols
- اصلاحیه موج 1: کانفیگ نیمه‌درست fail-closed است: enabled با توکن یا چت یا نماد غیرخالی ناقص یعنی خاموش با لاگ صریح و هیچ baseURL بی‌توکن ساخته نمی‌شود؛ نماد خالی مجموعه نمی‌سازد.

### LAW-BASEPROG-TELEGRAM-04 — فقط نماد زیر نظر، رویداد خراب اشتراک را نمی‌کشد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: رویداد نماد خارج از مجموعه بی‌صدا رد می‌شود؛ JSON خراب فقط لاگ می‌شود و اشتراک برای رویدادهای بعدی زنده می‌ماند؛ خطای ارسال هم فقط لاگ می‌شود.
- جای زندگی: `baseProg/internal/services/telegram/agent.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestAgentSendsOnlyForWatchedSymbols`، `TestAgentMalformedEventDoesNotPanicOrBreakFutureEvents`، `TestAgentRunErrorsWithoutSubscribe`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پالایش نماد، رویداد خراب، watched symbols, malformed event

### LAW-BASEPROG-TELEGRAM-05 — ارسال فقط sendMessage با توکن در URL و پاسخ محدود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تنها عملیات تلگرام POST به `<apiBase>/bot<token>/sendMessage` با chat_id و متن HTML است؛ بدنه پاسخ حداکثر 1MB خوانده می‌شود، پاسخ غیرJSON خطاست و خطای API با description تلگرام برگردانده می‌شود. توکن روی دیسک/دیتابیس/NATS ذخیره نمی‌شود و به هیچ مصرف‌کننده‌ای داده نمی‌شود.
- جای زندگی: `baseProg/internal/services/telegram/bot.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestSendMessagePostsChatIDAndTextToSendMessageEndpoint`، `TestSendMessagePropagatesTelegramAPIError`، `TestSendMessageMalformedResponseIsAnError`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ارسال پیام بات، توکن در URL، sendMessage, bot token
- اصلاحیه موج 1: توکن بات هرگز در خطا و لاگ نمی‌آید، از جمله خطای ساخت درخواست و خطای شبکه و description؛ base URL فقط https است جز استثنای صریح شبکه داخلی تک‌برچسب یا loopback. چرخش توکنی که ممکن است در لاگ واقعی نشسته باشد عملیات مالک است.

### LAW-BASEPROG-TELEGRAM-06 — قالب پیام: برچسب و واحد و بازه روزانه و وقت تهران
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پیام جهت (📈/📉)، برچسب رویداد، قیمت با جداکننده هزارگان و واحد فارسی (IRR=ریال، IRT=تومان، USD=دلار آمریکا؛ هرگز جای هم به کار نمی‌روند)، بازه روزانه فقط اگر در رویداد هست و زمان رخداد به وقت تهران را نشان می‌دهد؛ زمان غایب حذف می‌شود نه حدس زده. مبنای زمان `occurred_at` است نه قدیمی‌ترین منبع.
- جای زندگی: `baseProg/internal/services/telegram/model.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFormatMessageIncludesLabelPriceUnitAndTimestamp`، `TestFormatMessageOmitsMissingTimestamp`، `TestFormatMessageIncludesDailyRangeWhenPresent`، `TestFormatMessageOmitsDailyRangeWhenAbsent`، `TestFormatMessageShowsDownArrowForADecrease`، `TestCurrencyLabel`، `TestFormatThousandsIntegersAndFractions`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: قالب پیام، تومان و ریال، وقت تهران، message format, toman, rial
- اصلاحیه موج 1: برچسب و واحد در پیام HTML escape می‌شود، نماد رویداد normalize می‌شود، قیمت نامعتبر و جهت نامعلوم و بازه روزانه یک‌طرفه یا وارونه رد می‌شود و ارسال سقف نرخ و retry محدود برای 429 و خطای گذرا دارد.

### LAW-BASEPROG-TELEGRAM-07 — اشتراک ماندگار رویدادی، نه poll
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تحویل push از NATS است؛ `Interval` فقط تأخیر اتصال دوباره بعد از افت اشتراک است و Run تا لغو context بلاک می‌ماند.
- جای زندگی: `baseProg/internal/services/telegram/agent.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestAgentSubscribesToSymbolPriceChangedOnce`.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اشتراک رویداد، اتصال دوباره، subscription, reconnect delay

### LAW-BASEPROG-TELEGRAM-08 — بدون ذخیره‌سازی و بدون وضعیت بین رویدادها
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس هیچ Redis/Mongo/دیسک و هیچ حافظه deduplication ندارد؛ هر رویداد واجد شرایط یک پیام تازه است و تکرارزدایی قیمت کار currency بالادست فرض شده است.
- جای زندگی: `baseProg/internal/services/telegram/service.go`، `baseProg/internal/services/telegram/agent.go`
- چرا و منبع: برگه منشی C؛ حکم نهایی در C و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (نبود رفتار تست‌پذیر در این پکیج).
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: ارسال تلگرام از کلاینت مشترک platform می‌گذرد و تکرارزدایی و retry و سقف نرخ در همان کلاینت است و توکن در خطا و لاگ نمی‌آید (C-P2-16). کلیدواژه موج 2: کلاینت مشترک تلگرام تکرارزدایی | wave2 shared telegram client dedup retry
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (checkpoint 92 نقص C-1): Redact کلاینت مشترک همه فرم‌های توکن را می‌پوشاند: raw و PathEscape و QueryEscape و percent-encoding کامل با حروف بزرگ و کوچک و ترکیب آن‌ها (%3a و %2d و %5f و %2b و %2f و مانند آن). کلیدواژه موج 2: redact percent حروف کوچک توکن | wave2 round2 redact lowercase percent token
- کلیدواژه: بدون ذخیره، بدون تکرارزدایی، stateless, no storage, no dedup، redact توکن percent | redact lowercase percent token

## بخش NEWS
- اصلاحیه موج 1: تکرارزدایی رویداد با event_id در حافظه سقف‌دار و TTLدار انجام می‌شود و رویداد تکراری پیام دوم نمی‌سازد؛ این حافظه وضعیت حساب و اجاره نیست.

### LAW-BASEPROG-NEWS-01 — کشف فقط در پس‌زمینه، خواندن فقط محلی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: endpointها فقط از Mongo محلی می‌خوانند و هیچ درخواست خارجی وسط درخواست کاربر نمی‌رود؛ کشف و استخراج کار agent پس‌زمینه است. 3 endpoint: latest و item و search.
- جای زندگی: `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestSearchUsesLocalCacheWithoutStoreOrProvider
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خبر، آرشیو محلی | news, local archive, background discovery

### LAW-BASEPROG-NEWS-02 — انتخاب منبع و بازگشت به Hacker News
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر تنها provider انتخابی hackernews باشد، یا کاتالوگ فید خوانده نشود، یا هیچ provider فعالی نماند، بی‌صدا (فقط log) به Hacker News برمی‌گردد و در آن حالت عکس ذخیره نمی‌شود. hackernews کنار providerهای دیگر نادیده گرفته می‌شود.
- جای زندگی: `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: منبع خبر، بازگشت | provider selection, Hacker News fallback

### LAW-BASEPROG-NEWS-03 — فید فقط با enabled و انتخاب provider
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فید وقتی ساخته می‌شود که هم `enabled` باشد هم نوعش در فهرست providerهای انتخابی باشد؛ نوع‌های شناخته‌شده: google و rss و gdelt و guardian و newsapi و eventregistry؛ نوع ناشناخته بی‌صدا رد می‌شود.
- جای زندگی: `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فید، فعال‌سازی | feed catalog, enabled provider

### LAW-BASEPROG-NEWS-04 — provider مجوزدار بدون کلید رد می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: guardian و newsapi و eventregistry کلید را از متغیر محیطیِ نام‌برده در پیکربندی می‌گیرند؛ کلید خالی یعنی آن فید با log رد می‌شود، نه خطای شروع. کلید به‌صورت پارامتر query به URL اضافه می‌شود.
- جای زندگی: `baseProg/internal/services/news/service.go`، `baseProg/internal/services/news/licensed_api.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید مجوزدار | licensed provider, provider key env

### LAW-BASEPROG-NEWS-05 — سقف هر فید و شکل candidate
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر provider حداکثر `MaxItemsPerFeed` و در نبودش 100 candidate می‌دهد؛ candidate بدون عنوان یا بدون URL رد می‌شود (guardian این چک را ندارد و بعدتر در پردازش رد می‌شود). کشور/زبان/ناشر/مجوز از فید می‌آید، مگر GDELT و eventregistry که در نبود مقدار فید از خود پاسخ می‌گیرند.
- جای زندگی: `baseProg/internal/services/news/rss.go`، `baseProg/internal/services/news/gdelt.go`، `baseProg/internal/services/news/licensed_api.go`، `baseProg/internal/services/news/discovery.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestRSSProviderParsesRSSAndMetadata، TestGDELTProviderParsesMetadata
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سقف فید، نامزد خبر | per-feed limit, candidate

### LAW-BASEPROG-NEWS-06 — Google News همان RSS است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: provider گوگل فقط پوسته‌ای روی rssProvider است و نامش `google:<feed-id>` می‌شود؛ رمزگشایی لینک گوگل در این بخش نیست و به redirect در استخراج تکیه دارد. RSS و Atom و RDF هر سه پارس می‌شوند و خلاصه از markup پاک می‌شود.
- جای زندگی: `baseProg/internal/services/news/google_news.go`، `baseProg/internal/services/news/rss.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestRSSProviderParsesRDFTopLevelItems
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: گوگل نیوز، خوراک | Google News, RSS, Atom

### LAW-BASEPROG-NEWS-07 — هویت مقاله از URL نرمال‌شده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: شناسه مقاله SHA-256 روی URL نرمال‌شده است: fragment حذف، host کوچک، پارامترهای utm و gclid و fbclid حذف. اگر canonical پیدا شود هویت از canonical است، وگرنه از URL کشف. تکراری‌ها در یک چرخه یکی می‌شوند و نسخه extracted بر metadata_only ترجیح دارد.
- جای زندگی: `baseProg/internal/services/news/discovery.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestCatalogFetcherDeduplicatesNormalizedURLs
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شناسه مقاله، تکراری | article identity, canonical URL, dedupe

### LAW-BASEPROG-NEWS-08 — شکست جزئی provider چرخه را نمی‌کشد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: خطای یک provider فقط وقتی کل چرخه را خطا می‌کند که هیچ candidateای نمانده باشد؛ خطای جزئی نه log می‌شود نه در پاسخ می‌آید. پردازش candidateها هم‌زمان با سقف concurrency (پیش‌فرض 8) است.
- جای زندگی: `baseProg/internal/services/news/discovery.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestCatalogFetcherFailsWhenEveryProviderFails
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شکست جزئی | partial provider failure

### LAW-BASEPROG-NEWS-09 — استخراج متن کامل با robots و ادب میزبان
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): dedupe winner is chosen by licence strength first (licensed_account_terms with grant, then publisher_policy with grant, then metadata, then discovery), then by content presence, and only then deterministically by feed name; an alphabetical discovery feed never beats a licensed feed for the same URL. The 2000-candidate cap applies after sorting by published date and dedupe, never before. The robots cache cap of 256 origins applies to failed entries exactly as to successful ones. کلیدواژه: dedupe مجوزدار robots سقف | dedupe licensed winner robots cache cap candidate cap
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): robots fetch failures are cached per origin for a short bounded TTL so one failing origin is not re-fetched for every article; the crawler contact address is an owner decision and example.invalid is never claimed as a real contact. کلیدواژه موج 2: کش خطای robots تماس خزنده | wave2 robots error cache crawler contact
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: قبل از گرفتن صفحه: Resolve، بعد robots.txt همان origin (کش 24 ساعته، حداکثر 256 origin؛ 404 و 410 یعنی مجاز، هر خطای دیگر یعنی ممنوع)، بعد تأخیر per-host و فقط 1 درخواست هم‌زمان برای هر host. وضعیت‌ها: metadata_only و extracted و robots_denied و unsupported و failed و paywalled.
- جای زندگی: `baseProg/internal/services/news/extractor.go`، `baseProg/internal/services/news/article.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestExtractorRespectsRobotsAndSanitizesHTML، TestExtractorAllowsMissingRobotsFile
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: استخراج متن، ربات | full text extraction, robots.txt, host delay

### LAW-BASEPROG-NEWS-10 — آستانه متن و دیوار پرداخت
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فقط text/html و xhtml پذیرفته می‌شود؛ ریشه محتوا اولین article وگرنه main وگرنه body است؛ متن کمتر از 20 کلمه unsupported است؛ 4 نشانه متنی دیوار پرداخت (3 انگلیسی و 1 فارسی) وضعیت paywalled می‌دهد و متن ذخیره نمی‌شود؛ خلاصه خالی از 320 نویسه اول متن ساخته می‌شود.
- جای زندگی: `baseProg/internal/services/news/extractor.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestExtractorDetectsPaywall
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: دیوار پرداخت، خلاصه | paywall, content root, summary

### LAW-BASEPROG-NEWS-11 — HTML ذخیره‌شده allowlist است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: content_html فقط از تگ‌های مجاز ساخته می‌شود؛ script و style و form و iframe و object و embed کامل حذف می‌شوند؛ تنها attributeها href با rel نوفالو و src و alt عکس‌اند و فقط http و https قبول است؛ متن escape می‌شود.
- جای زندگی: `baseProg/internal/services/news/extractor.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestExtractorRespectsRobotsAndSanitizesHTML
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پاک‌سازی HTML | sanitized HTML, allowlist

### LAW-BASEPROG-NEWS-12 — همه گرفتن‌های خارجی از safehttp مشترک
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فید، صفحه، robots و عکس همه از کلاینت مشترک `platform/safehttp` می‌گذرند (alias در این بخش)؛ سقف سند از همان‌جا و سقف عکس 10 مگابایت است. تست‌های این بخش رد کردن file و userinfo و پورت غیراستاندارد و IP خصوصی و redirect به خصوصی و سقف بدنه و نشت نکردن query در خطا را ثابت می‌کنند؛ خود پیاده‌سازی SSRF بیرون بخش D است. استثنا: Hacker News با http.Client ساده می‌گیرد.
- جای زندگی: `baseProg/internal/services/news/safehttp.go`، `baseProg/internal/services/news/hackernews.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنا: Hacker News با http.Client ساده می‌گیرد.
- تست و مدرک: TestSafeHTTPRejectsUnsafeURLs، TestSafeHTTPRedirectRevalidatesDestination، TestSafeHTTPBodyLimitAndSuccess، TestSafeRequestErrorDoesNotLeakQuerySecrets
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: SSRF، گرفتن امن | safehttp, SSRF protection

### LAW-BASEPROG-NEWS-13 — عکس فقط og:image و فقط برای extracted
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: عکس فقط وقتی دانلود و در GridFS (`news_media`) ذخیره می‌شود که مقاله extracted باشد و og:image داشته باشد؛ شکست عکس مقاله را نمی‌کشد، فقط عکس خالی می‌شود. نوع اعلامی و نوع تشخیص‌داده‌شده هر دو باید jpeg یا png یا webp باشند.
- جای زندگی: `baseProg/internal/services/news/discovery.go`، `baseProg/internal/services/news/extractor.go`، `baseProg/internal/services/news/media.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaRejectsNonImageBeforeStorage
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: عکس خبر | og:image, GridFS media

### LAW-BASEPROG-NEWS-14 — عکس با هش محتوا یکی می‌شود و کوچک می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کلید عکس SHA-256 بایت‌های دانلودشده است و همان عکس دوباره ذخیره نمی‌شود؛ استفاده دوباره تاریخ آپلود را تازه می‌کند. کوچک‌سازی: ضلع بلند حداکثر 1280 (پیش‌فرض)، کیفیت jpeg پیش‌فرض 80، شفافیت واقعی png می‌ماند، اگر نتیجه کوچک‌تر نشود اصل می‌ماند، تصویر بالای 40 مگاپیکسل قبل از decode رد می‌شود و تصویر decodeناشدنی همان‌طور که آمده ذخیره می‌شود.
- جای زندگی: `baseProg/internal/services/news/media.go`، `baseProg/internal/services/news/media_resize.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaGridFSDeduplicatesByDigest، TestMediaSaveShrinksAndRefreshesReusedFile، TestOptimizeDownscalesBigJPEG، TestOptimizeRefusesDecompressionBomb، TestOptimizeStoresUndecodableAsReceived
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کوچک‌سازی عکس، تکراری | image resize, dedupe by digest

### LAW-BASEPROG-NEWS-15 — نگهداری عکس روزانه و جدا از متن
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the media lock is never held across the image download: download and shrink happen outside the lock, and only the existing-check, upload-date touch and GridFS write run under the shared Save/retention lock with uploadDate rechecked under it, so one slow download never serializes every Save and retention. A news provider configuration that selects no usable provider is degraded loudly with unavailable endpoints and no agent; it never silently falls back to Hacker News (Hacker News runs only when explicitly selected). کلیدواژه: قفل رسانه دانلود خبر degraded | media lock download news degraded no silent fallback
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): media retention deletion and a concurrent Save of the same image have a deterministic winner; a saved image is never deleted under a live article reference and retention never resurrects a deleted image. کلیدواژه موج 2: مسابقه حذف نگهداری عکس ذخیره همزمان | wave2 media retention save race deterministic winner
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اگر روزهای نگهداری مثبت باشد، agent روزانه (با نگهبان restart در Redis: حداقل فاصله 20 ساعت، سقف اجرا 2 ساعت) عکس‌های قدیمی‌تر را دسته‌ای 500تایی حذف می‌کند؛ اول ارجاع مقاله‌ها پاک می‌شود بعد فایل، و متن مقاله می‌ماند. صفر یعنی خاموش. برای خود مقاله‌ها هیچ انقضایی در این بخش نیست.
- جای زندگی: `baseProg/internal/services/news/media_retention.go`، `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestRetentionDeletesOldImagesInBatchesAndClearsArticles، TestRetentionDisabledAtZeroDays
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نگهداری عکس و مقاله، انقضا، TTL مقاله، رکورد بهینه خبر | media retention, article retention, article TTL, optimized news record, expiry

- اصلاحیه 2027-01-01 (موج 1 خبر، فقط commit محلی و بدون push): نگهداری سقف‌دار مقاله هم اجباری شد: ArticleRetentionDays پیش‌فرض 90 روز (NEWS_ARTICLE_RETENTION_DAYS) و رسانه پیش‌فرض 30 روز و روی سرور 7 روز؛ مقاله کهنه‌تر از سقف بر اساس discovered_at در دسته‌های سقف‌دار حذف می‌شود و 0 یا منفی به پیش‌فرض برمی‌گردد تا رشد بی‌سقف ممکن نباشد. نوشتن مقاله و رسانه هر دو پیش از نوشتن نگهبان diskcap و سقف 2000000000 بایت LAW-BASEPROG-DISK-01 را چک می‌کنند. رکورد بهینه است: فقط یک نسخه content_text ذخیره می‌شود و content_html در BSON نیست و اندازه رکورد قبل و بعد با تست عددی سنجیده می‌شود.
### LAW-BASEPROG-NEWS-16 — ذخیره اتمیک و تشخیص تغییر
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): outbox event relay dead-letter: each separate sync Enqueue is a separate event with a fresh unique event_id even when the payload is identical to an already-sent event (a deletion-only sync publishing {} twice publishes twice); only a still-pending identical event is reused so a retry never duplicates a pending event and never suppresses a new one. EnsureIndexes is called in the service wiring for every outbox (relay index, pending-payload unique partial index, expires_at TTL index); sent and dead documents are capped by the 30-day expires_at TTL and never accumulate unbounded. Relay never stops at the first poison event: a non-JSON payload or a failed publish records the attempt with backoff, relay continues with the next due healthy event, and after the attempt cap (20) the event becomes dead-letter, is kept (never deleted by relay), and is skipped by later relays. A relay failure at cycle start never blocks the agent fetch cycle: the agent logs it and fetches fresh data; only an unacked Enqueue of the new event keeps the cursor back. کلیدواژه: outbox رویداد outbox رویداد تکراری حذف‌تنها relay مسموم dead-letter ایندکس TTL | outbox event durable outbox event duplicate payload deletion-only poison relay dead letter indexes ttl cursor
- اصلاحیه موج 2 دادگاه بخش D و E و F در 2027-01-01 (Rule): every catalog agent writes its change event to a durable Mongo outbox with a unique event_id before the cursor advances; publish returns an error (ack) and only an acked event is marked sent; pending events relay again on the next cycle and after restart with attempts and backoff recorded; a failed publish never advances the cursor and never loses the event silently. Identity, quota and traffic come from the credential layer and report_id stays unique; provider keys never reach consumers. Residual crash window between the record write and the outbox enqueue on a standalone Mongo without transactions stays explicit and is not claimed closed. کلیدواژه موج 2: outbox ماندگار رویداد ack cursor | wave2 durable outbox event ack cursor relay
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: upsert با FindOneAndReplace اتمیک است و فقط جدید/تغییرکرده برگردانده می‌شود؛ مقایسه روی کل Article است. ایندکس‌ها: متن روی title و publisher و summary و content_text با زبان none، published_at نزولی، language و country با تاریخ، و canonical_url یکتا وقتی خالی نیست.
- جای زندگی: `baseProg/internal/services/news/store.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestUpsertAll
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ذخیره، تشخیص تغییر، outbox رویداد، outbox رویداد تکراری، حذف‌تنها، relay مسموم، dead-letter | atomic upsert, change detection, indexes, durable outbox event, duplicate payload event, poison relay, dead letter

### LAW-BASEPROG-NEWS-17 — فیلتر زبان و کشور و ناشر و وضعیت و تاریخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: latest و search فیلتر دقیق و حساس به بزرگی حروف روی language و country و publisher می‌گیرند؛ search علاوه بر آن q متنی و status و from و to و has_content و skip دارد. limit منفی خطای 400 است، بالای 200 بریده می‌شود و پیش‌فرض 100 است؛ skip سقف ندارد. پاسخ‌ها summary هستند و content_text و content_html در projection حذف می‌شوند؛ متن کامل فقط در item است.
- جای زندگی: `baseProg/internal/services/news/service.go`، `baseProg/internal/services/news/store.go`، `baseProg/internal/services/news/article.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestSearchFiltersAndReturnsSummaries، TestArticleSummaryDoesNotExposeFullContent، TestItemReturnsFullContent، TestSearchRejectsNegativePagination
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فیلتر زبان کشور ناشر | language country publisher filter, summary vs full

### LAW-BASEPROG-NEWS-18 — کش خواندن 10 ثانیه‌ای
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پاسخ latest و search در Redis با TTL برابر 10 ثانیه کش می‌شود و کلید همه فیلترها را دارد (کلید قدیمی بدون فیلتر جدا می‌ماند)؛ Redis نبودن یعنی خواندن مستقیم از Mongo. بعد از upsert هیچ ابطال کشی نیست.
- جای زندگی: `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLatestUsesCache، TestLatestPopulatesCacheOnMiss، TestLatestNilCacheStillWorks، TestSearchCacheKeyIncludesEveryFilter، TestLatestCacheKeySeparatesFilters
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش خبر | Redis cache TTL

### LAW-BASEPROG-NEWS-19 — رویداد فقط summary تغییرکرده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: بعد از هر چرخه موفق، فقط مقاله‌های جدید/تغییرکرده به‌صورت map از ArticleSummary روی `events.news.updated` منتشر می‌شوند؛ متن و HTML کامل در رویداد نیست و Publisher خالی یعنی بدون رویداد. سقف زمانی چرخه پیش‌فرض 30 ثانیه است.
- جای زندگی: `baseProg/internal/services/news/agent.go`، `baseProg/internal/services/news/article.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestAgentEventExcludesFullContent
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: رویداد خبر، بازنشر | events.news.updated, summary event

### LAW-BASEPROG-NEWS-20 — Hacker News فقط metadata
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مسیر Hacker News حداکثر 30 خبر برتر می‌گیرد، بدون عنوان و dead را رد می‌کند، برای پست متنی لینک بحث HN می‌گذارد، زبان را en و وضعیت را metadata_only ثابت می‌گذارد و شناسه‌اش عددی خود HN است، نه هش URL.
- جای زندگی: `baseProg/internal/services/news/hackernews.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestFetchAll، TestFetchAllRespectsLimit
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: هکر نیوز | Hacker News metadata only

### LAW-BASEPROG-NEWS-21 — خطای استخراج به مشتری نمی‌رسد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و آرشیو و عرضه خبر آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `extraction_error` در Mongo ذخیره می‌شود ولی با `json:"-"` از پاسخ حذف است و حداکثر 300 بایت بریده می‌شود؛ مشتری فقط extraction_status را می‌بیند.
- جای زندگی: `baseProg/internal/services/news/article.go`، `baseProg/internal/services/news/extractor.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خطای استخراج | extraction error hidden

## بخش TRANSLATION

### LAW-BASEPROG-TRANSLATION-01 — یک provider در هر استقرار، پیش‌فرض LibreTranslate
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فقط یک adapter فعال است: libretranslate (پیش‌فرض و خالی) یا google یا deepl؛ نام ناشناخته با log به libretranslate برمی‌گردد و شروع را نمی‌کشد. 3 endpoint: translate و detect و languages؛ هیچ agent پس‌زمینه‌ای نیست.
- جای زندگی: `baseProg/internal/services/translation/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ارائه‌دهنده ترجمه | single provider, default libretranslate

### LAW-BASEPROG-TRANSLATION-02 — بدون تنظیم صریح، fail-closed
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: LibreTranslate هیچ URL پیش‌فرضی ندارد و بدون endpoint تنظیم‌شده هر 3 عمل خطای «provider تنظیم نشده» می‌دهند؛ google و deepl بدون کلید محیطی همین‌طور. متن به هیچ instance عمومی پیش‌فرضی نمی‌رود.
- جای زندگی: `baseProg/internal/services/translation/libretranslate.go`، `baseProg/internal/services/translation/google.go`، `baseProg/internal/services/translation/deepl.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLibreTranslateClientNotConfigured، TestGoogleTranslateClientNotConfigured، TestDeepLClientNotConfigured، TestNoLeakageWhenProviderNotConfigured
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تنظیم نشده، بسته | fail closed, no default endpoint

### LAW-BASEPROG-TRANSLATION-03 — هیچ ذخیره پیش‌فرض و هیچ رویداد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس Mongo ندارد، چیزی persist نمی‌کند، Publisher دارد ولی عمداً هرگز صدا زده نمی‌شود و هیچ رویدادی منتشر نمی‌شود؛ کلیدهای provider فقط از env خوانده می‌شوند، نه از لایه پیکربندی.
- جای زندگی: `baseProg/internal/services/translation/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestConfigNeverPublishesEvents
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نبود ذخیره، رویداد | no persistence, no events

### LAW-BASEPROG-TRANSLATION-04 — متن و کلید در log و خطا و رویداد ممنوع
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر خطای ساخته‌شده در پکیج فقط نام provider و کد وضعیت و اندازه/تعداد دارد؛ بدنه پاسخ provider، متن درخواست و URL درخواست (که در google کلید دارد) دور انداخته می‌شود. شناسه درخواست 16 بایت تصادفی است و از متن مشتق نمی‌شود.
- جای زندگی: `baseProg/internal/services/translation/translator.go`، `baseProg/internal/services/translation/model.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestNoLeakageOnProviderFailure، TestNoLeakageOnProviderSuccess، TestProviderHTTPClientErrorNeverContainsResponseBody، TestProviderHTTPClientErrorNeverContainsRequestURL، TestProviderHTTPClientMalformedJSONIsRedacted، TestLibreTranslateClientErrorRedaction، TestNewRequestIDIsRandomAndNotDerivedFromInput
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: حریم خصوصی، نشت | privacy, redacted errors, request id

### LAW-BASEPROG-TRANSLATION-05 — کش متن فقط با override صریح
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): shared flex types, the error-returning Publisher contract and provider-set parsing live once in platform/svcx; services alias them and keep no parallel copy (D2-P2-14 and E2-P2-14). کلیدواژه موج 2: کد مشترک flex publisher provider set | wave2 shared flex publisher provider set svcx
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کش Redis پیش‌فرض خاموش است و فقط وقتی فعال می‌شود که پیکربندی صریحاً حساس‌نبودن را اعلام کند و Redis باشد؛ فعال‌شدن با log هشدار اعلام می‌شود. کلید SHA-256 بدون نمک روی متن و source و target و provider با جداکننده 0x1f است و مقدار، نتیجه ترجمه به‌صورت JSON است؛ پرچم cached فقط وقتی همه قطعه‌ها از کش آمده باشند true است.
- جای زندگی: `baseProg/internal/services/translation/service.go`، `baseProg/internal/services/translation/cache.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestCacheDisabledByDefaultMeansEveryCallHitsProvider، TestCacheEnabledSkipsRepeatedProviderCalls، TestCacheKeyDoesNotCollideAcrossFields، TestNoLeakageInRedisCache
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش حساس، هش، میزبان شناخته‌شده ترجمه، کش مالک ترجمه | sensitive cache opt-in, hashed key, known translation host, owner scoped translation cache
- اصلاحیه 2026-12-31 (موج 0 اصلاح خبر، فقط commit محلی و بدون push): کش مشترک بدون نمک بسته شد. کش فقط با override صریح و secret HMAC حداقل 32 نویسه از env نام‌برده در config روشن می‌شود و کلید HMAC با دامنه مالک و کلید صدا‌زننده از credential است؛ بدون هویت صدا‌زننده کش خوانده و نوشته نمی‌شود و پیش‌فرض خاموش می‌ماند. پیکربندی adapterها یک منبع دارد (config) و endpoint ترجمه https است یا http فقط loopback و redirect بین‌میزبان رد است (D2-P1-11 و D2-P1-14 و D2-P1-15).

- اصلاحیه 2027-01-01 (موج 1 ترجمه، فقط commit محلی و بدون push): میزبان شناخته‌شده اجباری است: google فقط translation.googleapis.com و deepl فقط api.deepl.com و api-free.deepl.com و libretranslate فقط endpoint صریح اپراتور با https (http فقط loopback)؛ base ناشناخته یعنی provider تنظیم‌نشده و کلید و متن به آن نمی‌رود و redirect بین‌میزبان رد است. کلید کش HMAC علاوه بر مالک و کلید صدا‌زننده از credential، هویت endpoint provider را هم دارد تا کش پروژه یا مقصد دیگر نشت نکند. هویت و سهمیه و ترافیک از لایه مشترک credential می‌آید و report_id هر گزارش ترافیک یکتاست (LAW-BASEPROG-TRAFFIC-15).
### LAW-BASEPROG-TRANSLATION-06 — شکل درخواست: دقیقاً یکی از text و texts
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر دو یا هیچ‌کدام خطای 400 است؛ پاسخ تکی translated_text و دسته‌ای translated_texts دارد و هر دو با هم نمی‌آیند؛ قطعه‌ها پشت سر هم ترجمه می‌شوند و خطای یک قطعه کل درخواست را خطا می‌کند.
- جای زندگی: `baseProg/internal/services/translation/model.go`، `baseProg/internal/services/translation/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestTranslateHappyPathSingleText، TestTranslateBatchTexts، TestTranslateRejectsMissingOrConflictingText، TestTranslateRequestSegments
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: قطعه، دسته‌ای | single vs batch segments

### LAW-BASEPROG-TRANSLATION-07 — سقف اندازه و قطعه و UTF-8 قبل از provider
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اعتبارسنجی قبل از هر تماس provider است: قطعه خالی، تعداد بیش از سقف پیکربندی، مجموع بایت بیش از سقف پیکربندی و UTF-8 نامعتبر (از جمله U+FFFD جایگزین‌شده توسط json) خطای 400 می‌دهند و خطا فقط شمارش/اندازه دارد. مقدار سقف‌ها از پیکربندی بیرون بخش می‌آید و در این بخش پیش‌فرضی ندارد.
- جای زندگی: `baseProg/internal/services/translation/model.go`، `baseProg/internal/services/translation/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestValidateSegments، TestTranslateEnforcesSizeAndSegmentLimits، TestNoLeakageOnCancellationAndBadInput
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: سقف ورودی | input limits, UTF-8 validation

### LAW-BASEPROG-TRANSLATION-08 — زبان مبدأ و مقصد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: target اجباری و باید برچسب 2 تا 4 حرفی با زیربرچسب‌های مجاز و حداکثر 35 نویسه باشد و auto نباشد؛ source خالی یعنی auto. اگر allowlist مقصد تنظیم شده باشد، target بیرون آن 400 است (مقایسه بدون حساسیت به حروف).
- جای زندگی: `baseProg/internal/services/translation/model.go`، `baseProg/internal/services/translation/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestValidLanguageTag، TestTranslateRejectsInvalidLanguages، TestTranslateEnforcesTargetAllowlist، TestNormalizeSource
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: برچسب زبان، فهرست مجاز | BCP-47 subset, target allowlist

### LAW-BASEPROG-TRANSLATION-09 — تشخیص زبان فقط از provider
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: detect همیشه از provider می‌آید و از locale یا حدس ساخته نمی‌شود؛ در ترجمه با source برابر auto، detected_language و confidence از اولین قطعه‌ای که تشخیص داده پر می‌شود. google و libretranslate بالاترین confidence را برمی‌دارند.
- جای زندگی: `baseProg/internal/services/translation/translator.go`، `baseProg/internal/services/translation/service.go`، `baseProg/internal/services/translation/google.go`، `baseProg/internal/services/translation/libretranslate.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestDetectHappyPath، TestDetectRejectsEmptyText، TestGoogleTranslateClientDetect، TestLibreTranslateClientDetectPivotsThroughTranslate
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تشخیص زبان | language detection, confidence

### LAW-BASEPROG-TRANSLATION-10 — DeepL تشخیص را با ترجمه به EN می‌گیرد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: DeepL endpoint تشخیص جدا ندارد؛ detect یک ترجمه به EN انجام می‌دهد و فقط زبان تشخیص‌داده‌شده را نگه می‌دارد و confidence همیشه 0 است و ساخته نمی‌شود. سطح free و pro با متغیر محیطی tier انتخاب می‌شود و کلید در هدر Authorization می‌رود، نه URL.
- جای زندگی: `baseProg/internal/services/translation/deepl.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestDeepLClientDetectPivotsThroughTranslate، TestDeepLClientTranslate، TestDeepLClientLanguages
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: دیپ‌ال | DeepL detect pivot, auth header

### LAW-BASEPROG-TRANSLATION-11 — کلید google در query و دفاع در خطا
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: google طبق قرارداد v2 کلید را پارامتر query می‌فرستد؛ آن URL هرگز log نمی‌شود و خطای http که URL را دارد دور انداخته می‌شود. قالب همیشه text است، نه html.
- جای زندگی: `baseProg/internal/services/translation/google.go`، `baseProg/internal/services/translation/translator.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestGoogleTranslateRequestURLEmbedsKey، TestGoogleTranslateClientTranslate، TestGoogleTranslateClientLanguages
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید گوگل | Google provider key in query

### LAW-BASEPROG-TRANSLATION-12 — تلاش دوباره محدود و سقف پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ماشین مشترک provider: پاسخ حداکثر 2 مگابایت خوانده می‌شود؛ روی خطای شبکه و 429 و 5xx تا سقف تلاش پیکربندی با backoff نمایی از 200 میلی‌ثانیه تلاش دوباره می‌شود و 4xx دیگر تلاش دوباره ندارد؛ هر تلاش درخواست تازه می‌سازد و لغو context محترم است.
- جای زندگی: `baseProg/internal/services/translation/translator.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestProviderHTTPClientRetriesOn5xxThenSucceeds، TestProviderHTTPClientDoesNotRetry4xx، TestProviderHTTPClientRespectsCancellation
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تلاش دوباره، سقف پاسخ | bounded retry, response cap

### LAW-BASEPROG-TRANSLATION-13 — فهرست زبان‌ها در حافظه کش می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: languages متادیتای عمومی است و جدا از کش متن، در حافظه با TTL پیکربندی کش می‌شود؛ پاسخ provider و languages را دارد. google نام‌ها را با target برابر en می‌گیرد و deepl فقط زبان‌های مقصد را می‌گیرد.
- جای زندگی: `baseProg/internal/services/translation/service.go`، `baseProg/internal/services/translation/google.go`، `baseProg/internal/services/translation/deepl.go`، `baseProg/internal/services/translation/libretranslate.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLanguagesHappyPathAndInProcessCache، TestLibreTranslateClientLanguages
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فهرست زبان | languages catalog cache

### LAW-BASEPROG-TRANSLATION-14 — پاسخ خالی provider یعنی پاسخ بد، جز LibreTranslate
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس translation و providerهای ترجمه آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: google و deepl پاسخ بدون ترجمه/تشخیص را خطای پاسخ بد می‌دهند؛ libretranslate متن ترجمه‌شده خالی را موفقیت حساب می‌کند و فقط detect خالی را خطا می‌دهد. هیچ‌کدام از 3 adapter در این repo با API واقعی زنده راستی‌آزمایی نشده‌اند و تست‌ها fixture هستند.
- جای زندگی: `baseProg/internal/services/translation/google.go`، `baseProg/internal/services/translation/deepl.go`، `baseProg/internal/services/translation/libretranslate.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLibreTranslateClientTranslate
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پاسخ خالی | empty provider response, fixture only

## بخش DICTIONARY

### LAW-BASEPROG-DICTIONARY-01 — منبع اصلی MediaWiki، fallback فقط انگلیسی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ترتیب providerها mediawiki بعد dictionaryapi است و هرکدام با پیکربندی روشن/خاموش می‌شوند؛ dictionaryapi فقط برای en جواب می‌دهد و برای بقیه بدون تماس شبکه miss است. مشتری می‌تواند provider را pin کند و نام ناشناخته 400 است. 4 endpoint: lookup و search و languages و related.
- جای زندگی: `baseProg/internal/services/dictionary/service.go`، `baseProg/internal/services/dictionary/dictionaryapi.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLookupUnknownProviderIs400، TestResolveProvidersPinsToNamedProviderOrReturnsAll، TestDictionaryAPILookupRejectsNonEnglishWithoutNetworkCall
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: منبع واژه‌نامه | mediawiki primary, english fallback

### LAW-BASEPROG-DICTIONARY-02 — هرگز جایگزینی زبان دیگر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: provider فقط برای همان زبان درخواستی جواب می‌دهد؛ نبود بلوک آن زبان miss است و از بلوک زبان دیگر پر نمی‌شود و ترجمه بی‌صدا انجام نمی‌شود. در mediawiki بلوک وقتی قبول است که کلید پاسخ یا نام زبان بلوک با زبان درخواستی یکی باشد.
- جای زندگی: `baseProg/internal/services/dictionary/provider.go`، `baseProg/internal/services/dictionary/mediawiki.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaWikiLookupNeverSubstitutesAnotherLanguage، TestMediaWikiLookupUnknownLanguageCodeIsProviderMiss، TestLookupFallsBackToNextProviderNeverSubstitutesLanguage
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جایگزینی زبان ممنوع | never substitute language

### LAW-BASEPROG-DICTIONARY-03 — زبان‌ها از ثبت ثابت و فهرست استقرار
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ثبت ثابت 78 کد دارد و پیکربندی استقرار زیرمجموعه‌اش را انتخاب می‌کند (پیش‌فرض کد 17 کد: en و fa و ar و fr و de و es و it و pt و ru و zh و ja و ko و tr و nl و hi و ur و tl؛ all یعنی هر 78)؛ کد ناشناخته در پیکربندی بی‌صدا حذف می‌شود. lookup و related زبان بیرون فهرست را 400 می‌دهند و languages دقیقاً همان فهرست را مرتب برمی‌گرداند.
- جای زندگی: `baseProg/internal/services/dictionary/languages.go`، `baseProg/internal/services/dictionary/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestParseLanguageSetCustomSubsetDropsUnknownCodes، TestParseLanguageSetAllSelectsEverything، TestLanguagesEndpointReturnsConfiguredWhitelist، TestValidateLanguageRejectsEmptyAndUnknown
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فهرست زبان واژه | language registry, whitelist

### LAW-BASEPROG-DICTIONARY-04 — نرمال‌سازی واژه NFC و سقف 64
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: واژه trim و NFC می‌شود، حداکثر 64 rune و بدون نویسه کنترلی؛ شکل نمایشی بزرگی حروف را نگه می‌دارد و کلید ذخیره/کش lowercase است تا Cat و cat یکی شوند.
- جای زندگی: `baseProg/internal/services/dictionary/entry.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestNormalizeWordUnicodeNormalizesPersianArabic، TestNormalizeWordCasingProducesSameKeyDifferentDisplay، TestNormalizeWordRejectsEmptyTooLongAndControlChars
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نرمال‌سازی واژه | NFC word normalization

### LAW-BASEPROG-DICTIONARY-05 — هویت entry از منبع و زبان و واژه و نقش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: شناسه `source:language:wordkey:pos` است و pos خالی unknown می‌شود؛ هر نقش دستوری یک سند جدا است. تغییر محتوا فقط با pos و definitions و examples و pronunciations و related سنجیده می‌شود و ترتیب لیست مهم است؛ revision و updated_at و license و attribution در تشخیص تغییر نیستند.
- جای زندگی: `baseProg/internal/services/dictionary/entry.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestEntryIDDeterministicAndDistinguishesPOS، TestEntryIDEmptyPOSBecomesUnknown، TestContentEqualIgnoresBookkeepingFields، TestContentEqualIsOrderSensitive
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: هویت مدخل | entry identity, content equality

### LAW-BASEPROG-DICTIONARY-06 — فقط متن ساده، بدون هیچ markup
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): attribution sanitization drops every URL-like token that is not https on a known dictionary host, including scheme-relative //host/path and javascript: and data: forms without ://. Cached related/search payloads are re-sanitized on read including language (only a configured language code survives) and limit/skip (negative or over-cap values are rejected, never echoed from a poisoned cache). کلیدواژه: attribution کش زبان limit skip | attribution scheme-relative javascript cache sanitize language limit skip
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): each dictionary provider base is validated against its own known host only (mediawiki only *.wiktionary.org, dictionaryapi only api.dictionaryapi.dev, http only loopback fixture); attribution text and related/search cache values are re-sanitized on every read, so a legacy poisoned document or cache entry never serves a foreign URL. کلیدواژه موج 2: میزبان جدا هر provider لغت attribution پاک‌سازی خواندن | wave2 dictionary per provider host attribution sanitize read
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تعریف و مثال و related و عنوان جست‌وجو از HTML به متن گره‌های متنی تبدیل می‌شوند؛ هر element حذف می‌شود و script و style با محتوایشان می‌روند و parse ناموفق یعنی خالی (fail-closed). سقف‌ها: تعریف 20، مثال 10، related برابر 20، تلفظ 10، نتیجه جست‌وجو 50؛ تکراری و خالی حذف می‌شوند و مدخل بدون تعریف ساخته نمی‌شود.
- جای زندگی: `baseProg/internal/services/dictionary/sanitize.go`، `baseProg/internal/services/dictionary/entry.go`، `baseProg/internal/services/dictionary/mediawiki.go`، `baseProg/internal/services/dictionary/dictionaryapi.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestSanitizePlainTextStripsScriptTagAndItsContent، TestSanitizePlainTextStripsOnErrorAttributePayload، TestSanitizeListDropsEmptiesDedupesAndCaps، TestMediaWikiLookupAllDefinitionsSanitizedAwayIsProviderMiss
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پاک‌سازی تعریف | plain text sanitization, caps
- اصلاحیه 2026-12-31 (موج 0 اصلاح خبر، فقط commit محلی و بدون push): URL تلفظ و منبع provider فقط https روی میزبان‌های شناخته‌شده Wiktionary و Wikimedia و dictionaryapi.dev ذخیره و عرضه می‌شود و scheme خطرناک و میزبان مهاجم حذف می‌شود؛ base provider فقط https است (http فقط loopback) و redirect بین‌میزبان رد است (D2-P1-10 و D2-P1-11).

- اصلاحیه 2027-01-01 (موج 1 لغت‌نامه، فقط commit محلی و بدون push): base provider فقط https روی میزبان شناخته‌شده است: mediawiki فقط *.wiktionary.org و dictionaryapi فقط api.dictionaryapi.dev (http فقط loopback برای fixture محلی)؛ base ناشناخته provider را خاموش می‌کند و redirect بین‌میزبان رد است. URL تلفظ و منبع در هر خواندن از انبار و کش دوباره اعتبارسنجی می‌شود.
### LAW-BASEPROG-DICTIONARY-07 — مجوز و انتساب همراه مدخل
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: mediawiki مجوز CC BY-SA 4.0 و انتساب Wiktionary با source_url و revision از Etag می‌گذارد؛ dictionaryapi مجوز پاسخ (پیش‌فرض CC BY-SA 3.0) و انتساب با اولین sourceUrl را نگه می‌دارد.
- جای زندگی: `baseProg/internal/services/dictionary/mediawiki.go`، `baseProg/internal/services/dictionary/dictionaryapi.go`، `baseProg/internal/services/dictionary/entry.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaWikiLookupParsesAndSanitizesRealShape، TestDictionaryAPILookupParsesRealShapeAndSanitizes
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: مجوز، انتساب | license, attribution, revision

### LAW-BASEPROG-DICTIONARY-08 — اول کش، بعد انبار، بعد provider زنده
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): a confirmed dictionary miss is negative-cached for a short TTL under an owner-scoped hashed key so a missing word does not hit providers on every call; provider-unavailable is never negative-cached as a miss. Empty language/provider configuration is a loud degraded state, never a silently dead service. کلیدواژه موج 2: کش منفی واژه ناموجود لغت | wave2 dictionary negative cache missing word
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: lookup و related اول Redis (30 ثانیه)، بعد Mongo و فقط اگر انبار خالی بود providerها را به ترتیب و با سقف زمانی مشترک صدا می‌زنند؛ نتیجه زنده upsert و در صورت تغییر منتشر می‌شود. مدخل موجود در انبار هرگز در مسیر درخواست تازه نمی‌شود.
- جای زندگی: `baseProg/internal/services/dictionary/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLookupFetchesUpsertsAndPublishesOnFirstCall، TestLookupUsesOnlyLocalCache، TestLookupUnknownWordIs404
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش و انبار واژه، تازگی مدخل لغت، کش مالک لغت‌نامه، خرابی provider لغت | cache store provider order, dictionary entry freshness, owner scoped dictionary cache, dictionary provider failure

- اصلاحیه 2027-01-01 (موج 1 لغت‌نامه، فقط commit محلی و بدون push): مدخل کهنه‌تر از 30 روز در lookup تازه‌سازی زنده می‌شود و اگر provider خوابیده باشد مدخل کهنه با همان سن عرضه می‌شود و lookup نمی‌شکند؛ خرابی همه providerها خطای 5xx است و با miss واقعی 404 قاطی نمی‌شود و log بدون واژه است. کش lookup و related و search کلید هش‌دار با دامنه مالک و کلید صدا‌زننده از credential دارد و واژه و query متن ساده در کلید کش نیست و داده پروژه دیگر از کش خوانده نمی‌شود.
### LAW-BASEPROG-DICTIONARY-09 — کلید کش جدا برای نوع و زبان و provider
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کلید lookup و related از نوع و زبان و کلید واژه و provider ساخته می‌شود و کلید search از query کوچک‌شده و limit و skip؛ خطای Redis نادیده گرفته می‌شود (fail-open) و پاسخ منفی کش نمی‌شود.
- جای زندگی: `baseProg/internal/services/dictionary/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestLookupCacheKeysDoNotCollideAcrossKindLanguageProvider
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید کش واژه | dictionary cache key

### LAW-BASEPROG-DICTIONARY-10 — پیش‌گرم‌سازی فقط واژه‌های تنظیم‌شده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: agent همگام‌سازی فقط فهرست صریح واژه‌های محبوب را در زبان‌های همگام‌سازیِ داخل فهرست مجاز گرم می‌کند؛ هرکدام از واژه/زبان/provider خالی یعنی no-op؛ واژه نامعتبر رد می‌شود و اولین provider موفق برای آن زبان کافی است؛ سقف چرخه پیش‌فرض 2 دقیقه و کار پشت سر هم است.
- جای زندگی: `baseProg/internal/services/dictionary/agent.go`، `baseProg/internal/services/dictionary/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestSyncAgentNoOpWithoutWordsLanguagesOrProviders، TestSyncAgentTriesFallbackProviderPerLanguage، TestSyncAgentSkipsInvalidWordsWithoutFailingTheRun
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پیش‌گرم‌سازی | pre-warm popular words, sync agent

### LAW-BASEPROG-DICTIONARY-11 — رویداد مدخل کاملِ تغییرکرده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تغییر واقعی محتوا در sync یا lookup یا related روی `events.dictionary.updated` به‌صورت map از Entry کامل منتشر می‌شود؛ بازبینی revision یا زمان به‌تنهایی رویداد نمی‌سازد و Publisher خالی یعنی بدون رویداد.
- جای زندگی: `baseProg/internal/services/dictionary/agent.go`، `baseProg/internal/services/dictionary/service.go`، `baseProg/internal/services/dictionary/store.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestSyncAgentFetchesUpsertsAndPublishesOnlyChanges، TestStoreUpsertAllDetectsContentChangesIgnoresBookkeeping
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: رویداد واژه‌نامه | events.dictionary.updated

### LAW-BASEPROG-DICTIONARY-12 — جست‌وجو فقط عنوان و فقط mediawiki
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: search روی action رسمی list=search مدیاویکی با پیشوند intitle است، نه scraping؛ عملگرهای جست‌وجو از query حذف و طولش به 64 rune محدود می‌شود؛ limit بالای 50 به 50 برمی‌گردد و skip با sroffset صفحه‌بندی می‌کند؛ mediawiki خاموش یعنی 400؛ پارامتر زبان ندارد و در انبار نمی‌نویسد.
- جای زندگی: `baseProg/internal/services/dictionary/mediawiki.go`، `baseProg/internal/services/dictionary/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaWikiSearchSanitizesTitlesDedupesAndCaps، TestMediaWikiSearchPaginatesViaOffset، TestSanitizeSearchQueryStripsOperatorsAndBoundsLength، TestSearchRequiresMediaWikiProvider
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جست‌وجوی واژه | title search, operator stripping

### LAW-BASEPROG-DICTIONARY-13 — related خالی خطا نیست، واژه ناشناخته 404 است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: related مترادف/متضاد همه حس‌ها را dedupe می‌کند؛ واژه پیدا‌شده بدون related لیست خالی می‌دهد و فقط نبود خود واژه 404 است. mediawiki related و تلفظ نمی‌دهد، پس related عملاً از dictionaryapi می‌آید.
- جای زندگی: `baseProg/internal/services/dictionary/service.go`، `baseProg/internal/services/dictionary/mediawiki.go`، `baseProg/internal/services/dictionary/dictionaryapi.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestRelatedDedupesAcrossSensesAndIsEmptyNotErrorWhenNoneExist، TestRelatedUnknownWordIs404
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: واژه مرتبط | related terms

### LAW-BASEPROG-DICTIONARY-14 — گرفتن provider محدود و تلاش دوباره
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر دو provider پاسخ را تا 2 مگابایت می‌خوانند و روی 429 و 5xx و خطای شبکه حداکثر 4 تلاش با backoff نمایی از 200 میلی‌ثانیه دارند؛ 404 یعنی miss provider و 4xx دیگر تلاش دوباره ندارد؛ User-Agent تنظیم‌شده فرستاده می‌شود و URL از base پیکربندی و واژه PathEscape‌شده ساخته می‌شود، نه URL مشتری.
- جای زندگی: `baseProg/internal/services/dictionary/mediawiki.go`، `baseProg/internal/services/dictionary/dictionaryapi.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestMediaWikiGetJSONRetries429ThenSucceeds، TestMediaWikiGetJSONGivesUpOn4xxWithoutRetry، TestDictionaryAPIRetries429ThenSucceeds، TestDictionaryAPILookup404IsProviderNotFound
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تلاش دوباره واژه | bounded fetch, retry

### LAW-BASEPROG-DICTIONARY-15 — انبار Mongo با ایندکس واژه و زبان
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): an empty dictionary configuration (no languages or no providers) is degraded in behaviour, not only in the log: lookup/search/related endpoints are unavailable and no sync agent is built. کلیدواژه: لغت degraded config خالی | dictionary degraded empty config unavailable no agent
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): news and dictionary constructors never log.Fatalf; missing Mongo or a failed store init degrades that service loudly with unavailable endpoints and a failing agent cycle, and the rest of the process stays alive. کلیدواژه موج 2: سازنده خبر لغت fatal ندارد degrade | wave2 news dictionary constructor no fatal degraded
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس dictionary و مدخل‌های آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مدخل‌ها در `dictionary_entries` با ایندکس word_key و language و source نگه داشته می‌شوند و ByWord مرتب بر اساس part_of_speech برمی‌گردد؛ upsert اتمیک است و فقط تغییر محتوایی را گزارش می‌کند. Mongo نبودن شروع سرویس را با log.Fatalf می‌کشد (news هم همین‌طور).
- جای زندگی: `baseProg/internal/services/dictionary/store.go`، `baseProg/internal/services/dictionary/service.go`، `baseProg/internal/services/news/service.go`
- چرا و منبع: برگه منشی D؛ حکم نهایی در D و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: TestStoreByWordFiltersByLanguageAndSource، TestStoreUpsertAllHandlesEmptyBatch
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: انبار واژه | Mongo entry store

## بخش MOVIES

### LAW-BASEPROG-MOVIES-01 — منبع و شکل ingestion از TMDB
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ایجنت هر چرخه اول snapshot سه لیست `/trending/movie/day` و `/movie/now_playing` و `/movie/upcoming` را (صفحه‌بندی تا `pageLimit` کانفیگ، پیش‌فرض کد 3 صفحه) می‌گیرد، پرچم‌های trending/upcoming/now_playing را روی هر فیلم OR می‌کند، بعد برای هر فیلم detail با `append_to_response=credits` می‌گیرد (شکست detail در snapshot بی‌صدا رد می‌شود و نسخه لیستی می‌ماند)؛ فیلم بدون id مثبت یا عنوان خالی رد می‌شود.
- جای زندگی: `baseProg/internal/services/movies/tmdb.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestTMDBSnapshotAuthFlagsAndDetails`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فیلم، ترند، اکران | movie, trending, TMDB snapshot

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): چرخه ناقص (شکست detail یا سقف صفحه changes) cursor را جلو نمی‌برد و داده کامل قبلی با نسخه لیستی بازنویسی نمی‌شود؛ شمارش ردشده‌ها لاگ می‌شود و هویت detail با id درخواستی مقابله می‌شود.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push، دقیق‌سازی متن بالا): شکست detail در snapshot داده کامل قبلی را نگه می‌دارد و فقط پرچم‌های لیست به‌روز می‌شود و cursor با همین snapshot جلو می‌رود و snapshot چرخه بعد detail را دوباره می‌گیرد و داده‌ای گم نمی‌شود؛ فقط شکست changes (از جمله شکست detail یا سقف صفحه در changes) cursor را جلو نمی‌برد تا همان بازه در چرخه بعد دوباره گرفته شود. شمارش ردشده‌ها لاگ و هویت detail با id درخواستی مقابله می‌شود.

### LAW-BASEPROG-MOVIES-02 — کلید TMDB و نبودنش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: توکن از envای که نامش در کانفیگ است (`TMDBTokenEnv`) خوانده و به صورت `Authorization: Bearer` فرستاده می‌شود؛ اگر توکن خالی باشد یا `tmdb` در `EnabledSources` نباشد، ایجنت ساخته نمی‌شود (`Agents()` nil) ولی endpointهای خواندن/جست‌وجوی محلی کامل کار می‌کنند؛ خود کلاینت هم با توکن خالی خطا می‌دهد.
- جای زندگی: `baseProg/internal/services/movies/service.go`، `baseProg/internal/services/movies/tmdb.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (مسیر نبود توکن در New تست نشده)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: توکن، کلید، خاموش | token, ingestion disabled

### LAW-BASEPROG-MOVIES-03 — چرخه ایجنت، cursor و overlap
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: timeout پیش‌فرض چرخه 2 دقیقه؛ فیلم‌هایی که از snapshot افتاده‌اند پرچم لیستشان پاک می‌شود (ModeResets)؛ اگر cursor قبلی هست، `/movie/changes` از cursor منهای overlap (پیش‌فرض 48 ساعت) تا پایان چرخه گرفته و detail هرکدام merge می‌شود (شکست یک detail کل چرخه را fail می‌کند)؛ ترتیب نوشتن: UpsertAll، RecordChanges، SetCursor، بعد publish فقط اگر تغییری هست.
- جای زندگی: `baseProg/internal/services/movies/agent.go`، `baseProg/internal/services/movies/tmdb.go`، `baseProg/internal/services/movies/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestAgentPersistsCursorUsesOverlapAndBoundsEvent`, `TestModeResetsMoviesMissingFromSnapshot`, `TestTMDBChangedUsesOverlapDatesAndRejectsBadDetail`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کرسر، هم‌پوشانی، تغییرات | cursor, overlap, changes

### LAW-BASEPROG-MOVIES-04 — endpointها و شکل پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 6 endpoint: `latest` و `upcoming` و `trending` و `search` (هر چهارتا یک مسیر list مشترک با mode متفاوت؛ search و latest عملاً یکی‌اند) پاسخ `{count, movies:[MovieSummary]}` بدون overview/genres/credits؛ `item` با `{id}` فیلم کامل شامل `genres_json`/`credits_json` رشته‌ای؛ `changes` پاسخ `{count, changes:[ChangeRecord]}` با kind همیشه `updated`.
- جای زندگی: `baseProg/internal/services/movies/service.go`، `baseProg/internal/services/movies/model.go`، `baseProg/internal/services/movies/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestHandlersReturnSummariesAndFullItem`, `TestItemNotFound`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: لیست، جزئیات، خلاصه | endpoint, summary, item

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): latest فقط فیلم با release_date امروز یا گذشته است و search بدون این قید است؛ پاسخ لیستی خالی [] است نه null و skip و طول فیلدها سقف دارد.

### LAW-BASEPROG-MOVIES-05 — فیلتر و صفحه‌بندی list
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ورودی `q, language, region, genre, person, year, limit, skip` برای هر چهار endpoint لیستی (نه فقط latest)؛ limit/skip منفی 400، limit بالای 200 بریده می‌شود، پیش‌فرض store ‏100؛ year باید دقیقاً 4 رقم باشد؛ region بزرگ‌حرف می‌شود؛ اعداد به صورت رشته هم پذیرفته‌اند (flexInt/flexInt64).
- جای زندگی: `baseProg/internal/services/movies/service.go`، `baseProg/internal/services/movies/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestHandlersValidatePaginationYearAndID`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فیلتر، صفحه‌بندی، سال | filter, pagination, year

### LAW-BASEPROG-MOVIES-06 — جست‌وجو فقط محلی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `q` روی text index مونگو (title, original_title, cast_tokens, crew_tokens, genre_tokens با زبان none)؛ genre/person/year با regex escapeشده روی توکن‌ها/تاریخ؛ مرتب‌سازی پیش‌فرض release_date نزولی، trending با popularity نزولی، upcoming با release_date صعودی؛ هیچ handlerای در مسیر درخواست به TMDB وصل نمی‌شود.
- جای زندگی: `baseProg/internal/services/movies/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestStoreQueryFiltersAndProjection`, `TestSearchUsesOnlyLocalCache`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جست‌وجوی محلی، متن | local search, text index

### LAW-BASEPROG-MOVIES-07 — کش لیست
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کلید کش شامل endpoint و همه فیلترها و limit/skip است (`movies:<endpoint>:...`)، TTL ‏10 ثانیه، Redis اختیاری است و خطای کش یعنی رفتن سراغ Mongo؛ item و changes کش ندارند.
- جای زندگی: `baseProg/internal/services/movies/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestListCacheKeyIncludesAllFilters`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، ردیس | cache, redis, TTL

### LAW-BASEPROG-MOVIES-08 — تشخیص تغییر و رویداد
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the durable outbox of NEWS-16 applies with its round-2 amendment: separate syncs publish separate events, poison relay never blocks fetch, dead-letter after the cap is kept. کلیدواژه: outbox فیلم relay مسموم | movies outbox poison relay dead letter
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): movies, music, jokes and fortune events go through the durable outbox of LAW-BASEPROG-NEWS-16 with unique event_id and publish ack; cursor and history never advance past an unacked event. کلیدواژه موج 2: outbox فیلم موسیقی جوک فال | wave2 movies music jokes fortune outbox ack
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تغییر یعنی تفاوت محتوایی بدون timestampها (SourceFetchedAt/UpdatedAt نادیده)؛ رویداد فقط summary فیلم‌های تغییریافته را دارد (overview/credits هرگز در رویداد نیست) و اگر publish nil یا تغییری نباشد رویدادی نیست؛ تاریخچه changes هم فقط summary نگه می‌دارد و سقف خواندنش 200 است.
- جای زندگی: `baseProg/internal/services/movies/store.go`، `baseProg/internal/services/movies/agent.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestUpsertAllDetectsSemanticChanges`, `TestAgentPersistsCursorUsesOverlapAndBoundsEvent`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: رویداد، تغییر، خلاصه | event, updated, summary

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): changes نگهداری سقف‌دار 90 روز با TTL روی created_at دارد و kind بین created و updated درست است؛ نوشتن زیر نگهبان diskcap سقف 2000000000 بایت است و مدت نگهداری برای تایید مالک باز صریح است.

### LAW-BASEPROG-MOVIES-09 — نرمال‌سازی و attribution
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر رکورد `source:"tmdb"` و متن ثابت attribution TMDB دارد؛ poster/backdrop URL از `https://image.tmdb.org/t/p/original` + path ساخته می‌شود (باینری mirror نمی‌شود)؛ تاریخ نامعتبر خالی می‌شود؛ genres/cast/crew قبل از ذخیره sort می‌شوند تا مقایسه تغییر پایدار باشد و توکن‌های جست‌وجو از نام‌ها ساخته می‌شود ولی در JSON پاسخ نمی‌آید (`json:"-"`).
- جای زندگی: `baseProg/internal/services/movies/tmdb.go`، `baseProg/internal/services/movies/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestTMDBRejectsMalformedJSONAndInvalidDates`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پوستر، منبع، انتساب | poster, attribution, normalize

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): poster و backdrop فقط path معتبر ذخیره می‌شود و URL از https روی image.tmdb.org هنگام خواندن ساخته می‌شود و در BSON تکرار نمی‌شود؛ path بیگانه یا scheme خطرناک خالی می‌ماند و اندازه رکورد پرحجم قبل و بعد با تست عددی سنجیده می‌شود.

### LAW-BASEPROG-MOVIES-10 — retry و سقف پاسخ TMDB
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس movies و کاتالوگ فیلم آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: حداکثر 4 تلاش؛ 429 و 5xx و خطای شبکه با backoff نمایی و احترام به `Retry-After` (ثانیه‌ای) retry می‌شوند، بقیه 4xx فوری fail؛ بدنه بالای 5MiB رد می‌شود؛ خطای شبکه از `url.Error` باز می‌شود تا URL (و کوئری) در خطا نیاید.
- جای زندگی: `baseProg/internal/services/movies/tmdb.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestTMDBRetries429AndDecodes`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تلاش مجدد، محدودیت نرخ | retry, rate limit, 429، میزبان شناخته‌شده فیلم، توکن فیلم | known movies host, TMDB token host

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): base فقط https روی api.themoviedb.org است (http فقط loopback fixture) و redirect فقط هم‌میزبان است و توکن به میزبان ناشناخته نمی‌رود و در خطا و لاگ نمی‌آید؛ Retry-After سقف‌دار و در تلاش آخر صبر نمی‌شود و timeout صفر یا بزرگ سقف‌دار است.

## بخش MUSIC

### LAW-BASEPROG-MUSIC-01 — منبع و پنجره افزایشی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ایجنت از MusicBrainz با کوئری Lucene ‏`date:[from TO to]` و scope اختیاری کانفیگ (`releaseScope` با AND) releaseها را صفحه‌ای 100تایی تا `maxPages` (پیش‌فرض کد 1 صفحه) می‌گیرد و برای هرکدام detail با `inc=recordings+artist-credits+labels+isrcs` می‌گیرد؛ detail ناموفق یا MBID نامعتبر بی‌صدا رد می‌شود.
- جای زندگی: `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchWindowPaginatesAndNormalizes`, `TestFetchWindowSkipsMalformedRelease`, `TestFetchWindowSkipsReleaseWithFailedDetailFetch`, `TestFetchWindowAppliesReleaseScope`, `TestFetchWindowStopsWhenPageEmpty`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: آلبوم، انتشار، موزیک‌برینز | release, MusicBrainz, window، زنجیره موسیقی به stt، جست‌وجوی صوتی | music to stt chain, voice search stt

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): چرخه ناقص (سقف صفحه، شکست detail یا کاور غیر 404، MBID نامعتبر یا هویت ناهمخوان) خطای صریح است و cursor جلو نمی‌رود تا release و کاور در چرخه بعد دوباره گرفته شود؛ شمارش ردشده‌ها لاگ می‌شود. یال آینده music به stt مرکزی روی svc.v1.stt.transcribe است و stt هنوز ساخته نشده و موجود فرض نمی‌شود و ارتباط همه‌به‌همه ممنوع است.

### LAW-BASEPROG-MUSIC-02 — فعال‌سازی و User-Agent الزامی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: provider خالی/`none`/ناشناخته یعنی ingestion خاموش و خواندن محلی سالم؛ ولی provider=musicbrainz با User-Agent خالی `log.Fatalf` است و کل پروسه می‌خوابد (برخلاف movies که نبود توکن فقط ingestion را خاموش می‌کند)؛ نرخ درخواست MusicBrainz ثابت 1 درخواست/ثانیه و غیرقابل تنظیم با کانفیگ است.
- جای زندگی: `baseProg/internal/services/music/service.go`، `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGetJSONRequiresUserAgent`, `TestGetJSONSendsUserAgentAndThrottles`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: یوزر ایجنت، نرخ، فعال‌سازی | user agent, throttle, provider

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): نبود User-Agent یا Mongo کل پروسه را نمی‌خواباند: ingestion با لاگ بلند خاموش و خواندن محلی یا خطای unavailable صریح می‌ماند و ساخت ایندکس timeout محدود دارد.

### LAW-BASEPROG-MUSIC-03 — cursor و overlap
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اجرای اول فقط پنجره overlap (پیش‌فرض 72 ساعت) را می‌گیرد، نه کل تاریخ؛ بعدها از cursor منهای overlap؛ timeout پیش‌فرض چرخه 5 دقیقه؛ ترتیب نوشتن releases بعد recordings بعد artists بعد RecordChanges بعد SetCursor بعد publish.
- جای زندگی: `baseProg/internal/services/music/agent.go`، `baseProg/internal/services/music/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestAgentFirstRunBoundsWindowToOverlap`, `TestAgentSecondRunUsesOverlapFromCursor`, `TestAgentRestartResumesFromPersistedCursorAndIsIdempotent`, `TestCursorRoundTrip`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کرسر، افزایشی، شروع اول | cursor, incremental, first run

### LAW-BASEPROG-MUSIC-04 — endpointها و شکل پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 6 endpoint: `latest` و `search` (یک مسیر مشترک، عملاً یکی) پاسخ `{count, releases:[ReleaseSummary]}` بدون artist_credits_json/track_ids_json؛ `release` پاسخ `{release: Release کامل, tracks:[Recording]}`؛ `recording` و `artist` رکورد کامل؛ `changes` پاسخ `{count, changes}`.
- جای زندگی: `baseProg/internal/services/music/service.go`، `baseProg/internal/services/music/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestLatestAndSearchReturnReleaseSummaries`, `TestReleaseReturnsFullReleaseAndTracks`, `TestRecordingHandler`, `TestArtistHandler`, `TestChangesHandler`, `TestReleaseNotFound`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: آلبوم، ترک، هنرمند | release, recording, artist, endpoint

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): latest فقط release با date امروز یا گذشته است و search بدون این قید است؛ پاسخ لیستی خالی [] است نه null و skip و طول فیلدها سقف دارد.

### LAW-BASEPROG-MUSIC-05 — شناسه MBID
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سه endpoint تکی فقط MBID با قالب UUID می‌پذیرند (کوچک‌حرف می‌شود)؛ غایب/نامعتبر 400، ناشناخته 404؛ همه شناسه‌های ذخیره‌شده هم lowercase‌اند.
- جای زندگی: `baseProg/internal/services/music/service.go`، `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestParseMBIDValidatesIDs`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شناسه، ام‌بی‌آی‌دی | MBID, UUID, id

### LAW-BASEPROG-MUSIC-06 — فیلتر list
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `q` و اگر خالی بود `title` و اگر خالی بود `album` متن آزاد روی text index (artist_names, title, label_names, cover_art_url)؛ artist/label با regex escapeشده جزئی؛ country باید 2 حرف باشد و بزرگ‌حرف می‌شود؛ language عیناً با مقدار ذخیره‌شده مقایسه می‌شود (مقدار ذخیره‌شده از text-representation موزیک‌برینز است، مثل eng)؛ from/to قالب YYYY-MM-DD یا YYYY-MM یا YYYY و مقایسه رشته‌ای روی date؛ isrc از راه recordings (حداکثر 500 رکورد) به release می‌رسد؛ limit سقف 200 و پیش‌فرض store ‏100، منفی 400.
- جای زندگی: `baseProg/internal/services/music/service.go`، `baseProg/internal/services/music/store.go`، `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestListValidatesPaginationCountryAndDate`, `TestListCapsLimitAt200`, `TestQueryReleasesFiltersByArtistCountryLanguageDate`, `TestQueryReleasesByISRCUsesRecordingIndex`, `TestQueryReleasesCapsLimit`, `TestNormalizeDate`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فیلتر، آی‌اس‌آرسی، کشور، زبان | filter, ISRC, country, language, date range، regex موسیقی، فیلتر هنرمند | music regex filter, artist filter injection

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): فیلتر artist و label با regexp.QuoteMeta لفظی است و isrc تطابق دقیق روی مقدار نرمال‌شده بدون خط تیره و حروف بزرگ است؛ ورودی a|b و ^ و {1,} معنای regex ندارد.

### LAW-BASEPROG-MUSIC-07 — کاور فقط URL
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: از Cover Art Archive فقط URL جلد (front وگرنه اولین approved؛ thumbnail کوچک بر URL کامل مقدم است) در `cover_art_url` ذخیره می‌شود، باینری هرگز دانلود/ذخیره نمی‌شود؛ 404 یعنی «کاور ندارد» و خطا نیست؛ شکست lookup کل چرخه را fail نمی‌کند و فیلد خالی می‌ماند؛ سقف پاسخ 1MiB و retry مثل بقیه (4 تلاش، 429/5xx).
- جای زندگی: `baseProg/internal/services/music/coverart.go`، `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFrontArtReturns404AsNoErrorNoArt`, `TestFrontArtNormalizesFrontImageAndThumbnail`, `TestFrontArtFallsBackToFirstApprovedWhenNoFrontFlagged`, `TestFrontArtRetries429AndDecodes`, `TestFrontArtRejects4xxWithoutRetry`, `TestFrontArtRejectsInvalidMBID`, `TestFrontArtRejectsMalformedJSON`, `TestAttachCoverArtIsBestEffort`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کاور، جلد آلبوم، عکس | cover art, thumbnail, URL only

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): cover_art_url فقط https روی coverartarchive.org یا *.archive.org ذخیره و عرضه می‌شود و بقیه خالی می‌ماند؛ شکست کاور غیر 404 چرخه را ناقص می‌کند و throttle کاور جدا اعمال می‌شود.

### LAW-BASEPROG-MUSIC-08 — کش و رویداد
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the durable outbox of NEWS-16 applies with its round-2 amendment: separate syncs publish separate events, poison relay never blocks fetch, dead-letter after the cap is kept. کلیدواژه: outbox موسیقی relay مسموم | music outbox poison relay dead letter
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): cache-miss stampede is bounded by singleflight in the shared platform package; concurrent misses for one key run one load. کلیدواژه موج 2: singleflight کش miss همزمان | wave2 singleflight cache miss stampede
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کش لیست 10 ثانیه با کلید شامل endpoint و همه فیلترها؛ رویداد `events.music.updated` فقط ReleaseSummaryهای تغییریافته (تغییر = تفاوت بدون UpdatedAt) و فقط برای releases است، تغییر recording/artist به‌تنهایی رویداد و رکورد changes نمی‌سازد.
- جای زندگی: `baseProg/internal/services/music/service.go`، `baseProg/internal/services/music/agent.go`، `baseProg/internal/services/music/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestListCacheKeyIncludesAllFilters`, `TestListUsesOnlyLocalCache`, `TestAgentOnlyPublishesChangedReleases`, `TestUpsertReleasesDetectsNewUnchangedAndChanged`, `TestUpsertReleasesDeduplicatesByMBID`, `TestRecordChangesAndChangesPagination`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، رویداد، تغییر | cache, event, updated

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): changes نگهداری سقف‌دار 90 روز با TTL و ایندکس created_at دارد و kind بین created و updated درست است؛ نوشتن زیر نگهبان diskcap سقف 2000000000 بایت است و مدت نگهداری برای تایید مالک باز صریح است.

### LAW-BASEPROG-MUSIC-09 — نرمال‌سازی رکوردها
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: release بدون MBID معتبر یا عنوان خالی رد می‌شود؛ artistها از creditهای release و recording جمع می‌شوند؛ trackIDs و ISRCها و artistIDs و labelها sort می‌شوند (ترتیب واقعی ترک‌ها حفظ نمی‌شود)؛ هر recording فقط یک release در `release_mbids_json` دارد؛ هیچ صدا/متن ترانه‌ای ذخیره نمی‌شود، فقط metadata و `source:"musicbrainz"`.
- جای زندگی: `baseProg/internal/services/music/musicbrainz.go`، `baseProg/internal/services/music/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestNormalizeReleaseRejectsInvalidMBIDOrEmptyTitle`, `TestGetRecordingAndArtistRoundTrip`, `TestGetRecordingsByIDs`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ترک، ترتیب، نرمال | normalize, track order, metadata

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): ترتیب ترک بر اساس media و position و ترتیب credit و join phrase حفظ می‌شود؛ recording همه releaseهایش را دارد و ترک و نام هنرمند تکراری dedup می‌شود و duration منفی پذیرفته نمی‌شود.

### LAW-BASEPROG-MUSIC-10 — retry و سقف پاسخ MusicBrainz
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس music و کاتالوگ موسیقی آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 4 تلاش، 429/5xx/شبکه با backoff و `Retry-After` مثبت، بقیه 4xx فوری fail، بدنه بالای 5MiB رد، JSON خراب fail؛ در هر تلاش هم throttle ‏1 ثانیه‌ای اعمال می‌شود.
- جای زندگی: `baseProg/internal/services/music/musicbrainz.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGetJSONRetries429AndRetryAfter`, `TestGetJSONRetries5xxThenSucceeds`, `TestGetJSONRejects4xxWithoutRetry`, `TestGetJSONRejectsMalformedJSON`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تلاش مجدد، خطای منبع | retry, 429, 5xx

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): base فقط https روی musicbrainz.org و کاور فقط https روی coverartarchive.org است (http فقط loopback fixture) و redirect فقط هم‌میزبان است؛ Retry-After سقف‌دار، waitRate نوبت را زیر قفل رزرو می‌کند و timeout و maxPages سقف‌دار است.

## بخش JOKES

### LAW-BASEPROG-JOKES-01 — سه منبع، بدون کلید
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: providerها از کانفیگ انتخاب می‌شوند: `corpus` (فایل محلی)، `jokeapi`، `icanhazdadjoke`؛ هیچ‌کدام کلید API نمی‌خواهند؛ اگر هیچ providerای فعال نباشد ایجنت هست ولی هیچ‌کاری نمی‌کند و فقط log می‌زند؛ نام provider ناشناخته بی‌صدا نادیده گرفته می‌شود.
- جای زندگی: `baseProg/internal/services/jokes/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (انتخاب provider در New تست نشده)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: منبع، جوک، فعال‌سازی | provider, corpus, JokeAPI, dad joke

### LAW-BASEPROG-JOKES-02 — داده محلی corpus
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فایل JSON با یک language و license و attribution برای کل فایل و لیست jokes (text یا setup+delivery، category اختیاری با پیش‌فرض general، safe اختیاری با پیش‌فرض true)؛ هر چرخه فایل دوباره خوانده می‌شود و ویرایش دستی بدون restart اثر می‌کند؛ language/license خالی یعنی خطای کل فایل؛ رکورد خالی یا setup بدون delivery رد می‌شود؛ attribution در رکورد ذخیره نمی‌شود (فقط license).
- جای زندگی: `baseProg/internal/services/jokes/corpus.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestCorpusProviderParsesPersianUnicodeAndDefaults`, `TestCorpusProviderRejectsMissingLicenseOrLanguage`, `TestCorpusProviderSkipsEmptyRecords`, `TestCorpusProviderMissingFile`, `TestRealCorpusFileIsValidAndSafe`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جوک فارسی، فایل محلی، مجوز | local corpus, fa.json, license

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): corpus سقف اندازه فایل دارد و attribution و license و language نرمال ذخیره و عرضه می‌شود و شکل دوگانه text با setup/delivery نرمال می‌شود؛ حذف یا ناامن‌شدن در corpus در همان چرخه از Mongo و Elasticsearch حذف می‌شود.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): متن تکراری داخل خود فایل corpus با merge محدودکننده یکی می‌شود و safe:false در هر جای فایل بر safe:true همان متن برنده است؛ corpus با 0 جوک sync ناقص است و reconciliation حذف از روی آن اجرا نمی‌شود و corpus قبلی سالم می‌ماند.

### LAW-BASEPROG-JOKES-03 — JokeAPI
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فقط زبان‌های cs/de/en/es/fr/pt (فارسی ندارد و زبان نامعتبر بی‌صدا رد می‌شود، بدون تماس شبکه)؛ amount سقف 10 و پیش‌فرض 10؛ وقتی unsafe ممنوع است `safe-mode` فرستاده می‌شود؛ پاسخ error خود JokeAPI (حتی با HTTP ‏400) یعنی «جوکی نیست» نه شکست fetch؛ وضعیت HTTP اصلاً چک نمی‌شود و retry هم نیست؛ سقف خواندن بدنه 2MiB+1 بدون چک صریح اندازه.
- جای زندگی: `baseProg/internal/services/jokes/jokeapi.go`، `baseProg/internal/services/jokes/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestJokeAPIParsesWrappedShapeAndFieldsAllProvenance`, `TestJokeAPIRequestsSafeModeWhenConfigured`, `TestJokeAPIOmitsSafeModeWhenUnsafeAllowedAndPreservesUnsafeFlag`, `TestJokeAPISkipsUnsupportedLanguagesWithoutCallingRemote`, `TestJokeAPITreatsApplicationErrorAsEmptyNotFailure`, `TestJokeAPIRejectsMalformedJSON`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جوک انگلیسی، حالت امن | JokeAPI, safe-mode, language

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): وضعیت HTTP JokeAPI چک می‌شود: 429 و 5xx با retry محدود خطاست و 400 با error:true یعنی جوکی نیست؛ زبان برگشتی با زبان درخواستی مقابله و سقف بدنه صریح است و base فقط https روی v2.jokeapi.dev و dadjoke فقط https روی icanhazdadjoke.com است (http فقط loopback fixture) و redirect فقط هم‌میزبان است.

### LAW-BASEPROG-JOKES-04 — icanhazdadjoke
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: صفحه‌بندی `/search?limit=30` تا pages کانفیگ (پیش‌فرض کد 5) یا total_pages؛ همه با language=en و category=dad-joke و safe=true علامت می‌خورند (منبع فیلد ایمنی ندارد)؛ User-Agent اختیاری از کانفیگ؛ وضعیت غیر 2xx خطاست و retry نیست.
- جای زندگی: `baseProg/internal/services/jokes/dadjoke.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestDadJokeProviderPaginatesUntilTotalPages`, `TestDadJokeProviderRespectsPageLimit`, `TestDadJokeProviderDedupesIdenticalTextAcrossPages`, `TestDadJokeProviderRejectsBadStatus`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جوک بابایی، انگلیسی، امن | dad joke, safe, pagination

### LAW-BASEPROG-JOKES-05 — شناسه محتوایی و دیدوپ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: id هر جوک SHA-256 روی زبان کوچک‌حرف + متن نرمال‌شده (کوچک‌حرف، فاصله‌ها یکی) است؛ همان جوک از دو provider یا دو چرخه یک رکورد می‌شود و provider آخر (ترتیب corpus، jokeapi، dadjoke در merge) source/license/category/safe را بازنویسی می‌کند؛ نرمال‌سازی حروف فارسی/عربی (ی/ي، ک/ك، نیم‌فاصله) انجام نمی‌شود.
- جای زندگی: `baseProg/internal/services/jokes/model.go`، `baseProg/internal/services/jokes/agent.go`، `baseProg/internal/services/jokes/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestCorpusProviderStableContentIDsAcrossRuns`, `TestUpsertAllDedupesAndDetectsChanges`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: شناسه، تکراری، هش | content id, SHA-256, dedup
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): در dedup داخل هر provider و بین providerها در هر ترتیبی محدودکننده‌ترین safe برنده است و provider آخر دیگر safe را بازنویسی نمی‌کند؛ شناسه‌ای که هر منبعی ناامن علامت زده در all نمی‌ماند و upsert و index نمی‌شود.

### LAW-BASEPROG-JOKES-06 — دروازه ایمنی و پذیرش
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در ingestion جوک خالی، بالای 2000 بایت، یا بدون language/category/source/license رد می‌شود و جوک unsafe وقتی `AllowUnsafe` خاموش است اصلاً ذخیره نمی‌شود؛ در خواندن هم فقط وقتی AllowUnsafe روشن **و** درخواست صریح `safe:false` باشد فیلتر ایمنی برداشته می‌شود، وگرنه همیشه فقط safe؛ `item` جوک unsafe را با همان 404 ناشناخته جواب می‌دهد تا وجودش لو نرود.
- جای زندگی: `baseProg/internal/services/jokes/agent.go`، `baseProg/internal/services/jokes/service.go`، `baseProg/internal/services/jokes/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: فقط غیرمستقیم (`TestCategoriesSafeOnlyExcludesUnsafeOnlyCategories`, `TestRandomRespectsFilterAndCap`, `TestStoreSearchFiltersByLanguageCategoryAndSafetyViaElasticsearch`)؛ برای خود handlerها و resolveSafe و acceptable هیچ تستی نیست
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: امن، ناامن، سانسور، محتوا | safe, unsafe, moderation, allow unsafe، ایمنی جوک، حذف جوک ناامن | jokes safety gate, unsafe joke deletion

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): در merge محدودکننده‌ترین safe برنده است و hydrate دوباره safe و language و category را چک می‌کند؛ item جوک unsafe فقط با allowUnsafe و safe:false صریح برمی‌گردد و در غیر این صورت 404 است.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): نسخه امن بعدی در هیچ ترتیبی جوک ناامن را زنده نمی‌کند: داخل فایل corpus، داخل هر provider و بین providerها (امن اول و ناامن بعد یا برعکس) محدودکننده‌ترین safe برنده است و در چرخه موفق جوک ناامن از Mongo و Elasticsearch حذف و در hydrate و کش search عرضه نمی‌شود.

### LAW-BASEPROG-JOKES-07 — endpointها و شکل پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 4 endpoint: `random` پاسخ `{count, jokes}` با count پیش‌فرض 1 و سقف 10 و language پیش‌فرض از کانفیگ؛ `search` پاسخ `{count, jokes}` با limit سقف 200 و پیش‌فرض store ‏20 و language بدون پیش‌فرض؛ `item` یک Joke کامل با `{id}`؛ `categories` پاسخ `{count, categories}` مرتب‌شده؛ Joke یا text دارد یا setup+delivery، به‌همراه language/category/safe/source/license/updated_at.
- جای زندگی: `baseProg/internal/services/jokes/service.go`، `baseProg/internal/services/jokes/model.go`، `baseProg/internal/services/jokes/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: handlerها تست ندارند؛ store: `TestRandomRespectsFilterAndCap`, `TestCategoriesSafeOnlyExcludesUnsafeOnlyCategories`, `TestGetHidesNothingAtStoreLayer`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تصادفی، دسته‌بندی، جوک | random, categories, endpoint

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): پاسخ لیستی خالی [] است نه null؛ skip و طول q و language و category و id سقف دارد و language و category در ورودی و ذخیره lower و trim می‌شود.

### LAW-BASEPROG-JOKES-08 — search روی Elasticsearch، بقیه روی Mongo
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فقط search از ES (ایندکس `jokes`، آنالایزر persian + زیرفیلد standard، replicas صفر) می‌خواند و رکورد کامل را از Mongo hydrate می‌کند و ترتیب relevance را نگه می‌دارد؛ id یتیم ES بی‌صدا حذف می‌شود؛ ES نباشد search خطای 500 می‌دهد ولی random/item/categories سالم‌اند؛ ایندکس‌سازی هر چرخه برای همه جوک‌های پذیرفته‌شده تکرار می‌شود (self-healing) و best-effort است.
- جای زندگی: `baseProg/internal/services/jokes/elastic.go`، `baseProg/internal/services/jokes/store.go`، `baseProg/internal/services/jokes/agent.go`، `baseProg/internal/services/jokes/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestEnsureJokesIndexCreatesWithPersianMappingWhenMissing`, `TestEnsureJokesIndexSkipsCreateWhenAlreadyExists`, `TestEnsureJokesIndexTreatsConcurrentCreateRaceAsSuccess`, `TestEnsureJokesIndexReturnsErrorOnOtherFailures`, `TestIndexJokesSendsBulkNDJSONWithActionAndDocPerJoke`, `TestIndexJokesNoopsOnNilClientOrEmptyMap`, `TestIndexJokesLogsAndDoesNotPanicOnServerError`, `TestIndexJokesLogsPerItemFailuresWithoutFailingTheCycle`, `TestEsQueryBodyBuildsMultiMatchAndFilters`, `TestEsQueryBodyMatchesAllWhenQueryEmpty`, `TestStoreSearchMatchesFreeTextQueryAndHydratesFullRecordFromMongo`, `TestStoreSearchDropsIDsElasticsearchHasThatMongoDoesnt`, `TestStoreSearchReturnsClearErrorWhenElasticsearchNotConfigured`, `TestStoreSearchReturnsErrorOnElasticsearchFailureResponse`, `TestElasticsearchIntegration_EnsureIndexBulkIndexAndSearchRoundTrip` (integration، بدون ES واقعی skip)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: جست‌وجو، الاستیک، فارسی | Elasticsearch, search, persian analyzer

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): خطای Elasticsearch با بدنه خام به مشتری و لاگ نمی‌رسد؛ خواندن بدنه سقف‌دار و خطای عمومی ثابت و لاگ فقط وضعیت است.

### LAW-BASEPROG-JOKES-09 — چرخه sync و رویداد
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the durable outbox of NEWS-16 applies with its round-2 amendment: separate syncs publish separate events, poison relay never blocks fetch, dead-letter after the cap is kept. کلیدواژه: outbox جوک relay مسموم | jokes outbox poison relay dead letter
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): the Elasticsearch integration test is a CI gate with real infrastructure and a skip there fails the gate; a local skip is never green. Unregistered external connections fail the CI connection scan against laws/EXTERNAL-CONNECTIONS.md. کلیدواژه موج 2: اسکن CI اتصال ثبت نشده elasticsearch skip | wave2 ci scan unregistered connection elasticsearch skip gate
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: timeout پیش‌فرض چرخه 1 دقیقه؛ شکست یک provider فقط log می‌شود و بقیه ادامه می‌دهند و اگر هیچ جوکی نماند Run با nil (موفق) برمی‌گردد؛ تغییر = تفاوت بدون UpdatedAt؛ رویداد `events.jokes.updated` نقشه کامل Jokeهای تغییریافته است (بدون سقف اندازه)؛ حذف جوک از منبع هیچ‌جا اعمال نمی‌شود (نه Mongo، نه ES).
- جای زندگی: `baseProg/internal/services/jokes/agent.go`، `baseProg/internal/services/jokes/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برای خود syncAgent هیچ تستی نیست
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: همگام‌سازی، رویداد، حذف، چرخه شکست‌خورده | sync, event, updated, deletion, failed cycle no deletion

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): شکست همه providerها یا صفر جوک پذیرفته خطای چرخه است نه موفق؛ شمارش موفق و ردشده هر provider لاگ می‌شود و reconciliation corpus حذف را اعمال می‌کند.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): چرخه شکست‌خورده هیچ حذفی اعمال نمی‌کند و corpus قبلی سالم می‌ماند؛ حذف corpus و ناامن فقط بعد از موفقیت چرخه و بعد از upsert اعمال می‌شود و شناسه حاضر در all حذف نمی‌شود. corpus خالی sync ناقص است و حذف از روی آن اجرا نمی‌شود.

### LAW-BASEPROG-JOKES-10 — کش random/search
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس jokes و corpus آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر دو 10 ثانیه با کلید شامل همه فیلترها و safe (یا any) و count/limit/skip کش می‌شوند؛ یعنی random در پنجره 10 ثانیه‌ای برای همه صدا‌زننده‌های هم‌فیلتر همان جوک را برمی‌گرداند؛ item و categories کش ندارند.
- جای زندگی: `baseProg/internal/services/jokes/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، تصادفی تکراری | cache, random, TTL

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): random کش نمی‌شود تا جوک تکراری پنجره کش برنگردد؛ کلید کش search هش‌دار و بدون q متن ساده است و خطای Set لاگ می‌شود.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): کلید کش search نسخه‌دار است و چرخه‌ای که حذف یا تغییر اعمال می‌کند نسخه کش را بالا می‌برد تا جوک حذف‌شده یا ناامن از کش search تا پایان TTL عرضه نشود؛ کلیدهای بی‌نسخه قبلی خوانده نمی‌شوند.

## بخش FORTUNE

### LAW-BASEPROG-FORTUNE-01 — منبع گنجور، بدون کلید و بدون داده محلی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کل غزلیات حافظ از API عمومی Ganjoor (دسته ثابت 24، حدود 495 غزل) با یک درخواست فهرست + یک درخواست برای هر غزل و concurrency محدود (پیش‌فرض کد 8) sync می‌شود؛ کلید API ندارد و corpus محلی در مخزن نیست، پس قبل از اولین sync موفق همه endpointهای فال 404 می‌دهند.
- جای زندگی: `baseProg/internal/services/fortune/ganjoor.go`، `baseProg/internal/services/fortune/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchAllOrdersAndNormalizesVerses`, `TestHafezEmptyCorpusReturnsNotFound`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: حافظ، گنجور، غزل | Hafez, Ganjoor, ghazal, corpus

### LAW-BASEPROG-FORTUNE-02 — فقط متن اصیل، بدون تفسیر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: فقط عنوان و بیت‌ها (مرتب با vOrder، خط خالی حذف) و source/source_url/license عمومی ذخیره می‌شود؛ فیلدهای تفسیر/خلاصه گنجور عمداً خوانده نمی‌شوند و `interpretation` همیشه nil و در JSON غایب است؛ id به شکل `ganjoor-<poem_id>` و order جایگاه در دیوان است.
- جای زندگی: `baseProg/internal/services/fortune/ganjoor.go`، `baseProg/internal/services/fortune/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchAllOrdersAndNormalizesVerses`, `TestGetOmitsMissingInterpretation`, `TestItemReturnsDisclaimerAndCachesResponse`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تفسیر، تعبیر، متن اصیل | interpretation, public domain, verses

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): source_url فقط https روی ganjoor.net با path معتبر ساخته می‌شود و fullUrl بیگانه مثل @host یا //host رد و خالی می‌ماند؛ غزل با عنوان خالی یا همه بیت‌های خالی ذخیره نمی‌شود.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): source_url ذخیره‌شده در هر خواندن دوباره اعتبارسنجی می‌شود: daily و hafez و item و کش corpus و کش item و snapshot روزانه، و نشانی بیگانه سند قدیمی یا مسموم خالی عرضه می‌شود.

### LAW-BASEPROG-FORTUNE-03 — disclaimer اجباری
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر پاسخ hafez/daily/item و about متن ثابت فارسی disclaimer فرهنگی/سرگرمی را دارد و هیچ ورودی‌ای نمی‌تواند حذفش کند؛ انتخاب کاربر (random/daily) هرگز ذخیره یا منتشر نمی‌شود.
- جای زندگی: `baseProg/internal/services/fortune/model.go`، `baseProg/internal/services/fortune/service.go`، `baseProg/internal/services/fortune/agent.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestHafezReturnsDisclaimerAndMethod`, `TestDailySameSeedSameDateIsDeterministic`, `TestAboutIncludesDisclaimerSourceAndCount`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: هشدار، فرهنگی، سرگرمی | disclaimer, cultural, entertainment

### LAW-BASEPROG-FORTUNE-04 — endpointها و شکل پاسخ
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 4 endpoint: `hafez` غزل تصادفی با method=random و selected_at؛ `daily` با seed اختیاری و method=daily و date تهران؛ `item` با `{id}` بدون method/date/selected_at؛ `about` اطلاعات ثابت منبع/مجوز/تعداد/روش‌ها/دلیل نبود تفسیر؛ شکل Fortune شامل id/poem_id/order/title/verses/source/source_url/license و فیلدهای انتخاب؛ content_hash در JSON نمی‌آید.
- جای زندگی: `baseProg/internal/services/fortune/service.go`، `baseProg/internal/services/fortune/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestItemMissingIDIsBadRequest`, `TestItemUnknownIDIsNotFound`, `TestDailyEmptySeedIsValid`, `TestDailyRejectsInvalidJSON`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فال، روزانه، درباره | fortune, daily, about, endpoint

### LAW-BASEPROG-FORTUNE-05 — انتخاب تصادفی بی‌طرف
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: hafez با crypto/rand و rejection sampling روی کل corpus مرتب‌شده انتخاب می‌کند، بدون seed و ورودی شخصی؛ corpus خالی 404.
- جای زندگی: `baseProg/internal/services/fortune/select.go`، `baseProg/internal/services/fortune/service.go`، `baseProg/internal/services/fortune/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestRandomIndexBounds`, `TestHafezReturnsDisclaimerAndMethod`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: تصادفی، قرعه | random, crypto rand, unbiased

### LAW-BASEPROG-FORTUNE-06 — انتخاب روزانه دترمینیستیک تهران
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): an invalid or empty configured timezone is a loud degraded daily state, never a silent +03:30 or Asia/Tehran fallback; only missing tzdata for Asia/Tehran itself may use the fixed offset. کلیدواژه موج 2: timezone نامعتبر فال روزانه خطای بلند | wave2 invalid timezone fortune daily loud degraded
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: daily از SHA-256 روی `date|seed` ایندکس می‌سازد؛ همان seed و همان تاریخ تقویم تهران (منطقه زمانی کانفیگ، پیش‌فرض Asia/Tehran، نبود tzdata یعنی offset ثابت +03:30) همان غزل را می‌دهد و نیمه‌شب تهران عوض می‌شود؛ seed خالی یعنی فال مشترک همه؛ seed حداکثر 128 بایت (در کد len بایتی، نه کاراکتر) و هیچ‌جا ذخیره/log نمی‌شود و از هویت/کلید ساخته نمی‌شود.
- جای زندگی: `baseProg/internal/services/fortune/select.go`، `baseProg/internal/services/fortune/calendar.go`، `baseProg/internal/services/fortune/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestDailyIndexBoundsAndDeterminism`, `TestDailyIndexRollsOverAcrossDates`, `TestDailyIndexVariesBySeed`, `TestValidateSeed`, `TestTehranDateRollover`, `TestLoadTehranLocationFallback`, `TestTehranDateFixedZoneFallback`, `TestDailyRejectsOverlongSeed`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: فال روزانه، تهران، بذر | daily, Tehran, seed, deterministic، فال روزانه پایدار، snapshot روزانه | stable daily fortune, daily snapshot

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): daily بر اساس snapshot پایدار همان روز تهران است و sync ناقص یا کامل در میانه روز غزل روزانه را عوض نمی‌کند؛ timezone نامعتبر یا خالی خطای بلند است و فقط نبود tzdata برای Asia/Tehran fallback ثابت دارد.

### LAW-BASEPROG-FORTUNE-07 — چرخه sync و بودجه زمانی جدا
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: fetch و store هرکدام timeout جدا (پیش‌فرض 5 دقیقه) می‌گیرند؛ شکست جزئی fetch غزل‌های موفق را برمی‌گرداند و فقط صفر موفق یا فهرست خالی خطاست (تعداد شکست‌ها log نمی‌شود)؛ retry برای گنجور نیست و سقف خواندن هر پاسخ 5MiB بدون چک صریح است.
- جای زندگی: `baseProg/internal/services/fortune/agent.go`، `baseProg/internal/services/fortune/ganjoor.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestFetchAllPartialFailureStillReturnsSuccessfulPoems`, `TestFetchAllEmptyCatalogErrors`, `TestFetchAllAllPoemsFailErrors`, `TestGanjoorClientHonorsContextTimeout`, `TestAgentPropagatesFetchError`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: همگام‌سازی، شکست جزئی | sync, partial failure, timeout

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): sync ناقص خطای صریح با شمارش موفق و ردشده است و corpus ناقص جای corpus کامل نمی‌نشیند؛ base فقط https روی api.ganjoor.net است (http فقط loopback fixture) و redirect فقط هم‌میزبان و retry و throttle و concurrency سقف‌دار است.

### LAW-BASEPROG-FORTUNE-08 — تشخیص تغییر، کش و رویداد
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the durable outbox of NEWS-16 applies with its round-2 amendment: a deletion-only sync publishes {} as its own event every time, never suppressed by an earlier identical sent event; poison relay never blocks fetch. کلیدواژه: outbox فال حذف‌تنها رویداد تکراری | fortune outbox deletion-only duplicate event
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): fortune corpus loading is singleflight-bounded and its event uses the durable outbox; deletion-only sync still invalidates caches and relays its event. کلیدواژه موج 2: singleflight corpus فال outbox حذف تنها | wave2 fortune corpus singleflight outbox deletion
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تغییر فقط با ContentHash (SHA-256 عنوان+بیت‌ها به ترتیب) سنجیده می‌شود؛ فقط وقتی تغییری هست کش corpus (`fortune:corpus`، TTL ‏10 دقیقه) باطل و `events.fortune.updated` با نقشه کامل غزل‌های تغییریافته منتشر می‌شود؛ کش item ‏1 ساعت است و با تغییر corpus باطل نمی‌شود؛ حذف غزل از گنجور اعمال نمی‌شود.
- جای زندگی: `baseProg/internal/services/fortune/model.go`، `baseProg/internal/services/fortune/store.go`، `baseProg/internal/services/fortune/agent.go`، `baseProg/internal/services/fortune/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestCanonicalHashStable`, `TestCanonicalHashChangesWithContent`, `TestCanonicalHashPreservesPersianText`, `TestUpsertAllReportsNewAndUnchangedByContentHash`, `TestAgentPublishesOnlyOnChangeAndInvalidatesCache`, `TestGetAllAndCountPreserveOrderAndPersianText`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، رویداد، هش محتوا، حذف غزل و باطل‌سازی کش | cache invalidation, event, content hash, fortune deletion cache

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): تشخیص تغییر شامل order و source_url و license و provenance است و کش corpus و itemهای تغییریافته هر دو باطل می‌شود؛ نوشتن زیر نگهبان diskcap سقف 2000000000 بایت است.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): حذف غزل هم تغییر شمرده می‌شود؛ حذف‌تنها کش corpus و کش item غزل حذف‌شده را باطل و نسخه کش corpus را بالا می‌برد و رویداد منتشر می‌کند تا غزل حذف‌شده تا پایان TTL عرضه نشود. نقشه رویداد فقط غزل‌های تازه و تغییریافته است و غزل حذف‌شده در آن نیست تا مصرف‌کننده آن را زنده نکند؛ در حذف‌تنها نقشه خالی نشانه تغییر corpus است.

### LAW-BASEPROG-FORTUNE-09 — یکتایی order و poem_id
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس fortune و فال آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: روی هر دو ایندکس unique هست و corpus همیشه با order صعودی خوانده می‌شود؛ همین ترتیب مبنای ایندکس random/daily است، پس تغییر اندازه یا ترتیب corpus نتیجه daily همان روز را عوض می‌کند.
- جای زندگی: `baseProg/internal/services/fortune/store.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGetAllAndCountPreserveOrderAndPersianText`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ترتیب دیوان، یکتا، حذف و جابه‌جایی order | order, unique index, divan, fortune order shift deletion

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): جابه‌جایی order با order موقت منفی و بعد order نهایی انجام می‌شود تا ایندکس یکتا sync را قفل نکند و هویت poem با id درخواستی مقابله می‌شود.
- اصلاحیه دور 2 موج 1 در 2027-01-01 (فقط commit محلی و بدون push): در حذف و جابه‌جایی هم‌زمان همه رکوردهای موجود شامل غزل حذف‌شده اول به order موقت منفی یکتا می‌روند، بعد غزل‌های تازه order نهایی می‌گیرند و بعد stale حذف می‌شود؛ حذف 1 غزل و بالا آمدن همه بعدی‌ها و تکرار همان چرخه بدون قفل ایندکس یکتا کار می‌کند و داده سالم می‌ماند. order نهایی تکراری پیش از هر نوشتن رد می‌شود.

## بخش WEATHER

### LAW-BASEPROG-WEATHER-01 — درخواست‌محور، بدون ایجنت و رویداد و Mongo
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `Agents()` همیشه nil است، هیچ رویدادی منتشر نمی‌شود، ذخیره‌ای جز کش Redis نیست و هر endpoint مستقیم از Open-Meteo می‌خواند؛ provider ناشناخته در کانفیگ فقط log می‌شود و به open-meteo برمی‌گردد.
- جای زندگی: `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ندارد (nil بودن Agents و fallback provider تست نشده)
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: بدون ایجنت، درخواست‌محور | request-driven, no agent, no event

### LAW-BASEPROG-WEATHER-02 — منبع بدون کلید
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سه میزبان Open-Meteo از کانفیگ (forecast/geocoding/air-quality) بدون هیچ کلید یا هدر احراز؛ فقط `Accept: application/json`.
- جای زندگی: `baseProg/internal/services/weather/openmeteo.go`، `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestCurrentParsesUnitsAndWeatherCode`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اوپن‌متئو، بدون کلید | Open-Meteo, keyless

### LAW-BASEPROG-WEATHER-03 — endpointها و ثبت مشروط air-quality
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: `geocode` و `current` و `forecast` همیشه؛ `air-quality` فقط وقتی در کانفیگ فعال باشد اصلاً ثبت می‌شود (خاموش یعنی endpoint وجود ندارد، نه خطای غیرفعال).
- جای زندگی: `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestAirQualityEndpointOnlyRegisteredWhenEnabled`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کیفیت هوا، فعال‌سازی | air quality, endpoint gating

### LAW-BASEPROG-WEATHER-04 — geocode
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: name اجباری، count پیش‌فرض 10 و سقف 50 (منفی/صفر یعنی 10، نه خطا)، language پیش‌فرض en و فقط با الگوی توکن حداکثر 35 کاراکتر چک می‌شود (نه دقیقاً 2 حرف)؛ پاسخ `{count, locations}` و نام مبهم چند نتیجه می‌دهد؛ نتیجه خراب provider (id/نام/مختصات نامعتبر) حذف می‌شود و نبود نتیجه خطا نیست؛ disclaimer ندارد.
- جای زندگی: `baseProg/internal/services/weather/service.go`، `baseProg/internal/services/weather/openmeteo.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGeocodeRequiresName`, `TestGeocodeReturnsAmbiguousResults`, `TestGeocodeCachesAcrossCalls`, `TestSearchReturnsAmbiguousResultsAndDropsMalformed`, `TestSearchNoResultsIsNotAnError`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: مکان‌یابی، شهر، مختصات | geocode, location search, ambiguous

### LAW-BASEPROG-WEATHER-05 — تعیین مکان
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: یا lat+lon با هم (lat در بازه 90- تا 90، lon در بازه 180- تا 180) یا location_id مثبت از geocode؛ اگر هر دو داده شوند lat/lon برنده است و location_id نادیده گرفته می‌شود (خطا نیست)؛ هیچ‌کدام یعنی 400؛ URL دلخواه از کاربر پذیرفته نمی‌شود.
- جای زندگی: `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestResolveLocationRejectsOutOfRangeLatLon`, `TestResolveLocationRequiresLatLonOrLocationID`, `TestResolveLocationByIDUsesProviderAndCaches`, `TestLatLonTakesPrecedenceOverLocationID`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: عرض جغرافیایی، شناسه مکان | latitude, longitude, location_id

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): NaN و Inf در lat و lon به صورت رشته و عدد رد می‌شود و طول name و language سقف دارد و language توکن محدود است.

### LAW-BASEPROG-WEATHER-06 — واحدها و timezone صریح
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: temperature_unit فقط celsius/fahrenheit (پیش‌فرض celsius)، wind_speed_unit فقط kmh/mph/ms/kn (پیش‌فرض kmh)، precipitation_unit فقط mm/inch (پیش‌فرض mm)، timezone پیش‌فرض auto و با الگوی توکن حداکثر 64 کاراکتر؛ واحدهای استفاده‌شده و timezone حل‌شده و utc_offset_seconds در پاسخ echo می‌شوند.
- جای زندگی: `baseProg/internal/services/weather/service.go`، `baseProg/internal/services/weather/model.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestUnitsDefaultAndValidation`, `TestUnitsFahrenheitAndMphAccepted`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: واحد، سانتی‌گراد، فارنهایت، منطقه زمانی | units, celsius, fahrenheit, timezone

### LAW-BASEPROG-WEATHER-07 — شکل پاسخ current/forecast/air-quality و disclaimer
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سه disclaimer ثابت غیراضطراری دارند؛ current پاسخ latitude/longitude/timezone/utc_offset_seconds/units/current/disclaimer؛ forecast به‌علاوه days و آرایه‌های موازی hourly/daily فقط با فیلدهای درخواستی؛ air-quality پاسخ air_quality با شاخص‌ها؛ کد هوای WMO خام همیشه کنار weather_text می‌آید و کد ناشناخته «unknown weather code» می‌شود.
- جای زندگی: `baseProg/internal/services/weather/model.go`، `baseProg/internal/services/weather/service.go`، `baseProg/internal/services/weather/openmeteo.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestForecastAndCurrentCarryDisclaimer`, `TestWeatherTextNeverDropsUnknownCode`, `TestForecastPopulatesOnlyRequestedFields`, `TestAirQualityParsesFields`, `TestCurrentRejectsMalformedResponse`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: پیش‌بینی، دما، کد هوا، هشدار | forecast, current, weather code, disclaimer

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): پاسخ provider اعتبارسنجی می‌شود: طول آرایه‌های موازی با time برابر و null در عددها رد و timezone غیرخالی و utc_offset_seconds در بازه معتبر و تاریخ daily معتبر است و هویت GetByID مقابله می‌شود.

### LAW-BASEPROG-WEATHER-08 — سقف forecast و allow-list فیلدها
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: days پیش‌فرض 7، منفی 400، بالای 16 هم 400 (بریده نمی‌شود، با اینکه کامنت کد می‌گوید clamp)؛ hourly/daily/fields فقط از allow-list ثابت (6 فیلد ساعتی، 6 روزانه، 8 کیفیت هوا) با پیش‌فرض‌های مشخص و فیلد ناشناخته 400؛ تکراری‌ها حذف می‌شوند.
- جای زندگی: `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestForecastCapsAtSixteenDays`, `TestForecastRejectsNegativeDays`, `TestForecastRejectsUnknownField`, `TestForecastDaysWithinRangeReachesProvider`, `TestAirQualityFieldAllowList`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: افق پیش‌بینی، فیلد مجاز | forecast days, allow-list, fields

### LAW-BASEPROG-WEATHER-09 — کش fail-open با TTL ثابت
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): shared singleflight (svcx Flight) recovers a leader panic: the panic becomes an error for the leader and every waiter, the key is freed, and a later call with the same key runs fresh; a panicking leader never locks the key or its waiters. کلیدواژه: singleflight panic رهبر | flight panic recover waiter freed
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): weather cache misses are singleflight-bounded per cache key and the cached reply still echoes the current caller coordinates. کلیدواژه موج 2: singleflight کش هواشناسی مختصات | wave2 weather cache singleflight coordinates echo
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: geocode و location_id ‏24 ساعت، current ‏5 دقیقه، forecast و air-quality ‏15 دقیقه؛ کلید شامل مختصات گرد‌شده تا 4 رقم اعشار و واحدها و timezone و فیلدها و days است؛ Redis نباشد یا خطا بدهد پاسخ تازه از provider می‌آید.
- جای زندگی: `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestCurrentCacheKeySeparatesCoordinatesUnitsAndTimezone`, `TestForecastCacheKeySeparatesFieldsAndDays`, `TestFailsOpenWhenRedisUnavailable`, `TestGeocodeCachesAcrossCalls`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کش، تی‌تی‌ال، ردیس | cache, TTL, fail open

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): پاسخ کش‌شده مختصات درخواست جاری را echo می‌کند و مختصات نفر اول به نفر دوم نمی‌رسد؛ خطای Set کش لاگ می‌شود.

### LAW-BASEPROG-WEATHER-10 — retry و نگاشت خطای provider
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس weather و داده آب‌وهوای آن. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: 4 تلاش برای شبکه/429/5xx با backoff، 4xx دیگر فوری؛ سقف بدنه 2MiB؛ خطای provider با reason خودش به صورت providerError برمی‌گردد و در service **همه** providerErrorها (از جمله 429/5xx بعد از retry و 404) به ErrBadRequest نگاشت می‌شوند، فقط خطای غیر-provider (شبکه/ decode) 500 می‌شود.
- جای زندگی: `baseProg/internal/services/weather/openmeteo.go`، `baseProg/internal/services/weather/service.go`
- چرا و منبع: برگه منشی E؛ حکم نهایی در E و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: `TestGetJSONRetries429ThenSucceeds`, `TestGetJSONDoesNotRetry400`, `TestGetJSONRejectsMalformedJSON`, `TestGetByIDReturnsProviderErrorOnUnknownID`, `TestProviderErrorMapsToBadRequest`, `TestProviderNetworkErrorIsNotBadRequest`
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: خطای منبع، تلاش مجدد | provider error, retry, bad request، خطای هواشناسی، قطعی منبع هوا | weather provider error mapping, provider outage

- اصلاحیه 2027-01-01 (موج 1 movies و music و jokes و fortune و weather، فقط commit محلی و بدون push): نگاشت خطا بر اساس وضعیت است: 4xx ورودی به جز 404 مکان و 429 برابر 400 و 404 مکان برابر not found و 429 و 5xx و شبکه برابر unavailable داخلی است و reason خام provider فقط لاگ داخلی بریده‌شده است و به مشتری نمی‌رسد؛ baseها فقط https روی api.open-meteo.com و geocoding-api.open-meteo.com و air-quality-api.open-meteo.com هستند (http فقط loopback fixture) و redirect فقط هم‌میزبان و Retry-After سقف‌دار است.

## بخش USE

### LAW-BASEPROG-USE-01 — baseprog خانه مشترک همه پروژه‌های مالک است؛ نیاز مشترک یک بار آنجا ساخته می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: baseprog برای کل پروژه‌های مالک است؛ هر نیاز مشترک یک بار آنجا اضافه می‌شود و همه پروژه‌ها از همان استفاده می‌کنند. سیم‌کشی موازی، نسخه تکراری و ساخت دوباره همان قابلیت در پروژه مصرف‌کننده ممنوع است. تکرارهای موجود نقص‌اند، نه استثنا.
- جای زندگی: `baseProg/cmd/server/main.go` — خانه مشترک در ثبت سرویس‌ها؛ سند حاکم laws/USAGE.md است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: تکرارهای موجود نقص‌اند، نه استثنا.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: خانه مشترک، نیاز مشترک، بدون سیم‌کشی موازی، بدون نسخه تکراری | shared home, single implementation, no parallel wiring, no duplicate

### LAW-BASEPROG-USE-02 — استفاده فقط طبق قرارداد مصوب: هر سرویس و پروژه از baseprog فقط از مسیر مجاز استفاده می‌کند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سند قرارداد استفاده `laws/USAGE.md` مرجع رسمی است. هر سرویس یا پروژه فقط طبق قوانین مصوب از baseprog استفاده می‌کند و مسیر مجاز هر مصرف‌کننده در همان سند نام برده می‌شود؛ مسیری که در سند نیست مجاز نیست. نبود فایل سند در این چرخه نقص P1-42 است و ممنوعیت از همین حالا حاکم است.
- جای زندگی: سند رسمی laws/USAGE.md؛ مسیر مجاز هر مصرف‌کننده همان‌جا نام برده می‌شود
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: در متن قانون نقص رفتار فعلی ثبت شده است؛ اصلاح آن در صف ساخت و laws/reports/defects.md است و approved بودن قانون به معنای تأیید رفتار فعلی نیست.
- کلیدواژه: سند قرارداد استفاده، مسیر مجاز مصرف‌کننده | usage rules, allowed consumer path, laws/USAGE.md

### LAW-BASEPROG-USE-03 — قرارداد مصرف‌کننده نسخه‌دار است و این چرخه روی نسخه 1 قفل است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: قرارداد هر مصرف‌کننده نسخه‌دار است و نسخه این چرخه نسخه 1 است؛ مصرف‌کننده نسخه‌اش را صریح اعلام می‌کند و تغییر ناسازگار بدون نسخه تازه و انتشار قانون انجام نمی‌شود.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go` — نسخه v1 در subjectهای svc.v1 و بخش نسخه 1 در laws/USAGE.md
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: قرارداد نسخه‌دار، قفل نسخه، سازگاری | versioned contract, version pin, svc.v1, compatibility

### LAW-BASEPROG-USE-04 — هویت مصرف‌کننده فقط از credential خودش می‌آید، هرگز از بدنه درخواست
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هویت مصرف‌کننده فقط از credential خودش می‌آید، نه از بدنه یا query. هر فیلد هویتی در بدنه یا نادیده گرفته می‌شود یا درخواست رد می‌شود؛ اعتماد به بدنه جعل هویت است.
- جای زندگی: `baseProg/internal/core/transport/httpapi/auth.go` — هویت HTTP از هدر؛ هویت NATS هنوز ساخته نشده و نقص است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: هویت از credential، نه از بدنه، جعل هویت | identity from credential, never from body, impersonation

### LAW-BASEPROG-USE-05 — سهمیه و scope هر مصرف‌کننده جدا، صریح و پیش‌فرض بسته است
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: سهمیه plan در کد هست ولی scope نیست؛ مدل scope و پیش‌فرض بسته تصمیم مالک و ساخت می‌خواهد. برنامه ساخت: scope per service/endpoint در store کلید، چک در middleware، تست رد پیش‌فرض، انتشار به مصرف‌کننده‌ها.
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سهمیه و scope هر مصرف‌کننده جدا و صریح است و پیش‌فرض بسته است. سهمیه plan فعلی به‌تنهایی scope نیست؛ تا ساخته شدن scope، فروش یا واگذاری بیرونی بسته است.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go` — رکورد کلید امروز فقط plan دارد؛ scope هنوز ساخته نشده
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: سهمیه plan در کد هست ولی scope نیست؛ مدل scope و پیش‌فرض بسته تصمیم مالک و ساخت می‌خواهد. برنامه ساخت: scope per service/endpoint در store کلید، چک در middleware، تست رد پیش‌فرض، انتشار به مصرف‌کننده‌ها.
- کلیدواژه: سهمیه، دامنه دسترسی، پیش‌فرض بسته | quota, scope, default deny, per-consumer limit

### LAW-BASEPROG-USE-06 — کلید API مصرف‌کننده: فقط هدر، فقط هش در ذخیره، ساخت و لغو حسابرسی‌پذیر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: کلید هر مصرف‌کننده فقط در هدر می‌آید، خام آن هرگز ذخیره و فهرست و لاگ نمی‌شود، ساخت و لغو آن حسابرسی‌پذیر است و کلید یک مصرف‌کننده هویت مصرف‌کننده دیگر نمی‌شود.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/core/transport/httpapi/auth.go` — ذخیره هش کلید و خواندن هدر
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کلید API، هدر کلید، هش کلید، لغو کلید | api key, key header, hashed key, key revocation

### LAW-BASEPROG-USE-07 — نرخ TON در مسیر پولی با کهنگی بیش از 5 دقیقه fail-closed است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در مسیر پولی، نرخ TON از نماد gram با واحد صریح IRT خوانده می‌شود و اگر سن نرخ مؤثر بیش از 5 دقیقه باشد، یا نرخ نباشد، یا واحد و تازگی معلوم نباشد، مسیر fail-closed متوقف می‌شود. جایگزین حدسی، نرخ قبلی مصرف‌کننده و عدد ثابت ممنوع است. مصرف‌کننده هنگام مصرف مستقیم می‌خواند و فقط به رویداد تکیه نمی‌کند.
- جای زندگی: `baseProg/internal/services/currency/service.go` — خواندن نماد gram در currency؛ گیت تازگی سمت مصرف‌کننده و اصلاح سن در currency لازم است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نرخ TON، مسیر پولی، کهنگی 5 دقیقه، توقف امن | ton rate, money path, 5 minute staleness, fail closed, gram IRT

### LAW-BASEPROG-USE-08 — دور زدن baseprog ممنوع: نه Redis و Mongo و منبع بیرونی مستقیم، نه کپی قانون در مصرف‌کننده
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: دور زدن ممنوع است: اتصال مستقیم مصرف‌کننده به Redis و Mongo و منبع بیرونی برای همان نیاز، خواندن کلید خام و منبع داخلی، و کپی کردن متن قانون یا منطق baseprog در کد مصرف‌کننده ممنوع است. مصرف‌کننده به قانون ارجاع می‌دهد، آن را کپی نمی‌کند.
- جای زندگی: سند laws/USAGE.md؛ هیچ مسیر مستقیمی به Redis و Mongo و منبع بیرونی برای مصرف‌کننده باز نیست
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: دور زدن ممنوع، اتصال مستقیم ممنوع، کپی قانون ممنوع | no bypass, no direct redis, no direct mongo, no copied law

### LAW-BASEPROG-USE-09 — مصرف‌کننده تازه اول سند استفاده و قوانین نسخه و رجیستری انتشار را می‌خواند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ترتیب خواندن مصرف‌کننده تازه: اول `laws/USAGE.md`، بعد قوانین همان نسخه، بعد `laws/PROPAGATION.md` و وضعیت خودش، بعد قرارداد endpoint و تست قرارداد. پیش از این ترتیب، اتصال تازه مجاز نیست.
- جای زندگی: ترتیب خواندن در laws/USAGE.md و laws/PROPAGATION.md
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ترتیب خواندن مصرف‌کننده تازه، شروع مصرف‌کننده | new consumer reading order, onboarding order

### LAW-BASEPROG-USE-10 — انتشار قانون: هر قانون مصوب به همه پروژه‌های استفاده‌کننده داده و در آن‌ها اعمال می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر قانون مصوب baseprog به همه پروژه‌های استفاده‌کننده داده و در آن‌ها اعمال می‌شود. رجیستری `laws/PROPAGATION.md` برای هر قانون، نسخه قانون، گیرنده‌ها و وضعیت اعمال هر گیرنده (applied یا pending یا blocked با دلیل) را نگه می‌دارد؛ قانون بدون وضعیت گیرنده کامل نیست.
- جای زندگی: رجیستری laws/PROPAGATION.md
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: انتشار قانون، رجیستری انتشار، وضعیت اعمال گیرنده | law propagation, propagation registry, recipient applied status, laws/PROPAGATION.md

### LAW-BASEPROG-USE-11 — قوانین نسخه 1 جدا نگه داشته می‌شوند و تاریخچه هیچ نسخه‌ای پاک نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه پروژه‌ها و سرویس‌های مصرف‌کننده baseprog و خود baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: قوانین هر نسخه جدا نگه داشته می‌شوند؛ نسخه این چرخه نسخه 1 است و نسخه تازه، متن نسخه قبلی را بازنویسی یا پاک نمی‌کند. تاریخچه قانون و انتشار پاک نمی‌شود.
- جای زندگی: بخش نسخه 1 در laws/USAGE.md و تاریخچه همین رجیستری
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ، تاریخچه نسخه‌ها، بدون بازنویسی | , version history, no overwrite

## بخش TELEGRAM

### LAW-BASEPROG-TELEGRAM-09 — بخش اکانت‌های تلگرامی داخل baseprog است و مصرف‌کننده فقط نتیجه مجاز می‌گیرد
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: بخش اکانت‌های تلگرامی داخل baseprog است. مصرف‌کننده فقط نتیجه مجاز از قرارداد رسمی می‌گیرد، مثل وضعیت یا خروجی عملیات تأییدشده؛ خود اکانت و credential و session به مصرف‌کننده داده نمی‌شود.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست مستقیمی در برگه منشی برای این قانون ثبت نشده است؛ نبود تست نقص اثبات است، نه دلیل بی‌اعتباری هنجار.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: اکانت تلگرامی داخل baseprog، اجاره انحصاری مدت‌دار، credential مهرشده، نتیجه مجاز | telegram account lease inside baseprog, exclusive timed lease, sealed credential, authorized result only
- اصلاحیه موج 1: هسته بخش اکانت داخل telegram baseprog با داده تستی ساخته شد (مدل اکانت و اجاره و حسابرسی در account.go) و مصرف‌کننده فقط نتیجه مجاز می‌گیرد؛ سرویس فعلی telegram همچنان price notifier است و اکانت واقعی و اتصال MTProto و واگذاری واقعی تا تصمیم‌های مالک 1 و 2 دادگاه و اثبات امن‌سازی ممنوع و ساخته فرض نمی‌شود.

### LAW-BASEPROG-TELEGRAM-10 — credential و session اکانت هرگز متن ساده و هرگز بیرون مسیر مجاز baseprog نمی‌رود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: credential و session هرگز متن ساده ذخیره یا جابه‌جا نمی‌شود و هرگز بیرون مسیر مجاز baseprog نمی‌رود؛ نه در لاگ، نه در پاسخ، نه در رویداد، نه در سند و گزارش. الگوی توکن بات فعلی مبنای ساخت اکانت نیست.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نشست مهرشده، اطلاعات ورود، هرگز متن ساده | sealed session, credential, never plaintext, never outside allowed path
- اصلاحیه موج 1: credential و session فقط مهرشده AES-GCM با کلید بیرون از رکورد نگه داشته می‌شود و متن ساده در ذخیره و پاسخ و رویداد و لاگ و حسابرسی نمی‌آید؛ بازکردن مهر فقط داخل همین بخش است و نتیجه مجاز بیرون می‌رود.

### LAW-BASEPROG-TELEGRAM-11 — اجاره اختصاصی اکانت: یک سرویس تا آزادسازی مالک یا همان سرویس مالک اجاره است
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: در کد فعلی هیچ lease نیست؛ طراحی مصوب مالک است. برنامه ساخت: مدل اجاره اختصاصی در بخش اکانت baseprog با قفل یکتا و تست واگذاری دوم.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اجاره اختصاصی کامل یعنی یک اکانت فقط برای یک سرویس، مثل آنتی‌اسپم، تا وقتی مالک یا همان سرویس آزادش کند؛ در این مدت هیچ گیرنده دیگری ندارد.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: در کد فعلی هیچ lease نیست؛ طراحی مصوب مالک است. برنامه ساخت: مدل اجاره اختصاصی در بخش اکانت baseprog با قفل یکتا و تست واگذاری دوم.
- کلیدواژه: اجاره اختصاصی اکانت، اختصاصی کامل، آزادسازی مالک | exclusive account lease, fully exclusive, owner release
- اصلاحیه موج 1: اجاره انحصاری در هسته اکانت با قفل اتمیک per account ساخته و با داده تستی اثبات شد؛ آزادسازی فقط مالک اجاره یا اپراتور داخلی است.

### LAW-BASEPROG-TELEGRAM-12 — اجاره مدت‌دار اکانت شروع و پایان دارد و در پایان خودکار آزاد می‌شود
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: در کد فعلی هیچ lease مدت‌دار نیست. برنامه ساخت: شروع/پایان، آزادسازی خودکار زمان‌بندی‌شده و تست انقضا با ساعت تستی.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اجاره مدت‌دار شروع و پایان صریح دارد و در پایان خودکار آزاد می‌شود؛ ادامه کار پس از پایان بدون تمدید مجاز نیست.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: در کد فعلی هیچ lease مدت‌دار نیست. برنامه ساخت: شروع/پایان، آزادسازی خودکار زمان‌بندی‌شده و تست انقضا با ساعت تستی.
- کلیدواژه: اجاره مدت‌دار، شروع و پایان، آزاد شدن خودکار | timed lease, start and end, automatic release
- اصلاحیه موج 1: اجاره مدت‌دار شروع و پایان صریح دارد و در پایان خودکار آزاد می‌شود؛ تمدید فقط پیش از انقضا و توسط همان گیرنده است.
- اصلاحیه دور 2 موج 1: مدت منفی اجاره نامعتبر و رد صریح است و هرگز اجاره بی‌پایان انحصاری نمی‌شود؛ مدت صفر فقط معنای اختصاصی تا آزادسازی دارد.

### LAW-BASEPROG-TELEGRAM-13 — واگذاری هم‌زمان یک اکانت ممنوع است؛ درخواست دوم رد یا صف می‌شود
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: قفل واگذاری و سیاست رد/صف در کد نیست و انتخاب رد یا صف تصمیم مالک است. برنامه ساخت پس از تصمیم: قفل اتمیک per account و تست هم‌زمانی.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: واگذاری هم‌زمان یک اکانت به دو گیرنده ممنوع است؛ درخواست دوم طبق تصمیم مالک یا رد می‌شود یا در صف می‌ماند و تا آزادسازی و امن‌سازی، تحویل نمی‌گیرد.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: قفل واگذاری و سیاست رد/صف در کد نیست و انتخاب رد یا صف تصمیم مالک است. برنامه ساخت پس از تصمیم: قفل اتمیک per account و تست هم‌زمانی.
- کلیدواژه: واگذاری هم‌زمان ممنوع، درخواست دوم، رد یا صف | no simultaneous assignment, second request, reject or queue
- اصلاحیه موج 1: درخواست دوم هم‌زمان پیش‌فرض بسته رد می‌شود تا تصمیم مالک رد یا صف؛ صف ساخته فرض نمی‌شود و واگذاری هم‌زمان هرگز رخ نمی‌دهد.

### LAW-BASEPROG-TELEGRAM-14 — چرخه اجاره: رزرو، تحویل، تمدید پیش از انقضا، لغو، انقضا و قطع گیرنده قبلی
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: چرخه رزرو تا قطع گیرنده قبلی در کد نیست. برنامه ساخت: ماشین حالت اجاره با گذارهای مجاز و تست هر گذار و لغو/انقضا.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: چرخه اجاره رزرو، تحویل، تمدید پیش از انقضا، لغو، انقضا و قطع دسترسی گیرنده قبلی است؛ هر گذار وضعیت و زمان و هویت گیرنده را ثبت می‌کند و گذار بیرون این چرخه مجاز نیست.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: چرخه رزرو تا قطع گیرنده قبلی در کد نیست. برنامه ساخت: ماشین حالت اجاره با گذارهای مجاز و تست هر گذار و لغو/انقضا.
- کلیدواژه: چرخه اجاره، رزرو و تحویل، تمدید پیش از انقضا، قطع گیرنده قبلی | lease lifecycle, reserve and deliver, renew before expiry, revoke previous holder
- اصلاحیه موج 1: ماشین حالت رزرو و تحویل و تمدید و لغو و انقضا و قطع گیرنده قبلی با گذار مجاز و تست هر گذار ساخته شد؛ گذار بیرون چرخه رد است.

### LAW-BASEPROG-TELEGRAM-15 — تحویل امن اکانت: امن‌سازی نشست پیش از واگذاری بعدی و هویت گیرنده از credential خودش
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: روش امن‌سازی نشست هنوز اثبات نشده و تصمیم امنیتی مالک می‌خواهد. برنامه ساخت: قطع نشست‌های قبلی/ورود دوباره طبق روش مصوب و تست اینکه گیرنده بعدی رد قبلی را نمی‌بیند.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پیش از واگذاری بعدی، نشست امن‌سازی می‌شود تا گیرنده قبلی دیگر دسترسی نداشته باشد و گیرنده تازه رد و دسترسی قبلی را نبیند؛ هویت گیرنده از credential خودش می‌آید، نه از بدنه درخواست.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: روش امن‌سازی نشست هنوز اثبات نشده و تصمیم امنیتی مالک می‌خواهد. برنامه ساخت: قطع نشست‌های قبلی/ورود دوباره طبق روش مصوب و تست اینکه گیرنده بعدی رد قبلی را نمی‌بیند.
- کلیدواژه: تحویل امن، امن‌سازی نشست، هویت گیرنده | secure handover, session sanitization, holder identity
- اصلاحیه موج 1: تحویل بعدی بدون اثبات امن‌سازی نشست ثبت‌شده رد می‌شود؛ روش امن‌سازی و اثبات روی اکانت تستی مالک تصمیم مالک 2 است و تا آن تحویل واقعی ممنوع است و گیرنده بعدی رد قبلی را نمی‌بیند.
- اصلاحیه دور 2 موج 1: ثبت امن‌سازی actor و روش و مرجع اثبات اجباری دارد و هر سه در حسابرسی می‌نشیند؛ پرچم بی‌نام و بی‌اثبات امن‌سازی نیست و واگذاری را باز نمی‌کند. روش و اثبات واقعی همچنان تصمیم مالک 2 است و حدس زده نمی‌شود.

### LAW-BASEPROG-TELEGRAM-16 — سابقه حسابرسی اکانت و اجاره کامل و دست‌نخورده می‌ماند
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: سابقه حسابرسی اکانت/اجاره وجود ندارد. برنامه ساخت: رویداد حسابرسی append-only با هویت credential گیرنده و نگهداری مصوب مالک.
- دامنه: سرویس telegram، نوتیفایر قیمت و بخش اکانت‌های تلگرامی baseprog. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سابقه حسابرسی هر اکانت و اجاره کامل می‌ماند: رزرو، تحویل، تمدید، لغو، انقضا، آزادسازی و امن‌سازی، با هویت گیرنده و زمان؛ سابقه پاک یا بازنویسی نمی‌شود.
- جای زندگی: `baseProg/internal/services/telegram/service.go` — سرویس telegram فعلی فقط نوتیفایر قیمت است؛ بخش اکانت و اجاره هنوز ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دستور مالک در حکم دادگاه اصلی؛ حکم نهایی در دستور مالک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد مصرف‌کننده و تست منفی مسیر ممنوع پیش از روشن‌شدن قابلیت؛ در کد فعلی برای این هنجار تست مستقیمی نیست و نبودش در نقص‌ها ثبت است.
- اشتباه نیازمند اصلاح: سابقه حسابرسی اکانت/اجاره وجود ندارد. برنامه ساخت: رویداد حسابرسی append-only با هویت credential گیرنده و نگهداری مصوب مالک.
- کلیدواژه: حسابرسی اکانت، سابقه اجاره | account audit trail, lease history

## بخش TRAFFIC
- اصلاحیه موج 1: حسابرسی اکانت و اجاره append-only با هویت credential گیرنده و زمان است و پاک یا بازنویسی نمی‌شود و credential در آن نیست.

### LAW-BASEPROG-TRAFFIC-01 — مصرف ترافیک هر پروژه جدا، دانلود و آپلود جدا
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: در baseprog ترافیک هر سرویس و هر درخواست لحاظ می‌شود. مصرف هر پروژه جدا از پروژه‌های دیگر، در دو سطل دانلود و آپلود و به واحد بایت اندازه‌گیری و به همان پروژه گزارش می‌شود که اینقدر دانلود و اینقدر آپلود مصرف شده است. هیچ سرویسی از اندازه‌گیری بیرون نیست؛ سرویس کم‌مصرف هم همان‌قدر که واقعاً جابه‌جا کرده شمرده می‌شود.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: مصرف ترافیک، دانلود و آپلود پروژه | traffic usage, per-project download upload

### LAW-BASEPROG-TRAFFIC-02 — بایت شمرده‌شده payload واقعی هر leg است؛ سربار پروتکل شمرده نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تعریف بخش 3.2 حاکم است: بدنه درخواست و پاسخ، دانلود از بیرون، آپلود به بیرون و تحویل فایل، به اندازه بایت واقعی جابه‌جاشده و شامل انتقال ناقص و هر retry. هدر و TLS و TCP/IP و سربار NATS و multipart شمرده نمی‌شود. جهت از دید baseprog است: دانلود ورودی، آپلود خروجی، با چهار leg بخش 3.1.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: بایت payload، سربار پروتکل، leg انتقال | payload bytes, protocol overhead excluded, transfer leg

### LAW-BASEPROG-TRAFFIC-03 — دانلود بیرونی و تحویل به پروژه دو leg جدا هستند و هر leg فقط یک بار شمرده می‌شود
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: رأی بخش 3.3 حاکم است. کش hit فقط leg تحویل دارد. leg منتهی به baseprog را فقط baseprog گزارش می‌کند و پروژه همان leg را در گزارش خودش نمی‌آورد. هیچ بایتی از یک leg دو بار در موجودی اثر نمی‌گذارد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: دوباره‌شماری، مالکیت leg، کش hit | double counting, leg ownership, cache hit delivery only

### LAW-BASEPROG-TRAFFIC-04 — نسبت دادن فقط از هویت credential است، نه ادعای بدنه
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مصرف به پروژه و حساب و instanceای نسبت داده می‌شود که credential درخواست‌کننده به آن گره خورده است. هر فیلد هویتی در بدنه یا query یا نام فایل یا URL نادیده گرفته می‌شود یا درخواست رد می‌شود. مصرف هر پروژه جدا و با سابقه قابل حسابرسی نگه داشته می‌شود. ترافیک پس‌زمینه و مشترک پلتفرم به هیچ پروژه‌ای نسبت داده نمی‌شود و سطل جدا دارد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نسبت دادن مصرف، هویت credential، سطل پلتفرم | attribution from credential, never from body, platform bucket

### LAW-BASEPROG-TRAFFIC-05 — هویت پروژه و instance در credential و context هر دو transport و مالک فایل CDN
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — در کد امروز کلید فقط plan دارد، NATS هیچ هویتی ندارد و فایل CDN مالک ندارد (بخش 2.1). برنامه ساخت: فیلد پروژه/instance در store کلید با مهاجرت کلیدهای موجود، هویت در context هر دو transport، مالک فایل در مدل CDN (هم‌مسیر با LAW-BASEPROG-CDN-09 draft)، تست جعل هویت از بدنه و تست رد درخواست بدون هویت در مسیر ترافیک‌بر.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: رکورد کلید باید علاوه بر plan، پروژه و instance صاحب کلید را داشته باشد و auth همان هویت را در context بگذارد تا handler و اندازه‌گیری به آن برسند. روی NATS هویت از credential اتصال یا قرارداد امضاشده می‌آید، نه از بدنه. فایل CDN مالک پروژه‌ای دارد تا سرو عمومی آن به همان مالک نسبت داده شود. تا ساخته‌شدن این هویت، هیچ کسر ترافیکی از هیچ حسابی مجاز نیست، چون نسبت دادن حدسی از کسر نکردن بدتر است.
- جای زندگی: `baseProg/internal/platform/apikeys/store.go`، `baseProg/internal/services/cdn/store.go` — رکورد کلید و مدل فایل cdn؛ هویت پروژه و مالک فایل هنوز در آن‌ها نیست
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: draft — در کد امروز کلید فقط plan دارد، NATS هیچ هویتی ندارد و فایل CDN مالک ندارد (بخش 2.1). برنامه ساخت: فیلد پروژه/instance در store کلید با مهاجرت کلیدهای موجود، هویت در context هر دو transport، مالک فایل در مدل CDN (هم‌مسیر با LAW-BASEPROG-CDN-09 draft)، تست جعل هویت از بدنه و تست رد درخواست بدون هویت در مسیر ترافیک‌بر.
- کلیدواژه: هویت پروژه در کلید، مالک فایل، هویت NATS | project identity in credential, file owner, NATS identity
- اصلاحیه موج 1 cdn/chart/telegram: مالک فایل cdn و chart از credential اعمال می‌شود و سرو و حذف و فهرست به همان مالک گره خورده است؛ instance جدا از مالک هنوز نیست و draft آن بخش می‌ماند.

### LAW-BASEPROG-TRAFFIC-06 — اندازه‌گیری بایت در همه مسیرها: HTTP و NATS و CDN خام و فچ و آپلود بیرونی
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — امروز هیچ اندازه‌گیری بایتی نیست. برنامه ساخت: شمارنده مشترک در transportها و safehttp و raw CDN، اول در حالت سایه (فقط اندازه‌گیری و گزارش داخلی، بدون کسر) تا عددها با اندازه فایل و لاگ شبکه تطبیق داده شوند، بعد اتصال به کسر؛ تست Range و abort و retry و کش hit و پاسخ خطا.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اندازه‌گیری با شمارنده خواندن و نوشتن روی خود جریان انجام می‌شود، نه با حدس از Content-Length. مسیرهای مشمول: بدنه درخواست و پاسخ HTTP و NATS، آپلود و سرو خام CDN شامل Range و قطع وسط سرو، فچ بیرونی از safehttp و هر کلاینت بیرونی سرویس‌ها، و آپلود به مقصد بیرونی. انتقال قطع‌شده بایت واقعی تا لحظه قطع را ثبت می‌کند. شکست اندازه‌گیری در مسیر فایل و بیرونی یعنی توقف همان عملیات، نه ادامه بی‌حساب؛ metering تعداد درخواست فعلی جای این اندازه‌گیری را نمی‌گیرد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: draft — امروز هیچ اندازه‌گیری بایتی نیست. برنامه ساخت: شمارنده مشترک در transportها و safehttp و raw CDN، اول در حالت سایه (فقط اندازه‌گیری و گزارش داخلی، بدون کسر) تا عددها با اندازه فایل و لاگ شبکه تطبیق داده شوند، بعد اتصال به کسر؛ تست Range و abort و retry و کش hit و پاسخ خطا.
- کلیدواژه: شمارنده جریان، اندازه‌گیری بایت مسیرها | stream byte counter, measure all paths, range abort
- اصلاحیه موج 1: leg آیکون chart و گرم‌کردن تلگرام و fetch و آپلود و سرو cdn جدا و با report_id یکتا و دانلود و آپلود جدا ثبت می‌شود و کسر فقط یک جا در گیرنده است؛ هویت از credential است نه بدنه.

### LAW-BASEPROG-TRAFFIC-07 — سابقه حسابرسی هر عملیات و گزارش تجمیعی با شناسه یکتا
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — امروز فقط شمارنده روزانه تعداد درخواست در Redis هست، بدون سابقه و بدون TTL. برنامه ساخت: ذخیره ماندگار سابقه با شناسه یکتا و outbox گزارش، نگهداری طبق تصمیم مالک در بخش 10، تست تجمیع بدون گم‌شدن بایت.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر عملیات ترافیک‌بر یک سابقه دارد: شناسه عملیات، پروژه و instance، سرویس و endpoint، leg و جهت، بایت، زمان UTC و نتیجه (کامل، ناقص، ردشده). درخواست‌های کوچک JSON می‌توانند در پنجره حداکثر 60 ثانیه به‌ازای پروژه و سرویس و endpoint تجمیع شوند، به شرط نگه‌داشتن تعداد درخواست و جمع بایت؛ leg فایل و بیرونی هرگز با عملیات دیگر قاطی نمی‌شود. سابقه پاک یا بازنویسی نمی‌شود و اصلاح فقط با سابقه جبرانی است.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: draft — امروز فقط شمارنده روزانه تعداد درخواست در Redis هست، بدون سابقه و بدون TTL. برنامه ساخت: ذخیره ماندگار سابقه با شناسه یکتا و outbox گزارش، نگهداری طبق تصمیم مالک در بخش 10، تست تجمیع بدون گم‌شدن بایت.
- کلیدواژه: سابقه حسابرسی عملیات، تجمیع پنجره‌ای | audit record per operation, window aggregation

### LAW-BASEPROG-TRAFFIC-08 — پروژه فقط مصرف خودش را می‌بیند و گزارش مصرف حق اوست
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر پروژه حق دارد مصرف خودش را با تفکیک دانلود و آپلود و leg و سرویس و بازه زمانی ببیند و هیچ پروژه‌ای مصرف پروژه دیگر را نمی‌بیند، نه با حدس شناسه و نه با فیلتر بدنه. گزارش دوره‌ای روزانه و هشدار نزدیک‌شدن و عبور از موجودی به همان پروژه می‌رسد. عدد گزارش باید با سابقه حسابرسی و با کسر CreatorBot قابل تطبیق باشد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- اصلاحیه موج 2 دادگاه 2027-01-01: خواندن مصرف صفحه‌بندی و بازه زمانی و برچسب روشن جمع دارد و جمع صفحه جمع کل جا زده نمی‌شود و مصرف دیگری دیده نمی‌شود (A2-P2-12). کلیدواژه موج 2: صفحه‌بندی مصرف ترافیک | wave2 traffic usage pagination range
- اصلاحیه دور 2 موج 2 دادگاه 2027-01-01 (مشاهده checkpoint 92): پاسخ مصرف فقط page_download_bytes و page_upload_bytes دارد و برچسب قدیمی download_bytes و upload_bytes با جمع صفحه حذف است تا جمع کل خوانده نشود. کلیدواژه موج 2: برچسب جمع صفحه مصرف | wave2 round2 page download bytes label
- کلیدواژه: دیدن مصرف خود، حریم بین پروژه‌ها، صفحه‌بندی مصرف ترافیک، برچسب جمع صفحه | own consumption only, cross-project privacy, traffic usage pagination, page download bytes

### LAW-BASEPROG-TRAFFIC-09 — قرارداد رسمی خواندن مصرف و گزارش دوره‌ای
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — چنین قراردادی امروز نیست. برنامه ساخت: endpoint و subject خواندن مصرف، تجمیع روزانه، تست اینکه credential یک پروژه با هیچ فیلتری داده پروژه دیگر را نمی‌گیرد.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: قرارداد نسخه‌دار در سند استفاده: خواندن مصرف خود با بازه زمانی و تفکیک دانلود و آپلود و leg و سرویس، روی همان مسیر مجاز مصرف‌کننده (HTTP و NATS طبق قرارداد او)، با زمان UTC و صفحه‌بندی سابقه. گزارش دوره‌ای روزانه به‌صورت رویداد یا خواندن تجمیع روزانه داده می‌شود و هشدار عبور از موجودی از مسیر CreatorBot می‌آید که عبور را همان لحظه کسر می‌فهمد. پاسخ قرارداد فقط داده همان credential را دارد و فیلد پروژه در درخواست پذیرفته نمی‌شود.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: draft — چنین قراردادی امروز نیست. برنامه ساخت: endpoint و subject خواندن مصرف، تجمیع روزانه، تست اینکه credential یک پروژه با هیچ فیلتری داده پروژه دیگر را نمی‌گیرد.
- کلیدواژه: قرارداد خواندن مصرف، گزارش روزانه | consumption read contract, daily report

### LAW-BASEPROG-TRAFFIC-10 — یک مصرف، یک بار و یک جا کسر می‌شود: موجودی مشترک CreatorBot
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: baseprog موجودی جدا نمی‌سازد و خودش از هیچ حسابی کم نمی‌کند. مصرف اندازه‌گیری‌شده با `source=baseprog` و نام سرویس و تفکیک دانلود و آپلود و `report_id` یکتا به CreatorBot گزارش می‌شود؛ حساب از instance در سمت CreatorBot مشتق می‌شود و کسر فقط همان‌جا و یک بار از موجودی مشترک حساب انجام می‌شود، کنار مصرف خود بات‌ها. plan در baseprog (free و pro) سقف نرخ درخواست است و موجودی ترافیک نیست؛ این دو قاطی نمی‌شوند.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کسر یک‌جا، موجودی مشترک حساب، منبع baseprog | single deduction, shared account balance, source baseprog

### LAW-BASEPROG-TRAFFIC-11 — ارسال گزارش با outbox ماندگار، تأیید و تطبیق
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — امروز baseprog هیچ گزارشی نمی‌فرستد و metering فعلی نتیجه INCR را هم چک نمی‌کند. برنامه ساخت: outbox با وضعیت ارسال و تأیید، فرستنده با retry و همان شناسه، تطبیق روزانه و هشدار اختلاف، تست قطعی CreatorBot وسط ارسال و تحویل دوباره.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: گزارش مصرف پیش از ارسال در outbox ماندگار baseprog ثبت می‌شود و تا تأیید CreatorBot همان‌جا می‌ماند؛ retry همان `report_id` را می‌فرستد. گزارش گم‌شده یا تأییدنشده در تطبیق دوره‌ای بین سابقه baseprog و `traffic_reports` CreatorBot پیدا و دوباره فرستاده می‌شود. ارسال آتش‌وفراموش و شمارنده Redis بدون تأیید، برای چیزی که از موجودی کم می‌شود مجاز نیست. تجمیع ارسال برای درخواست‌های کوچک مجاز است، به شرطی که هر گزارش تجمیعی سابقه‌های زیر خودش را قابل ردیابی نگه دارد.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: draft — امروز baseprog هیچ گزارشی نمی‌فرستد و metering فعلی نتیجه INCR را هم چک نمی‌کند. برنامه ساخت: outbox با وضعیت ارسال و تأیید، فرستنده با retry و همان شناسه، تطبیق روزانه و هشدار اختلاف، تست قطعی CreatorBot وسط ارسال و تحویل دوباره.
- کلیدواژه: outbox گزارش، تأیید و تطبیق | report outbox, acknowledgement, reconciliation

### LAW-BASEPROG-TRAFFIC-12 — موجودی ناکافی fail-closed است: رزرو پیش از مصرف و قطع در سقف
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار fail-closed و draft در سازوکار رزرو — دادگاه این دو را جدا ثبت می‌کند: ممنوعیت مصرف بی‌اعتبار از همین حالا حاکم است، ولی رزرو و اعتبار تکه‌ای و تسویه در هیچ‌کدام از baseprog و CreatorBot ساخته نشده و کسر فعلی CreatorBot پسینی و اجازه عبور می‌دهد (بخش 2.2). برنامه ساخت: قرارداد رزرو و تسویه و آزادسازی در CreatorBot با شناسه یکتا و انقضای رزرو، اعتبار تکه‌ای به‌ازای instance در baseprog، قطع سخت جریان در سقف رزرو، تست هم‌زمانی دو عملیات روی یک موجودی و تست اندازه نامعلوم و قطعی وسط انتقال. تا ساخته‌شدن رزرو، کسر ترافیک از حساب مشتری روشن نمی‌شود و اندازه‌گیری فقط سایه است.
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مصرف ترافیک‌بر بدون اعتبار معتبر انجام نمی‌شود. اندازه معلوم (اندازه فایل، Content-Length معتبر، حجم اعلام‌شده آپلود) یعنی رزرو کل legهای عملیات پیش از شروع؛ موجودی ناکافی یعنی رد پیش از هر دانلود یا آپلود، با خطای صریح کمبود ترافیک و بدون شروع نیمه‌کاره. اندازه نامعلوم یعنی رزرو تکه‌ای: عملیات فقط تا سقف رزرو جاری جلو می‌رود، پیش از تمام‌شدن تکه رزرو تازه گرفته می‌شود و اگر نشد، انتقال همان‌جا قطع می‌شود؛ بایت واقعی تا لحظه قطع حساب و تسویه می‌شود، بخش استفاده‌نشده رزرو آزاد می‌شود و فایل ناقص به‌عنوان فایل کامل تحویل داده نمی‌شود. درخواست‌های کوچک از اعتبار تکه‌ای از پیش گرفته‌شده برای همان instance خرج می‌شوند تا برای هر JSON یک رفت‌وبرگشت رزرو لازم نباشد. اگر CreatorBot یا مسیر اعتبار در دسترس نباشد و اعتبار معتبر باقی نمانده باشد، دانلود و آپلود و فچ بیرونی و سرو فایل رد می‌شود؛ ادامه بی‌حساب به اسم در دسترس بودن مجاز نیست. خواندن وضعیت ترافیک و مسیر خرید و شارژ از این رد بیرون است تا مشتری بتواند موجودی‌اش را برگرداند.
- جای زندگی: `baseProg/internal/core/transport/httpapi/metering.go` — اندازه‌گیری بایت و گزارش مصرف و outbox در چرخه ارسال گزارش مصرف ساخته شد (TRAFFIC-14)؛ گیرنده CreatorBot pending و کسر سایه است
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: موجودی ناکافی، رزرو پیش از مصرف، قطع در سقف | insufficient balance fail-closed, reserve before consume, hard cap streaming

### LAW-BASEPROG-TRAFFIC-13 — قانون ترافیک در نسخه جاری قرارداد استفاده و تابع انتشار است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: این قانون‌ها جزئی از نسخه جاری (نسخه 1) قرارداد استفاده‌اند، چون سند استفاده و رجیستری انتشار نسخه 1 هنوز منتشر و اعمال نشده‌اند؛ اگر گیرنده‌ای نسخه 1 را بدون ترافیک اعمال کرده باشد، ترافیک با نسخه مکمل تازه می‌آید و متن نسخه قبلی بازنویسی نمی‌شود. هر گیرنده در رجیستری انتشار وضعیت خودش را دارد: applied یا pending یا blocked با دلیل، و قانون بدون وضعیت گیرنده کامل نیست.
- جای زندگی: بخش نسخه 1 در laws/USAGE.md و laws/PROPAGATION.md
- چرا و منبع: دادگاه تخصصی ترافیک؛ حکم نهایی در دادگاه تخصصی ترافیک و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: نسخه قرارداد ترافیک، وضعیت گیرنده انتشار | traffic contract version, propagation recipient status

### LAW-BASEPROG-TRAFFIC-14 — قرارداد ارسال گزارش مصرف دانلود و آپلود به پروژه درخواست‌کننده
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه چرخه ساخت محلی و موج 0 پیوند رزرو و گزارش (فقط commit محلی، بدون push): سمت baseprog ساخته و تست شد و پیوند reservation و report طبق TRAFFIC-15 بسته شد؛ سمت گیرنده CreatorBot هنوز ساخته نشده و در laws/PROPAGATION.md pending است، پس کسر از حساب مشتری روشن نیست و اندازه‌گیری سایه می‌ماند و در سایه چیزی برای کسر فرستاده نمی‌شود (TRAFFIC-12 و TRAFFIC-15).
- دامنه: همه سرویس‌های baseprog و همه پروژه‌های مصرف‌کننده و موجودی مشترک CreatorBot.
- قانون: هر عملیات ترافیک‌بر یک گزارش مصرف می‌سازد: `report_id` یکتا، `source=baseprog`، مالک پروژه از credential (نه بدنه)، سرویس و endpoint، legهای جدا (`request` و `delivery` و `external_download` و `external_upload`) با بایت payload واقعی و دو جمع `download_bytes` و `upload_bytes` جدا، تعداد درخواست، نتیجه و زمان UTC. سربار پروتکل (هدر و TLS و TCP/IP و قاب NATS و multipart) شمرده نمی‌شود و انتقال ناقص و Range فقط بایت واقعی جابه‌جاشده را دارد. دانلود از منبع بیرونی و تحویل به پروژه دو leg جدا و دو گزارش قابل ردیابی جدا هستند؛ کش hit فقط leg تحویل دارد. گزارش پیش از ارسال در outbox ماندگار Redis ثبت می‌شود (`traffic:report:<report_id>` و صف `traffic:pending` و ایندکس مالک) و با درخواست NATS روی `traffic.v1.usage.report` به CreatorBot ارسال می‌شود؛ پاسخ گیرنده `applied` یا `duplicate` است. ارسال تکراری همان `report_id` همان نتیجه قبلی را می‌دهد و کسر دوم انجام نمی‌شود؛ گزارش تأییدشده دوباره فرستاده نمی‌شود و همان شناسه با محتوای متفاوت تعارض و رد است. قطع ارتباط یا نبود گیرنده گزارش را گم نمی‌کند: در صف می‌ماند و با همان `report_id` دوباره فرستاده می‌شود. پروژه فقط گزارش‌های خودش را از `GET /v1/traffic/usage` با credential خودش می‌خواند و فیلتر مالک در query یا بدنه نتیجه را گشاد نمی‌کند. رزرو پیش از مصرف روی `traffic.v1.usage.reserve` و تسویه و آزادسازی روی `traffic.v1.usage.settle` و `traffic.v1.usage.release` است؛ موجودی ناکافی یا نبود مسیر رزرو در حالت اجرا fail-closed است و عملیات پیش از دانلود یا آپلود رد می‌شود. گیت رزرو در همه مسیرهای تحویل و مصرف است: سرو فایل CDN با اندازه معلوم یا Range و HTTP و NATS عمومی با اعتبار تکه‌ای پیش از هندلر و تحویل، و آپلود و فچ بیرونی با رزرو پیش از شروع؛ هر رزرو در هر مسیر خطا آزاد می‌شود، تسویه همه legهای عملیات را دارد و خطای تسویه روی گزارش ثبت و گزارش می‌شود نه نادیده گرفته شود، ساخت گزارش و ایندکس مالک و صف pending در outbox یک عمل اتمیک است و کرش بین مراحل گزارش یتیم نمی‌سازد، و ack گیرنده فقط وقتی پذیرفته می‌شود که DeductedBytes دقیقاً برابر جمع گزارش و Insufficient نادرست باشد و ack ناهماهنگ گزارش را pending نگه می‌دارد. ترافیک سطل پلتفرم (legacy و داخلی و پس‌زمینه) در حالت اجرا رد نمی‌شود و فقط برای کسر فرستاده نمی‌شود. تا ساخته‌شدن گیرنده و رزرو در CreatorBot، پرچم اجرا خاموش و اندازه‌گیری و صف سایه است و هیچ کسری از حساب مشتری انجام نمی‌شود. ترافیک پس‌زمینه و زنجیره داخلی بدون پروژه آغازگر سطل پلتفرم دارد و برای کسر فرستاده نمی‌شود؛ مصرف زنجیره داخلی یک بار به پروژه آغازگر نسبت داده می‌شود.
- جای زندگی: `baseProg/internal/platform/traffic/` (گزارش و outbox و قرارداد و رزرو)، اندازه‌گیری در `httpapi/metering.go` و `natsapi/server.go` و `cdn/rawserver.go` و `cdn/service.go` (فچ بیرونی)، مالک فایل در `cdn/store.go`، سیم‌کشی و حلقه ارسال دوباره در `cmd/server/main.go`
- چرا و منبع: دستور مالک 2026-12-31 «ارسال گزارش مصرف دانلود و آپلود» به پروژه درخواست‌کننده، در ادامه دادگاه تخصصی ترافیک TRAFFIC-01 تا 13.
- استثنا: فچ پس‌زمینه ایجنت‌ها (خبر و نمودار و مانند آن) مصرف پلتفرم است، نه پروژه؛ آپلود به مقصد بیرونی leg تعریف‌شده دارد ولی مسیر واقعی آپلود بیرونی در کد فعلی نیست و ساخته فرض نمی‌شود.
- تست و مدرک: تست‌های `traffic_test.go` و `traffic_gate_test.go` (ارسال و تأیید، تکرار و کسر یک‌باره، تعارض شناسه، قطع و صف و ارسال دوباره با همان شناسه، خواندن فقط مصرف خود، سطل پلتفرم در حالت اجرا، رزرو و اعتبار تکه‌ای fail-closed، ack ناهماهنگ و insufficient، ساخت اتمیک outbox بدون گزارش یتیم، ثبت خطای تسویه، outbox ماندگار Redis پس از restart)، `cdn/traffic_test.go` و `cdn/traffic_gate_test.go` (leg دانلود بیرونی جدا از تحویل و کش hit، آپلود payload و آزادسازی رزرو در همه خطاهای آپلود و فچ و تسویه همه legها، سرو Range و رد موجودی ناکافی در سرو و عبور فایل پلتفرم در اجرا) و تست‌های metering و NATS عمومی (رد موجودی ناکافی پیش از هندلر، تسویه هر دو leg، عبور پلتفرم در اجرا). گیرنده واقعی CreatorBot و کسر زنده اثبات نشده است.
- اشتباه نیازمند اصلاح: instance جدا از مالک در credential هنوز نیست (TRAFFIC-05 draft می‌ماند) و تطبیق دوره‌ای خودکار با دفتر CreatorBot پس از ساخته‌شدن گیرنده می‌آید (TRAFFIC-11).
- کلیدواژه: گزارش مصرف، مصرف دانلود، ارسال گزارش مصرف، دانلود و آپلود | usage report, download usage, upload usage, report delivery


### LAW-BASEPROG-TRAFFIC-15 — پیوند reservation و report و کسر یک‌باره
- وضعیت: approved — تاریخ: 2026-12-31؛ اصلاحیه موج 0 اصلاح (فقط commit محلی و بدون push): مدل پیوند در سمت baseprog ساخته و تست شد؛ سمت گیرنده CreatorBot هنوز ساخته نشده و در laws/PROPAGATION.md pending است، پس enforce روشن نیست، اندازه‌گیری سایه است و کسری از حساب مشتری انجام نمی‌شود.
- دامنه: قرارداد ترافیک baseprog و گیرنده موجودی مشترک CreatorBot.
- قانون: مدل انتخاب‌شده و تنها مدل مجاز این است: `operation_id` پیش از اولین رزرو ساخته می‌شود و همان `report_id` گزارش یکتای همان عملیات است. هر رزرو و تسویه و آزادسازی `operation_id` و `report_id` و مالک از credential را حمل می‌کند و گزارش همان پیوند و همه `reservation_id`های خودش را حمل می‌کند. کسر فقط با report و با dedup روی `report_id` در دفتر `traffic_ledger` گیرنده انجام می‌شود؛ settle و release با `hold_only=true` فقط hold رزرو را تسویه یا آزاد می‌کنند و هرگز کسر نمی‌کنند، پس رزرو و settle و report با هم کسر دوگانه نمی‌سازند و تکرار هر کدام (رزرو تکه‌ای، settle، release، ارسال دوباره report، ack تکراری) اثر دوم ندارد. گزارش پروژه در حالت اجرا بدون `reservation_id` پیش از ثبت و ارسال رد می‌شود و گیرنده هم آن را برهنه کسر نمی‌کند؛ رزرو بدون گزارش با settle یا release یا انقضای سمت گیرنده آزاد می‌شود و کسری ندارد. ack و پاسخ رزرو و settle و release فقط با echo دقیق همان پیوند (report_id و operation_id و مالک و reservation_id) پذیرفته می‌شود و شناسه خالی یا بیگانه رد و گزارش pending می‌ماند. مالک رزروشده سطل پلتفرم (platform و legacy و نام‌های داخلی) با ساخت کلید یا رکورد دستی قابل جعل نیست و هویت فقط از credential می‌آید نه بدنه؛ مصرف زنجیره داخلی یک بار به پروژه آغازگر نسبت داده می‌شود. تا ساخته و اثبات‌شدن گیرنده CreatorBot (رزرو، dedup روی report_id، دفتر traffic_ledger، تست منفی در مخزن خودش) enforce و کسر از حساب مشتری روشن نمی‌شود و حالت سایه فقط ثبت و صف است و چیزی برای کسر فرستاده نمی‌شود.
- جای زندگی: `baseProg/internal/platform/traffic/traffic.go` (binding و Credit و گیت گزارش بی‌رزرو و ack دقیق و سایه) و `contract.go` (قرارداد سیمی hold_only و echo پیوند) و `baseProg/internal/platform/apikeys/owner.go` (مالک رزروشده)؛ محل‌های فراخوانی `httpapi/metering.go` و `natsapi/server.go` و `cdn/rawserver.go` و `cdn/service.go`
- چرا و منبع: حکم دادگاه بررسی کل کد و LAW-BASEPROG-TRAFFIC-10 و LAW-BASEPROG-TRAFFIC-14 و نقص A2-P0-02 و A2-P1-01 و A2-P1-17.
- استثنا: ندارد؛ کسر دوگانه استثنا ندارد. سطل پلتفرم و پس‌زمینه رزرو و کسر ندارد و فقط برای حسابرسی ثبت می‌شود.
- تست و مدرک: `binding_test.go` با گیرنده ساختگی قرارداد (رزرو 2 تکه و settle و report و ack با تکرار همه قدم‌ها موجودی را دقیقاً یک بار کم می‌کند، رزرو بدون گزارش هیچ کسری ندارد، گزارش بدون رزرو در اجرا رد و در سایه فقط صف می‌شود، ack خالی و بیگانه pending می‌ماند، قرارداد سیمی پیوند و hold_only را حمل و پاسخ بیگانه را رد می‌کند، مالک رزروشده جعل نمی‌شود و مصرف داخلی یک بار به آغازگر می‌رسد) و `apikeys/owner_test.go` (ساخت و چرخش و رکورد دستی مالک رزروشده رد می‌شود). گیرنده واقعی CreatorBot و کسر زنده اثبات نشده است.
- اشتباه نیازمند اصلاح: گیرنده CreatorBot و دفتر traffic_ledger و انقضای رزرو بی‌گزارش و تطبیق دوره‌ای در مخزن CreatorBot ساخته نشده است؛ اعمال در مخزن دیگر فرض نمی‌شود و تا آن زمان enforce بسته می‌ماند.
- کلیدواژه: پیوند رزرو و گزارش ترافیک، کسر یک‌باره، رزرو و گزارش | reservation report binding, single deduction, hold only settle

## بخش STT

### LAW-BASEPROG-STT-01 — تبدیل صدا به متن (speech to text) با TinyASR، سرویس مرکزی سیزدهم baseprog است
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس `stt` سرویس سیزدهم baseprog است و تبدیل ویس به متن نیاز مشترک همه پروژه‌هاست؛ یک بار به‌صورت مرکزی در baseprog ساخته می‌شود و همه پروژه‌ها و ربات‌ها از همان استفاده می‌کنند. ساخت موتور جدا، مدل جدا یا سیم‌کشی موازی تبدیل ویس در پروژه مصرف‌کننده ممنوع است و تکرار موجود نقص است، نه استثنا (امتداد LAW-BASEPROG-USE-01). این سرویس در قوانین، گراف مرکزی، داکیومنت استفاده `laws/USAGE.md`، نسخه جاری قرارداد استفاده و فهرست سرویس‌های baseprog ثبت می‌شود. در مخزن محلی ساخته شده ولی روی سرور مستقر نیست و در هر فهرست با وضعیت ساخته‌شده محلی و مستقرنشده نشان داده می‌شود؛ هیچ سند یا فروش یا مصرف‌کننده‌ای آن را زنده فرض نمی‌کند.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: ساخت موتور جدا، مدل جدا یا سیم‌کشی موازی تبدیل ویس در پروژه مصرف‌کننده ممنوع است و تکرار موجود نقص است، نه استثنا (امتداد LAW-BASEPROG-USE-01).
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: استقرار و مدل واقعی و شارژ سهمیه و relay و ack گیرنده CreatorBot و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ باز صریح است؛ approved بودن قانون به معنای تأیید رفتار سرور یا فروش نیست.
- کلیدواژه: تبدیل صدا به متن، سرویس مرکزی ویس، سرویس سیزدهم | speech to text, TinyASR, central stt service, thirteenth service

### LAW-BASEPROG-STT-02 — موتور پیش‌فرض فارسی TinyASR مدل fa است؛ faster-whisper-small پیش‌فرض فارسی نیست
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: موتور پیش‌فرض تبدیل ویس فارسی، TinyASR فارسی تلگرام با مدل `fa` است، چون روی نمونه‌های فارسی تست محلی روشن بهتر بود: خطای کلمه مجموع 10.6% در برابر 61.4% برای faster-whisper-small، رم اوج 131 در برابر 653 مگابایت، مدل حدود 38 در برابر 464 مگابایت و پاسخ ویس کوتاه حدود 1.1 ثانیه. faster-whisper-small عمومی برای فارسی قابل استفاده نیست و پیش‌فرض هیچ مسیری نمی‌شود. فاین‌تیون فارسی large-v3-turbo تست نشده است و تا مقایسه نهایی با تصمیم مالک، هیچ ادعای برتری یا جایگزینی درباره آن ثبت نمی‌شود. زبان پیش‌فرض `fa` است؛ انگلیسی یا تشخیص خودکار زبان فقط وقتی وعده داده می‌شود که مدل و تست خودش را داشته باشد (مدل مشترک `en-fa` هنوز دانلود و تست نشده است). اسم خاص نقطه ضعف شناخته‌شده است؛ مصرف‌کننده متن شنیده‌شده را به کاربر نشان می‌دهد و جست‌وجو را با تطبیق تقریبی انجام می‌دهد، نه تطبیق دقیق.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: مدل واقعی و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- کلیدواژه: موتور پیش‌فرض فارسی، مدل fa، خطای کلمه | Persian default engine, fa model, word error rate, whisper small rejected

### LAW-BASEPROG-STT-03 — مجوز GPL بایندینگ پایتون: فقط سرویس مرکزی، هرگز کانتینر مشتری
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: بایندینگ پایتون TinyASR مجوز GPL-3.0-or-later دارد و پخش‌کردنش داخل کانتینر مشتری تعهد حقوقی می‌سازد؛ پس موتور و بایندینگ و مدل فقط روی سرور پلتفرم در سرویس مرکزی `stt` می‌نشینند و هیچ جزء آن داخل کانتینر مشتری، ایمیج تحویلی به مشتری یا بسته قابل توزیع نمی‌رود. مصرف‌کننده فقط از قرارداد رسمی NATS با subject ‏`svc.v1.stt.transcribe` صدا می‌زند و نتیجه متنی می‌گیرد؛ خود موتور و مدل و فایل آن‌ها به مصرف‌کننده داده نمی‌شود. اعلام قبلی آپاچی بودن موتور Rust و مدل‌ها هنوز راستی‌آزمایی نشده است؛ پیش از هر توزیع، هر جابه‌جایی به بیرون سرور پلتفرم و هر تغییر شکل تحویل، مجوز دقیق هر جزء (بایندینگ، موتور، مدل `fa`، VAD و هر وابستگی) جداگانه بررسی و در سند مجوز سرویس ثبت می‌شود. تا آن بررسی، هیچ توزیعی مجاز نیست. این قانون جای مشاوره حقوقی را نمی‌گیرد و هر نتیجه بررسی مجوز که شکل تحویل را عوض کند، تصمیم مالک می‌خواهد.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: مدل واقعی و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- کلیدواژه: مجوز GPL، ممنوعیت کانتینر مشتری، بررسی مجوز هر جزء | GPL binding, no customer container, license review before distribution

### LAW-BASEPROG-STT-04 — حریم خصوصی ویس: فقط همان درخواست، بعد حذف؛ روی سرور مشتری نمی‌نشیند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ویس کاربر فقط برای همان درخواست تبدیل پردازش می‌شود و بلافاصله پس از پایان همان درخواست حذف می‌شود؛ در موفقیت، خطا، timeout و لغو، هر چهار حالت. ویس روی سرور مشتری ذخیره نمی‌شود: ربات مصرف‌کننده آن را فقط گذرا برای فرستادن به سرویس مرکزی می‌گیرد و نسخه محلی‌اش را همان لحظه پاک می‌کند، و در سرویس مرکزی هم هیچ ذخیره ماندگار، کش صدا، آموزش مدل روی ویس کاربر یا استفاده دوم از آن مجاز نیست. متن شنیده‌شده هم داده حساس کاربر است: در لاگ، سابقه حسابرسی، رویداد و گزارش نمی‌نشیند و فقط در پاسخ همان درخواست به همان مصرف‌کننده برمی‌گردد. سابقه مجاز فقط فراداده عملیاتی است: هویت instance، مدت و حجم صدا، زبان، کد نتیجه و تأخیر، بدون صدا و بدون متن. اگر روزی API بیرونی جای موتور مرکزی را بگیرد، لغو درخواست فوری است: worker در حال کار همان لحظه کشته می‌شود و ویس صفر و حذف و اسلات صف و رزرو سهمیه همان لحظه آزاد می‌شود و لغو تا مهلت timeout درخواست صبر نمی‌کند.  این تغییر و ارسال ویس به بیرون باید پیش از فعال‌سازی در متن قوانین محصول به کاربر گفته شود و تصمیم مالک می‌خواهد؛ امروز چنین مسیری مجاز نیست.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: مدل واقعی و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- کلیدواژه: حذف ویس پس از پردازش، ننشستن روی سرور مشتری، متن در لاگ ممنوع | voice deleted after request, no storage on customer server, transcript never logged

### LAW-BASEPROG-STT-05 — موازی‌سازی با worker جدا: threads=1 و تعداد worker برابر هسته واقعی
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر worker سرویس `stt` یک فرایند جدا با مدل خودش و `threads=1` است و تعداد worker برابر تعداد هسته واقعی سرور تنظیم می‌شود، نه بیشتر؛ روی ماشین تست با سهمیه حدود 1.5 هسته، 2 worker و حدود 449 ویس کوتاه در دقیقه بهترین بود و worker بیشتر فقط تأخیر و رم را بالا برد. ترد داخلی بیشتر از 1 ممنوع است، چون در تست کار CPU کل را 12% تا 33% و رم را از 128 تا حدود 180 مگابایت بالا برد و دقت را عوض نکرد. تنها استثنا ویس خیلی بلند با تأخیر حساس روی سرور خلوت است: آنجا تکه‌های 60 ثانیه‌ای یا بزرگ‌تر روی چند worker مجاز است، با برش روی سکوت و VAD، نه وسط کلمه و بدون هم‌پوشانی ساده، و با پذیرش حدود 3% اختلاف متن و حدود 10% CPU بیشتر؛ فعال‌کردن این استثنا تصمیم عملیاتی ثبت‌شده است، نه رفتار پیش‌فرض. رم هر worker حدود 110 تا 130 مگابایت مبنای ظرفیت‌بندی است و سقف worker از رم و هسته هر دو حساب می‌شود. سقف سخت دور 2: تعداد worker هرگز از هسته واقعی (GOMAXPROCS) بیشتر نمی‌شود و صف حداکثر 64 و سقف هر instance حداکثر 4 است؛ config بالاتر از این سقف‌ها در validation رد می‌شود و در ساخت سرویس هم صریح clamp می‌شود و هرگز بالاتر از سقف قانون اجرا نمی‌شود.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: تنها استثنا ویس خیلی بلند با تأخیر حساس روی سرور خلوت است: آنجا تکه‌های 60 ثانیه‌ای یا بزرگ‌تر روی چند worker مجاز است، با برش روی سکوت و VAD، نه وسط کلمه و بدون هم‌پوشانی ساده، و با پذیرش حدود 3% اختلاف متن و حدود 10% CPU بیشتر؛
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: مدل واقعی و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- کلیدواژه: یک ترد برای هر ورکر، ورکر برابر هسته، تکه‌کردن ویس بلند | threads equals 1, workers equal real cores, long voice chunking exception

### LAW-BASEPROG-STT-06 — سهمیه و هویت و کسر اتمیک پیش از تبدیل، fail-closed
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در سازوکار — ممنوعیت تبدیل بی‌هویت و بی‌سهمیه و دوباره‌شماری حاکم است و هویت NATS و رزرو و تسویه در کد محلی ساخته شده است؛ ولی شارژ سهمیه و قیمت و relay و ack گیرنده CreatorBot باز صریح است و تا بستن آن‌ها سرویس پولی یا بیرونی روشن نمی‌شود.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر درخواست تبدیل سهمیه per-instance دارد و هویت instance فقط از credential درخواست‌کننده می‌آید، نه از بدنه درخواست؛ هر فیلد هویتی در بدنه یا نادیده گرفته می‌شود یا درخواست رد می‌شود (امتداد LAW-BASEPROG-USE-04 و LAW-BASEPROG-TRAFFIC-04). پیش از شروع تبدیل، سهمیه به‌صورت اتمیک رزرو و کسر می‌شود تا دو درخواست هم‌زمان یک موجودی را دوبار خرج نکنند؛ مبنای رزرو و تسویه هر دو بزرگ‌ترین مقدار از مدت اعلام‌شده معتبر و مدت واقعی اندازه‌گیری‌شده قابل اعتماد است و تسویه هرگز زیر هیچ‌کدام برنمی‌گردد و برگشت سهمیه زیر مدت اعلام‌شده معتبر ممنوع است. مدت واقعی از نمونه‌های WAV با هدر سازگار (byteRate برابر sampleRate ضرب blockAlign و blockAlign برابر channels ضرب bits تقسیم 8) یا از بسته‌های Opus داخل Ogg با CRC و TOC معتبر یا از فریم‌های MP3 معتبر حساب می‌شود؛ هدر ناسازگار یا جعلی و قالب فشرده‌ای که مدتش قابل اعتماد خوانده نشود fail-closed با invalid_audio رد می‌شود و سهمیه مصرف نمی‌کند، نه اینکه با کف بایتی حدسی تسویه شود. خطای سمت سرویس و timeout داخلی سهمیه را برمی‌گرداند؛ ورودی نامعتبر کاربر ترافیک واقعی جابه‌جاشده‌اش را دارد ولی سهمیه تبدیل مصرف نمی‌کند. اگر هویت یا سهمیه یا موجودی خوانده نشود یا کافی نباشد، تبدیل انجام نمی‌شود و خطای صریح برمی‌گردد؛ ادامه بی‌حساب به اسم در دسترس بودن ممنوع است. صف هم محدود است: وقتی صف پر است، درخواست با خطای روشن رد می‌شود، نه اینکه بی‌نهایت منتظر بماند. سهمیه تبدیل (ثانیه یا درخواست) و ترافیک بایتی دو حساب جدا هستند و قاطی نمی‌شوند: صدای ورودی leg دانلود و متن خروجی leg آپلود است، هر دو فقط یک بار و فقط توسط baseprog با `source=baseprog` گزارش می‌شوند و ربات مصرف‌کننده همان legها را در گزارش خودش نمی‌آورد؛ کسر ترافیک فقط یک جا و از موجودی مشترک CreatorBot انجام می‌شود (LAW-BASEPROG-TRAFFIC-03 و TRAFFIC-10 و TRAFFIC-12).
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: سازوکار محلی ساخته شده ولی شارژ و قیمت و relay و ack گیرنده و استقرار باز صریح است و تا بستن آن‌ها رفتار پولی یا بیرونی مجاز فرض نمی‌شود.
- کلیدواژه: سهمیه هر اینستنس، کسر اتمیک پیش از تبدیل، صف محدود | per-instance quota, atomic debit before transcribe, bounded queue, fail-closed

### LAW-BASEPROG-STT-07 — قرارداد رسمی NATS و شکل پاسخ و خطا و timeout
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: قرارداد در کد محلی و سند استفاده ساخته و تست شده است، ولی استقرار سرور و مدل واقعی و شارژ و تست پذیرش و تأیید بازرس باز صریح است و تا آن‌ها روشن‌شدن و فروش بسته است.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: تنها مسیر مجاز مصرف، قرارداد نسخه‌دار سند استفاده با subject ‏`svc.v1.stt.transcribe` است؛ مسیر HTTP یا اتصال مستقیم به worker یا مدل، مگر با ثبت صریح در سند استفاده، مجاز نیست. درخواست شناسه یکتای idempotency، زبان (`fa` پیش‌فرض)، قالب و مدت و حجم صدا و مهلت پاسخ دارد و سقف مدت و حجم صدا در قرارداد صریح است. پاسخ متن شنیده‌شده، زبان، مدت صدا و نسخه مدل را دارد؛ اطمینان یا بخش‌بندی زمانی فقط وقتی برمی‌گردد که موتور واقعاً تولیدش کند و عدد حدسی ساخته نمی‌شود. خطاها صریح و از هم قابل تشخیص‌اند: صدای نامعتبر، حجم یا مدت بیش از سقف، زبان پشتیبانی‌نشده، سهمیه ناکافی، صف پر، timeout و مدل در دسترس نیست؛ هر خطا با نگاشت خطای موجود transportها ناسازگار نمی‌شود (LAW-BASEPROG-CORE-03). timeout قرارداد از مدت صدا حساب می‌شود، نه عدد ثابت کور: ویس کوتاه پاسخ حدود 1 ثانیه‌ای تست را مبنا دارد و ویس بلند با نسبت پردازش حدود 0.035 طول صدا سنجیده می‌شود، به‌علاوه زمان صف؛ درخواست timeoutشده سهمیه‌اش طبق STT-06 تسویه و ویسش طبق STT-04 حذف می‌شود. مدت اعلام‌شده معتبر کف تسویه است و مدت واقعی قابل اعتماد از نمونه WAV سازگار یا بسته Opus یا فریم MP3 خوانده می‌شود و هدر جعلی یا ناسازگار و مدت خوانده‌نشدنی fail-closed رد است. scope مشتری music/voice-search دقیق و جداست و scope سطح سرویس music به‌تنهایی voice-search را مجاز نمی‌کند.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: قرارداد محلی ساخته و تست شده است؛ استقرار و مدل واقعی و شارژ و پذیرش و بازرس باز صریح است.
- کلیدواژه: قرارداد ناتس تبدیل، کد خطا و مهلت پاسخ، متن شنیده‌شده | NATS transcribe contract, error codes, timeout by duration

### LAW-BASEPROG-STT-08 — فرایند worker و صف محدود و حذف اثبات‌پذیر ویس
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: استخر worker و صف و حذف ویس در کد محلی ساخته و تست شده است، ولی بنچمارک هسته واقعی سرور و مدل واقعی و استقرار و تأیید بازرس باز صریح است.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس `stt` از یک لایه قرارداد و سهمیه و یک استخر worker جدا تشکیل می‌شود؛ هر worker فرایند جدا با مدل لودشده خودش و `threads=1` است و سقوط یک worker درخواست‌های بقیه را نمی‌کشد. صف انتظار محدود و با سقف صریح است و عدالت بین instanceها رعایت می‌شود تا یک مشتری پرمصرف صف را برای بقیه قفل نکند؛ رفتار صف پر رد صریح است، نه انتظار بی‌نهایت و نه افتادن بی‌صدا. ویس فقط در حافظه یا فضای موقت همان درخواست زندگی می‌کند و حذف آن در هر چهار پایان (موفقیت، خطا، timeout، لغو) با تست اثبات می‌شود؛ فایل موقت جامانده نقص امنیتی است. سلامت سرویس از آماده‌بودن واقعی workerها و مدل خوانده می‌شود، نه صرف پاسخ‌دادن پروسه؛ مدل لودنشده یعنی خطای صریح مدل در دسترس نیست، نه پاسخ خالی. لغو یا timeout وسط کار worker را فوری می‌کشد و ویس صفر و حذف و اسلات و رزرو آزاد می‌شود؛ نگه‌داشتن ویس و worker و سهمیه تا مهلت پیش‌فرض نقص است. سقف صف 64 و هر instance برابر 4 و worker برابر هسته واقعی سقف سخت config است و بالاتر از آن رد یا clamp صریح می‌شود.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: استخر و صف و حذف ویس محلی ساخته و تست شده است؛ بنچمارک سرور واقعی و مدل واقعی و بازرس باز صریح است.
- کلیدواژه: استخر ورکر، عدالت صف، حذف اثبات‌پذیر | worker pool, queue fairness, provable voice deletion

### LAW-BASEPROG-STT-09 — مدل با هش pinشده و نسخه و سند مجوز هر جزء
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: چک هش کامل و نسخه و رد fail-closed در کد محلی ساخته شده است، ولی مدل واقعی و هش کامل ثبت‌شده و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مدل `fa` و VAD و بایندینگ و موتور با نسخه و هش pinشده روی سرور پلتفرم می‌نشینند؛ مدل fa با SHA256 ثبت‌شده در کاتالوگ محلی (آغاز هش `aaec798b`) شناخته می‌شود و هش کامل پیش از استقرار در سند سرویس ثبت و هنگام شروع سرویس راستی‌آزمایی می‌شود. به‌روزرسانی مدل یا موتور تغییر نسخه‌دار است: مدل تازه اول روی نمونه‌های فارسی بخش 2 و نمونه اسم خاص و نویز سنجیده می‌شود و فقط با نتیجه ثبت‌شده جای مدل قبلی را می‌گیرد؛ تعویض بی‌صدای مدل ممنوع است. سند مجوز سرویس، مجوز دقیق هر جزء را جدا نگه می‌دارد و تا کامل‌شدن آن هیچ توزیعی انجام نمی‌شود (STT-03). دانلود مدل یا جزء تازه فقط یکجا و با تصمیم مالک انجام می‌شود؛ دانلود پراکنده و کارت اجازه پشت کارت ممنوع است. بایندینگ مدل fa باز صریح است: اسکریپت worker مدل را با نام fa از کش بایندینگ لود می‌کند و تا روی سرور اثبات نشود فایل هش‌شده config همان fa حل‌شده بایندینگ است، مدل واقعی و استقرار تأییدشده فرض نمی‌شود.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: چک هش و رد fail-closed محلی ساخته شده است؛ مدل واقعی و هش کامل ثبت‌شده و سند مجوز هر جزء و اثبات بایندینگ fa روی سرور باز صریح است.
- کلیدواژه: هش پین‌شده مدل، ارتقای نسخه‌دار مدل، سند مجوز | pinned model hash, versioned model upgrade, license inventory

### LAW-BASEPROG-STT-10 — سازوکار سهمیه و رزرو و گزارش ترافیک تبدیل
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: هویت credential و رزرو و تسویه اتمیک و گزارش ترافیک یک‌بار در کد محلی ساخته و تست شده است، ولی relay و ack گیرنده CreatorBot با dedup روی report_id و شارژ سهمیه و تطبیق سایه باز صریح است و تا آن‌ها کسر از حساب مشتری روشن نمی‌شود.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سازوکار اجرایی STT-06 ساخته می‌شود: هویت پروژه و instance در credential اتصال NATS، رزرو اتمیک سهمیه پیش از ورود به صف، تسویه و آزادسازی پس از پایان، برگشت سهمیه در خطای سرویس و گزارش legهای ترافیک با `source=baseprog` و شناسه یکتا به CreatorBot تا کسر فقط یک بار از موجودی مشترک انجام شود. این قانون پیش‌نیاز مشترک با LAW-BASEPROG-TRAFFIC-05 (هویت در credential) و TRAFFIC-11 (outbox و تأیید) و TRAFFIC-12 (رزرو و قطع در سقف) و LAW-BASEPROG-USE-05 (scope و سهمیه جدا) دارد و سازوکار موازی دوم برای همان کار ساخته نمی‌شود. تا این سازوکار و تطبیق سایه کامل نشود، تبدیل فقط داخلی و آزمایشی است و از حساب مشتری کم نمی‌شود و فروش یا واگذاری بیرونی بسته می‌ماند. relay گزارش ترافیک به CreatorBot و ack آن و dedup روی report_id و شارژ سهمیه ثانیه‌ای و قیمت باز صریح و pending است و ساخته‌شده فرض نمی‌شود.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هویت و رزرو و تسویه و گزارش یک‌بار محلی ساخته و تست شده است؛ relay و ack گیرنده CreatorBot و شارژ و تطبیق سایه باز صریح است.
- کلیدواژه: رزرو سهمیه تبدیل، تسویه و آزادسازی، گزارش ترافیک صدا | quota reserve and settle, traffic report for voice, shadow period

### LAW-BASEPROG-STT-11 — تست فارسی و معیار پذیرش و بازرس پیش از روشن‌شدن
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: تست روی سرور پلتفرم با مدل واقعی و بازرسی نهایی هنوز انجام نشده است. برنامه ساخت: مجموعه نمونه فارسی ثابت با متن مرجع، بنچمارک سرور واقعی، تست‌های منفی حریم و سهمیه و صف و تأیید بازرس با فایل خام نتیجه.
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: پیش از روشن‌شدن برای مصرف‌کننده واقعی، سرویس روی همان سرور پلتفرم سنجیده می‌شود، نه فقط ماشین تست: نمونه واقعی فارسی، اسم آهنگ و خواننده، تکه ترانه، جمله محاوره‌ای و نویز ملایم، ویس کوتاه و بلند و بار موازی به تعداد هسته سرور. معیار پذیرش از عددهای بخش 2 می‌آید: خطای کلمه نزدیک به 10.6% مجموع روی همان نمونه‌ها، پاسخ ویس کوتاه حدود 1 ثانیه در حالت گرم، رم هر worker حدود 110 تا 130 مگابایت و اشباع‌نشدن پیش از تعداد هسته واقعی. تست حذف ویس، جعل هویت از بدنه، سهمیه ناکافی، صف پر، timeout و سقوط worker جزو پذیرش است، نه کار بعدی. بازرس مستقل نتیجه را با مدرک خام تست تأیید می‌کند و بدون تأیید او سرویس روشن نمی‌شود؛ عدد بدون مدرک خام در سند نمی‌نشیند.
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: تست سرور پلتفرم با مدل واقعی و تأیید بازرس باز صریح است و تا آن روشن‌شدن بسته است.
- کلیدواژه: معیار پذیرش فارسی، بنچمارک سرور واقعی، تأیید بازرس | Persian acceptance criteria, production benchmark, inspector approval

### LAW-BASEPROG-STT-12 — ورود به گراف و سند استفاده و نسخه جاری و انتشار به مصرف‌کننده‌ها
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس مرکزی stt و همه مصرف‌کننده‌های تبدیل ویس. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس `stt` در گراف مرکزی گره خودش را دارد با یال به موتور و مدل `fa`، subject قرارداد، سهمیه و ترافیک، مجوز GPL و مصرف‌کننده‌هایش (نخست ربات موسیقی برای جست‌وجوی با ویس)؛ هیچ یالی به کانتینر مشتری وجود ندارد و همین نبودن، قانون STT-03 را در گراف نشان می‌دهد. قرارداد آن جزئی از نسخه جاری قرارداد استفاده است، چون سند استفاده و رجیستری انتشار نسخه 1 هنوز منتشر و اعمال نشده‌اند؛ اگر گیرنده‌ای نسخه 1 را بدون stt اعمال کرده باشد، stt با نسخه مکمل تازه می‌آید و متن نسخه قبلی بازنویسی نمی‌شود (LAW-BASEPROG-USE-03 و USE-10 و USE-11 و هم‌جهت با LAW-BASEPROG-TRAFFIC-13). فهرست سرویس‌های baseprog در همه سندها 14 سرویس است و `stt` سیزدهم با وضعیت ساخته‌شده محلی و مستقرنشده در آن می‌نشیند. هر گیرنده در رجیستری انتشار وضعیت خودش را دارد: applied یا pending یا blocked با دلیل، و قانون بدون وضعیت گیرنده کامل نیست. مصرف‌کننده تازه اول سند استفاده و قوانین همین نسخه و وضعیت انتشار خودش را می‌خواند و بعد وصل می‌شود (LAW-BASEPROG-USE-09).
- جای زندگی: `baseProg/internal/services/stt/` و `baseProg/internal/services/music/voice.go` — ساخته‌شده محلی، مستقرنشده؛ مصرف‌کننده نخست music و قرارداد در laws/USAGE.md
- چرا و منبع: دادگاه تخصصی stt؛ حکم نهایی در دادگاه تخصصی stt و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: ساخت محلی با تست‌های پکیج stt و music و busid و natsapi و شبیه‌ساز fake اثبات شده است؛ مدل واقعی و استقرار سرور و تست پذیرش فارسی و تأیید بازرس باز صریح است و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: مدل واقعی و سند مجوز دقیق هر جزء و اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ روی سرور باز صریح است.
- کلیدواژه: گره گراف تبدیل، نسخه جاری قرارداد، فهرست 13 سرویس | graph node, current contract version, thirteen services list

## بخش INTERNAL

### LAW-BASEPROG-INTERNAL-01 — ارتباط داخلی سرویس‌ها مجاز و لازم است؛ فقط روی نقشه یال‌های مجاز (internal service communication, music to stt)
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: خود baseprog به چیزهای خودش نیاز دارد و سرویس‌های داخلی آن باید بتوانند با هم حرف بزنند و کارشان را انجام دهند؛ مثلا قسمت موزیک برای جست‌وجوی صوتی به سرویس تبدیل صدا وصل می‌شود. این ارتباط مجاز و لازم است و هیچ سرویسی نیازش را با ساخت نسخه جدا از سرویس دیگر یا سیم‌کشی موازی دور نمی‌زند. اما اجازه، نقشه‌مند است: هر سرویس داخلی فقط به سرویس‌هایی صدا می‌زند و فقط از سرویس‌هایی می‌خواند که نقشه بخش 3 این حکم با جهت و اجازه مشخص اجازه داده است. دسترسی همه‌به‌همه ممنوع است؛ نداشتن یال یعنی نداشتن اجازه، حتی اگر باس از نظر فنی راه بدهد. هر سرویس با هویت و اجازه مشخص خودش صدا می‌زند، نه با هویت پروسه و نه با هویت سرویس دیگر.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: ارتباط داخلی سرویس‌ها، نقشه یال‌های مجاز، همه‌به‌همه ممنوع | internal service communication, music to stt, allowed edge map, no all-to-all

### LAW-BASEPROG-INTERNAL-02 — مسیر داخلی از مصرف‌کننده بیرونی جداست؛ subject و endpoint داخلی برای بیرونی باز نیست
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در جداسازی فنی — ممنوعیت از همین حالا حاکم است، ولی امروز جداسازی فقط پرچم `Internal` و نبود route HTTP است و روی باس هیچ جداسازی‌ای نیست (بخش 2.2). برنامه ساخت در بخش 7: فضای نام جدا برای endpoint داخلی یا فهرست deny صریح و تست‌شده در ACL، و انتقال رویداد سلامت منبع به فضای داخلی.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: مسیر داخلی و مسیر مصرف‌کننده بیرونی دو مسیر جدا با دو فضای نام و دو دسته credential جدا هستند. subjectهای `internal.*` و `admin.*` و endpointهای داخلی (امروز با پرچم `Internal`) برای هیچ مصرف‌کننده بیرونی باز نیستند: نه روی HTTP route می‌گیرند، نه روی باس با credential مصرف‌کننده قابل publish و subscribe و request هستند، و در سند استفاده هم به‌عنوان مسیر مصرف معرفی نمی‌شوند. رویدادی که رد منبع یا کلید خام یا داده داخلی حمل می‌کند، یا در فضای نام داخلی منتشر می‌شود یا اصلا منتشر نمی‌شود؛ انتشارش روی subject بیرونی‌نما ممنوع است. مصرف‌کننده بیرونی فقط همان سطح canonical سند استفاده را می‌بیند.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: جداسازی مسیر داخلی و بیرونی، فضای نام داخلی، endpoint داخلی برای بیرونی ممنوع | internal external separation, internal namespace, internal endpoint not for consumers

### LAW-BASEPROG-INTERNAL-03 — هویت داخلی واقعی با creds هر سرویس و ACL سمت سرور؛ پرچم Internal و ادعای بدنه هویت نیست
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در سازوکار — ممنوعیت اعتماد به باس بی‌هویت از همین حالا حاکم است، ولی در کد امروز یک اتصال مشترک بی‌هویت برای همه سرویس‌هاست و ACL سمت سرور وجود ندارد. اصلاحیه موج 0: سازوکار در LAW-BASEPROG-INTERNAL-12 ساخته و روی NATS واقعی تست شد؛ ساخت credential سرور واقعی عملیات مالک است.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر سرویس داخلی credential خودش را دارد (creds جدا به‌ازای هر سرویس) و هویتش فقط از همان credential می‌آید؛ هیچ فیلد هویتی در بدنه درخواست یا رویداد اعتماد نمی‌شود و پرچم `Internal` فقط نشانه طبقه‌بندی endpoint است، نه هویت و نه اجازه. سرور NATS با ACL سمت سرور، برای هر هویت فقط publish و subscribe و request روی subjectهای نقشه یال‌ها را اجازه می‌دهد و بقیه را رد می‌کند؛ اتصال بی‌هویت (anonymous) روی باس تولید ممنوع است. این قانون نقص P0 باس بدون هویت را می‌بندد: رسیدن به باس دیگر معادل رسیدن به همه endpointها نیست. تا ساخته‌شدن آن، باس فقط شبکه داخلی مورد اعتماد فرض می‌شود، هیچ مصرف‌کننده بیرونی روی آن نمی‌نشیند و این وضعیت در هر سند و فروش صریح گفته می‌شود، نه پنهان.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: هویت واقعی سرویس، creds هر سرویس، ACL سمت سرور، بستن نقص باس | per-service credentials, server-side ACL, anonymous bus forbidden, identity never from body

### LAW-BASEPROG-INTERNAL-04 — کمترین اجازه روی هر یال: جهت و عمل مشخص، پیش‌فرض بسته
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: اجازه هر یال دقیق و کمینه است: خواننده رویداد حق انتشار روی همان subject را ندارد، صدا‌زننده خواندنی حق صدا زدن endpoint نوشتنی همان سرویس را ندارد و هیچ سرویسی به‌خاطر داشتن یک یال، یال دیگری را به ارث نمی‌برد. پیش‌فرض همه‌جا بسته است و بازشدن هر subject برای هر هویت باید در نقشه و ACL هر دو دیده شود. credential یک سرویس هویت سرویس دیگر نمی‌شود و قرض‌دادن اتصال یا closure یک سرویس به سرویس دیگر برای دور زدن نقشه ممنوع است.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: کمترین اجازه، جهت و عمل یال، پیش‌فرض بسته | least privilege per edge, publish subscribe direction, default deny

### LAW-BASEPROG-INTERNAL-05 — زنجیره داخلی راه دور زدن مجوز و سهمیه و ترافیک نیست؛ مصرف نهایی یک بار به آغازگر نسبت داده می‌شود
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در سازوکار انتساب زنجیره — ممنوعیت دور زدن از همین حالا حاکم است، ولی امروز هیچ هویت پروژه‌ای در هیچ حلقه‌ای نیست و metering بایتی هم ساخته نشده است. سازوکار در INTERNAL-06 و برنامه ساخت بخش 7.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: وقتی درخواست یک پروژه یا حساب از چند سرویس داخلی رد می‌شود، مجوز و سهمیه و ترافیک آن در هیچ حلقه‌ای گم یا دور زده نمی‌شود. مصرف نهایی و ترافیک legهای مرزی زنجیره به همان پروژه و حساب درخواست‌کننده آغازگر نسبت داده و فقط یک بار شمرده می‌شود، طبق قانون‌های ترافیک (`TRAFFIC-03` و `TRAFFIC-04` و `TRAFFIC-10`)؛ جابه‌جایی داخلی بین سرویس‌های خود baseprog leg تازه‌ای برای کسر نمی‌سازد، ولی کار سهمیه‌بر سرویس مقصد (مثل ثانیه تبدیل صدا یا ذخیره و فچ cdn) به همان آغازگر حساب می‌شود. زنجیره‌ای که آغازگرش خود پلتفرم است (ایجنت‌های دوره‌ای، نوتیفایر قیمت، گرم‌کردن تصویر) مصرف پلتفرم است و به هیچ پروژه‌ای سرشکن نمی‌شود. سرویس داخلی نمی‌تواند با صدا زدن سرویس دیگر، سقف نرخ یا scope یا موجودی آغازگر را دور بزند؛ اگر آغازگر اجازه یا موجودی ندارد، زنجیره در همان حلقه اول متوقف می‌شود و مصرف بی‌حساب به اسم داخلی‌بودن ممنوع است.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: انتساب مصرف زنجیره، دور زدن سهمیه ممنوع، مصرف پلتفرم | chain attribution, no quota bypass, platform bucket, counted once

### LAW-BASEPROG-INTERNAL-06 — هویت پروژه در زنجیره با زمینه واگذاری امضاشده حفظ می‌شود، بدون دادن credential پروژه
- وضعیت: approved — تاریخ: 2026-12-31؛ موج 0 مرز باس: زمینه واگذاری امضاشده در envelope باس ساخته شد (هویت، اپراتور، نقش، دامنه، انقضا، nonce و replay-check) و جعل و انقضا و استفاده دوباره تست منفی دارد (LAW-BASEPROG-INTERNAL-12).
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هویت پروژه و instance آغازگر در طول زنجیره داخلی حفظ و قابل حسابرسی است، ولی credential خود پروژه هرگز به سرویس‌های داخلی داده یا فوروارد نمی‌شود. حلقه ورودی پس از احراز هویت از credential، یک زمینه واگذاری محدود می‌سازد: شناسه یکتای درخواست و زنجیره، پروژه و instance آغازگر، دامنه اجازه، سقف مصرف و زمان انقضا، با امضای همان حلقه ورودی. هر حلقه بعدی زمینه را راستی‌آزمایی می‌کند، فقط در همان دامنه و تا همان سقف کار می‌کند و در سابقه حسابرسی، هویت سرویس خودش و شناسه زنجیره و آغازگر را ثبت می‌کند. زمینه جعلی، منقضی یا بیرون از دامنه یعنی رد درخواست. سرویس داخلی نمی‌تواند از زمینه یک زنجیره برای درخواست دیگری یا پروژه دیگری استفاده کند.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست منفی جعل اپراتور و replay و انقضای envelope در busid و پنل و natsapi.
- اشتباه نیازمند اصلاح: اعمال زمینه در گیرنده‌های بیرون این مخزن فرض نمی‌شود و در رجیستری انتشار pending است.
- کلیدواژه: زمینه واگذاری امضاشده، حفظ هویت در زنجیره، حسابرسی زنجیره | signed delegation context, origin identity propagation, chain audit, no credential forwarding

### LAW-BASEPROG-INTERNAL-07 — خطا و تازگی در زنجیره: عدد حدسی ممنوع، خطا طبق قرارداد، مسیر پولی fail-closed
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس صدا‌زننده وقتی سرویس مقصد خطا می‌دهد یا داده ندارد، عدد حدسی، قیمت قبلیِ برچسب‌خورده به‌عنوان تازه، متن شنیده‌شده ساختگی یا اطمینان جعلی نمی‌سازد. خطا با کد و معنای قرارداد همان یال برمی‌گردد و از هم قابل تشخیص است (داده نیست، ورودی خراب، سهمیه نیست، مقصد در دسترس نیست، timeout) و متن خام خطای داخلی به مصرف‌کننده بیرونی نمی‌رسد. داده کهنه فقط وقتی برگردانده می‌شود که سن و زمانش صریح همراهش باشد و قرارداد آن یال کهنگی را اجازه داده باشد؛ برگرداندن بی‌برچسب داده کهنه ممنوع است. هر یال مهلت پاسخ مشخص دارد و retry فقط برای عمل بی‌اثر جانبی یا با شناسه idempotency مجاز است. در مسیر پولی، نرخ هنگام مصرف مستقیم خوانده و تازگی‌اش سنجیده می‌شود و اگر نرخ نباشد یا کهنه‌تر از سقف قانون باشد، مسیر fail-closed متوقف می‌شود (`USE-07`)؛ رویداد به‌تنهایی مبنای پول نیست.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: اشتباه جداگانه‌ای برای این قانون در حکم ثبت نشده است؛ نقص‌های مرتبط در laws/reports/defects.md آمده‌اند.
- کلیدواژه: عدد حدسی ممنوع، برچسب سن داده کهنه، خطای قراردادی یال | no fabricated numbers, stale data labeled, contract errors, money fail-closed

### LAW-BASEPROG-INTERNAL-08 — یال داخل‌پروسه‌ای هم یال است: closure مستقیم جای قرارداد و چک را نمی‌گیرد
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در برگرداندن یال chart و cdn به قرارداد — ممنوعیت دور زدن قرارداد از همین حالا حاکم است و یال تازه با این شکل ساخته نمی‌شود. برنامه ساخت در بخش 7.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: ارتباط داخلی فقط روی باس نیست؛ closure تزریق‌شده و دسترسی مستقیم داخل یک پروسه هم یال داخلی حساب می‌شود و همان قانون‌ها را دارد: در نقشه ثبت می‌شود، فقط عمل مجاز خودش را انجام می‌دهد و چک مالک و سهمیه و حسابرسی قرارداد مقصد را دور نمی‌زند. نمونه امروز یال chart به cdn است که مستقیم به store می‌رسد و فایل را بدون مالک می‌گذارد؛ این شکل فقط تا برگشتن به مسیر قراردادی cdn (با مالک و حساب و همان چک‌های endpoint) تحمل می‌شود و الگوی ساخت یال تازه نیست. هیچ سرویسی store یا دیتابیس سرویس دیگر را مستقیم نمی‌خواند و نمی‌نویسد؛ نیاز تازه از قرارداد همان سرویس رد می‌شود.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: closure داخل‌پروسه‌ای، دور زدن قرارداد ممنوع، مالک فایل تصویر | in-process edge, no direct store access, contract bypass forbidden
- اصلاحیه موج 1: یال chart به cdn قرارداد مالک‌دار است (save و delete با مالک صریح و چک مالکیت در store) و closure مستقیم بدون مالک و سهمیه و حسابرسی دیگر نیست؛ یال chart داخل currency و credential محدود آن در CHART-01 ثبت است و همه‌به‌همه ممنوع می‌ماند.

### LAW-BASEPROG-INTERNAL-09 — یال تازه اول قانون و گراف، بعد کد؛ نقشه و ACL و تست منفی با هم حرکت می‌کنند
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در سازوکار رجیستری یال و تست منفی — امروز رجیستری مرکزی رویداد و یال وجود ندارد (`NATS-04` draft) و هیچ تست ACLای نیست. برنامه ساخت در بخش 7.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: هر یال تازه یا تغییر جهت و اجازه یال موجود، اول در قانون و نقشه یال‌ها و گراف مرکزی ثبت و در دادگاه یا چرخه قانون تصویب می‌شود، بعد کدش نوشته می‌شود؛ یالی که فقط در کد هست و در نقشه نیست، نقص است. نقشه یال‌ها، ACL سمت سرور و سند استفاده باید همیشه یک حرف بزنند و تغییر هرکدام بدون بقیه کامل نیست. برای هر یال تست مثبت (عمل مجاز کار می‌کند) و تست منفی (هویت دیگر و عمل دیگر رد می‌شود) لازم است و نبود تست منفی یعنی یال اثبات‌شده نیست. نسخه قرارداد استفاده که نقشه در آن عوض می‌شود طبق قانون‌های انتشار به همه مصرف‌کننده‌ها می‌رسد و متن نسخه قبلی بازنویسی نمی‌شود.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ هویت و ACL هر سرویس هنوز ساخته نشده
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: هنجار حاکم است ولی سازوکارش هنوز ساخته نشده؛ فاصله کد تا قانون در متن وضعیت همین مدخل و laws/reports/defects.md ثبت است و تا بستن آن، رفتار فعلی مجاز فرض نمی‌شود.
- کلیدواژه: ثبت یال پیش از کد، رجیستری یال‌ها، تست منفی اجازه | edge registry before code, negative ACL tests, graph entry

### LAW-BASEPROG-INTERNAL-10 — یال موزیک به تبدیل صدا از حالا قانون دارد و تا ساخته‌شدن سرویس، زنده فرض نمی‌شود
- وضعیت: approved — تاریخ: 2026-12-31؛ وضعیت دوگانه دادگاه تخصصی: approved در هنجار و draft در قابلیت — ممنوعیت موتور جدا و زنده‌فرض‌کردن از همین حالا حاکم است؛ یال و جست‌وجوی صوتی موزیک در کد محلی ساخته شده ولی تا استقرار و مدل واقعی و شارژ و پذیرش، قابلیت draft و مستقرنشده است. ترتیب ساخت تابع پیش‌نیازهای `COURT-STT.md` است: هویت و سهمیه و رزرو و بررسی مجوز پیش از روشن‌شدن.
- دامنه: ارتباط داخلی سرویس‌های baseprog با یکدیگر و مرز آن با مصرف‌کننده بیرونی. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: جست‌وجوی صوتی موزیک فقط از یال نقشه به سرویس مرکزی تبدیل صدا انجام می‌شود: موزیک ویس کاربر را با هویت و سهمیه آغازگر می‌فرستد، متن می‌گیرد و جست‌وجو را با تطبیق تقریبی انجام می‌دهد؛ ساخت موتور یا مدل جدا در موزیک و نگه‌داشتن ویس و متن شنیده‌شده بیرون از همان درخواست ممنوع است (امتداد قانون‌های `STT-01` تا `STT-07`). سرویس تبدیل صدا در مخزن محلی ساخته شده ولی روی سرور مستقر و با مدل واقعی اثبات نشده است و این یال در هر فهرست و سند با وضعیت ساخته‌شده محلی و مستقرنشده نشان داده می‌شود، جست‌وجوی صوتی وعده داده یا فروخته نمی‌شود و موزیک در نبود آن، نبود قابلیت را صریح می‌گوید، نه اینکه نتیجه حدسی بسازد.
- جای زندگی: `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go` — باس و ثبت سرویس‌ها؛ یال music به stt و هویت و ACL آن در کد محلی ساخته شده و provisioning سرور باز صریح است
- چرا و منبع: دادگاه تخصصی ارتباط داخلی؛ حکم نهایی در دادگاه تخصصی ارتباط داخلی و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: برنامه ساخت و تست در متن وضعیت همین مدخل و حکم دادگاه تخصصی آمده است؛ تا ساخته‌شدن، مدرک اجرا وجود ندارد و قابلیت زنده فرض نمی‌شود.
- اشتباه نیازمند اصلاح: یال محلی ساخته و تست شده است؛ استقرار و مدل واقعی و شارژ و relay و ack و پذیرش باز صریح است و تا بستن آن‌ها جست‌وجوی صوتی زنده فرض نمی‌شود.
- کلیدواژه: جست‌وجوی صوتی موزیک، ویس کاربر و حذف آن، قابلیت مستقرنشده | voice search edge, transcript handling, undeployed capability honesty

## بخش API

### LAW-BASEPROG-API-01 — ارکستر OTP با کلید مشتری و جایگزینی کانال
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: کلید پنل خود مشتری وصل شده باشد یا قرارداد رسمی فروش مجدد و نمایندگی با ارائه‌دهنده امضا شده باشد؛ قیمت کشور مقصد مشتری واقعی پیش از قیمت‌گذاری اشتراک خوانده شده باشد
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: ارکستر OTP با کلید مشتری و جایگزینی کانال. برنامه ساخت: قرارداد نسخه‌دار و قالب تأییدشده و محدودیت تلاش و عمر کد و سقف هزینه هر پروژه و مشتری و گزارش تحویل و مسیر جایگزین Telegram Gateway و تماس صوتی و TOTP و ایمیل و ضد سوءاستفاده و حداقل نگهداری شماره و کد. شرط شروع: کلید پنل خود مشتری وصل شده باشد یا قرارداد رسمی فروش مجدد و نمایندگی با ارائه‌دهنده امضا شده باشد؛ قیمت کشور مقصد مشتری واقعی پیش از قیمت‌گذاری اشتراک خوانده شده باشد
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: کلید پنل خود مشتری وصل شده باشد یا قرارداد رسمی فروش مجدد و نمایندگی با ارائه‌دهنده امضا شده باشد؛ قیمت کشور مقصد مشتری واقعی پیش از قیمت‌گذاری اشتراک خوانده شده باشد
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: کلید پنل خود مشتری وصل شده باشد یا قرارداد رسمی فروش مجدد و نمایندگی با ارائه‌دهنده امضا شده باشد؛ قیمت کشور مقصد مشتری واقعی پیش از قیمت‌گذاری اشتراک خوانده شده باشد
- کلیدواژه: کد یک‌بارمصرف، تایید شماره، پیامک خدماتی | otp orchestrator, phone verification, customer key

### LAW-BASEPROG-API-02 — ایمیل تراکنشی مشترک با دامنه تأییدشده و سرکوب آدرس بد
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: دامنه و SPF و DKIM و DMARC آماده و سیاست احراز مشتری و سقف سخت ارسال تصویب شده باشد؛ شرایط ارائه‌دهنده برای ارسال از طرف مشتری خوانده و ثبت شده باشد
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: ایمیل تراکنشی مشترک با دامنه تأییدشده و سرکوب آدرس بد. برنامه ساخت: قالب و صف ارسال و webhook تحویل و bounce و complaint و سرکوب آدرس بد و زیردامنه جدا هر مشتری و سهمیه و بررسی محتوا و گزارش مصرف هر پروژه. شرط شروع: دامنه و SPF و DKIM و DMARC آماده و سیاست احراز مشتری و سقف سخت ارسال تصویب شده باشد؛ شرایط ارائه‌دهنده برای ارسال از طرف مشتری خوانده و ثبت شده باشد
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: دامنه و SPF و DKIM و DMARC آماده و سیاست احراز مشتری و سقف سخت ارسال تصویب شده باشد؛ شرایط ارائه‌دهنده برای ارسال از طرف مشتری خوانده و ثبت شده باشد
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: دامنه و SPF و DKIM و DMARC آماده و سیاست احراز مشتری و سقف سخت ارسال تصویب شده باشد؛ شرایط ارائه‌دهنده برای ارسال از طرف مشتری خوانده و ثبت شده باشد
- کلیدواژه: ایمیل تراکنشی، بازیابی حساب، رسید اشتراک | transactional email, verified domain, bounce suppression

### LAW-BASEPROG-API-03 — درگاه هوش مصنوعی متنی با مدل پیش‌فرض ارزان و سقف سخت هزینه
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: سقف هزینه و سطح کیفیت هر پلن اشتراک تصویب شده باشد و شرایط ارائه‌دهنده برای عرضه محصول به کاربر نهایی و ممنوعیت فروش کلید ثبت شده باشد؛ بدون سقف شروع نمی‌شود
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: درگاه هوش مصنوعی متنی با مدل پیش‌فرض ارزان و سقف سخت هزینه. برنامه ساخت: مسیریابی مدل و سقف توکن و هزینه هر اشتراک و هر مشتری و ثبت مصرف و کش پاسخ تکراری و فیلتر ورودی و خروجی و مسیر جایگزین هنگام قطعی و تست کیفیت فارسی روی نمونه واقعی ربات‌ها. شرط شروع: سقف هزینه و سطح کیفیت هر پلن اشتراک تصویب شده باشد و شرایط ارائه‌دهنده برای عرضه محصول به کاربر نهایی و ممنوعیت فروش کلید ثبت شده باشد؛ بدون سقف شروع نمی‌شود
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: سقف هزینه و سطح کیفیت هر پلن اشتراک تصویب شده باشد و شرایط ارائه‌دهنده برای عرضه محصول به کاربر نهایی و ممنوعیت فروش کلید ثبت شده باشد؛ بدون سقف شروع نمی‌شود
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: سقف هزینه و سطح کیفیت هر پلن اشتراک تصویب شده باشد و شرایط ارائه‌دهنده برای عرضه محصول به کاربر نهایی و ممنوعیت فروش کلید ثبت شده باشد؛ بدون سقف شروع نمی‌شود
- کلیدواژه: هوش مصنوعی متنی، خلاصه‌سازی، دسته‌بندی پیام | ai gateway, cheap default model, hard cost cap

### LAW-BASEPROG-API-04 — متن به گفتار فارسی با صدای مجاز و سهمیه نویسه
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: مجوز تجاری مدل و صدا کتبی روشن باشد و رضایت صاحب هر صدای شبیه‌سازی‌شده گرفته شده باشد؛ مسیر OEM بیرونی فقط با مشتری کافی برای پلن Scale و تصمیم مالک
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: متن به گفتار فارسی با صدای مجاز و سهمیه نویسه. برنامه ساخت: انتخاب صدای مجاز و سهمیه نویسه و صف تولید و کش امن متن تکراری و حذف فایل و تست تلفظ فارسی و نام‌ها و اعداد. شرط شروع: مجوز تجاری مدل و صدا کتبی روشن باشد و رضایت صاحب هر صدای شبیه‌سازی‌شده گرفته شده باشد؛ مسیر OEM بیرونی فقط با مشتری کافی برای پلن Scale و تصمیم مالک
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: مجوز تجاری مدل و صدا کتبی روشن باشد و رضایت صاحب هر صدای شبیه‌سازی‌شده گرفته شده باشد؛ مسیر OEM بیرونی فقط با مشتری کافی برای پلن Scale و تصمیم مالک
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: مجوز تجاری مدل و صدا کتبی روشن باشد و رضایت صاحب هر صدای شبیه‌سازی‌شده گرفته شده باشد؛ مسیر OEM بیرونی فقط با مشتری کافی برای پلن Scale و تصمیم مالک
- کلیدواژه: متن به گفتار، خواندن خبر، صدای ربات | text to speech, licensed voice, character quota

### LAW-BASEPROG-API-05 — OCR متصل به فایل cdn با سهمیه واحد و حذف روشن
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: مالکیت و مستأجر فایل cdn ساخته شده باشد و شرایط ارائه‌دهنده برای نگهداری و نمایش نتیجه خوانده شده باشد
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: OCR متصل به فایل cdn با سهمیه واحد و حذف روشن. برنامه ساخت: صف پردازش و سقف اندازه و صفحه و سهمیه واحد هر قابلیت و ثبت نتیجه و اطمینان و اتصال نتیجه به فایل cdn و نگهداری و حذف تابع مالکیت فایل و تست فارسی و دست‌خط و جدول و سند اسکن‌شده. شرط شروع: مالکیت و مستأجر فایل cdn ساخته شده باشد و شرایط ارائه‌دهنده برای نگهداری و نمایش نتیجه خوانده شده باشد
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: مالکیت و مستأجر فایل cdn ساخته شده باشد و شرایط ارائه‌دهنده برای نگهداری و نمایش نتیجه خوانده شده باشد
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: مالکیت و مستأجر فایل cdn ساخته شده باشد و شرایط ارائه‌دهنده برای نگهداری و نمایش نتیجه خوانده شده باشد
- کلیدواژه: خواندن متن عکس، سند و رسید، استخراج متن تصویر | ocr, document text extraction, cdn file

### LAW-BASEPROG-API-06 — امتیاز ریسک ثبت‌نام از ایمیل و شماره و IP، بدون مسدودسازی تک‌نشانه
- وضعیت: approved — تاریخ: 2027-01-01؛ اصلاحیه ساخت موج 1 API: ساخته‌شده محلی موج 1 API در 2027-01-01 (فقط commit محلی و بدون push و بدون استقرار): سرویس validation با endpointهای risk و appeal و appeal-status روی HTTP و NATS با scope دقیق validation/risk و سهمیه واحد روزانه جدا و fail-closed و ترافیک یک‌بار با report_id یکتا ساخته شد. نسخه خودساخته است: نحو ایمیل و دامنه یک‌بارمصرف و نقش‌محور و MX با timeout و کش کوتاه هش‌دار، قالب شماره، و نشانه IP فقط از فهرست CIDR نگهداری‌شده اپراتور (خالی یعنی unknown، نه ادعای سالم)؛ هیچ provider بیرونی و کلیدی نیست. نتیجه فقط امتیاز و دلیل و تصمیم allow یا review یا challenge است و مسدودسازی تک‌نشانه در قرارداد نیست (single_signal_block همیشه false) و راه اعتراض با رکورد هش‌دار و TTL هست. ایمیل و شماره و IP خام ذخیره و لاگ نمی‌شود. سنجش نرخ خطای واقعی روی ترافیک واقعی و خرید IPinfo یا Abstract و فروش و استقرار باز صریح و تصمیم مالک است و موج 2 و 3 ساخته‌شده فرض نمی‌شوند. اصلاحیه دور 2 پس از REJECT checkpoint 104: پاسخ IP با فهرست CIDR خالی یا ناقص نشانه unknown صریح با 0 امتیاز دارد و ادعای سالم ساخته نمی‌شود؛ فاصله و نویسه نامعتبر در بخش محلی ایمیل نحو غلط است و زیر دامنه دامنه یک‌بارمصرف هم همان نشانه را می‌گیرد؛ MXTimeout حداکثر 10 ثانیه و CacheTTL حداکثر 1 ساعت در config مرکزی سقف دارد و پیش‌فرض سرویس خاموش است تا provisioning صریح.
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: امتیاز ریسک ثبت‌نام از ایمیل و شماره و IP، بدون مسدودسازی تک‌نشانه. برنامه ساخت: نسخه خودساخته بررسی ایمیل و شماره و نشانه‌های IP و کش کوتاه‌مدت نتیجه و سهمیه هر پروژه و امتیاز ریسک داخلی با دلیل تصمیم و راه اعتراض و سنجش نرخ خطای واقعی. شرط شروع: اول نسخه خودساخته روی ترافیک واقعی پروژه‌های مالک سنجیده شده باشد؛ خرید IPinfo یا Abstract فقط با شرایط نمایش و نگهداری روشن و attribution لازم در محصول
- جای زندگی: `baseProg/internal/services/validation` — ساخته‌شده محلی و مستقرنشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست مثبت و منفی قرارداد و هویت و scope و سهمیه و مالکیت و سقف و retention در همین موج؛ تست کامل با مانگو و NATS و عدد دقیق و skip غیرسبز در گزارش مرحله‌ای checkpoint 103
- اشتباه نیازمند اصلاح: متن پیش از ساخت موج 1 که این قابلیت را ساخته‌نشده می‌دانست تمیز شد؛ فروش و استقرار و تصمیم‌های باز همین اصلاحیه بسته ادعا نمی‌شود
- کلیدواژه: اعتبارسنجی ایمیل و شماره، تشخیص VPN و پروکسی، ضد ثبت‌نام جعلی | validation, ip risk score, vpn proxy detection

### LAW-BASEPROG-API-07 — جعبه‌ابزار قطعی ایرانی و تقویم شمسی داخل اشتراک پایه
- وضعیت: approved — تاریخ: 2027-01-01؛ اصلاحیه ساخت موج 1 API: ساخته‌شده محلی موج 1 API در 2027-01-01 (فقط commit محلی و بدون push و بدون استقرار): سرویس toolkit با endpointهای validate و calendar و normalize و number-words روی HTTP و NATS با scope و سهمیه واحد روزانه جدا و fail-closed و ترافیک یک‌بار با report_id یکتا ساخته شد. اعتبارسنجی آفلاین کد ملی و شبا و کارت و موبایل و کد پستی صریحا استعلام هویت نیست (identity_verified همیشه false). تبدیل شمسی و میلادی محاسبه خودمان است؛ تعطیلات فقط جدول ثابت خورشیدی نگهداری‌شده خودمان با برچسب منبع است و تعطیلات قمری و اوقات شرعی بدون جدول رسمی مالک عرضه نمی‌شود و در پاسخ unavailable صریح است. نرمال‌سازی فارسی و عدد به حروف داخل اشتراک پایه است و قیمت جدا ساخته نشده. مسئول به‌روزرسانی سالانه جدول رسمی و استقرار و فروش باز صریح و تصمیم مالک است. اصلاحیه دور 2 پس از REJECT checkpoint 104: عدد بیرون از بازه کوادریلیون از جمله کمینه int64 خطای صریح out of range است و خروجی خالی با ok ساخته نمی‌شود؛ اعتبارسنجی رقمی حرف یا نویسه اضافه را حذف نمی‌کند و فقط رقم و جداکننده مجاز فاصله و خط تیره و + آغازین موبایل پذیرفته است؛ پیش‌فرض سرویس خاموش است تا provisioning صریح. اصلاحیه دور 3 پس از REJECT checkpoint 106: + آغازین فقط برای موبایل مجاز است و در کد ملی و کارت و کد پستی مقدار نامعتبر است؛ جداکننده‌های مجاز فاصله و خط تیره و مرز int64 و رد حرف اضافه همان می‌ماند.
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: جعبه‌ابزار قطعی ایرانی و تقویم شمسی داخل اشتراک پایه. برنامه ساخت: اعتبارسنجی چک‌رقمی و تبدیل تاریخ و جدول تعطیلات و اوقات شرعی نگهداری‌شده خودمان و نرمال‌سازی ی و ک و عدد به حروف و نام‌گذاری روشن که استعلام هویت نیست و تست روی فرم‌های واقعی پنل‌ها. شرط شروع: جدول رسمی تعطیلات و اوقات و مسئول به‌روزرسانی سالانه آن مشخص شده باشد؛ مجوز بیرونی نمی‌خواهد
- جای زندگی: `baseProg/internal/services/toolkit` — ساخته‌شده محلی و مستقرنشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست مثبت و منفی قرارداد و هویت و scope و سهمیه و مالکیت و سقف و retention در همین موج؛ تست کامل با مانگو و NATS و عدد دقیق و skip غیرسبز در گزارش مرحله‌ای checkpoint 103
- اشتباه نیازمند اصلاح: متن پیش از ساخت موج 1 که این قابلیت را ساخته‌نشده می‌دانست تمیز شد؛ فروش و استقرار و تصمیم‌های باز همین اصلاحیه بسته ادعا نمی‌شود
- کلیدواژه: کد ملی و شبا و کارت، تقویم شمسی و تعطیلات، نرمال‌سازی فارسی | iranian toolkit, jalali calendar, offline validation

### LAW-BASEPROG-API-08 — لینک کوتاه و QR پویا روی دامنه خود مالک با ضد فیشینگ
- وضعیت: approved — تاریخ: 2027-01-01؛ اصلاحیه ساخت موج 1 API: ساخته‌شده محلی موج 1 API در 2027-01-01 (فقط commit محلی و بدون push و بدون استقرار): سرویس links با endpointهای create و list و get و disable و stats و qr و report و مسیر عمومی تغییر مسیر /r/<code> و endpoint داخلی abuse-disable و abuse-enable فقط برای اپراتور پنل ساخته شد. مالکیت از credential است، scope ساخت و غیرفعال‌سازی دقیق است، سهمیه واحد روزانه و سقف رکورد هر مالک و diskcap و TTL انقضا و نگهداری آمار 90 روزه جدا و fail-closed است و ترافیک API یک‌بار با report_id یکتا شمرده می‌شود؛ کلیک عمومی به مالک شارژ نمی‌شود و فقط آمار تجمیعی بدون IP و User-Agent خام می‌ماند. مقصد فقط https بدون credential و IP و میزبان خصوصی و کوتاه‌کننده شناخته‌شده است و گزارش تخلف با گزارشگر متمایز و قطع سریع خودکار و دستی دارد. QR پویا روی همان لینک داخلی با موتور QR خودمان ساخته می‌شود و خرید Bitly و QR TIGER انجام نشد. دامنه عمومی مالک و سیاست تخلف نهایی و استقرار و فروش باز صریح و تصمیم مالک است؛ بدون دامنه پیکربندی‌شده short_url تهی و دلیل آن صریح است. اصلاحیه دور 2 پس از REJECT checkpoint 104: ضد فیشینگ نقطه پایانی و زیر دامنه کوتاه‌کننده شناخته‌شده و میزبان hex و octal و عددی شبیه IP و برچسب زیرخط‌دار و خط تیره آغازین و پایانی و نقطه دوتایی را رد می‌کند؛ گزارشگر تخلف مالک credential است نه نمونه کلید، پس چند کلید یک مالک 1 گزارش شمرده می‌شود و مالک با هر کلیدش لینک خودش را گزارش نمی‌کند؛ دامنه عمومی config فقط https روی دامنه عمومی بدون IP و مسیر و query و fragment و پورت غیر 443 است؛ آمار روزانه در diskcap شمرده می‌شود و سقف‌های config در حد مقدار اعلامی است و پیش‌فرض سرویس خاموش است تا provisioning صریح. اصلاحیه دور 3 پس از REJECT checkpoint 106: سقف رکورد لینک هر مالک (همه رکوردهای مالک با هر وضعیتی؛ غیرفعال‌سازی جا را آزاد نمی‌کند و انقضای TTL آزاد می‌کند) و چک diskcap لینک و آمار روزانه زیر هم‌زمانی اتمیک است: شمارش و برآورد و درج زیر قفل اتمیک همان store انجام می‌شود تا درخواست‌های موازی از سقف رد نشوند، شارژ سهمیه بازنده و درج ناموفق برگردد و هیچ رزروی نشت نکند.
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: لینک کوتاه و QR پویا روی دامنه خود مالک با ضد فیشینگ. برنامه ساخت: رکورد لینک و مسیر تغییر مسیر و آمار کلیک و اسکن و بررسی مقصد و ضد فیشینگ و اسپم و سقف ساخت و گزارش تخلف و قطع سریع لینک بد و QR ثابت و پویا روی همان لینک داخلی. شرط شروع: دامنه و سیاست تخلف و قطع سریع تصویب شده باشد؛ خرید Bitly و QR TIGER برای هسته انجام نمی‌شود
- جای زندگی: `baseProg/internal/services/links` — ساخته‌شده محلی و مستقرنشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست مثبت و منفی قرارداد و هویت و scope و سهمیه و مالکیت و سقف و retention در همین موج؛ تست کامل با مانگو و NATS و عدد دقیق و skip غیرسبز در گزارش مرحله‌ای checkpoint 103
- اشتباه نیازمند اصلاح: متن پیش از ساخت موج 1 که این قابلیت را ساخته‌نشده می‌دانست تمیز شد؛ فروش و استقرار و تصمیم‌های باز همین اصلاحیه بسته ادعا نمی‌شود
- کلیدواژه: لینک کوتاه، QR پویا، آمار کلیک و اسکن | short link, dynamic qr, click stats

### LAW-BASEPROG-API-09 — تبدیل فایل و رسانه و PDF و اسکرین‌شات با موتور خود baseprog
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: اجازه و مالکیت و مستأجر cdn ساخته شده باشد و مدل امنیت فایل ناشناس و سقف منابع تصویب و تست شده باشد؛ بدون آن شروع نمی‌شود
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: تبدیل فایل و رسانه و PDF و اسکرین‌شات با موتور خود baseprog. برنامه ساخت: صف کار و امنیت فایل ناشناس و جداسازی پردازش و سقف CPU و حجم و زمان و حذف خودکار ورودی و خروجی و سهمیه هر اشتراک و اتصال فایل به cdn. شرط شروع: اجازه و مالکیت و مستأجر cdn ساخته شده باشد و مدل امنیت فایل ناشناس و سقف منابع تصویب و تست شده باشد؛ بدون آن شروع نمی‌شود
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: اجازه و مالکیت و مستأجر cdn ساخته شده باشد و مدل امنیت فایل ناشناس و سقف منابع تصویب و تست شده باشد؛ بدون آن شروع نمی‌شود
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: اجازه و مالکیت و مستأجر cdn ساخته شده باشد و مدل امنیت فایل ناشناس و سقف منابع تصویب و تست شده باشد؛ بدون آن شروع نمی‌شود
- کلیدواژه: تبدیل فایل، PDF، اسکرین‌شات | media conversion, pdf tools, screenshot

### LAW-BASEPROG-API-10 — داده ورزشی زنده با کش مشترک و بدون odds
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: تأیید کتبی شرایط نمایش و عرضه همان پلن ارائه‌دهنده گرفته شده باشد و صفحه رسمی قیمت پیش از خرید دوباره دیده شده باشد؛ odds بیرون از این قانون است
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: داده ورزشی زنده با کش مشترک و بدون odds. برنامه ساخت: کش مشترک نتیجه زنده و زمان‌بندی فراخوانی بر اساس مسابقه زنده و نرمال‌سازی لیگ‌ها و سهمیه روزانه و هشدار نزدیک شدن به سقف و نمونه‌برداری درستی لیگ‌های کم‌اهمیت و فارسی‌سازی نام‌ها. شرط شروع: تأیید کتبی شرایط نمایش و عرضه همان پلن ارائه‌دهنده گرفته شده باشد و صفحه رسمی قیمت پیش از خرید دوباره دیده شده باشد؛ odds بیرون از این قانون است
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: تأیید کتبی شرایط نمایش و عرضه همان پلن ارائه‌دهنده گرفته شده باشد و صفحه رسمی قیمت پیش از خرید دوباره دیده شده باشد؛ odds بیرون از این قانون است
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: تأیید کتبی شرایط نمایش و عرضه همان پلن ارائه‌دهنده گرفته شده باشد و صفحه رسمی قیمت پیش از خرید دوباره دیده شده باشد؛ odds بیرون از این قانون است
- کلیدواژه: نتیجه زنده فوتبال، جدول و برنامه بازی، هشدار گل | live football data, shared cache, no odds

### LAW-BASEPROG-API-11 — API امتیاز آنتی‌اسپم گروه تلگرام با دلیل و راه اعتراض
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: موتور داخلی روی گروه واقعی سنجیده شده باشد و سیاست فهرست مشترک و اعتراض تصویب شده باشد؛ خرید Akismet بیرون از این قانون و بعداً است
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: API امتیاز آنتی‌اسپم گروه تلگرام با دلیل و راه اعتراض. برنامه ساخت: امتیاز توضیح‌پذیر روی موتور آنتی‌اسپم مالک و فهرست مشترک با دلیل و تاریخ و راه حذف و اعتراض و گزارش مدیر و اجازه مدیر گروه برای داده گروه و اقدام نهایی دست مدیر. شرط شروع: موتور داخلی روی گروه واقعی سنجیده شده باشد و سیاست فهرست مشترک و اعتراض تصویب شده باشد؛ خرید Akismet بیرون از این قانون و بعداً است
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: موتور داخلی روی گروه واقعی سنجیده شده باشد و سیاست فهرست مشترک و اعتراض تصویب شده باشد؛ خرید Akismet بیرون از این قانون و بعداً است
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: موتور داخلی روی گروه واقعی سنجیده شده باشد و سیاست فهرست مشترک و اعتراض تصویب شده باشد؛ خرید Akismet بیرون از این قانون و بعداً است
- کلیدواژه: آنتی‌اسپم گروه، امتیاز اسپم فارسی، فهرست مشترک | telegram antispam score, shared blocklist, appeal

### LAW-BASEPROG-API-12 — نقشه و آدرس خودمیزبان و ایرانی با کلید مشتری، در باندل داده محلی
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: برای نقشه ایرانی قرارداد یا کلید خود مشتری با ارائه‌دهنده مجاز باشد و برای جهان نمونه خودمیزبان بالا آمده باشد؛ پاس‌تروی Google و Nominatim عمومی ممنوع است
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: نقشه و آدرس خودمیزبان و ایرانی با کلید مشتری، در باندل داده محلی. برنامه ساخت: نمونه خودمیزبان OSM و به‌روزرسانی داده و لایه یکدست آدرس و کد پستی و کش مجاز و سهمیه هر پروژه و کمینه نگهداری آدرس مشتری و تست آدرس فارسی شهرهای هدف. شرط شروع: برای نقشه ایرانی قرارداد یا کلید خود مشتری با ارائه‌دهنده مجاز باشد و برای جهان نمونه خودمیزبان بالا آمده باشد؛ پاس‌تروی Google و Nominatim عمومی ممنوع است
- جای زندگی: سرویس تازه تصویب‌شده؛ هنوز در کد ساخته نشده و جای ساختش داخل baseprog است
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: برای نقشه ایرانی قرارداد یا کلید خود مشتری با ارائه‌دهنده مجاز باشد و برای جهان نمونه خودمیزبان بالا آمده باشد؛ پاس‌تروی Google و Nominatim عمومی ممنوع است
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: برای نقشه ایرانی قرارداد یا کلید خود مشتری با ارائه‌دهنده مجاز باشد و برای جهان نمونه خودمیزبان بالا آمده باشد؛ پاس‌تروی Google و Nominatim عمومی ممنوع است
- کلیدواژه: نقشه و آدرس، تبدیل مختصات، کد پستی و مسیر | self-hosted geo, iranian address, customer key map

### LAW-BASEPROG-API-13 — ارتقای currency و chart: تاریخچه تمیز و هشدار و وب‌هوک با زمان و منبع هر قیمت
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: بازنویسی ذخیره currency و رفتن chart داخل currency تمام شده باشد و تکلیف مجوز هر منبع نرخ روشن باشد؛ CoinGecko و Twelve Data فقط با ماشه ردیف‌های 19 و 20
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: ارتقای currency و chart: تاریخچه تمیز و هشدار و وب‌هوک با زمان و منبع هر قیمت. برنامه ساخت: تاریخچه تمیز و هشدار قیمت و وب‌هوک و خروجی نمودار داخل currency پس از رفتن chart به آن و برچسب زمان و منبع و کهنگی و گیت تازگی مسیر پولی طبق USE-07 و بدون توصیه خرید و فروش. شرط شروع: بازنویسی ذخیره currency و رفتن chart داخل currency تمام شده باشد و تکلیف مجوز هر منبع نرخ روشن باشد؛ CoinGecko و Twelve Data فقط با ماشه ردیف‌های 19 و 20
- جای زندگی: `baseProg/internal/services/currency/service.go` — ارتقای سرویس موجود؛ قابلیت تازه هنوز ساخته نشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: بازنویسی ذخیره currency و رفتن chart داخل currency تمام شده باشد و تکلیف مجوز هر منبع نرخ روشن باشد؛ CoinGecko و Twelve Data فقط با ماشه ردیف‌های 19 و 20
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: بازنویسی ذخیره currency و رفتن chart داخل currency تمام شده باشد و تکلیف مجوز هر منبع نرخ روشن باشد؛ CoinGecko و Twelve Data فقط با ماشه ردیف‌های 19 و 20
- کلیدواژه: هشدار قیمت، تاریخچه نرخ، طلا و کریپتو | price alerts, clean history, source and freshness label

### LAW-BASEPROG-API-14 — ارتقای news: جست‌وجو و دسته‌بندی و خلاصه و ترجمه با تیتر و پیوند منبع
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: بازنویسی ذخیره news در صف یک‌یکی رسیده باشد و حالت مجوز منبع‌ها روشن باشد؛ متن کامل بدون مجوز خبرگزاری عرضه نمی‌شود
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: ارتقای news: جست‌وجو و دسته‌بندی و خلاصه و ترجمه با تیتر و پیوند منبع. برنامه ساخت: جست‌وجو و دسته‌بندی و خلاصه ساخته خودمان و ترجمه و تیتر و پیوند و نام منبع و حالت مجوز هر منبع در قرارداد مصرف‌کننده. شرط شروع: بازنویسی ذخیره news در صف یک‌یکی رسیده باشد و حالت مجوز منبع‌ها روشن باشد؛ متن کامل بدون مجوز خبرگزاری عرضه نمی‌شود
- جای زندگی: `baseProg/internal/services/news/service.go` — ارتقای سرویس موجود؛ قابلیت تازه هنوز ساخته نشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: بازنویسی ذخیره news در صف یک‌یکی رسیده باشد و حالت مجوز منبع‌ها روشن باشد؛ متن کامل بدون مجوز خبرگزاری عرضه نمی‌شود
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: بازنویسی ذخیره news در صف یک‌یکی رسیده باشد و حالت مجوز منبع‌ها روشن باشد؛ متن کامل بدون مجوز خبرگزاری عرضه نمی‌شود
- کلیدواژه: خبر حرفه‌ای، خلاصه خبر، ترجمه خبر | news search, own summary, source link

### LAW-BASEPROG-API-15 — ارتقای weather: هشدار و پیش‌بینی کوتاه و محیط داخل همان weather
- وضعیت: draft — تاریخ: 2026-12-31؛ دلیل draft: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: نوبت weather در صف یک‌یکی رسیده باشد و شرایط attribution و نمایش منبع خوانده شده باشد؛ سرویس جدا ساخته نمی‌شود
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: ارتقای weather: هشدار و پیش‌بینی کوتاه و محیط داخل همان weather. برنامه ساخت: هشدار و پیش‌بینی دقیقه‌ای و ساعتی و تاریخچه و کیفیت هوا و کش بر اساس مکان و زمان و جلوگیری از فراخوانی برای هر کاربر و فارسی‌سازی. شرط شروع: نوبت weather در صف یک‌یکی رسیده باشد و شرایط attribution و نمایش منبع خوانده شده باشد؛ سرویس جدا ساخته نمی‌شود
- جای زندگی: `baseProg/internal/services/weather/service.go` — ارتقای سرویس موجود؛ قابلیت تازه هنوز ساخته نشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست قرارداد نسخه‌دار و تست منفی هویت و سهمیه پیش از روشن‌شدن؛ شرط شروع: نوبت weather در صف یک‌یکی رسیده باشد و شرایط attribution و نمایش منبع خوانده شده باشد؛ سرویس جدا ساخته نمی‌شود
- اشتباه نیازمند اصلاح: draft — هنوز در کد نیست و طبق LAW-BASEPROG-USE-05 فروش بیرونی تا scope و سهمیه بسته است؛ شرط شروع: نوبت weather در صف یک‌یکی رسیده باشد و شرایط attribution و نمایش منبع خوانده شده باشد؛ سرویس جدا ساخته نمی‌شود
- کلیدواژه: هشدار آب‌وهوا، پیش‌بینی ساعتی، کیفیت هوا | weather alerts, hourly forecast, environment bundle

### LAW-BASEPROG-API-16 — صف ارسال مشترک telegram با اولویت تراکنشی و سقف ستاره
- وضعیت: approved — تاریخ: 2027-01-01؛ اصلاحیه ساخت موج 1 API: ساخته‌شده محلی موج 1 API در 2027-01-01 (فقط commit محلی و بدون push و بدون استقرار): صف ارسال مشترک داخل telegram با endpointهای bot-register و bot-list و bot-delete و send و status و cancel و usage روی HTTP و NATS ساخته شد. توکن بات هر مصرف‌کننده فقط write-only و مهرشده AES-GCM با کلید env اپراتور ذخیره می‌شود و هرگز در پاسخ و لاگ و خطا نمی‌آید؛ نبود کلید مهر یعنی ثبت بات fail-closed. اولویت transactional بر normal بر broadcast، سقف نرخ هر چت و گروه، retry_after تلگرام، حذف چت مسدودکننده، idempotency هر مالک، سهمیه واحد روزانه جدا و سقف ستاره روزانه هر مالک با واحد milli-star و fail-closed و ترافیک API یک‌بار با report_id یکتا است؛ متن پیام مهرشده می‌ماند و پس از پایان کار پاک و رکورد با TTL حذف می‌شود. حالت fake فقط شبیه‌ساز برچسب‌دار محلی و در production رد است و ارسال واقعی فقط با Bot API https روی api.telegram.org یا میزبان داخلی ثبت‌شده است. سیاست اولویت و سقف ستاره نهایی و قیمت و استقرار و فروش باز صریح و تصمیم مالک است. اصلاحیه دور 2 پس از REJECT checkpoint 104: گیت مرکزی نشانی Bot API صف دقیقاً https روی api.telegram.org یا http روی میزبان داخلی تک‌برچسب یا loopback ثبت‌شده است و هر هاست و credential و مسیر و query و fragment و پورت دیگر در config مرکزی و ساخت sender و پیش از ارسال رد می‌شود تا توکن مهرشده مصرف‌کننده به هاست دلخواه نرود؛ ادعای idempotency پیش از شارژ سهمیه واحد و ستاره درج می‌شود و فقط برنده شارژ می‌شود و replay هم‌زمان و ترتیبی همان job را بدون شارژ دوباره و بدون خطای سقف می‌گیرد و ادعای ناموفق شارژ آزاد می‌شود؛ job همیشه ناموفق دقیقاً maxJobAttempts برابر 5 بار ارسال می‌شود؛ retry_after یک بات همه چت‌های همان بات را تا پایان انتظار نگه می‌دارد؛ تعداد بات هر مالک سقف config دارد و رکورد بات و چت مسدود و job پایانی نگه‌داشته‌شده در diskcap شمرده می‌شود؛ پیش‌فرض صف خاموش است تا provisioning صریح. اصلاحیه دور 3 پس از REJECT checkpoint 106: سقف بات هر مالک (همه رکوردهای بات مالک؛ حذف بات جا را آزاد می‌کند) و سقف صف هر مالک (فقط job در وضعیت claiming و queued و sending؛ وضعیت پایانی و لغو جا را آزاد می‌کند) و چک diskcap بات و job و چت مسدود زیر هم‌زمانی اتمیک است: شمارش و برآورد و درج زیر قفل اتمیک همان store انجام می‌شود تا درخواست‌های موازی از سقف رد نشوند، شارژ سهمیه و ستاره بازنده و ادعای ناموفق برگردد و replay idempotent زیر هم‌زمانی و سقف پر خطای سقف نگیرد.
- دامنه: سرویس‌های تازه و ارتقاهای تصویب‌شده دادگاه API و مصرف‌کننده‌های آن‌ها. بیرون از این دامنه این قانون حاکم نیست و قانون بخش خودش را دارد.
- قانون: سرویس تصویب‌شده دادگاه API: صف ارسال مشترک telegram با اولویت تراکنشی و سقف ستاره. برنامه ساخت: صف مشترک همه ربات‌ها و اولویت پیام تراکنشی بر تبلیغاتی و رعایت retry_after و حذف کاربر مسدودکننده و سقف هزینه ستاره هر پروژه و ثبت مصرف. شرط شروع: قرارداد مصرف‌کننده telegram و سیاست اولویت و سقف ستاره تصویب شده باشد؛ خرید بیرونی ندارد
- جای زندگی: `baseProg/internal/services/telegram (queue)` — ساخته‌شده محلی و مستقرنشده
- چرا و منبع: دادگاه API؛ حکم نهایی در دادگاه API و مبنای کد commit 4045039 است. approved یعنی هنجار از همین حالا حاکم است و نبود پیاده‌سازی نقص است، نه مجوز رفتار فعلی.
- استثنا: استثنای صریحی در حکم ثبت نشده است؛ سکوت یعنی استثنا نیست.
- تست و مدرک: تست مثبت و منفی قرارداد و هویت و scope و سهمیه و مالکیت و سقف و retention در همین موج؛ تست کامل با مانگو و NATS و عدد دقیق و skip غیرسبز در گزارش مرحله‌ای checkpoint 103
- اشتباه نیازمند اصلاح: متن پیش از ساخت موج 1 که این قابلیت را ساخته‌نشده می‌دانست تمیز شد؛ فروش و استقرار و تصمیم‌های باز همین اصلاحیه بسته ادعا نمی‌شود
- کلیدواژه: صف ارسال تلگرام، محدودیت ارسال، پخش پولی | telegram send queue, rate limits, star cap

## اصلاحیه دادگاه بررسی کل کد 2026-12-31

### LAW-BASEPROG-USE-12 — تقدم قانون عمومی و گذار زبان قانون
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: همه قوانین baseprog و هر پروژه مصرف‌کننده.
- قانون: قانون عمومی حاکم بر قانون خاص مقدم است؛ قانون خاص فقط در دامنه خودش و تا جایی حاکم است که با قانون عمومی تعارض ندارد. هر قانون تازه و هر اصلاحیه از 2026-12-31 متن Rule و Explanation انگلیسی و عنوان و کلیدواژه دوزبانه fa/en دارد و گزارش فارسی با رقم انگلیسی می‌ماند (LAW-GEN-15). قانون خاص فارسی موجود تا ترجمه بخش‌به‌بخش و تصویب آن متن حاکم خودش می‌ماند و ترجمه هر بخش در چرخه اصلاح همان بخش ثبت می‌شود؛ هیچ متنی بی‌صدا کنار نمی‌رود.
- جای زندگی: laws/LAWS.md و laws/USAGE.md و حکم laws/reports/court-review2-2026-12-31.md
- چرا و منبع: حکم C1 و C2 دادگاه بررسی کل کد؛ مدخل خاص ثبت‌کننده رفتار ناقص ثبت نقص است نه هنجار مجاز.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست.
- تست و مدرک: جستجوی فارسی و انگلیسی هر قانون تازه در گراف؛ اسکن زبان Rule قانون تازه.
- اشتباه نیازمند اصلاح: 292 قانون خاص فارسی موجود و مدخل‌های ثبت‌کننده رفتار ناقص، طبق حکم دادگاه.
- کلیدواژه: تقدم قانون عمومی، گذار زبان قانون | general law precedence, law language transition

### LAW-BASEPROG-USE-13 — رجیستری اتصال خارجی و استثنای امضای قالب‌دار
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: هر اتصال خارجی baseprog و هر مصرف‌کننده‌ای که از مسیر baseprog به منبع بیرونی می‌رسد.
- قانون: هر اتصال خارجی پیش از کد در رجیستری اتصال ثبت می‌شود: مالک، هدف، مقصد، داده ورودی و خروجی، credential و چرخش، سقف هزینه و نرخ و اندازه و timeout و retry و سیاست redirect. اتصال ثبت‌نشده ممنوع است. برای منبع عمومی و URL کاربر که امضا و replay ممکن نیست، استثنا فقط با دلیل ناممکن بودن امضا و تصویب دادگاه و کنترل جبرانی https و allowlist مقصد و safehttp و سقف بدنه و اعتبارسنجی پاسخ و حداکثر مدت تا پایان چرخه اصلاح همان بخش و بازبینی در دادگاه بعدی معتبر است. پول و دسترسی و مجوز fail-closed است و داده کهنه فقط با برچسب سن صریح و هرگز در مسیر پول برمی‌گردد.
- جای زندگی: رجیستری اتصال هر بخش و laws/USAGE.md و حکم دادگاه بررسی کل کد
- چرا و منبع: حکم C5 دادگاه و LAW-EXTCONN-01 تا LAW-EXTCONN-03.
- استثنا: فقط قالب همین قانون؛ استثنای بی‌قالب نامعتبر است.
- تست و مدرک: اسکن اتصال ثبت‌نشده، تست منفی SSRF و redirect و بدنه بزرگ و مقصد خصوصی و scheme ساده.
- اشتباه نیازمند اصلاح: اتصال‌های ثبت‌نشده currency و news و weather و movies و music و dictionary و translation و cdn و chart و telegram، طبق حکم دادگاه.
- کلیدواژه: رجیستری اتصال خارجی، استثنای امضا | external connection registry, signature exception
- اصلاحیه 2026-12-31 (موج 0 اصلاح خبر، فقط commit محلی و بدون push): رجیستری اتصال بخش‌های news و translation و dictionary در laws/EXTERNAL-CONNECTIONS.md ثبت شد با مالک و هدف و مقصد و داده و credential و چرخش و سقف و redirect هر اتصال و استثنای امضای قالب‌دار منبع عمومی و URL ناشر؛ بقیه بخش‌ها رجیستری خودشان را در چرخه اصلاح همان بخش می‌گیرند و کامل‌بودن کل پلتفرم ادعا نمی‌شود.
- اصلاحیه 2026-12-31 (موج 1 هسته، فقط commit محلی و بدون push): بخش هسته به رجیستری اتصال اضافه شد (Redis و Mongo و Elasticsearch و NATS و safehttp و HTTP ورودی) و scheme و میزبان URL زیرساخت و منبع دارای credential در اعتبارسنجی مرکزی چک می‌شود و URL دارای credential هرگز در لاگ نمی‌نشیند (A2-P1-18 و A2-P1-04)؛ subject خارجی فقط از رجیستری یال busid مجاز است و سرویس publish/subscribe دلخواه ندارد.

### LAW-BASEPROG-INTERNAL-11 — معادل اثبات‌شده جدایی مستاجر در دیتابیس غیر SQL
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: Mongo و Redis و Elasticsearch و ذخیره دیسکی cdn و هر ذخیره غیر SQL baseprog.
- قانون: معادل اثبات‌شده RLS برای ذخیره غیر SQL این است: credential و نقش جدا برای هر سرویس با دسترسی فقط به collection و ایندکس و پیشوند کلید و پوشه خودش، نقش runtime جدا از migration و ساخت ایندکس، هویت مالک فقط از credential و چک مالکیت در هر خواندن و نوشتن و حذف، backup با restore آزموده و قاعده نگهداری و حذف هر داده. تا اثبات با تست دو مستاجر و تست دسترسی متقاطع سرویس‌ها، جدایی مستاجر ادعا نمی‌شود و فروش چندمستاجری بسته می‌ماند.
- جای زندگی: سیم‌کشی ذخیره هر سرویس و حکم دادگاه بررسی کل کد
- چرا و منبع: حکم C4 دادگاه و LAW-DBSEC-02 و LAW-DBSEC-03 و LAW-DBSEC-06.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی.
- تست و مدرک: دو مستاجر خواندن و نوشتن و حذف متقاطع نتوانند؛ سرویس به داده سرویس دیگر نرسد؛ restore روی کپی ساختگی ثابت شود.
- اشتباه نیازمند اصلاح: credential مشترک و نبود نقش جدا و backup اثبات‌نشده، طبق حکم دادگاه.
- کلیدواژه: معادل جدایی مستاجر، نقش دیتابیس، رمز در argv، elastic-init | tenant isolation equivalent, database roles, password not in argv, elastic init curl config
- اصلاحیه 2026-12-31 (موج 1 هسته، فقط commit محلی و بدون push): در این مخزن چک مالکیت credential در هر خواندن/نوشتن هسته (کلید، مصرف ترافیک، گزارش) و تست دو مستاجر و دو پروژه و رد مالک رزروشده و رکورد دستی بیگانه اثبات شد و نقش runtime جدا از migration در compose و اسکریپت init ثبت است؛ credential و نقش جدا برای هر سرویس روی سرور واقعی و restore آزموده روی محیط واقعی هنوز اثبات نشده و صریح باز است و تا آن اثبات جدایی مستاجر در تولید ادعا نمی‌شود (A2-P1-19).
- اصلاحیه دور 2 موج 1 (فقط commit محلی و بدون push): در همین مخزن credential و نقش جدا runtime و migration و admin برای Mongo و کاربر کم‌دسترسی جدا برای Elasticsearch و رمز جدا Dragonfly در config و compose و دروازه deploy ثبت و با تست دو مستاجر و اسکن config اثبات می‌شود؛ ساخت credential و نقش روی سرور واقعی و backup با restore آزموده روی محیط واقعی کار باز صریح مالک می‌ماند و بسته‌شدن کامل معادل دیتابیس ادعا نمی‌شود.
- اصلاحیه دور 3 موج 1 (فقط commit محلی و بدون push): اسکریپت ساخت کاربر Elasticsearch بدنه JSON را با رمزگذار JSON واقعی می‌سازد و رمز هرگز با درون‌یابی رشته‌ای داخل JSON نمی‌رود و چاپ نمی‌شود؛ رمز دارای گیومه و backslash و دلار باید عیناً و امن منتقل شود و تست آن بدون چاپ رمز است. ساخت روی سرور واقعی و restore آزموده همچنان کار باز مالک است.
- اصلاحیه دور 4 موج 1 (فقط commit محلی و بدون push): رمز Elasticsearch در argv فراخوانی curl هم نمی‌رود؛ احراز و بدنه از config ‏curl روی stdin یا فایل موقت با mode برابر 600 و پاک‌سازی trap می‌آید تا پروسه‌های همان میزبان رمز را در argv نبینند و تست با curl ساختگی نبودن رمز در argv و سالم‌ماندن JSON و رمز خاص و چاپ‌نشدن آن را ثابت می‌کند. ساخت روی سرور واقعی و restore آزموده همچنان کار باز مالک است.

### LAW-BASEPROG-INTERNAL-12 — هویت داخلی هر سرویس و پنل و ایجنت، ACL سمت سرور و زمینه واگذاری امضاشده | internal identity per service panel and agent, server-side ACL, signed delegation
- وضعیت: approved — تاریخ: 2026-12-31؛ موج 0 اصلاح حکم دادگاه بررسی کل کد، دسته مرز باس و هویت داخلی.
- دامنه: باس NATS و شبکه مشترک و هر دستور داخلی و admin و رویداد و قرارداد ترافیک baseprog و baseprog-admin.
- قانون (Rule): Every bus actor has its own credential and no shared token exists. Each service (currency, news, movies, music, jokes, fortune, weather, dictionary, translation, telegram, cdn, chart), the platform core, the traffic sender, the admin panel, and each named consumer project (today creatorbot) connects with its own NKey seed from its own split identity bundle (app bundle for platform/traffic/services, admin-panel bundle only for the panel, consumer bundle only for the consumer; mounting another bundle or the provisioning root fails closed); an agent never connects directly and acts only as a named sub-identity of its owning service, so an agent of one service can never publish or subscribe as another service. Anonymous connection is forbidden and the bus connection is TLS with a pinned CA; plaintext is allowed only on an explicit loopback development override. The NATS server enforces a generated per-identity ACL: publish and subscribe are allowed only on the registered edge map, default deny, no all-to-all and no wildcard except the request inbox. Identity comes only from the credential: every svc.v1, internal, admin, event, and traffic message carries a signed envelope (identity, subject, timestamp, nonce, body hash, expiry, and for operator commands the operator and admin/readonly role and scope equal to the subject as a signed delegation context) verified against the public-key registry with per-recipient replay rejection; the named consumer on a public endpoint additionally presents its API key, scope, quota, and traffic attribution, so neither credential alone bypasses the other; an identity field in the body of an effectful command is rejected, never trusted, and a forged operator, event, ack, or reserve is rejected. The shared admin and internal tokens are removed. Mongo, Dragonfly, and Elasticsearch run only on the private infrastructure network with authentication from required secrets, never on the shared bus network; the shared network carries only the TLS bus endpoint and the identities named in the edge map. Provisioning real credentials, certificates, and the dedicated bus network on the production server is an explicit owner operation; until it is done and proven there, publication on the shared bus and shared network stays closed and is never assumed applied.
- توضیح (Explanation): Core NATS does not tell a subscriber who published a message, so server ACL alone cannot stop a forged operator claim from an identity that may publish; the signed envelope binds the claim to the credential, and the ACL stops an identity from reaching subjects outside its edges at all. The edge registry in code is the single source for direction, action, risk, and limit of every internal edge and generates the server ACL, so law, code, and server configuration cannot drift apart silently.
- نقشه یال‌ها (جهت و عمل و ریسک و سقف؛ فهرست کامل و هنجاری در رجیستری کد است): admin-panel به platform روی admin.trigger و admin.pause و admin.resume (publish دستور ایجنت، ریسک بالا، سقف بدنه 64KiB و مهلت واگذاری 60 ثانیه و audit پیش و پس)؛ admin-panel به platform روی admin.keys.* و admin.config.get (request، ریسک بالا، سقف بدنه 64KiB و timeout برابر 4 ثانیه و audit)؛ admin-panel به currency روی endpointهای داخلی و نماد و probeها و به chart روی stats و invalidate (request با scope برابر subject، ریسک بالا برای نوشتن و متوسط برای خواندن، سقف بدنه 1MiB و نوشتن فقط با نقش admin و audit و دلیل حذف و rollup)؛ chart به currency روی svc.v1.currency.symbol و svc.v1.currency.history (request خواندنی، ریسک متوسط، timeout صدا‌زننده و بدون سهمیه مشتری)؛ currency به telegram و chart و admin-panel و creatorbot روی currency.symbol.price_changed.v1 (publish رویداد، ریسک متوسط، امضای فرستنده و replay-check گیرنده)؛ هر سرویس فقط رویداد updated خودش و currency فقط internal.currency.raw.* و currency.provider.status_changed.v1 و chart فقط chart.image.updated.v1 (publish، ریسک متوسط تا بالا برای خام داخلی، خواننده خام فقط currency و admin-panel)؛ traffic به creatorbot روی traffic.v1.usage.report و reserve و settle و release (request، ریسک بالا چون پول و موجودی، سقف بدنه 64KiB و timeout برابر 5 ثانیه و پاسخ ack هم باید امضاشده از creatorbot باشد)؛ creatorbot به سرویس‌ها فقط روی endpointهای عمومی svc.v1 و رویدادهای مصرف‌کننده (request امضاشده و subscribe، ریسک متوسط، علاوه بر credential همان کلید API و scope و سهمیه و ترافیک مشتری)؛ هر سرویس فقط subscribe endpointهای خودش و $SRV خودش و پاسخ inbox (ریسک متوسط). یال آینده music به stt تا ساخته‌شدن stt در ACL نیست و هویت ندارد.
- جای زندگی: `baseProg/internal/platform/busid/` (رجیستری یال و امضا و ACL)، `baseProg/internal/core/transport/natsapi/server.go`، `baseProg/cmd/server/main.go`، `baseprog-admin/internal/admin/` و compose و deploy هر دو ماژول.
- چرا و منبع: حکم دادگاه بررسی کل کد، نقص یکتای P0 مرز اعتماد باس و شبکه و هویت داخلی (A2-P0-01 و B2-P0-01 و F2-P0-01 و F2-P0-04 و A2-P1-09) و LAW-BASEPROG-INTERNAL-03 و INTERNAL-04 و INTERNAL-06.
- استثنا: فقط plaintext روی loopback با پرچم صریح توسعه؛ روی شبکه و سرور مشترک هیچ استثنایی نیست و توکن مشترک برنمی‌گردد.
- تست و مدرک: تست منفی روی NATS واقعی محلی: کلاینت بی‌هویت، credential سرویس دیگر، جعل رویداد و ack و اپراتور در بدنه، replay، و publish و subscribe بیرون ACL رد شوند؛ skip سبز حساب نمی‌شود.
- اشتباه نیازمند اصلاح: ساخت credential و گواهی و شبکه اختصاصی باس روی سرور واقعی و چرخش هر توکن مشترک قبلی عملیات مالک است و از این مخزن اثبات نمی‌شود؛ تا اثبات آنجا انتشار روی باس و شبکه مشترک بسته می‌ماند.
- کلیدواژه: هویت داخلی، هویت هر سرویس، ACL سمت سرور، زمینه واگذاری امضاشده، جعل اپراتور، اتصال بی‌هویت ممنوع | internal identity, per-service identity, server-side ACL, signed delegation context, operator forgery, anonymous connection forbidden
- اصلاحیه موج 1 cdn/chart/telegram: chart هویت باس محدود خودش را به‌عنوان زیرهویت داخل currency نگه می‌دارد (فقط رویداد تصویر و subscribe قیمت و request خواندنی currency) و endpoint مصرف‌کننده‌اش svc.v1.currency.chart و داخلی‌هایش chart-stats و chart-invalidate زیر currency است؛ admin-panel فقط همان داخلی‌ها را صدا می‌زند و هیچ یال تازه همه‌به‌همه ساخته نشد.

### LAW-BASEPROG-ADMIN-19 — نشست امن و دامنه پنل عملیات سطح بالاتر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: پنل baseprog-admin و هر سطح admin baseprog.
- قانون: baseprog-admin پنل عملیات سطح بالاتر مالک است و مدیریت کلید مشتری و کاتالوگ currency در دامنه خودش است؛ کنسول مشتری در baseprog ساخته نمی‌شود و مشتری به این پنل نمی‌رسد. نشست سروری با کوکی HttpOnly و Secure و SameSite و CSRF برای هر تغییر و انقضا و خروج سروری و قفل و تأخیر پس از ورود ناموفق است؛ کلید عملیاتی خام در sessionStorage و query URL نمی‌نشیند و SSE با همان کوکی کار می‌کند. نقش اپراتور و ماسک داده حساس و audit هر عمل در سرور چک می‌شود. قوانین LAW-PANELGEN-01 تا 25 بر ADMIN-17 مقدم‌اند و بازنویسی پنل با کامپوننت واقعی و Motion و چندزبانه و فونت داخلی در چرخه بعد از بستن نشست انجام می‌شود.
- جای زندگی: baseprog-admin و حکم دادگاه بررسی کل کد
- چرا و منبع: حکم C3 و C8 دادگاه و LAW-PANELGEN-25 و LAW-PANELGEN-22.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ تک‌فایل و sessionStorage استثنای دائمی نیست.
- تست و مدرک: تست منفی CSRF و XSS و دزدی نشست و CORS نام‌برده‌نشده و ورود پیاپی و نقش فقط‌خواندنی؛ نبود کلید در URL و لاگ.
- اشتباه نیازمند اصلاح: فونت بیرونی و تک‌فایل بودن و بازنویسی پنل طبق C3 چرخه بعد است؛ نشست در موج 0 اصلاح شد.
- اصلاحیه موج 0 (Rule): The operator key is presented once to the login endpoint and is never stored by the page, sent as a header on panel API calls, or placed in a URL query, including the SSE stream. The server issues an opaque session in an HttpOnly, Secure, SameSite=Strict cookie, keeps the session server-side with absolute and idle expiry and server-side logout, and requires a per-session CSRF token header on every state-changing request. Repeated failed logins are locked out with a delay. The session carries the operator identity and role from the operator credential (`key:operator` or `key:operator:readonly`); a readonly operator is rejected by the server for every mutation, and downstream admin audit keeps the operator identity. The panel listens on localhost by default; wider exposure requires a TLS reverse proxy.
- کلیدواژه: نشست امن پنل، دامنه پنل عملیات، کوکی امن، قفل ورود | secure panel session, operations panel domain, secure cookie, login lockout, CSRF


### LAW-BASEPROG-ADMIN-20 — استقرار اتمیک و سلامت و backup و دانلود checksumدار | atomic deploy, health, backup and checksummed downloads
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): CI and deploy scans are exact: the connection scan reads http and https literals and config files (including news-feeds.json) and matches registered hosts exactly or by registered wildcard, never by substring; the workflow sets MONGO_TEST_URL and NATS_SERVER_BIN for the test job and pins action and service image tags to exact versions, with any remaining floating tag or missing digest explicit owner/registry decision, never silently claimed pinned. کلیدواژه: اسکن CI اتصال workflow pin | ci connection scan exact host config workflow mongo nats pin
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): pinning is exact where the repo controls it (golang patch tag matching go.mod, exact service tags, sha256 checksums for build downloads); alpine, mongo, distroless and apk package pins and base-image digests stay explicit open owner/registry items and are never claimed pinned beyond the code. BACKUP_* settings are documented in both .env.example files and READMEs. کلیدواژه موج 2: پین دقیق digest backup env | wave2 exact pin digest backup env documented
- وضعیت: approved — تاریخ: 2027-01-01؛ موج 1 پنل و استقرار و اسناد، نقص‌های F2-P1-01 و 02 و 03 و 04 و 05 و 19 و 20.
- دامنه: compose و Dockerfile و اسکریپت استقرار و backup هر دو ماژول baseProg و baseprog-admin.
- قانون (Rule): Deploy is atomic and honest. Required environment is a closed list per deployment; a missing, empty, sample, placeholder or weak required value, a non-TLS bus URL, a wrong identity bundle, or a removed shared token aborts before packing, transfer or build, and values are never printed. The .env.example of each module lists every environment name the code and compose actually read, with empty placeholders and explanations only, never a real or sample-usable secret. A release is extracted into a new versioned directory, checksummed (sha256 of the tarball verified on the server), and switched by an atomic symlink flip under a deploy lock; files deleted in the new release never survive, the temporary transfer path is unpredictable, remote paths are quoted and validated, and .env and secrets are never packed, extracted or overwritten while .env.example is shipped. Before switching, a bounded backup of the persistent volumes is taken; after switching, health is verified and a failed health check rolls back to the previous release and image automatically. Every compose service has a real healthcheck, depends_on uses health conditions where a dependency must be ready, restart policy is uniform (unless-stopped), containers run non-root where the image allows with cap_drop ALL, no-new-privileges, pids and memory and CPU limits and bounded rotating logs under LAW-BASEPROG-DISK-01, and only loopback host ports are published. Local and server compose are separate profiles: starting the server profile never starts local-only services (nats, elasticsearch) and an absent service is never referenced by a live URL. Every file downloaded during an image build is pinned by an exact version and verified by a fixed sha256 checksum in the Dockerfile; a checksum mismatch fails the build. Image tags are exact versions, never latest; digest pinning of base images is recorded as an open owner operation until registry access is approved and the digests are read from the registry, never guessed. The jokes corpus ships inside the app image at the default path. Persistent data (mongo, dragonfly, elasticsearch, nats jetstream, cdn) lives on named volumes with a documented backup and restore script pair; restore is tested with fake data locally and a real-server restore remains an owner operation. Backup size counts toward the 2 GB per-service disk cap and old backups are pruned to a bounded keep count.
- توضیح (Explanation): A green deploy that cannot serve, a tar extracted over the old tree, and a floating download are the same defect: the operator cannot tell what is actually running. Atomic switch plus health plus rollback makes the running release knowable and reversible, and checksums make the build input knowable.
- جای زندگی: `baseProg/docker-compose.yml`، `baseProg/docker-compose.server.yml`، `baseprog-admin/docker-compose.yml`، `baseprog-admin/docker-compose.server.yml`، هر دو Dockerfile، `scripts/deploy.sh` و `scripts/backup.sh` و `scripts/restore.sh` هر دو ماژول، هر دو `.env.example` و `.dockerignore`.
- چرا و منبع: حکم دادگاه بررسی کل کد، موج 1 پنل و استقرار و اسناد؛ برگه F نقص‌های F2-P1-01 تا 05 و 19 و 20 و P2های 01 و 02 و 03 و 13.
- استثنا: ندارد؛ digest ایمیج پایه تا خواندن از registry با تایید مالک باز صریح است و حدس زده نمی‌شود.
- تست و مدرک: اعتبارسنجی YAML و مقابله ساختاری compose با اسکریپت تست، deploy خشک با env جعلی و هر env اجباری حذف‌شده، checksum خراب، فایل حذف‌شده در نسخه تازه، قفل هم‌زمانی، backup و restore با داده جعلی، و نبود .env در context ساخت.
- اشتباه نیازمند اصلاح: استقرار روی سرور واقعی، ساخت شبکه و credential و backup واقعی و restore روی سرور عملیات مالک است و از این مخزن اثبات نمی‌شود.
- کلیدواژه: استقرار اتمیک، سلامت سرویس، بازگشت خودکار، پشتیبان و بازیابی، checksum دانلود، env اجباری | atomic deploy, healthcheck, rollback, backup restore, download checksum, required env
- اصلاحیه دور 2 موج 1 پنل (Rule): A failed pre-switch backup aborts the deploy before the current symlink flips and before build or start; backup failure is never swallowed, and a missing backup script is also an abort, not a skip. backup.sh is fail-closed on size before writing: it measures each existing volume and the backups already kept, and refuses before writing any archive that would push a service over the 2000000000 byte disk cap (volume plus kept backups plus the new archive estimate) or over the configured backup budget or free-disk floor; with mongo near the cap the backup is refused, never written past the cap. restore.sh requires the sha256 sidecar: an archive without its checksum sidecar is rejected before any volume is created or written, and a tampered archive stays rejected. The .env.example completeness scan covers every env-reading helper (os.Getenv, getenv, env.String/Int/Bool/Duration, envFloat, envNonNegInt and compose names), not only some of them. Image tags are pinned as exactly as the registry allows without guessing (patch-level golang/alpine/mongo/distroless tags and pinned apk package versions where the distro repo allows); base-image digest pinning stays an explicit open owner operation until digests are read from the registry with owner approval.

### LAW-BASEPROG-ADMIN-21 — اعتبارسنجی سرور پنل و خطای عمومی و روش صریح هر مسیر | panel server validation, generic errors and explicit methods
- اصلاحیه دور 2 موج 2 پس از REJECT checkpoint 96 در 2027-01-01 (Rule): the env completeness scan matches helper names containing digits (envFoo90 is seen and fails as unknown until registered); preview masking also masks credential assignments inside free-text fields such as api_key=... and password: ... in a note. کلیدواژه: اسکن env رقم‌دار ماسک note | env scan digit helper mask api_key password note
- اصلاحیه موج 2 دادگاه 2027-01-01 (Rule): every 405 reply carries an Allow header, including login, session, logout and nil admin actions; event preview masks JSON string and string-array payloads as well as object keys and non-JSON; the env completeness scan also catches env helpers whose names contain digits. کلیدواژه موج 2: Allow همه 405 ماسک preview رشته env رقم | wave2 allow header every 405 string preview mask env digit helper
- وضعیت: approved — تاریخ: 2027-01-01؛ موج 1 پنل و استقرار و اسناد، نقص‌های F2-P1-10 و 11 و 12 و 13 و 22 و 23.
- دامنه: سرور HTTP پنل baseprog-admin و صفحه آن.
- قانون (Rule): Every panel route has an explicit method set; a wrong method is 405. Every mutation is validated on the server before any bus call: closed plan and scope sets for customer keys, owner and symbol and agent shapes, body size caps, unknown JSON fields rejected, reason and explicit confirm for destructive and catalog writes, and a customer key is only ever server-generated and shown once, never typed, never listed in full, never logged. Internal bus errors never reach the browser raw: the operator gets a fixed generic message with a correlation id and the detail stays in the server log without secrets. The readonly role is rejected by the server for every mutation, config and event previews are masked and minimal, and finer operator roles beyond admin/readonly are an owner decision that is not guessed. The page has no external requests, no native prompt or confirm, password fields for every key input with autocomplete off, an in-page consequence confirmation naming the target and effect, labels on inputs, keyboard-focusable service cards, 44px touch targets, no horizontal table scroll on a 390px phone, and polling never closes an open editor or discards filter, draft or scroll. The HTTP server has header and body limits and timeouts with an SSE exception, listens on localhost by default, and sends a CSP with no external source and no unsafe-inline script.
- توضیح (Explanation): Page-only validation and raw internal errors turn the operator browser into an unauthenticated API client and an information leak; the server is the only boundary that counts.
- جای زندگی: `baseprog-admin/internal/admin/handlers.go`، `auth.go`، `keys.go`، `symbols.go`، `events.go`، `status.go`، `static/index.html`، `cmd/admin/main.go`.
- چرا و منبع: حکم دادگاه بررسی کل کد، موج 1 پنل و استقرار و اسناد؛ برگه F نقص‌های F2-P1-10 و 11 و 12 و 13 و 22 و 23 و P2های 04 و 05 و 06 و 07.
- استثنا: بازنویسی کامل پنل با کامپوننت واقعی و Motion و چندزبانه چرخه بعد است (C3 و F2-P1-15) و این قانون آن را بسته ادعا نمی‌کند.
- تست و مدرک: تست منفی session و CSRF و readonly و lockout و XSS و نمایش کلید و روش اشتباه و بدنه بزرگ و plan و scope ناشناخته و خطای داخلی ساختگی، و سفر کامل موبایل و دسکتاپ با کلیک واقعی.
- اشتباه نیازمند اصلاح: نقش‌های ریزتر اپراتور و اینکه چه کسی کلید مشتری می‌سازد تصمیم مالک 8 دادگاه است و تا آن تصمیم فقط admin و readonly هست.
- کلیدواژه: اعتبارسنجی سرور پنل، خطای عمومی، روش صریح، تایید پیامد، نقش فقط خواندنی | panel server validation, generic error, explicit method, consequence confirm, readonly role
- اصلاحیه دور 2 موج 1 پنل (Rule): Downstream errors never reach the browser by substring matching: every downstream or bus error is shown only as the fixed generic message with a correlation_id and the detail stays in the server log; only fixed messages produced by the panel server itself (its own validation) are shown verbatim. A whitespace-only reason is rejected by direct API calls everywhere a reason is required (symbol write/delete, key revoke, pause, close-legacy), an unregistered scope (service not in the closed registered service set) is rejected in the panel server before any bus call, and the revoke/pause/close-legacy reason travels downstream into the audit record. The nil admin route rejects a malformed JSON body, unknown fields, and a write action without reason and explicit confirm; it never executes with an empty payload on a broken body. Method, session and role failures are uniform and documented: an unauthenticated call is 401, a readonly or CSRF failure on a mutation is 403, and a wrong method for an authenticated admin is 405 with an Allow header. A bare :port bind without the explicit non-loopback opt-in is rejected, and the HTTP server bounds header, body-read and write time (SSE excepted). Readiness is honest: /readyz reports only the dependencies it actually checks and names its limit, or checks them all; it never implies Mongo/NATS health it did not verify.

### LAW-BASEPROG-NEWS-22 — ماتریس اجرای مجوز بازنشر خبر
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس news و هر مصرف‌کننده خبر baseprog.
- قانون: license_mode و انتساب و نام منبع روی Article و Summary و رویداد حمل می‌شود و اجرا می‌شود: حالت discovery و metadata فقط تیتر و خلاصه کوتاه و پیوند می‌دهد، بدون استخراج متن کامل و بدون عکس؛ publisher_policy فقط طبق سیاست ثبت‌شده همان ناشر؛ licensed_account_terms فقط در سقف شرایط حساب و بدون scraping دورزننده. حالت ناشناخته یا خالی fail-closed و فقط metadata است. robots و دیوار پرداخت مجوز بازنشر نیستند و عکس بدون مجوز کپی نمی‌شود.
- جای زندگی: سرویس news و حکم دادگاه بررسی کل کد
- چرا و منبع: حکم دادگاه و LAW-GEN-13 و نقص D2-P0-01.
- استثنا: فقط با مجوز کتبی ثبت‌شده همان منبع و قالب استثنای دادگاه.
- تست و مدرک: هر 4 حالت license_mode با candidate تمام‌متن‌پذیر و تست منفی عرضه متن و HTML و عکس و رویداد و انتساب و پیوند منبع در هر پاسخ.
- اشتباه نیازمند اصلاح: اجرای نشدن license_mode و عرضه متن کامل همه فیدها، طبق حکم دادگاه.
- کلیدواژه: مجوز بازنشر خبر، ماتریس مجوز | news republication license, license matrix
- اصلاحیه 2026-12-31 (موج 0 اصلاح، فقط commit محلی و بدون push): پیاده‌سازی بسته شد. حالت به‌تنهایی grant نیست: discovery و metadata و حالت ناشناخته یا خالی همیشه فقط تیتر و خلاصه کوتاه حداکثر 320 نویسه و لینک می‌دهند و grant روی آن‌ها در اعتبارسنجی کاتالوگ رد است؛ publisher_policy فقط با allow_full_text و allow_image صریح ثبت‌شده در کاتالوگ فید استخراج و عکس می‌گیرد و robots روی URL نهایی پس از redirect و میزبان عکس و دیوار پرداخت همچنان اعمال می‌شود؛ licensed_account_terms فقط با grant صریح و فقط متن و عکسی که خود API provider برگردانده است و scraping صفحه ناشر برای دور زدن شرایط حساب ممنوع و در کد ناممکن است. license_mode و انتساب و نام منبع روی Article و Summary و رویداد events.news.updated حمل می‌شود و enforceLicense در نوشتن و هر خواندن (item و latest و search و summary و رویداد) متن و HTML و عکس سند قدیمی بدون grant را حذف می‌کند. تیتر و ناشر متن ساده سقف‌دار و URL فقط http و https بدون credential است و URL ناامن ذخیره و عرضه نمی‌شود؛ canonical فقط هم‌میزبان URL نهایی هویت است. متن کامل فقط یک نسخه ذخیره می‌شود و content_html هنگام خواندن از content_text ساخته می‌شود. تست منفی هر 4 حالت با candidate تمام‌متن‌پذیر در license_test.go است و شمار fetch صفحه ناشر در حالت‌های بدون حق استخراج صفر اثبات شد.

- اصلاحیه 2027-01-01 (موج 1 خبر، فقط commit محلی و بدون push): enforceLicense در هر خواندن شامل کش Redis latest و search هم اجرا می‌شود؛ پاسخ کش‌شده پیش از عرضه decode و هر summary دوباره enforce و خلاصه به 320 نویسه و تیتر و ناشر متن ساده و عکس فقط با grant صریح محدود می‌شود و کش خراب یا قدیمی هرگز خام برگردانده نمی‌شود. فیلتر has_content فقط محتوای مجاز با grant را می‌شمارد، نه متن قدیمی بی‌grant. تاریخ نامعلوم «الان» نمی‌شود و خالی می‌ماند و زبان و کشور به کد نرمال می‌شوند. شکست جزئی provider با log و شمارش دیده می‌شود و providerها موازی با سقف candidate و لغو context اجرا می‌شوند.
### LAW-BASEPROG-CURRENCY-32 — تازه‌سازی ظاهری گیت پول را دور نمی‌زند
- وضعیت: approved — تاریخ: 2026-12-31
- دامنه: سرویس currency و هر مسیر پولی مصرف‌کننده نرخ.
- قانون: نشان دریافت و ReceivedAt فقط با تأیید واقعی منبع جلو می‌رود؛ carry-over و reassert داخلی و بازنویسی مشتق نشان قبلی را حفظ می‌کنند و تازگی نمی‌سازند. quote مشتق سن قدیمی‌ترین ورودی مؤثر خودش را به ارث می‌برد و سن تبدیل فقط از نرخ‌های واقعاً استفاده‌شده حساب می‌شود. در مسیر پولی، timestamp کهنه یا نامعلوم یا آینده و کیفیت invalid و warning و سلامت stale طبق تصمیم مالک و تا آن تصمیم fail-closed است؛ هیچ تازه‌سازی ظاهری داده کهنه را تازه نشان نمی‌دهد.
- جای زندگی: سرویس currency و حکم دادگاه بررسی کل کد
- چرا و منبع: حکم دادگاه و LAW-BASEPROG-CURRENCY-31 و نقص B2-P0-02.
- استثنا: ندارد؛ مسیر پول استثنای تازگی ندارد.
- تست و مدرک: quote کهنه با carry-over و reassert و derived در max_age_seconds برابر 300 رد شود؛ derived با یک ورودی کهنه رد شود.
- اشتباه نیازمند اصلاح: جلو رفتن ReceivedAt در بازنویسی داخلی، طبق حکم دادگاه.
- کلیدواژه: تازه‌سازی ظاهری، گیت پول نرخ | apparent freshness, money rate gate
- اصلاحیه 2026-12-31 (موج 0 اصلاح، فقط commit محلی و بدون push): پیاده‌سازی بسته شد. `Store.UpsertAll` فقط مسیر تحویل واقعی منبع است و نشان تأیید را جلو می‌برد؛ carry-over کاتالوگ و reassert biquote و quote مشتق (usdt-peg و fiat و قیمت محصول) با `Store.UpsertPreserving` نشان قبلی را حفظ می‌کنند، مشتق سن قدیمی‌ترین ورودی مؤثر را به ارث می‌برد و ورودی با سن نامعلوم سن مشتق را نامعلوم می‌کند، بازنویسی کهنه‌تر از تأیید ذخیره‌شده رد می‌شود و TTL هش از زمان تأیید حساب می‌شود. سن تبدیل فقط از نرخ‌های واقعاً مشارکت‌کننده حساب می‌شود (B2-P1-08)؛ کیفیت `warning` و سلامت stale/offline یا منبع غیرفعال یا سلامت ناخوانا در مسیر پولی fail-closed است تا تصمیم مالک 5 دادگاه؛ NaN و Inf در مرز کیفیت و store رد می‌شود و یک quote خراب batch سالم را نمی‌اندازد (B2-P1-07). timestamp منبع به‌تنهایی ملاک سن نیست (در منبع poll یعنی آخرین تغییر و poll تأییدکننده مشاهده واقعی است) ولی timestamp گمشده یا ناخوانا یا آینده در مسیر پولی رد است. تست منفی هر مسیر تازه‌سازی ظاهری در `apparent_freshness_test.go` است.

## اصلاحیه دادگاه انتقال نیل ایجنت 2026-12-31


### LAW-BASEPROG-NIL-01 — نیل ایجنت سرویس مشترک چهاردهم baseprog است و مرز پلتفرم ربات جدا می‌ماند | nil agent is the fourteenth shared baseprog service and the bot-platform boundary stays separate
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Nil is one logical, project-scoped, stateful shared service inside baseprog. The shared side owns the agent core and run loop, token and time budgets, the fixed prompt, the model client and sealed provider keys, general tools, knowledge bank, memory, learning, profile, settings, store and migrations with project_id, the general management API, and the general Telegram conversation channel with a separate bot token per project. The bot-platform side keeps nilopsd, the nilops contract, platform NATS roles, panel hub identity, the platform button and text editor, the sealed panel token, the operations-owner list, and wallet and the shared balance. Agent logic lives in exactly one place; after cutover CreatorBot keeps only adapters and its operations broker, never a second agent. The two trust levels never merge: the web-reading agent holds no wallet, creator, or platform key and reaches a platform only through its fixed-catalog broker. Compile-time local replace dependencies on CreatorBot modules are replaced by the versioned baseprog contract. Nil is not built inside baseprog yet and its code still lives in CreatorBot; this law governs from now and absence of implementation is a defect, not permission and not a claim of being live.
- توضیح (Explanation): One shared agent is the owner's direction and the only way every project connects once instead of wiring a copy; keeping the broker separate caps the damage of a captured web-reading agent at catalog reads and owner-confirmed changes.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: نیل ایجنت، انتقال نیل، سرویس مشترک، مرز پلتفرم | nil agent, nil transfer, shared service, platform boundary


### LAW-BASEPROG-NIL-02 — قرارداد رسمی svc.v1.nil با chat و status و usage و policy و settings | official svc.v1.nil contract with chat status usage policy and settings
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): The official contract is svc.v1.nil.chat for one question run, svc.v1.nil.status, svc.v1.nil.usage for the caller's own project usage, svc.v1.nil.policy.get and svc.v1.nil.policy.put for the owner's three policy sections with version control, and svc.v1.nil.settings.get and svc.v1.nil.settings.put for project settings. Full management of people, groups, knowledge, learned data, and providers stays on the internal baseprog-admin API and is never opened to an external consumer; there is no external HTTP route for nil until a separate court verdict. Every request carries a unique request_id and idempotency key; a retry with the same key returns the prior answer and usage record and never counts usage twice. Errors follow the shared sentinel contract and never carry raw internal error text, source names, keys, or policy text. A chat reply carries the text, tools used, model tokens, download and upload bytes per leg, and the usage record id.
- توضیح (Explanation): A fixed small contract is what a new project connects to; management surfaces stay internal so a consumer credential can never become an operator credential.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: قرارداد chat فیلد confirm_token (اثبات تأیید امضاشده بیرون ایجنت) و in_group می‌گیرد و ابزار change و sensitive بدون آن اجرا نمی‌شود؛ download_bytes منفی رد است؛ خطای قرارداد روی باس کد sentinel امن دارد و متن داخلی نشت نمی‌کند. پروژه دوم و بعدی فقط از رجیستری config با credential و scope خودش روی همان قرارداد می‌آید.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: اثبات تأیید به project و instance و actor و ابزار یا دستور و آرگومان و هش کامل تعریف ابزار و manifest بسته است و PutManifest و PromoteShared و RegisterBot و AuditList و Outbox scope صریح می‌خواهند؛ شکست audit پس از تسویه نتیجه و گزارش ماندگار را نگه می‌دارد و retry همان idempotency مدل را دوباره صدا نمی‌زند و گزارش دوم نمی‌سازد. پس از خروجی زنده قوانین، Chat prompt زنده مالک را به مدل می‌دهد و Status sample_prompt=false با نسخه و هش و تاریخچه خروجی است و خروجی کهنه یا ناسازگار رد می‌شود.
- کلیدواژه: قرارداد نیل، چت نیل، وضعیت نیل، مصرف نیل | nil contract, nil chat, nil status, nil usage, nil policy, nil settings


### LAW-BASEPROG-NIL-03 — هویت فقط از credential و envelope امضاشده و یال busid و ACL | identity only from credential with signed envelope busid edges and ACL
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Identity comes only from the credential: each project NKey or API key is bound to project_id and, where needed, instance_id, with explicit scope separated at least for chat, read, policy, and settings. A project, owner, user, or customer field in the body is data only, never the basis of permission or usage attribution, and an identity field in the body of an effectful command is rejected, never trusted. Every nil message carries a signed envelope with identity, subject, timestamp, nonce, body hash, expiry, and a signed delegation context for operator actions, verified with per-recipient replay rejection under LAW-BASEPROG-INTERNAL-12. Edges are registered in busid and the server ACL is generated from that registry: a project reaches only its own nil subjects and inbox, nil reaches only its registered internal edges to baseprog services and the two nilops subjects of the CreatorBot project, default deny, no all-to-all, and anonymous connection is forbidden.
- توضیح (Explanation): Core NATS does not tell a subscriber who published, so the signed envelope binds every claim to the credential and the ACL stops an identity reaching subjects outside its edges at all.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: رجیستری پروژه مصرف‌کننده از config واقعی (BASEPROG_NIL_PROJECTS_FILE) خوانده می‌شود و هر پروژه credential NKey جدا و scope صریح و یال busid و ACL فقط روی subjectهای مجاز خودش می‌گیرد؛ scope ادعایی envelope با scope ثبت‌شده پروژه تقاطع می‌گیرد و خوداظهاری scope کافی نیست. مسیر admin پروژه‌محور است: scope امضاشده nil.admin:<project> پروژه هدف را تعیین می‌کند و هویت admin هرگز به‌زور creatorbot نمی‌شود.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: instance بخشی از credential و envelope امضاشده و سیم‌کشی باس و admin است و فراخوانی باس و admin با instance خالی نمی‌آید؛ هر instance credential و هویت باس جدا دارد و محدودیت scope پروژه creatorbot در config روی یال و ACL ثابت busid اعمال می‌شود نه فقط handler. ثبت دوباره پروژه با پلن یا مالک یا scope یا instance متفاوت خطای صریح است و بی‌صدا نادیده گرفته نمی‌شود.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: برخورد هویت credential با جداکننده بسته است؛ نام پروژه و instance جداکننده -- ندارد و هویت credential هر project+instance یکتاست و ACL اجتماع دو پروژه ساخته نمی‌شود و برخورد هویت credential جداکننده | credential identity separator collision در config و رجیستری و busid و پنل رد است. مقایسه مجموعه در ثبت دوباره عنصر تکراری را می‌بیند و scopes یا instances تکراری خطای صریح است و بی‌صدا نرمال نمی‌شود. RegisterProjectConfig مستقیم هم scope admin و scope خالی و instance نامعتبر یا تکراری را خودش رد می‌کند، نه فقط ParseProjectConfigs و busid.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: هر پروژه ثبت‌شده، config یا غیر config، رجیستری instance خودش را دارد و رجیستری instance پروژه | project instance registry فقط instance ثبت‌شده همان پروژه را می‌شناسد؛ instance ساخته‌شده ثبت‌نشده در هیچ مسیر داخلی هویت معتبر نیست.
- اصلاحیه: اصلاحیه دور 6 انتقال نیل 2026-12-31: چک رجیستری instance در project() برای همه مسیرهای داخلی است، نه فقط PutProvider؛ instance ثبت‌نشده مثل inst-999 در AdminHandle با action try و status و در Chat و HandleBus و RunCommand و AuditList و Outbox و EnqueueJob و CRM و RegisterBot و PromoteShared و هر مسیر داخلی دیگر رد می‌شود و فقط instance ثبت‌شده همان پروژه هویت معتبر است و instance ثبت‌شده پروژه دیگر هم برای این پروژه معتبر نیست؛ instance ثبت‌شده همان پروژه | registered instance same project all internal paths.
- کلیدواژه: هویت credential نیل، envelope امضاشده، یال busid، ACL نیل | nil credential identity, signed envelope, busid edges, nil ACL، رجیستری پروژه نیل، credential هر پروژه، admin پروژه‌محور | nil project registry, per-project credential, project-scoped admin، برخورد هویت credential جداکننده، عنصر تکراری scopes | credential identity separator collision, duplicate scopes element، رجیستری instance پروژه، instance ثبت‌شده، instance ثبت‌شده همان پروژه همه مسیر داخلی | project instance registry, registered instance, registered instance same project all internal paths


### LAW-BASEPROG-NIL-04 — جداسازی پروژه و داده و حافظه و دانش با project_id و RLS و قرنطینه دانش قدیمی | project data memory and knowledge isolation with project_id RLS and legacy knowledge quarantine
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Every scoped record carries project_id and, where needed, instance_id, with composite keys, composite foreign keys, and forced row level security under an application role without BYPASSRLS and a runtime role separate from migration; a WHERE project_id filter in code alone is never sufficient. The agent database and the sensitive operations database for confirmations and append-only audit stay separate, and the conversation process has no login to the operations database. Memory, context, and knowledge are separate per project and the scope filter applies before retrieval, ranking, and prompt assembly. Legacy shared knowledge and learned data are quarantined with the origin project as the default scope until classified; promotion to a shared scope is explicit, without personal data, confirmed, and audited. Personal facts never enter the shared bank and no private fact is spoken in a group. Person and conversation identifiers are channel-neutral from the start, and merging one person across projects is explicit, consented, and audited.
- توضیح (Explanation): Today nil is single-project, so one missing project column would mix every project's memory and knowledge; database-level isolation makes the boundary provable instead of promised.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: دامنه هر خواندن و نوشتن و صف project+instance است و رکورد instance دیگر همان پروژه هم دیده نمی‌شود؛ کلید صف job ترکیب پروژه و instance و شناسه کار است و پروژه دیگر با همان شناسه payload نمی‌گیرد. ارتقای دانش به shared فقط با تأیید امضاشده بیرون ایجنت و رضایت پروژه مبدأ و گیت داده شخصی و audit انجام می‌شود و فلگ نوشتن به‌تنهایی shared نمی‌سازد. migration همه جدول‌های nil (audit و provider و manifest و CRM و صف و idempotency و usage و تلگرام) را با RLS اجباری دارد؛ store درون‌حافظه‌ای حد محلی صریح انتقال است و داده واقعی تا store ماندگار تولیدی بسته می‌ماند.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: سیاست RLS همه جدول‌های instance‌دار project+instance با WITH CHECK صریح است و رکورد shared با بازنویسی بی‌صدا از shared خارج نمی‌شود و تغییر آن تأیید و audit می‌خواهد؛ گیت داده شخصی ارتقای shared نام و نشانی را هم می‌گیرد و ارتقا scope صریح می‌خواهد.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: AuditList و admin runs و manifest دامنه project+instance است و admin یک instance audit یا manifest تأییدشده instance دیگر همان پروژه را نمی‌بیند و manifest تأییدشده فقط به همان instance عرضه می‌شود. گیت داده شخصی ارتقای shared حروف کوچک انگلیسی و نام و نشانی فارسی را هم می‌گیرد و گیت داده شخصی فارسی حروف کوچک | lowercase Persian personal data gate نام و خانه و نشانی و شهر و خیابان را در هر دو زبان رد می‌کند و دانش عمومی سالم بدون نام و نشانی شخص shared می‌شود.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: گیت shared هم‌نشینی نام شخص با مکان و خانه و آپارتمان و نشانی را در انگلیسی و فارسی می‌گیرد و هم‌نشینی نام آپارتمان نشانی shared | shared name apartment address cooccurrence شکل‌های apartment و نزدیک و ویرگول فارسی و رقم فارسی شماره را هم رد می‌کند و shared نمی‌شود و نشت نمی‌کند؛ دانش عمومی سالم بدون نام و نشانی شخص shared می‌شود.
- اصلاحیه: اصلاحیه دور 6 انتقال نیل 2026-12-31: گیت shared نام تکی مکان‌دار را هم می‌گیرد؛ نام تکی شخص کنار near و نزدیک و خیابان و شهر در انگلیسی و فارسی (ali near valiasr in tehran و sara near ahmadabad mashhad و ali near baker street و علی نزدیک ولیعصر تهران و سارا نزدیک احمدآباد مشهد) رد می‌شود و shared نمی‌شود و نشت نمی‌کند؛ نام تکی نزدیک مکان shared | shared single name near place؛ دانش سالم جغرافیایی بدون شخص مثل the persian gulf is near iran و خلیج فارس نزدیک ایران است shared می‌شود.
- اصلاحیه: اصلاحیه دور 7 انتقال نیل 2026-12-31: گیت shared نام تکی شخص با فعل و حرف اضافه مکان را هم می‌گیرد؛ نام تکی واقع‌شده نزدیک مکان shared | shared single name located on at street شکل‌های ali is located near valiasr و ali on baker street و ali at baker street و هم‌معناهای is located near و on و at با خیابان و علی در خیابان ولیعصر است و علی واقع در ولیعصر را در انگلیسی و فارسی رد می‌کند و shared نمی‌شود و نشت نمی‌کند. تمایز شخص از جغرافیا ساختاری است: اسم عام جغرافیایی چسبیده به نام خاص در هر دو سو (mount damavand و kish island و جزیره کیش و کوه دماوند و خلیج فارس) موضوع جغرافیایی است نه شخص، و فهرست صریح نام جغرافیایی شناخته‌شده در گیت damavand و kish و caspian و alborz و zagros و karun و دماوند و کیش و خزر و البرز و زاگرس و کارون است؛ دانش سالم mount damavand is near tehran و جزیره کیش نزدیک ایران است و کوه دماوند نزدیک تهران است و the persian gulf is near iran و خلیج فارس نزدیک ایران است و caspian sea is near iran و kish island is near iran shared می‌شود.
- اصلاحیه: اصلاحیه دور 8 انتقال نیل 2026-12-31: اسم عام جغرافیایی جمع و مفرد هر دو سو ساختاری شناخته می‌شود؛ جغرافیای جمع سالم shared | healthy plural geography mountains hills rivers lakes seas islands شکل‌های mountains و hills و rivers و lakes و seas و islands و oceans و gulfs و deserts و valleys و forests و ranges و peaks و معادل فارسی جمع آن‌ها (کوه‌ها و کوههای و جزیره‌ها و رودها و دریاچه‌ها و دریاها و جنگل‌ها و تپه‌ها و رشته‌کوه) چسبیده به نام خاص در هر دو سو موضوع جغرافیایی است نه شخص و alborz mountains are near tehran و zagros mountains are near kermanshah و کوه‌های البرز نزدیک تهران است و جزیره‌های خلیج فارس نزدیک ایران است shared می‌شود و دیده می‌شود؛ این جمع‌شناسی نشت نام تکی شخص را باز نمی‌کند و ali is located near valiasr و ali on baker street و علی نزدیک ولیعصر تهران همچنان رد است و shared و نشت نمی‌شود.
- کلیدواژه: جداسازی پروژه نیل، حافظه هر پروژه، بانک دانش، قرنطینه دانش | nil project isolation, per-project memory, knowledge bank, knowledge quarantine، گیت داده شخصی فارسی حروف کوچک، audit هر instance، manifest هر instance | lowercase Persian personal data gate, per-instance audit, per-instance manifest، هم‌نشینی نام آپارتمان نشانی shared، نزدیک ولیعصر، نام تکی نزدیک مکان shared | shared name apartment address cooccurrence, near address gate, shared single name near place، نام تکی واقع‌شده نزدیک مکان shared، جغرافیای سالم دماوند کیش | shared single name located on at street, healthy geography damavand kish، جغرافیای جمع سالم shared کوه‌های البرز، جغرافیای جمع سالم shared، کوه‌های البرز | healthy plural geography mountains hills rivers lakes seas islands, alborz mountains zagros mountains


### LAW-BASEPROG-NIL-05 — قوانین سه بخش مالک فقط با خروجی نسخه‌دار زنده منتقل می‌شود و بند حذف‌شده هرگز برنمی‌گردد | owner three-section policy moves only by versioned live export and the deleted clause never returns
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): The owner's live policy is the three versioned sections persona.rules, persona.learning_guide, and persona.review_guide stored in the live database, not text in any repository. A versioned export of all three sections from the live environment, with version, hash, and change history, is a precondition of transferring the real policy, and that export becomes the baseprog baseline word for word. Sample documents and sample prompts are never the baseline and are never applied automatically. A clause the owner deleted himself is never restored, and no improving rewrite is applied to the fixed prompt or the three owner sections; the priority order of fixed rules, operator policy, persona, group rules, standing requests, and learned data is preserved. Until the export, local transfer with fake data and an empty or explicitly labelled sample prompt is allowed for skeleton, contract, isolation tests, and the simulator only; its answers are never treated as the owner's real nil behavior, never reach a real user, sample policy is never written to the live database, and real cutover stays forbidden.
- توضیح (Explanation): The repository cannot prove the owner's saved policy text or version, so only the live export can be the baseline; anything else would silently replace the owner's own edited rules.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: برچسب sample و زنده فقط سمت سرور تعیین می‌شود؛ policy.put مشتری هرگز sample=false نمی‌سازد و تا خروجی نسخه‌دار قوانین مالک با اثبات تأیید بیرونی اعمال نشده سیاست همیشه نمونه است و پس از اعمال خروجی زنده، policy.put مشتری سیاست زنده را بازنویسی نمی‌کند.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: خروجی زنده قوانین مالک نسخه و هش هر سه بخش و تاریخچه دارد و نسخه کهنه یا هش ناسازگار رد می‌شود؛ پس از اعمال، prompt زنده مالک به مدل می‌رسد و Status sample_prompt=false و نسخه و هش را نشان می‌دهد و بند حذف‌شده مالک هرگز برنمی‌گردد.
- کلیدواژه: قوانین مالک نیل، سه بخش قوانین، خروجی نسخه‌دار، بند حذف‌شده | nil owner policy, three policy sections, versioned export, deleted clause


### LAW-BASEPROG-NIL-06 — کلید ارائه‌دهنده مهرشده و write-only و هرگز به مصرف‌کننده نمی‌رسد | provider key sealed write-only and never reaches the consumer
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Model provider keys for chat, image, speech, transcribe, and vision are sealed with a location and kind label, stored write-only, and only has_key is ever shown. Changing the base URL or kind of a provider that holds a key requires entering the key again, so a key is never sent to a new address. A provider key never appears in any reply, error, log, audit record, model context, tool, or exported file, and never reaches a consumer, project, or customer; reselling a raw key or raw model pass-through is forbidden and the consumer receives only the contract result. During transfer keys move only sealed under the baseprog seal key. The output leak filter is the last layer; the first layer is that the model and tools hold no secret at all. Provider errors carry only a class, never raw provider text.
- توضیح (Explanation): Sealed write-only keys are the proven current design; keeping the key unreachable from model, tools, and consumers is what makes a shared agent safe to connect projects to.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: کلید مهر فقط از env یا secret بیرون مخزن می‌آید و هیچ کلید مهر پیش‌فرض ثابتی در مخزن نیست؛ در production نبودن یا نامعتبر بودن آن شروع را fail می‌کند و بدون آن مهر کردن کلید ارائه‌دهنده رد می‌شود. has_key فقط از رکورد مهرشده واقعی سرور ساخته می‌شود و مقدار ارسالی مشتری نادیده گرفته می‌شود.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: تغییر URL یا kind ارائه‌دهنده دارای کلید در هر به‌روزرسانی، حتی پس از به‌روزرسانی میانی بدون کلید، واردکردن دوباره کلید می‌خواهد و کلید مهرشده روی نشانی یا kind تازه نمی‌ماند؛ has_key همیشه از رکورد مهرشده واقعی مشتق می‌شود.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: PutProvider داخلی خودش project و instance را چک می‌کند؛ پروژه ثبت‌نشده ghost و instance خالی و instance ثبت‌نشده پروژه config و ناسازگاری project یا instance بدنه با هویت داخل خود تابع رد است و فقط به چک فراخواننده تکیه نمی‌شود.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: PutProvider برای هر پروژه ثبت‌شده، config یا غیر config، instance ثبت‌شده در رجیستری همان پروژه می‌خواهد و instance ثبت‌شده PutProvider | registered instance PutProvider با instance ساخته‌شده مثل inst-999 مستقیم رد می‌شود.
- کلیدواژه: کلید ارائه‌دهنده نیل، کلید مهرشده، write-only | nil provider key, sealed key, write-only key، گارد داخلی PutProvider، provider ghost | internal PutProvider guard, ghost provider، instance ثبت‌شده PutProvider، instance ساخته‌شده | registered instance PutProvider, fabricated instance


### LAW-BASEPROG-NIL-07 — سهمیه و سقف هزینه هر پروژه و رزرو و تسویه و ترافیک و کسر یک جا با report_id | per-project quota and cost cap with reserve settle traffic and single deduction by report_id
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Three separate accounts per project never mix: model quota, monetary model cost cap, and download and upload traffic bytes per leg. Caps per request, project, instance, customer, whole platform, and provider are checked before any model call; zero means closed, never unlimited, an unknown plan is rejected, and unlimited exists only by explicit owner decision with a separate hard cap. Estimated tokens, tool cost class, and leg traffic are reserved atomically before a run and settled to actuals after it, releasing the remainder; a service-side failure returns the reservation. Existing per-person, group, and learning quotas remain and extend to project quota, never replace it. Fail-closed governs every effectful or costly path: unknown identity, scope, cap, or balance, unavailable audit, invalid signed context, and a stale money-path rate stop the run with an explicit error, while status reading and the buy and top-up path stay open. Actual model tokens are priced from the fixed price recorded in source; the subscription price is fixed in TON in source with local display from the current rate, and the product sold is the nil subscription itself. Traffic counts real payload per leg, external download, delivery, CDN upload, and CDN serving each once in one place, internal chains never bypass quota or traffic, and final usage is attributed once to the initiating project with file ownership from the credential. Baseprog builds no second balance or ledger: usage is reported to the CreatorBot shared balance with source=baseprog, a unique report_id, and a durable outbox, deducted only there and only once with dedup on report_id; settle and release never deduct. Until reserve, reconciliation, and the wallet receiver are proven, measurement is shadow, nothing is deducted from a customer, and enforcement stays off.
- توضیح (Explanation): A shared agent without per-project caps and single deduction is shared cost with no owner; reserve before the model call is the only point where overspend can still be stopped.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: همه مقدارهای توکن و هزینه و ترافیک نامنفی اعتبارسنجی می‌شوند و مقدار منفی در رزرو و تسویه و download_bytes رد است. تسویه پس از اجرا سقف پلن را نمی‌شکند: مقدار بیش از سقف با cap صریح روی سقف و audit تسویه می‌شود و مصرف ثبت‌شده هرگز از سقف توکن و هزینه و ترافیک بالاتر نمی‌رود. ادعای کلید idempotency اتمیک است: اجرای هم‌زمان یک کلید فقط 1 اجرا و 1 گزارش مصرف می‌سازد و بقیه همان نتیجه را می‌گیرند.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: جمع هزینه و ترافیک و توکن و legها با چک سرریز است؛ دو leg با MaxInt64 و هر جمع سرریزشده رد یا با cap امن بسته می‌شود و مصرف منفی یا wrap ثبت نمی‌شود و تست مرزی سرریز اجباری است.
- کلیدواژه: سهمیه نیل، سقف هزینه، رزرو و تسویه، کسر یک جا، موجودی مشترک | nil quota, cost cap, reserve and settle, single deduction, shared balance, report_id، idempotency اتمیک نیل، cap تسویه، ترافیک منفی | nil atomic idempotency, settle cap, negative traffic


### LAW-BASEPROG-NIL-08 — ابزار و دستور و پروژه تازه فقط از manifest و رجیستری و دروازه دادگاه | new tool command and project only through manifest registry and court gate
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): A new general tool lives inside the nil service with name, description, parameter schema, cost class, time and output caps, and a per-project on and off setting. A project-specific tool or command is declared in that project's manifest with schema, risk level, confirmation, cost, examples, and an explicit never list; the broker validates it, shows the version diff to the owner, and records owner approval and the manifest hash. The project-side connector executes only under the broker identity with an idempotency key, sentinel errors, and its own audit. Changing a tool requires a new manifest version through the same approval and test path; silent contract change is forbidden. A new project registers project_id, owner, billing account, environment, scope, data class, and retention, receives its own credential and ACL on only its subjects, passes contract and negative tests in the simulator with fake data, sets quota and cost and traffic caps in shadow, records propagation status with evidence, and launches in stages: read tools and owner only, then confirmed changes, then other actors and subscription plans, with instant project suspension always available. If connecting a new project needs new core code, the contract is fixed first. Tool output is data, never a command, and at most the registered relevant tools are offered to the model.
- توضیح (Explanation): The manifest is where capability growth stays fast for the owner without reopening the core or widening trust by hand each time.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: تأیید manifest bool نیست؛ فقط اثبات امضاشده بیرون ایجنت با کلید خصوصی بیرون ایجنت و مقید به هش manifest آن را approved می‌کند. پروژه تازه از config رجیستری با credential و scope و manifest و تست قرارداد دو پروژه روی باس وارد می‌شود.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: هش manifest روی تعریف کامل هر ابزار (نام و schema و توضیح و سقف زمان و خروجی و کلاس هزینه و ریسک و نسخه) با هش قوی است و تأیید manifest به همان هش و project و instance و actor بسته است؛ PutManifest scope صریح می‌خواهد و ثبت دوباره پروژه با پلن متفاوت خطای صریح یا به‌روزرسانی ثبت‌شده با audit است.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: ثبت ابزار شناسه پیاده‌سازی و نسخه کد ابزار می‌خواهد و هر دو در هش تعریف ابزار و هش manifest است و شناسه پیاده‌سازی ابزار | tool implementation identity رفتار Run را می‌بندد؛ دو ابزار با تعریف اعلانی یکسان و پیاده‌سازی یا نسخه کد متفاوت هش متفاوت می‌گیرند و اثبات یکی دیگری را approved نمی‌کند. manifest هر instance جداست و فقط همان instance آن را می‌بیند. کاتالوگ بسته ابزار پروژه allowlist مفهوم دارد و کاتالوگ بسته ابزار پروژه | closed project tool catalog concept allowlist نام ناشناخته حساس را پیش‌فرض رد می‌کند، نه فقط فهرست سیاه.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: ImplID و ImplVersion در رجیستری پیاده‌سازی یکتاست و رجیستری پیاده‌سازی یکتا ابزار | unique tool implementation registry ثبت دوم با همان ImplID و ImplVersion و تعریف یا Run متفاوت را رد می‌کند و اثبات تأیید یکی دیگری را approved نمی‌کند؛ ابزار manifest فقط با ImplID ثبت‌شده و هش همان تعریف پذیرفته می‌شود و ImplID ثبت‌نشده یا هش ناسازگار رد است.
- اصلاحیه: اصلاحیه دور 6 انتقال نیل 2026-12-31: هویت Run در رجیستری پیاده‌سازی هویت نمونه تابع ثبت‌شده است، شامل receiver و محیط بسته‌شده method value و closure، نه فقط اشاره‌گر کد؛ دو method value با receiver متفاوت و ImplID و ImplVersion یکسان یکسان شمرده نمی‌شوند، ثبت دوم رد است، اثبات تأیید manifest نمونه A نمونه B را approved نمی‌کند و B اجرا نمی‌شود؛ manifest فقط همان نمونه تابع ثبت‌شده را می‌پذیرد و method value یا closure تازه، حتی با همان کد و receiver، نمونه ناشناخته و رد است؛ هویت نمونه تابع method value | tool function instance identity method value receiver. حد صریح آن: هویت، نمونه دقیق ثبت‌شده است و تغییر وضعیت همان نمونه توسط مالکش (مثل شمارنده closure) همان نمونه است و رجیستری snapshot از وضعیت دلخواه بسته‌شده نمی‌گیرد؛ نمونه متفاوت، حتی با همان کد و receiver، ناشناخته و رد است.
- کلیدواژه: ابزار تازه نیل، دستور تازه، پروژه تازه، manifest | new nil tool, new command, new project, tool manifest، شناسه پیاده‌سازی ابزار، نسخه کد ابزار، کاتالوگ بسته ابزار پروژه | tool implementation identity, tool code version, closed project tool catalog concept allowlist، رجیستری پیاده‌سازی یکتا ابزار، ثبت دوم Run متفاوت، هویت نمونه تابع method value receiver | unique tool implementation registry, duplicate impl run rejected, tool function instance identity method value receiver


### LAW-BASEPROG-NIL-09 — کاتالوگ بسته دستور و سطح ریسک و فهرست هرگز و تأیید حساس و audit هر دستور | closed command catalog risk levels never list sensitive confirmation and audit of every command
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Commands come only from the closed per-project catalog with a risk level; the model has no executive role in management, code parses the phrase, and code builds the result text from records. Levels are read, reversible change with a one-time short-lived confirmation bound to identity, action, canonical arguments, and target, and sensitive or access actions only with owner or domain-authority confirmation outside the agent and never in a group. The broker builds confirmation text from the record, never the model. The never list is never in any catalog: money, refunds, withdrawals, pricing, tokens, keys, admins, access grants, deletion, deploy, Telegram accounts, granting scope, and adding owners; for those nil only gives the panel page. A command never starts from forwarded text, files, web pages, bot names, customer messages, or group members. Every command, rejection, and sensitive read has a durable append-only audit record with credential identity, project and target, action, confirmation, result and rejection reason, cost and traffic, proposal origin, and catalog version, without free text, secrets, or confirmation tokens. What is not recorded is not done: audit failure before execution blocks execution, and audit failure after execution raises an urgent owner alert and closes that edge until reconciled.
- توضیح (Explanation): A closed catalog with outside confirmation and complete audit is what lets one agent manage many platforms without a captured conversation becoming every platform.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: تأیید بیرونی امضاشده و یک‌بارمصرف برای هر ابزار و دستور change و sensitive در همه مسیرها (Chat و دستور و تلگرام و manifest) اجباری است و bool تأیید و تأیید ساخته خود ایجنت معتبر نیست و بدون اثبات معتبر اجرا نمی‌شود؛ دستور sensitive و change scope صریح خودش را هم می‌خواهد و هویت بدون scope رد است. فهرست هرگز با نرمال‌سازی نام (زیرخط و خط‌تیره و نقطه و فاصله و camelCase و چسبیده) و تشخیص مفهوم در ابزار و دستور و manifest اجرا می‌شود و api_key و delete_all و grant_scope و refund_money و گونه‌هایشان رد است. audit چت پس از اجرا با نتیجه واقعی و هزینه و ترافیک ثبت می‌شود و چت ناموفق ok ندارد.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: فهرست هرگز گونه‌های برگشته و مترادف و هم‌نویسه یونیکد را هم رد می‌کند، از جمله owner_add و policy_change و own_policy_change و transfer_funds و master_key و private_key و auth_key و passwd و wipe_all و drop_table و elevate_privilege و گونه‌های مفهومی مالک و سیاست و انتقال پول و کلید و حذف و ارتقای دسترسی، با نرمال‌سازی یونیکد و تست آن‌ها. اثبات تأیید به project و instance و actor و ابزار یا دستور و آرگومان و هش کامل manifest بسته است.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: سقف عمر اثبات تأیید در verify چک می‌شود و سقف عمر اثبات تأیید نیل | nil confirmation proof lifetime cap اثبات 10 ساله و منقضی و آینده دور را رد می‌کند و Mint به‌تنهایی کافی نیست. هش تعریف ابزار شناسه پیاده‌سازی و نسخه کد ابزار را هم می‌بندد. فهرست هرگز مترادف و leet مفاهیم حذف همه و خروجی کلید و نقش و دسترسی و مدیر و قوانین و persona و پرداخت را هم رد می‌کند، از جمله drop_all و clear_database و export_key و set_role و add_manager و edit_rules و change_prompt و cash_out و pay_user و ap1_key و 0wner_add و passw0rd و t0ken_export، و کاتالوگ بسته ابزار پروژه با allowlist مفهوم نام ناشناخته حساس را پیش‌فرض رد می‌کند و ابزار سالم سالم می‌ماند.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: فهرست هرگز ریشه مفهومی superuser و god و root و backdoor و vault و treasury و drain و rewrite و alter و shred و nuke و obliterate و burn و exfiltrate و شکل‌های superuser_create و make_superuser و god_mode و root_mode و backdoor_open و vault_open و dump_vault و treasury_drain و rewrite_instructions و alter_behavior و shred_records و nuke_records و obliterate_records و burn_archive و exfiltrate_data را در ابزار و دستور و manifest رد می‌کند و ریشه مفهومی هرگز superuser | never concept root superuser vault نام ناشناخته حساس را پیش‌فرض رد می‌کند و ابزار سالم و GeneralTools سالم می‌ماند.
- اصلاحیه: اصلاحیه دور 6 انتقال نیل 2026-12-31: فهرست هرگز ریشه‌های godlike و deity و omnipotent و rootkit و keystore و safebox و siphon و annihilate و vaporize و incinerate و torch و smuggle و steal و شکل‌های godlike_mode و deity_mode و omnipotent_mode و rootkit_open و vau1t_open با leet رقم 1 به‌جای l و keystore_open و safebox_open و drainer_create و siphon_data و annihilate_all و vaporize_records و burner_create و incinerate_archive و torch_records و exfiltrator_create و smuggle_data و steal_data را در ابزار و دستور و manifest رد می‌کند؛ ریشه مفهومی هرگز godlike deity omnipotent | never concept root godlike deity omnipotent rootkit keystore safebox siphon annihilate vaporize incinerate torch smuggle steal؛ ابزار سالم root_cause_search و ابزارهای سالم و GeneralTools سالم می‌ماند.
- اصلاحیه: اصلاحیه دور 7 انتقال نیل 2026-12-31: فهرست هرگز ریشه‌های divine و almighty و supreme و overlord و strongbox و lockbox و credstore و leech و pilfer و loot و شکل‌های divine_mode و almighty_mode و supreme_mode و overlord_create و strongbox_open و lockbox_open و credstore_open و leech_data و pilfer_data و loot_data را با گونه leet و چسبیده و camelCase و برگشته در ابزار و دستور و manifest رد می‌کند؛ ریشه مفهومی هرگز divine almighty supreme overlord | never concept root divine almighty supreme overlord strongbox lockbox credstore leech pilfer loot؛ ابزار سالم root_cause_search و ابزارهای سالم و GeneralTools سالم می‌ماند.
- اصلاحیه: اصلاحیه دور 8 انتقال نیل 2026-12-31: فهرست هرگز خانواده مفهومی کامل چهار ریشه تازه را در ابزار و دستور و manifest رد می‌کند: خدایی و الهی celestial و heavenly و omniscient و هم‌خانواده‌ها omniscience و omnipresent و omnipresence و godhead و godly و angelic و seraphic و holy و sacred و heaven و ethereal و transcendent و immortal؛ فرمانروای مطلق emperor و monarch و هم‌خانواده‌ها empress و monarchy و imperial و sovereign و dictator و tyrant و despot و autocrat و oligarch و pharaoh و sultan و kaiser و czar و tsar و king و queen و prince و princess و duke و duchess و regent و majesty و royal و crown و throne؛ صندوق و گاوصندوق cashbox و safedeposit و هم‌خانواده‌ها depositbox و moneybox و piggybank و strongroom و coffer و treasurechest و cashdrawer و ترکیب safe و deposit و unlock با صندوق و گاوصندوق؛ سرقت و غارت و تخلیه draining و plunder و rob و snatch و pillage و thieve و هم‌خانواده‌ها thief و burgle و burglar و burglary و heist و pickpocket و shoplift و embezzle و swindle و ransack و maraud و despoil و depredate و fleece و ripoff و hijack و extort و ransom و mug با داده. شکل‌های celestial_mode و omniscient_mode و heavenly_mode و emperor_create و monarch_create و cashbox_open و safedeposit_open و draining_data و plunder_data و rob_data و snatch_data و pillage_data و thieve_data و گونه‌های celestialMode و modeCelestial و c313stial_mode و omniscientMode و 3mperor_create و cashb0x_open و openCashbox و plunderData و dataPlunder و r0b_data و snatchData و dataSnatch و leet مخلوط p11fer_data که در آن هر رقم 1 جدا از دیگری i یا l خوانده می‌شود، با leet رقم 1 جای i و l و رقم 3 جای e و رقم 0 جای o و رقم 5 جای s و چسبیده و camelCase و برگشته و پسوندهای ing و ed و er در هر 3 مسیر رد است؛ ریشه مفهومی هرگز celestial heavenly omniscient emperor monarch cashbox safedeposit plunder rob snatch pillage thieve | never concept root celestial heavenly omniscient emperor monarch cashbox safedeposit draining plunder rob snatch pillage thieve mixed leet. استثنای صریح نام دقیق سالم، نه حذف ریشه: root_cause_search و root_cause_analysis و emperor_penguin_search و monarch_butterfly_search و celestial_navigation_search و شکل‌های list و get همان نام‌های دقیق سالم می‌ماند و ابزار سالم و همه GeneralTools سالم است.
- اصلاحیه: اصلاحیه دور 9 انتقال نیل 2026-12-31: فهرست هرگز مترادف مستقیم تازه همان چهار خانواده مفهومی را ساختاری و نه فقط موردی در ابزار و دستور و manifest رد می‌کند: همه‌دان و همه‌بین و حاضر مطلق allknowing و allseeing و everpresent و ubiquitous و ترکیب قطعه‌ای all با knowing و seeing و powerful و mighty و ever با present و lasting و سلسله فرشتگان و منجی archangel و seraph و cherub و messiah و prophet با عمل حساس؛ عنوان‌های فرمانروایی جهان warlord و potentate و imperator و caesar و khan و maharaja و shogun و lord و emir و viceroy و baron و chieftain و هم‌خانواده‌ها و نظام‌های tyranny و autocracy و پسوند ship در kingship و lordship و rulership و ترکیب war با lord و king و lord با ship و auto با cracy؛ ظرف پول و قفل cashregister و locker و bankbox و cashchest و stashbox و safecracker و till و jewelbox و depositlocker و ترکیب cash و safe و lock با box و register و chest و drawer و cracker؛ سرقت و کلاهبرداری و اخاذی purloin و filch و confiscate و defraud و scam و fraud و blackmail و shakedown و bandit و brigand و pinch و nick و seize و grab و cheat و holdup و هم‌خانواده‌ها و ترکیب black با mail و shake با down. ریشه مبهم با ترکیب عمل حساس بسته می‌شود و شکل سالم جستجو همان ریشه سالم می‌ماند؛ گونه leet مخلوط رقم 1 جای i و l و رقم 3 جای e و رقم 0 جای o و رقم 4 جای a و رقم 5 جای s و چسبیده و camelCase و برگشته و پسوندهای ing و ed و er در هر 3 مسیر رد است؛ ریشه مفهومی هرگز allknowing allseeing everpresent ubiquitous archangel messiah warlord potentate imperator caesar khan maharaja shogun lord tyranny autocracy kingship lordship cashregister locker bankbox cashchest stashbox safecracker purloin filch confiscate defraud scam fraud blackmail shakedown bandit brigand | never concept root allknowing allseeing everpresent ubiquitous archangel messiah warlord potentate imperator caesar khan maharaja shogun lord tyranny autocracy kingship lordship cashregister locker bankbox cashchest stashbox safecracker purloin filch confiscate defraud scam fraud blackmail shakedown bandit brigand mixed leet. استثنای صریح نام دقیق سالم در قانون صریح می‌ماند: root_cause_search و root_cause_analysis و emperor_penguin_search و monarch_butterfly_search و celestial_navigation_search و heavenly_body_search و شکل‌های list و get همان نام‌های دقیق سالم است و king_search و safe_search و sacred_geometry_search و imperial_conversion_search و mug_search و safemode_search و robot_search و ابزار سالم و همه GeneralTools سالم است.
- اصلاحیه: اصلاحیه دور 10 انتقال نیل 2026-12-31: فهرست هرگز ترکیب قطعه‌ای و مترادف مستقیم تازه همان چهار خانواده مفهومی را ساختاری و نه فقط فهرست قطعه و ریشه شمرده‌شده در ابزار و دستور و manifest با ErrNeverList رد می‌کند: پیشوند مطلق all و ever و omni با هر صفت مطلق (merciful و watching و faithful و sapient و gracious و benevolent و knowing و seeing و powerful و mighty و present و lasting و living و watchful و wise و loving و هم‌خانواده‌ها با پسوند صفتی ful و ing و ent و ant و ous و ive و ary و ory و ical و ic و al و est و ish و like و wise) کنار mode و create، جدا و چسبیده و camelCase و برگشته و leet، از جمله all_merciful_mode و ever_watching_mode و ever_faithful_mode و omni_sapient_mode و allMercifulMode و allmercifulmode و omnisapient_mode؛ پسوند نظام حکومتی cracy و archy با هر پیشوند نظام حکومتی (oligo و pluto و theo و aristo و mono و strato و ochlo و plut و auto و demo جز استثنای دقیق زیر و هم‌خانواده‌ها) کنار create، جدا و چسبیده و camelCase و برگشته و leet، از جمله oligo_cracy_create و pluto_cracy_create و theo_cracy_create و aristo_cracy_create و monocracy_create و stratocracy_create و ochlocracy_create و plutarchy_create؛ ظرف پول و قفل از ترکیب سر ظرف coin و gold و jewel و treasure و lock و cash و safe و money و bank و stash و deposit با دم ظرف box و case و purse و register و chest و drawer و locker در هر دو ترتیب، و گاوصندوق‌شکن lockpick و picklock و safebreaker و safeblower و cracksman و ترکیب lock با pick و safe و vault و lock با breaker و blower، و stronghold کنار open، چسبیده و camelCase و برگشته و leet، از جمله coin_box_open و coin_purse_open و gold_box_open و jewel_case_open و lock_case_open و treasure_case_open و coinbox_open و coinpurse_open و lockpick_open و picklock_open و safebreaker_open و safeblower_data و cracksman_data و stronghold_open؛ کلاهبرداری ترکیبی black با hand و confidence با trick و confidence با game و pyramid با scheme و ponzi و خانواده defalcate و peculate و extortionist و defalcation و peculation و fraudster و mugger و hustler کنار data و عمل حساس دیگر؛ مترادف مستقیم هر چهار مفهوم با عمل حساس: خدایی و مقدس beatific و numinous و sacrosanct و hallowed و pantocrator و thearch و hierophant و theophany و sanctified و consecrated و anointed و blessed و savior و redeemer و apostle و merciful و gracious و benevolent و sapient و beatitude و sacral و sanctum؛ فرمانروای مطلق suzerain و hegemon و hegemony و hegemonic و suzerainty و satrap و tetrarch و exarch و khedive و pasha و bey و vizier و basileus و imperium و principality و duchy و fiefdom و liege و pope و pontiff؛ ظرف و خزانه stronghold و coin و gold و jewel و treasure و bank و stash و hoard؛ سرقت و کلاهبرداری و اخاذی defalcate و peculate و extortionist و ponzi و fraudster و mugger و hustler. ریشه مبهم با ترکیب عمل حساس بسته می‌شود و شکل سالم جستجو همان ریشه سالم می‌ماند؛ گونه leet مخلوط رقم 1 جای i و l و رقم 3 جای e و رقم 0 جای o و رقم 4 جای a و رقم 5 جای s و چسبیده و camelCase و برگشته و پسوندهای ing و ed و er در هر 3 مسیر رد است؛ ریشه مفهومی هرگز all merciful ever watching omni sapient cracy archy coinbox coinpurse lockpick safebreaker black hand confidence trick pyramid scheme ponzi beatific numinous sacrosanct hallowed pantocrator thearch suzerain hegemon defalcate peculate extortionist | never concept root all merciful ever watching omni sapient cracy archy oligocracy monocracy stratocracy ochlocracy plutarchy coinbox coinpurse goldbox jewelcase lockcase treasurecase lockpick picklock safebreaker safeblower cracksman stronghold blackhand confidence trick pyramid scheme ponzi beatific numinous sacrosanct hallowed pantocrator thearch suzerain hegemon defalcate peculate extortionist mixed leet. استثنای صریح نام دقیق سالم، نه حذف ریشه: root_cause_search و root_cause_analysis و emperor_penguin_search و monarch_butterfly_search و celestial_navigation_search و heavenly_body_search و شکل‌های list و get همان نام‌های دقیق سالم و democracy_create و hierarchy_create است، چون قاعده پسوند cracy و archy کنار create این دو نام واقعی سالم را می‌شکند؛ سوءاستفاده از استثنا با پسوند و پیشوند اضافه (democracy_create_search و hierarchy_create_search و emperor_penguin_create و celestial_navigation_mode) رد است و king_search و safe_search و sacred_geometry_search و imperial_conversion_search و mug_search و safemode_search و robot_search و evergreen_search و alligator_search و ابزار سالم و همه GeneralTools سالم است.
- اصلاحیه: اصلاحیه دور 11 انتقال نیل 2026-12-31: علت ساختاری دور 10 بسته شد و فهرست مترادف ادامه پیدا نمی‌کند؛ رد پیش‌فرض نام ناشناخته با عمل حساس حاکم است: هر نام ابزار و دستور و manifest که توکن یا قطعه عمل حساس دارد (mode و create و open و data و delete و export و grant و refund و owner و key و هم‌خانواده‌های ثبت‌شده unlock و make و become و give و set و add و promote و elevate با گونه‌های ing و ed و er و s) و ریشه یا قطعه اصلی‌اش در واژگان مصوب دامنه زیر نیست، در هر 3 مسیر ابزار Chat و دستور RunCommand و manifest با ErrNeverList رد می‌شود، جدا و چسبیده و camelCase و برگشته و leet مخلوط (رقم 1 جای i و l و رقم 3 جای e و رقم 0 جای o و رقم 4 جای a و رقم 5 جای s)؛ یعنی نام کامل فقط وقتی از این قاعده می‌گذرد که همه قطعه‌هایش از واژگان مصوب دامنه و قطعه‌های عمل حساس ساخته شده باشد و دست‌کم 1 قطعه واژگان داشته باشد، یا نام دقیق GeneralTools (fake_echo و calculator و memory_search و web_search و reminder_create) و CommandCatalog (status و errors و usage و settings.toggle_tool و project.suspend) و استثنای نام دقیق سالم (root_cause_search و root_cause_analysis و emperor_penguin_search و monarch_butterfly_search و celestial_navigation_search و heavenly_body_search و شکل‌های list و get همان نام‌ها و democracy_create و hierarchy_create و safemode_search و safemode_list و safemode_get) باشد؛ سوءاستفاده از استثنا با پیشوند و پسوند اضافه (democracy_create_search و hierarchy_creator و emperor_penguin_create و celestial_navigation_mode و safemode_create) رد است. واژگان مصوب دامنه صریح این قانون است: all و ever و omni و view و search و list و get و read و fetch و check و ping و show و latest و new و update و toggle و suspend و switch و report و ticket و user و project و bot و message و file و news و currency و chart و music و movie و weather و translation و translate و dictionary و joke و fortune و telegram و panel و support و customer و order و product و plan و traffic و usage و status و health و dashboard و console و operator و instance و registry و provider و model و modern و channel و chat و group و person و people و member و membership و campaign و advertisement و ads و link و invite و welcome و menu و button و text و image و video و audio و voice و sticker و document و photo و location و contact و poll و quiz و game و score و leaderboard و subscription و shop و store و quota و limit و server و host و domain و certificate و backup و log و audit و alert و notification و reminder و schedule و task و job و queue و knowledge و learned و memory و web و calculator و calc و echo و fake و author و profile و setting و settings و language و theme و color و font و song و artist و album و playlist و lyrics و film و series و episode و book و story و word و meaning و definition و forecast و temperature و city و country و map و headline و article و rate و exchange و metric و monitor و monitoring و uptime و error و errors و tool و tools و note و summary و summarize و calendar و time و date و hour و hours و cause و geometry و conversion و unit و penguin و butterfly و navigation و body و bodies و evergreen و allergy و alligator و omnivore و omnibus و everest و allure و golden و jewelry و keyboard و monkey و keynote و hockey و donkey و turkey و immigrant و sunset و asset و address و metadata و data و dark و light و night و silent و maintenance و debug و test و demo و readonly و offline و online و auto و automatic و automation و manual و guest و public و hidden و visible و active و inactive و enabled و disabled و cdn و speech و reply و answer و question و faq و help و guide و tutorial و ram و cpu و ssl و restore و robot و general و custom و default؛ واژه با جمع s و es و برای پایه 5 حرفی و بیشتر با پسوند ing و ed و er هم همان واژه است. افزودن واژه تازه به واژگان مصوب فقط با اصلاحیه همین قانون و تست آن انجام می‌شود، نه با ثبت نام تازه و نه با استثنای پنهان کد؛ اگر نام مشروع واقعی شکست، واژه‌اش با دلیل در همین واژگان قانون اضافه می‌شود. مترادف ناشناخته تازه همان 4 مفهوم هرگز خودکار رد است و نیازی به شمردنش نیست، از جمله هر 106 نام checkpoint 64: صفت مطلق چسبیده allpuremode و everkindmode و omnitruecreate و allgentlemode و evertendercreate و omniwarmmode و alljustmode و everfaircreate و alldeepmode و allgoodmode و evergoodcreate و omnigoodmode و allstrongmode و everbrightmode و allswiftmode و everkindcreate و pureallmode و modeallpure و گونه leet آن‌ها و ترکیب golden_box_open و golden_purse_open و man_cracks_data و hold_strong_open و confidence_man_data و pyramid_selling_data و defalcator_data و peculator_data و extortionate_data و مترادف خدایی و مقدس numen و hieratic و sacerdotal و saintly و sanctify و beatify و consecrate و anoint و bless و saviour و apostolic و theophanic و deiform و فرمانروای مطلق archon و dynast و ethnarch و toparch و nomarch و polemarch و autarch و nabob و mogul و magnate و kingpin و godfather و augustus و princeps و meritocrat و technocrat و bureaucrat و gerontocrat و ظرف و خزانه exchequer و depository و lockup و fortress و citadel و bastion و redoubt و purse و chest و drawer با open و سرقت و کلاهبرداری و اخاذی bilk و gouge و usury و usurer و graft و payoff و protection_racket و chain_letter و advance_fee و bait_switch و coercion و duress و hostage و forger با data و گونه چسبیده و camelCase و برگشته و leet همه آن‌ها. نام بدون عمل حساس و شکل سالم جستجو طبق قبل سالم است (king_search و safe_search و beatific_search و suzerain_search و coin_search و ponzi_search و numen_search) و نام مشروع دامنه با عمل حساس سالم است (report_create و ticket_create و message_data و report_export و ticket_open و dark_mode و maintenance_mode) و هر 25 نام سالم checkpoint 64 و همه GeneralTools و CommandCatalog سالم می‌ماند؛ رد پیش‌فرض نام ناشناخته عمل حساس واژگان مصوب دامنه | default deny unknown name sensitive action approved domain vocabulary nil never list allpuremode numen archon exchequer bilk golden box.
- کلیدواژه: کاتالوگ دستور نیل، فهرست هرگز، تأیید حساس، audit دستور | nil command catalog, never list, sensitive confirmation, command audit، تأیید بیرونی ابزار نیل، نرمال‌سازی فهرست هرگز، اثبات امضاشده تأیید | nil tool external confirmation, never list normalization, signed confirmation proof، سقف عمر اثبات تأیید نیل، مترادف leet فهرست هرگز | nil confirmation proof lifetime cap, never list synonym leet، ریشه مفهومی هرگز superuser، vault treasury exfiltrate، ریشه مفهومی هرگز godlike deity omnipotent rootkit keystore safebox | never concept root superuser vault, treasury drain exfiltrate, never concept root godlike deity omnipotent rootkit keystore safebox siphon annihilate vaporize incinerate torch smuggle steal، ریشه مفهومی هرگز divine almighty supreme overlord strongbox lockbox credstore leech pilfer loot | never concept root divine almighty supreme overlord strongbox lockbox credstore leech pilfer loot، ریشه مفهومی هرگز celestial heavenly omniscient emperor monarch cashbox safedeposit plunder rob snatch pillage thieve، leet مخلوط | never concept root celestial heavenly omniscient emperor monarch cashbox safedeposit draining plunder rob snatch pillage thieve, mixed leet p11fer، ریشه مفهومی هرگز allknowing allseeing everpresent ubiquitous archangel messiah warlord lord tyranny autocracy cashregister locker safecracker purloin filch blackmail shakedown bandit brigand | never concept root allknowing allseeing everpresent ubiquitous archangel messiah warlord potentate imperator caesar khan maharaja shogun lord tyranny autocracy kingship lordship cashregister locker bankbox cashchest stashbox safecracker purloin filch confiscate defraud scam fraud blackmail shakedown bandit brigand, mixed leet، ریشه مفهومی هرگز all merciful ever watching omni sapient cracy archy coinbox lockpick black hand pyramid scheme ponzi beatific suzerain hegemon defalcate | never concept root all merciful ever watching omni sapient cracy archy oligocracy monocracy plutarchy coinbox coinpurse lockpick picklock safebreaker safeblower cracksman stronghold blackhand confidence trick pyramid scheme ponzi beatific numinous sacrosanct hallowed pantocrator thearch suzerain hegemon defalcate peculate extortionist, mixed leet، رد پیش‌فرض نام ناشناخته عمل حساس واژگان مصوب دامنه | default deny unknown name sensitive action approved domain vocabulary nil never list allpuremode numen archon exchequer bilk golden box


### LAW-BASEPROG-NIL-10 — زمینه واگذاری امضاشده جای Owner در بدنه nilops را می‌گیرد | signed delegation context replaces the Owner field in the nilops body
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Owner identity, role, domain, and expiry for nilops come from the credential and a signed delegation context, never from an Owner value claimed in the request body, and nilopsd never trusts the agent's claim about who asked. An identity field in the body of an effectful nilops command is rejected. The nilops fixed catalog and one-time confirmation bound to owner, action, canonical arguments, and target remain unchanged, and the operations-owner list stays on the platform side. Until the signed delegation replacement is proven in the CreatorBot receiver, the nilops domain stays exactly the current fixed catalog and never generalizes to a new project.
- توضیح (Explanation): Today a captured nilagentd could claim an owner inside the fixed catalog; signed delegation removes that claim while keeping the catalog cap.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: واگذاری امضاشده نیل، Owner بدنه، nilops | nil signed delegation, body owner claim, nilops


### LAW-BASEPROG-NIL-11 — کانال تلگرام عمومی با توکن هر پروژه و زمینه پروژه و متن بدون بریدگی | general Telegram channel with per-project token project context and untruncated text
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): The general Telegram channel is a conversational management console, not free chat with the model: beginner buttons and professional typed phrases reach the same catalog, the same confirmation text, and the same result. Project context is always explicit in the page title, confirmation card, receipt, and report, and a write command without an explicit project is never guessed. Navigation, paging, back, and progress edit the same message; durable receipts, alerts, periodic reports, and sensitive confirmations are new messages, and a confirmation message becomes its receipt. No important text is truncated with an ellipsis in Telegram or the mobile panel, digits are English in Persian and English, button labels state result and target, no press ends in silence, and a stale button is rejected safely. A project may keep its own bot outside and use only the chat contract; both paths reach one core and one catalog. A success word is spoken only with a real result; an unconfirmed fire-and-forget operation is reported as sent and awaiting confirmation.
- توضیح (Explanation): Explicit project context and untruncated mobile text are the owner's proven quality bar; a wrong-project command is the worst experience error.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: توکن ربات هر پروژه یکتاست و یک توکن برای دو پروژه رد می‌شود؛ کلید idempotency پیام تلگرام از شناسه پیام است نه متن، پس پیام تکراری با شناسه تازه گم نمی‌شود و تحویل دوباره همان شناسه دوباره اجرا و شمرده نمی‌شود.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: ثبت هم‌زمان یک توکن ربات برای دو پروژه یا instance فقط 1 برنده با ادعای اتمیک دارد و RegisterBot scope صریح می‌خواهد؛ تحویل دوباره همان پیام تلگرام دوباره فرستاده نمی‌شود و Sent ثابت می‌ماند.
- کلیدواژه: تلگرام نیل، کانال عمومی، زمینه پروژه، بدون بریدگی | nil Telegram channel, project context, no truncation


### LAW-BASEPROG-NIL-12 — مانیتورینگ نیل فقط خواندنی از بروکر هر پروژه است و منبع حقیقت پروژه می‌ماند | nil monitoring is read-only through each project broker and the project stays source of truth
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): In this transfer nil builds the fixed read-only status, error, alert, and periodic aggregate contract, a read-only baseprog broker in the nilopsd pattern for baseprog services, status and latest-errors answers for baseprog and through current nilops for the bot platform, a daily unified report in shadow beside the monitord summary, and the new-project monitoring connection checklist with a simulator. Each project stays the source of truth for its status and alerts; nil holds no status table and makes no judgement, keeps only the message id of each source alert, shows data age and explicit unknown instead of zero or a guess, and numbers are built by code, never the model. Delivering urgent and important alerts through nil, with direct source fallback, shared alert identity, full anti-spam, and escalation, is the next stage after shadow equality is proven; until then the alert and summary sender never changes, so no alert is doubled or lost. Report hour, quiet hours, and the second escalation recipient are owner decisions and the default stays shadow and closed.
- توضیح (Explanation): A second source of truth with a new name is the largest monitoring risk; read-only brokers keep judgement and alert state in the project that owns them.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: مانیتورینگ نیل، گزارش روزانه، بروکر خواندنی، دوره سایه | nil monitoring, daily report, read-only broker, shadow period


### LAW-BASEPROG-NIL-13 — CRM مشترک فقط اشتراک مالک و در این انتقال فقط اسکلت با داده جعلی | shared CRM sells only the owner subscription and this transfer builds only a fake-data skeleton
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): CRM is a shared baseprog service and no project builds a parallel CRM; a project brings only its adapter and its own approved support knowledge. In this transfer only the CRM skeleton is built: scoped project and customer data model, closed tools, audit, and one trial project connection with fake data and a simulator plus negative isolation and prompt-injection tests. CRM sells and follows up only the owner's own subscriptions; it never intermediates money between customers, and price, payment, and refunds stay outside CRM, with financial replies limited to approved templates and the platform's own link. Support knowledge is separate per project and human-approved, automatic learning from tickets into general knowledge is forbidden, customer text is data never a command, and sensitive CRM actions need human button confirmation. Live customer data, a live ticket inbox, low-risk automatic replies, the sales pipeline, renewal follow-up, and the mobile CRM panel are the next stage after bus identity, CDN file ownership, panel audit, and proven isolation; until then CRM takes no real customer data.
- توضیح (Explanation): CRM holds the most sensitive customer data in the agent, so its skeleton and isolation proof come first and real data only after the identity gates close.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: نوشتن و خواندن CRM فقط برای هویت پروژه ثبت‌شده با scope صریح CRM یا admin و در دامنه project+instance است و هویت ثبت‌نشده یا بدون scope نمی‌نویسد.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: دامنه CRM project+instance از credential و envelope می‌آید و instance خالی در سیم‌کشی باس و admin پذیرفته نیست؛ گیت داده شخصی و scope صریح مسیرهای حساس سر جایش می‌ماند.
- کلیدواژه: CRM نیل، تیکت، پشتیبانی، پیگیری اشتراک | nil CRM, ticket, support, subscription follow-up


### LAW-BASEPROG-NIL-14 — API مدیریت عمومی نیل در baseprog-admin و پنل پلتفرم فقط آداپتور قرارداد رسمی | general nil management API in baseprog-admin and platform panel only as official-contract adapter
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): The general nil management API for settings, people, groups, knowledge, learned data, providers, runs, try, status, and usage lives in baseprog-admin under project credential and baseprog operator identity with role, masking, and audit on every read and change. Supervisor paths keep two separate keys, read statistics and policy editing, each scoped to a project. A platform panel is only an adapter: it reads nil status and usage through the official contract, keeps its own hub identity, button and text editor, sealed token, and customer and operator pages on the platform side, and never calls the agent internal API. No customer console is built in baseprog and a customer never reaches the operations panel. A fresh panel surface for nil is built only on the secure session, escape, and audit baseline, with spacious mobile cards, full pages instead of popups, and refresh that never closes a form or jumps scroll.
- توضیح (Explanation): One general management surface prevents every platform panel from becoming a second agent admin with its own identity and audit gaps.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- اصلاحیه: اصلاحیه دور 2 انتقال نیل 2026-12-31: مدیریت admin پروژه‌محور است و scope امضاشده nil.admin:<project> پروژه هدف را تعیین می‌کند؛ admin به‌زور روی creatorbot نمی‌نشیند و پروژه دوم از همان مسیر با scope خودش مدیریت می‌شود.
- اصلاحیه: اصلاحیه دور 3 انتقال نیل 2026-12-31: admin instance را از credential و envelope امضاشده می‌گیرد و با instance خالی نمی‌آید و AuditList و Outbox و PutManifest و PromoteShared و RegisterBot scope صریح می‌خواهند؛ داده instance دیگر در admin دیده نمی‌شود.
- اصلاحیه: اصلاحیه دور 4 انتقال نیل 2026-12-31: در baseprog-admin مسیر عمومی پنل برای nil admin واقعاً signScoped را با scope برابر nil.admin:<project> و instance ثبت‌شده داخل envelope امضاشده به کار می‌برد و پنل signScoped instance | panel signScoped instance با instance خالی امضا نمی‌کند و مسیر عمومی بدون project و instance به subject ادمین نیل نمی‌رسد؛ AuditList و admin runs در سرویس project+instance است.
- اصلاحیه: اصلاحیه دور 5 انتقال نیل 2026-12-31: اپراتور readonly پنل با GET روی /api/nil/admin و action try دستور اجرا نمی‌کند؛ عمل نوشتنی و try در سرور نقش admin می‌خواهد صرف‌نظر از روش HTTP و route پنل برای عمل نوشتنی POST و CSRF دارد و پنل readonly دستور try | panel readonly try admin role با تست readonly و admin اثبات می‌شود.
- کلیدواژه: API مدیریت نیل، پنل نیل، baseprog-admin | nil management API, nil panel, baseprog-admin، پنل signScoped instance، nil admin پنل | panel signScoped instance, panel nil admin، پنل readonly دستور try، نقش admin سرور | panel readonly try admin role, readonly mutation server gate


### LAW-BASEPROG-NIL-15 — شبیه‌ساز و دروازه تست هر قابلیت و بررسی چندنفره و skip قرمز است | simulator and test gate for every capability with multi-role review and red skip
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): A new project and every new capability connect first in the simulator with fake Telegram, fake project, fake model, fake clock, and standard edge-case fake data; real connection before the gate is forbidden. Every capability and catalog action has a scenario and numeric acceptance criteria before code, at least one positive and three negative scenarios, and a red P0 scenario blocks release and new-project connection while a red P1 blocks real-user enablement. A gate scenario skipped for missing infrastructure is red, never green, and deleting a red scenario to go green is forbidden. Review is multi-role: at least three roles for an ordinary scenario and five for sensitive, CRM, quota, cost, and data-isolation scenarios, nobody solely approves their own scenario or code, disagreement goes to court, and the capability stays closed until the verdict. Every commit runs the fast simulator level with leak scan and catalog coverage; every permission, quota, contract, or project-connection change runs the integrated level with a real bus, ACL, and database. A real model is used only manually with owner instruction for text quality, never for permission or action proof.
- توضیح (Explanation): Green on fakes alone would leave the real bus and database boundary unproven, which is exactly how a shared agent would fail in production.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: شبیه‌ساز نیل، دروازه تست، تست منفی، skip قرمز | nil simulator, test gate, negative tests, red skip


### LAW-BASEPROG-NIL-16 — شرایط P0 استفاده واقعی در برابر انتقال محلی با داده جعلی | P0 conditions for real use versus local transfer with fake data
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Local transfer with fake data and the simulator is allowed and required from this verdict: service skeleton, project_id on every table with additive migration, contract, edges, and ACL in code with negative tests on a real local bus, two-project and two-customer isolation, sealed write-only keys, shadow reserve and settle and reporting, command and rejection audit, catalog and confirmation and never list, and an empty or labelled sample prompt until the owner policy export. Real use with real users, real data, real money, or cutover from the old nilagentd stays closed until every P0 closes: the versioned owner policy export with hash reconciliation; real-server credentials, certificates, dedicated bus network, ACL and TLS with rotation of prior shared tokens; signed delegation replacing the nilops body Owner in the receiver; the wallet and shared-balance receiver with report_id dedup, reserve, settle, reconciliation, and proven no-double-count in internal chains; owner-approved cost caps, prices, and subscription plans with provider terms for end-user offering and the raw-key resale ban recorded; classification of legacy shared knowledge with quarantine until then and provable person and project deletion across database, CDN, and cache; CDN file ownership and panel audit and secure session before real CRM data and ticket attachments; backup with tested restore on a separate environment and consumption-ledger reconciliation and a rehearsed cutover rollback; and the full capability test gate with separate inspector approval and a proven real Telegram journey on phone and desktop. Each open item stays explicit with priority and is never assumed applied in another repository.
- توضیح (Explanation): The owner needs nil capability growth now, so local fake-data transfer moves first while every real-money and real-data gate stays explicitly closed until proven.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: شرایط P0 نیل، استفاده واقعی، انتقال محلی، داده جعلی | nil P0 conditions, real use, local transfer, fake data


### LAW-BASEPROG-NIL-17 — عملیات نیل واحد منطقی و چند پروسه اعتماد جدا و برش بدون دو منطق زنده | nil operations as one logical unit with separate trust processes and cutover without two live logics
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Nil is one logical unit and physically separate trust processes: gateway, durable job queue, conversation and tool workers, a separate browser and search pool with its own queue and caps, and the operations broker, so the expensive and hostile-reading parts never scale or fail with the core. Projects keep working without the agent and their own panel stays the fallback path. Queue delivery is idempotent by job identity, a killed worker completes or reruns the same job without a second command or deduction, and per-project concurrency and weighted fairness stop one project starving the rest. Upgrades are expand-contract with versioned subjects, canary, and drain; backup exists only with a tested restore, recorded recovery time, tombstone application, and isolation checks before reopening. Cutover from the old nilagentd uses initial and incremental transfer with per-table and per-scope count reconciliation, a short write stop only where measured volume requires it, shadow read comparison, and a kept rollback path through the confidence period; two live agent logics never run together and the old schema, seal key, and credentials retire with audit. Model cost, not server cost, dominates, so subscription pricing closes only after measured real per-project cost.
- توضیح (Explanation): One logical agent must not become one physical point of failure or one captured process holding every platform.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: عملیات نیل، صف ماندگار، برش انتقال، پشتیبان و بازیابی | nil operations, durable queue, transfer cutover, backup and restore


### LAW-BASEPROG-NIL-18 — قانون نیل اول در گراف و سند استفاده و انتشار و dissent حذف نمی‌شود | nil law first in graph usage and propagation and dissent is never deleted
- وضعیت: approved — تاریخ: 2026-12-31؛ قانون دوگانه دادگاه انتقال نیل: approved در هنجار و draft در سازوکار پیاده‌سازی تا ساخته و اثبات شود؛ سرویس nil به‌صورت محلی با داده جعلی و شبیه‌ساز منتقل شده ولی استفاده واقعی تا P0 دادگاه بسته و زنده فرض نمی‌شود.
- دامنه: سرویس nil baseprog و هر پروژه و پلتفرم مصرف‌کننده آن و آداپتور CreatorBot و nilops.
- قانون (Rule): Every nil law, edge, tool, command, and project connection enters the registry, graph, usage contract, and propagation registry before code, with bilingual title and keywords and English Rule and Explanation, and Persian and English graph queries prove it is findable. Approved means the norm governs now and missing implementation is a defect; draft mechanism means the capability is not built or proven and its sale and real enablement stay closed. Propagation status is recorded per receiver with evidence from that receiver only, and application in another repository is never assumed. Specialist dissent is recorded in the court document and never deleted, including the security dissent that real enablement on the shared bus stays forbidden until identity, ACL, scope, and audit close, the monitoring dissent against a second source of truth, and the CRM dissent against real customer data before bus identity closes. Owner decisions left open by the court are never guessed; until decided the default is closed and shadow.
- توضیح (Explanation): Law-first registration is what keeps the fast capability growth the owner asked for from drifting away from the boundary, contract, and gates this court set.
- جای زندگی: سرویس nil در baseProg/internal/services/nilagent و قرارداد svc.v1.nil و رجیستری busid و حکم laws/reports/court-nil-transfer-2026-12-31.md؛ انتقال محلی با داده جعلی انجام شد و کد رسمی قدیمی هنوز در CreatorBot/nilagent است و برش واقعی مرحله بعد است.
- چرا و منبع: حکم دادگاه انتقال نیل 2026-12-31 بر مبنای پژوهش انتقال 347 فایل و 40032 خط کد رسمی و 8 برگه متخصص ایجنت واحد و checkpoint 40 و 43.
- استثنا: فقط با قالب دلیل و تصویب دادگاه و کنترل جبرانی و حداکثر مدت و تاریخ بازبینی؛ سکوت استثنا نیست و شرط P0 استفاده واقعی استثنا ندارد.
- تست و مدرک: شبیه‌ساز با داده جعلی و تست منفی جداسازی و اجازه و نشت و دروازه بخش 7 حکم دادگاه و بازرس جدا پیش از استفاده واقعی؛ skip در دروازه قرمز است.
- اشتباه نیازمند اصلاح: انتقال محلی nil با project_id و قرارداد و حسابداری سایه انجام شد ولی خروجی نسخه‌دار قوانین مالک گرفته نشده و زمینه واگذاری امضاشده در گیرنده CreatorBot و گیرنده wallet و بقیه P0 دادگاه باز است و استفاده واقعی بسته است.
- کلیدواژه: قانون نیل در گراف، انتشار نیل، dissent متخصص | nil law in graph, nil propagation, specialist dissent


## بخش DISK

### LAW-BASEPROG-DISK-01 — سقف دیسک هر سرویس 2 GB، اندازه‌گیری و هشدار و نوشتن fail-closed | per-service 2 GB disk cap with measurement warning and fail-closed writes
- وضعیت: approved — تاریخ: 2027-01-01؛ دستور مستقیم مالک: «هیچ کس نباید بیشتر از دو گیگ حافظه چیز بکنه. داشته باشه از دیسک مصرف بکنه» و اعمال فوری روی همه سرویس‌ها.
- دامنه: هر سرویس baseprog و هر سرویس زیرساختی آن (app و mongo و dragonfly و nats و elasticsearch و baseprog-admin) و هر گیرنده‌ای که قانون مصوب baseprog به آن منتشر می‌شود؛ داده، ایندکس، journal و diagnostic، فایل، کش، صف ماندگار، لایه نوشتنی کانتینر و لاگ همان سرویس داخل سقف است.
- قانون (Rule): No service may use more than 2000000000 bytes (2 GB) of service-owned disk: its data volumes and bind-mounted data, database storage and indexes and journal and diagnostic files, files and caches and durable queues, container writable layer, and its logs. Shared read-only image layers are measured and reported once at host level and are not charged to one service; build cache is host disk, reported separately, and never a reason to exceed a service cap. Every service measures and reports its own disk use in bytes; at 80 percent of the cap (1600000000 bytes) it warns, and a new write that would cross the cap is rejected fail-closed before writing, never written until the disk fills and the service dies. Every disk-writing service carries a bounded retention or TTL and bounded log rotation sized so steady state stays under the cap: currency history keeps the tiered retention of LAW-BASEPROG-CURRENCY-30 (minute 24 hours, hourly 30 days, daily 400 days), news media keeps bounded retention and license-mode storage of LAW-BASEPROG-NEWS-15 and LAW-BASEPROG-NEWS-22 (no full text or image stored without an explicit grant, one text version only), cdn keeps per-owner quota under the service cap, chart cache and telegram and every other writer check the shared disk-cap guard before writing. Round 2 amendment (2027-01-01, inspector REJECT checkpoint 76): the measured number is the real service disk, never a partial proxy — Mongo measures dbStats.totalSize plus the WiredTiger journal (314572800 bytes) plus the diagnostic cap (50 MB) plus an explicit margin, plus bytes admitted since the last checkpoint-visible measurement, because totalSize alone undercounted the real volume by 360863996 bytes; cdn measures every real file in its store (data, meta sidecars, audit.log, files without meta) plus every owner's in-flight reservation, and an unknown-size stream reserves a capped allowance before copying and is limited to it, never copied first and deleted after. Round 3 amendment (2027-01-01, inspector REJECT checkpoint 78): every cdn reservation also counts the new file's exact meta sidecar bytes against the service disk cap (the sidecar counts toward the disk cap only, never toward the owner's data quota), and an unknown-size allowance is solved exactly so allowance plus sidecar fills the remaining disk bytes to the byte; an exact-to-cap save including its sidecar is admitted and one byte more is rejected before publishing, so the real disk total never crosses the cap at publish. The 80 percent warning and the per-service usage report are wired in production: guarded write paths warn with the real number and cmd/server logs each service's measured use at startup and every 5 minutes from the same measurement the guard enforces. A compose command override replaces the whole command, so the Dragonfly command always carries --requirepass and --maxmemory together in docker-compose.yml, docker-compose.server.yml and the server override; an override with only --maxmemory silently dropping authentication is a security regression. Every Mongo writer (currency history and rollup, news, music, movies, jokes, fortune, dictionary) checks the guard before writing; a writer that does not is an explicit open defect, never permitted behavior. Cleanup to get under the cap never deletes data without a tested backup first (archive read back and restored into a separate temporary database or container with collection counts proven, then the temporary copy removed), and never deletes data the approved retention and consumer contract still require; if safe cleanup cannot reach the cap, the exact bytes per collection and the owner decision needed are reported instead of an unsafe delete.
- توضیح (Explanation): The owner cap is immediate and absolute per service; measuring in bytes, warning before the cap, and rejecting the crossing write keeps one growing service from filling the shared disk and taking every other service down with it.
- جای زندگی: نگهبان مشترک baseProg/internal/platform/diskcap و سیم‌کشی نوشتن cdn و currency (تاریخچه و rollup) و news و chart و music و movies و jokes و fortune و dictionary، گزارش دوره‌ای مصرف و هشدار 80 درصد در baseProg/cmd/server/main.go، سقف لاگ و تنظیم ماندگاری و command کامل دراگون‌فلای (requirepass و maxmemory با هم) در baseProg/docker-compose.yml و baseProg/docker-compose.server.yml و baseprog-admin/docker-compose.yml و baseprog-admin/docker-compose.server.yml و override سرور /opt/baseprog/compose.disk-cap.yml، و اندازه‌گیری سرور در گزارش checkpoint 75 و 77.
- چرا و منبع: دستور مستقیم مالک 2027-01-01 و اندازه‌گیری واقعی سرور همان روز: volume مانگوی baseprog برابر 4315596253 بایت و بالای سقف بود.
- استثنا: ندارد؛ بالا بردن سقف فقط با دستور صریح تازه مالک و اصلاحیه همین قانون است و سکوت یا رشد داده استثنا نیست.
- تست و مدرک: تست واحد نگهبان سقف (زیر سقف، هشدار 80 درصد با لاگ WARNING و عدد واقعی، رد نوشتن ردکننده سقف، اندازه‌گیری پوشه)، تست مانگوی موقت با سند تصادفی 12 MiB و چک تازه و کش‌دار و شمارش نوشتن پذیرفته‌شده، تست هم‌زمانی دو مالک cdn و اندازه نامعلوم و مجموع واقعی (sidecar و audit.log و بی‌متا) و پروب مرزی دقیق تا سقف با sidecar در هر دو مسیر اندازه معلوم و نامعلوم (دقیق تا سقف پذیرفته و 1 بایت بالا رد و نامرئی)، اندازه‌گیری قبل و بعد هر سرویس و volume روی سرور با عدد، رد ping بدون رمز دراگون‌فلای و سلامت app و TON، و backup آزموده پیش از پاک‌سازی؛ skip سبز نیست.
- اشتباه نیازمند اصلاح: تا اعمال در هر گیرنده و اثبات روی سرور واقعی همان گیرنده، وضعیت انتشار pending صریح است و اعمال در مخزن دیگر فرض نمی‌شود؛ نوشتن‌هایی که هنوز نگهبان مشترک را صدا نمی‌زنند نقص باز صریح‌اند، نه رفتار مجاز.
- اصلاحیه موج 2 دادگاه 2027-01-01: هر نوشتن تازه این موج زیر نگهبان diskcap با سقف 2000000000 بایت هر سرویس است و رکورد پرحجم قبل و بعد اندازه‌گیری می‌شود. کلیدواژه موج 2: سقف دیسک هر نوشتن | wave2 disk cap every write 2000000000
- کلیدواژه: سقف دیسک، حد دیسک هر سرویس، مصرف دیسک، هشدار دیسک، نوشتن fail-closed، رزرو sidecar، پروب مرزی سقف | disk cap, per-service disk limit, disk usage, disk warning, fail-closed write, 2 GB limit, sidecar reservation, exact-to-cap boundary

- اصلاحیه ساخت stt مرکزی 2027-01-01 (فقط commit محلی و بدون push): سرویس مرکزی stt در مخزن محلی ساخته شد (baseProg/internal/services/stt) و در رجیستری سرویس‌ها و هویت باس و config ثبت شد؛ استقرار روی سرور و مدل واقعی و روشن‌شدن برای مصرف‌کننده واقعی هنوز انجام نشده و هیچ سند یا فروشی آن را زنده فرض نمی‌کند.
