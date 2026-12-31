# سند رسمی قرارداد استفاده از baseprog

- کلیدواژه: قوانین استفاده | usage contract

این سند مرجع رسمی استفاده از baseprog است (LAW-BASEPROG-USE-02). هر سرویس یا پروژه فقط طبق قوانین مصوب از baseprog استفاده می‌کند و مسیر مجاز هر مصرف‌کننده در همین سند نام برده می‌شود؛ مسیری که در این سند نیست مجاز نیست. متن حاکم هر قانون در laws/LAWS.md است و این سند آن را کپی نمی‌کند، به شناسه‌اش ارجاع می‌دهد (LAW-BASEPROG-USE-08). وضعیت اعمال هر گیرنده در laws/PROPAGATION.md مرجع است.

## ترتیب خواندن مصرف‌کننده تازه

1. همین سند laws/USAGE.md
2. قوانین همان نسخه در laws/LAWS.md (بخش نسخه 1 در همین سند)
3. laws/PROPAGATION.md و وضعیت اعمال خودش
4. قرارداد endpoint همان سرویس و تست قرارداد

پیش از این ترتیب، اتصال تازه مجاز نیست (LAW-BASEPROG-USE-09).

## مسیر مجاز هر مصرف‌کننده

| مصرف‌کننده | مسیر مجاز | هویت و ACL |
|---|---|---|
| پروژه داخلی مالک | NATS request-reply روی `svc.v1.<service>.<endpoint>` و رویدادهای ثبت‌شده در این سند | credential جدا برای هر پروژه و ACL سمت سرور فقط روی سطح canonical همین سند؛ اتصال بی‌هویت روی باس تولید ممنوع است (LAW-BASEPROG-INTERNAL-03) |
| سرویس پلتفرم CreatorBot | NATS روی `svc.v1.<service>.<endpoint>` برای نیاز مشترک، و گزارش ترافیک و موجودی مشترک از قرارداد خودش | credential خودش و scope صریح؛ هویت پروژه و instance از credential می‌آید، نه از بدنه (LAW-BASEPROG-USE-04 و LAW-BASEPROG-TRAFFIC-04) |
| مشتری با کلید API | فقط HTTP روی `/v1/<service>/<endpoint>` با هدر `X-API-Key` | کلید فقط در هدر، خام آن هرگز ذخیره و فهرست و لاگ نمی‌شود و فقط هش آن می‌ماند (LAW-BASEPROG-USE-06)؛ تا scope و سهمیه جدا ساخته نشود فروش و واگذاری بیرونی بسته است (LAW-BASEPROG-USE-05) |

subjectهای `internal.*` و `admin.*` و endpointهای داخلی برای هیچ مصرف‌کننده‌ای باز نیستند: نه روی HTTP route می‌گیرند و نه روی باس با credential مصرف‌کننده قابل publish و subscribe و request هستند (LAW-BASEPROG-INTERNAL-02 و LAW-BASEPROG-CORE-02). رسیدن به باس اجازه نیست؛ هر هویت فقط subjectهای نقشه و سند را دارد و پیش‌فرض همه‌جا بسته است (LAW-BASEPROG-INTERNAL-04). پنل baseprog-admin مصرف‌کننده نیست و سطح admin فقط هویت عملیاتی ادمین را می‌پذیرد.

## قرارداد درخواست و پاسخ و خطا و نسخه

- نسخه قرارداد این چرخه نسخه 1 است و مصرف‌کننده نسخه‌اش را صریح اعلام می‌کند؛ تغییر ناسازگار بدون نسخه تازه و انتشار قانون انجام نمی‌شود (LAW-BASEPROG-USE-03 و LAW-BASEPROG-USE-11). تغییر قرارداد فقط با قانون و نسخه تازه است و متن نسخه قبلی بازنویسی یا پاک نمی‌شود.
- درخواست بدنه JSON خام یا query تخت است و پاسخ JSON بدون envelope برمی‌گردد؛ همان handler هر دو transport را سرو می‌کند (LAW-BASEPROG-CORE-01).
- خطا با قرارداد sentinel نگاشت می‌شود (LAW-BASEPROG-CORE-03): روی HTTP کدهای 400 و 401 و 404 و 429 و 500 و روی NATS کد رشته‌ای هم‌معنا؛ متن خام خطای داخلی و نام منبع و کلید خام به مصرف‌کننده نمی‌رسد (LAW-BASEPROG-CURRENCY-02 و LAW-BASEPROG-INTERNAL-07).
- خطای منبع بیرونی عدد ساختگی نمی‌سازد: داده نیست، ورودی خراب، سهمیه نیست، مقصد در دسترس نیست و timeout از هم قابل تشخیص‌اند و مصرف‌کننده خطا را با صفر یا آخرین مقدار خودش پر نمی‌کند.
- هر عمل سهمیه‌بر یا اثرگذار شناسه idempotency دارد و retry فقط برای عمل بی‌اثر جانبی یا با همان شناسه مجاز است.

## احراز هویت و scope و سهمیه

- هویت مصرف‌کننده فقط از credential خودش می‌آید، نه از بدنه یا query؛ هر فیلد هویتی در بدنه یا نادیده گرفته می‌شود یا درخواست رد می‌شود و اعتماد به بدنه جعل هویت است (LAW-BASEPROG-USE-04).
- scope و سهمیه هر مصرف‌کننده جدا و صریح و پیش‌فرض بسته است؛ plan فعلی (free برابر 30 و pro برابر 600 درخواست در دقیقه) فقط سقف نرخ درخواست است، نه scope و نه موجودی ترافیک (LAW-BASEPROG-USE-05 و LAW-BASEPROG-TRAFFIC-10). plan ناشناخته باید رد شود، نه سهمیه نامحدود بگیرد.
- ساخت و لغو کلید حسابرسی‌پذیر است و کلید یک مصرف‌کننده هویت مصرف‌کننده دیگر نمی‌شود (LAW-BASEPROG-USE-06).

## خطا و تازگی و نرخ TON

- در مسیر پولی، نرخ TON از نماد gram با واحد صریح IRT خوانده می‌شود و اگر سن نرخ مؤثر بیش از 5 دقیقه باشد، یا نرخ نباشد، یا واحد و تازگی معلوم نباشد، مسیر fail-closed متوقف می‌شود (LAW-BASEPROG-USE-07).
- جایگزین حدسی، نرخ قبلی مصرف‌کننده و عدد ثابت ممنوع است؛ مصرف‌کننده هنگام مصرف مستقیم می‌خواند و فقط به رویداد تکیه نمی‌کند. خواندن عمومی گیت تازگی ندارد ولی داده کهنه فقط با برچسب سن صریح برمی‌گردد (LAW-BASEPROG-CURRENCY-25 و LAW-BASEPROG-INTERNAL-07).
- واحد خروجی همیشه از فیلد currency پاسخ خوانده و در درخواست صریح گفته می‌شود؛ وجود زنده gram تا اثبات کاتالوگ زنده draft است (LAW-BASEPROG-CURRENCY-26)؛ سن واقعی و گیت تازگی با LAW-BASEPROG-CURRENCY-31 ساخته شده است: درخواست مسیر پولی `max_age_seconds` برابر 300 می‌فرستد و پاسخ `age_seconds` و `stale` و `effective_updated_at` دارد.

## ممنوعیت دور زدن

دور زدن ممنوع است (LAW-BASEPROG-USE-01 و LAW-BASEPROG-USE-08): اتصال مستقیم مصرف‌کننده به Redis و Mongo و منبع بیرونی برای همان نیاز، خواندن کلید خام و منبع داخلی، ساخت نسخه تکراری یا سیم‌کشی موازی همان قابلیت در پروژه مصرف‌کننده و کپی کردن متن قانون یا منطق baseprog در کد مصرف‌کننده ممنوع است. مصرف‌کننده به قانون ارجاع می‌دهد، آن را کپی نمی‌کند. تکرار موجود نقص است، نه استثنا.

## اکانت و اجاره تلگرامی

- بخش اکانت‌های تلگرامی داخل baseprog است و مصرف‌کننده فقط نتیجه مجاز از قرارداد رسمی می‌گیرد؛ خود اکانت و credential و session به مصرف‌کننده داده نمی‌شود و هرگز متن ساده ذخیره یا جابه‌جا نمی‌شود (LAW-BASEPROG-TELEGRAM-09 و LAW-BASEPROG-TELEGRAM-10). نوتیفایر قیمت telegram با بخش اکانت قاطی نمی‌شود.
- اجاره اختصاصی کامل یعنی یک اکانت فقط برای یک سرویس، مثل آنتی‌اسپم، تا وقتی مالک یا همان سرویس آزادش کند و در این مدت هیچ گیرنده دیگری ندارد (LAW-BASEPROG-TELEGRAM-11). اجاره مدت‌دار شروع و پایان صریح دارد و در پایان خودکار آزاد می‌شود (LAW-BASEPROG-TELEGRAM-12).
- واگذاری هم‌زمان یک اکانت به دو گیرنده ممنوع است و درخواست دوم طبق تصمیم مالک رد یا صف می‌شود (LAW-BASEPROG-TELEGRAM-13). چرخه اجاره رزرو و تحویل و تمدید پیش از انقضا و لغو و انقضا و قطع دسترسی گیرنده قبلی است (LAW-BASEPROG-TELEGRAM-14).
- تحویل امن یعنی پیش از واگذاری بعدی نشست امن‌سازی می‌شود تا گیرنده قبلی دیگر دسترسی نداشته باشد و گیرنده تازه رد قبلی را نبیند؛ هویت گیرنده از credential خودش می‌آید (LAW-BASEPROG-TELEGRAM-15) و سابقه حسابرسی هر اکانت و اجاره کامل و دست‌نخورده می‌ماند (LAW-BASEPROG-TELEGRAM-16).
- این قابلیت هنوز ساخته نشده و قانون‌های اجاره draft هستند؛ تا ساخت و اثبات امن‌سازی روی اکانت تستی، اکانت واقعی منتقل نمی‌شود و هیچ مصرف‌کننده‌ای آن را زنده فرض نمی‌کند.

## ترافیک دانلود و آپلود و گزارش مصرف

- ترافیک هر پروژه جدا، در دو سطل دانلود و آپلود و به واحد بایت اندازه‌گیری و به همان پروژه گزارش می‌شود؛ هیچ سرویسی از اندازه‌گیری بیرون نیست (LAW-BASEPROG-TRAFFIC-01). بایت شمرده‌شده payload واقعی هر leg است و سربار پروتکل شمرده نمی‌شود (LAW-BASEPROG-TRAFFIC-02).
- دانلود بیرونی و تحویل به پروژه دو leg جدا هستند و هر leg فقط یک بار شمرده می‌شود؛ leg منتهی به baseprog را فقط baseprog گزارش می‌کند و پروژه همان leg را در گزارش خودش نمی‌آورد تا دوباره‌شماری نشود (LAW-BASEPROG-TRAFFIC-03).
- نسبت دادن فقط از هویت credential است، نه ادعای بدنه (LAW-BASEPROG-TRAFFIC-04) و هویت پروژه و instance در credential و context هر دو transport و مالک فایل cdn می‌نشیند (LAW-BASEPROG-TRAFFIC-05).
- پروژه فقط مصرف خودش را می‌بیند و گزارش مصرف حق اوست (LAW-BASEPROG-TRAFFIC-08) و قرارداد خواندن مصرف و گزارش دوره‌ای در همین سند نسخه‌دار است (LAW-BASEPROG-TRAFFIC-09).
- یک مصرف، یک بار و یک جا کسر می‌شود: baseprog موجودی جدا نمی‌سازد و مصرف را با source=baseprog و report_id یکتا به CreatorBot گزارش می‌کند تا کسر فقط از موجودی مشترک حساب انجام شود (LAW-BASEPROG-TRAFFIC-10)؛ ارسال با outbox ماندگار و تأیید و تطبیق است (LAW-BASEPROG-TRAFFIC-11).
- موجودی ناکافی fail-closed است: رزرو پیش از مصرف و قطع در سقف، و تا ساخته‌شدن رزرو کسر ترافیک از حساب مشتری روشن نمی‌شود و اندازه‌گیری فقط سایه است (LAW-BASEPROG-TRAFFIC-12). قانون ترافیک جزئی از نسخه جاری همین سند و تابع انتشار است (LAW-BASEPROG-TRAFFIC-13).
- قرارداد ارسال گزارش مصرف (LAW-BASEPROG-TRAFFIC-14): هر گزارش `report_id` یکتا و `source=baseprog` و مالک از credential و legهای جدا `request` و `delivery` و `external_download` و `external_upload` با جمع جدا `download_bytes` و `upload_bytes` دارد؛ سربار پروتکل شمرده نمی‌شود. گزارش اول در outbox ماندگار baseprog ثبت و بعد با NATS روی `traffic.v1.usage.report` به CreatorBot فرستاده می‌شود؛ گیرنده برای همان `report_id` فقط یک بار کسر می‌کند و تکرار را با `duplicate` و همان نتیجه قبلی پاسخ می‌دهد. قطع ارتباط گزارش را در صف نگه می‌دارد و ارسال دوباره با همان `report_id` است. پروژه مصرف خودش را از `GET /v1/traffic/usage` با credential خودش می‌خواند و مصرف پروژه دیگر را نمی‌بیند. رزرو و تسویه و آزادسازی روی `traffic.v1.usage.reserve` و `traffic.v1.usage.settle` و `traffic.v1.usage.release` است و در حالت اجرا موجودی ناکافی fail-closed است. سمت گیرنده CreatorBot هنوز اعمال نشده و وضعیتش در laws/PROPAGATION.md pending است؛ تا آن زمان اندازه‌گیری سایه است و کسری از حساب مشتری انجام نمی‌شود.

## تبدیل صدا به متن مرکزی

- سرویس stt سرویس سیزدهم و مرکزی baseprog است و موتور پیش‌فرض فارسی آن TinyASR مدل fa است؛ ساخت موتور یا مدل جدا در مصرف‌کننده ممنوع است (LAW-BASEPROG-STT-01 و LAW-BASEPROG-STT-02). تنها مسیر مجاز قرارداد NATS با subject ‏svc.v1.stt.transcribe است (LAW-BASEPROG-STT-07).
- بایندینگ پایتون TinyASR مجوز GPL-3.0-or-later دارد و موتور و بایندینگ و مدل فقط روی سرور پلتفرم می‌نشینند و هرگز داخل کانتینر مشتری یا بسته قابل توزیع نمی‌روند (LAW-BASEPROG-STT-03).
- ویس فقط برای همان درخواست پردازش و بلافاصله پس از پایان همان درخواست حذف می‌شود و متن شنیده‌شده در لاگ و سابقه و رویداد نمی‌نشیند (LAW-BASEPROG-STT-04). سهمیه per-instance و کسر اتمیک پیش از تبدیل و fail-closed در نبود هویت یا موجودی حاکم است (LAW-BASEPROG-STT-06).
- این سرویس هنوز ساخته نشده است؛ تا ساخت و تست پذیرش و تأیید بازرس، جست‌وجوی صوتی وعده داده یا فروخته نمی‌شود (LAW-BASEPROG-STT-11 و LAW-BASEPROG-INTERNAL-10).

## ارتباط داخلی سرویس‌ها

ارتباط داخلی سرویس‌ها مجاز و لازم است ولی فقط روی نقشه یال‌های مجاز و دسترسی همه‌به‌همه ممنوع است (LAW-BASEPROG-INTERNAL-01). نقشه 10 یال دارد: رویداد قیمت currency به telegram و به chart؛ درخواست chart به currency برای نماد و تاریخچه canonical؛ ذخیره تصویر chart در cdn با مالک مشخص؛ حلقه خام داخلی currency فقط برای ایجنت‌های خودش؛ رویداد سلامت منبع فقط برای داشبورد ادمین داخلی؛ رویداد تصویر chart و رویدادهای updated سرویس‌ها فقط با انتشار خود همان سرویس و خواندن ثبت‌شده در این سند؛ یال آینده موزیک به stt روی svc.v1.stt.transcribe؛ و سطح admin فقط برای هویت عملیاتی ادمین. هر یال دیگری که در نقشه نیست ممنوع است، حتی اگر روی باس از نظر فنی ممکن باشد.

زنجیره داخلی راه دور زدن مجوز و سهمیه و ترافیک نیست و مصرف نهایی یک بار به آغازگر نسبت داده می‌شود (LAW-BASEPROG-INTERNAL-05)؛ هویت پروژه در زنجیره با زمینه واگذاری امضاشده حفظ می‌شود و credential پروژه به سرویس داخلی داده نمی‌شود (LAW-BASEPROG-INTERNAL-06). یال داخل‌پروسه‌ای هم یال است و closure مستقیم جای قرارداد و چک را نمی‌گیرد (LAW-BASEPROG-INTERNAL-08). یال تازه اول قانون و گراف، بعد کد است و نقشه و ACL و تست منفی با هم حرکت می‌کنند (LAW-BASEPROG-INTERNAL-09).

## سرویس‌های تازه دادگاه API

16 قانون LAW-BASEPROG-API-01 تا LAW-BASEPROG-API-16 همه draft هستند و هیچ‌کدام امروز مسیر مصرف مجاز ندارند: ارکستر OTP با کلید مشتری، ایمیل تراکنشی، درگاه هوش مصنوعی با سقف سخت، متن به گفتار فارسی مجاز، OCR متصل به cdn، امتیاز ریسک ثبت‌نام، جعبه‌ابزار ایرانی و تقویم، لینک و QR داخلی، تبدیل فایل و PDF و اسکرین‌شات، ورزش زنده بدون odds، API آنتی‌اسپم گروه، نقشه خودمیزبان و ایرانی با کلید مشتری و ارتقای currency و news و weather و صف ارسال telegram. ساخت هرکدام فقط در نوبت صف ساخت و پس از شرط شروع خودش و با قرارداد نسخه‌دار همین سند شروع می‌شود؛ مدل درآمد فقط اشتراک محصول خود baseprog است و واسطه‌گری پول و فروش کلید و اعتبار و پاس‌تروی خام رد است.

صف ساخت نهایی: 1 بازنویسی ذخیره currency و گیت تازگی gram، 2 رفتن chart داخل currency، 3 اجازه و مالکیت cdn، 4 stt مرکزی TinyASR، 5 موج 1 داخلی API، 6 OTP و ایمیل و هوش مصنوعی، 7 تبدیل فایل و OCR، 8 متن به گفتار، 9 ورزش و آنتی‌اسپم و نقشه.

## قانون انتشار و وظیفه مصرف‌کننده

هر قانون مصوب baseprog به همه پروژه‌های استفاده‌کننده داده و در آن‌ها اعمال می‌شود (LAW-BASEPROG-USE-10). وظیفه مصرف‌کننده این است: قانون تازه را در پروژه خودش اعمال کند، وضعیتش را در laws/PROPAGATION.md به applied یا pending یا blocked با دلیل برساند و تا اعمال، رفتار ناسازگار تازه نسازد. قانون بدون وضعیت گیرنده کامل نیست. قوانین هر نسخه جدا نگه داشته می‌شوند و نسخه تازه متن نسخه قبلی را بازنویسی یا پاک نمی‌کند (LAW-BASEPROG-USE-11)؛ تاریخچه نسخه‌ها در همین سند می‌ماند و پاک نمی‌شود.

## نسخه 1

- کلیدواژه: قوانین نسخه 1 | version 1 laws

نسخه 1 نخستین نسخه قرارداد استفاده baseprog است و از 2026-12-31 حاکم است. قوانین مصوب این نسخه 253 قانون approved و قوانین draft آن 39 قانون است؛ جمع رجیستری نسخه 1 برابر 292 قانون در laws/LAWS.md است. قانون draft هنجار یا طراحی تصویب‌شده‌ای است که قابلیتش هنوز ساخته یا اثبات نشده و فروش و عرضه آن تا ساخت و حکم تازه بسته است.

تغییرات نسبت به نسخه قبل: نسخه قبلی وجود ندارد و همه قوانین این نسخه تازه‌اند؛ هیچ متنی از نسخه‌ای پیشین بازنویسی نشده است.

اصلاحیه نسخه 1 در چرخه ساخت محلی 2026-12-31 (سرویس 1 currency، فقط commit محلی و بدون push): دو قانون LAW-BASEPROG-CURRENCY-30 (ذخیره قیمت بهینه: کندل دقیقه‌ای و پلکان نگهداری و ایندکس و TTL) و LAW-BASEPROG-CURRENCY-31 (سن واقعی نرخ و گیت تازگی مسیر پولی با `max_age_seconds`) به همین نسخه اضافه شد و قانون‌های 14 و 16 و 17 و 19 و 25 و 26 اصلاحیه گرفتند؛ جمع رجیستری 289 قانون شد (247 approved و 42 draft). قرارداد مصرف‌کننده سازگار ماند: فیلدهای پاسخ `age_seconds` و `stale` و `effective_updated_at` و پارامتر درخواست `max_age_seconds` افزودنی‌اند و معنای `updated_at` به زمان منبع مشارکت‌کننده اصلاح شد؛ تنها کاهش وضوح، تاریخچه زیر دقیقه‌ای است که دیگر قول داده نمی‌شود و کندل و OHLC قرارداد قبلی سر جایش است. مصرف‌کننده مسیر پولی باید `max_age_seconds` برابر 300 بفرستد و خطای آن را fail-closed بگیرد؛ تا اعمال در گیرنده، وضعیتش در laws/PROPAGATION.md pending می‌ماند. اصلاحیه همان چرخه پس از حکم REJECT بازرس: نشان لایه منبع rollup روی نوشتن اول ثبت می‌شود تا اجرای دوباره بعد از کرش count را دوباره نشمارد (قانون 19 و 30)، تغییر متادیتا در قیمت ثابت استثنای صریح بازنویسی JSON است، و `max_age_seconds` سرریزکننده و سن نامعلوم یا نشان دریافت آینده نرخ تبدیل یا منبع، سن مؤثر را نامعلوم و مسیر پولی را fail-closed می‌کند (قانون 31)؛ قرارداد مصرف‌کننده عوض نشده است.

اصلاحیه نسخه 1 در چرخه مهاجرت کلید 2026-12-31 (فقط commit محلی و بدون push): LAW-BASEPROG-AUTH-06 (مهاجرت کلید قدیمی به رکورد نسخه 2 Redis با هش و مالک و scope و سهمیه، کارکرد قدیمی تا مهلت مشخص و بستن مسیر قدیمی با پرچم ماندگار و رد fallback ثابت پس از آن) و LAW-BASEPROG-AUTH-07 (لغو فوری کلید در HTTP و NATS و داخلی و چرخش) اضافه شد و AUTH-02 و QUOTA-02 و ADMIN-09 و ADMIN-14 از draft یا متن قدیمی به approved اصلاح شدند؛ جمع رجیستری 291 قانون شد (252 approved و 39 draft). قرارداد مصرف‌کننده: کلید تازه scope صریح `service` یا `service/endpoint` و plan فقط free یا pro دارد و plan ناشناخته رد است؛ روی NATS عمومی همان کلید در هدر `X-API-Key` لازم است و endpoint داخلی فقط توکن داخلی می‌خواهد؛ پاسخ admin هرگز مقدار کامل کلید را ندارد و نمایش فقط ماسک‌شده با مالک و scope و سهمیه و ساخت و آخرین استفاده و وضعیت است. گیرنده‌ای که هنوز کلید قدیمی یا فراخوانی NATS بدون هدر دارد تا مهاجرت و اعمال هدر در مخزن خودش pending است و اعمال در مخزن دیگر فرض نمی‌شود.

اصلاحیه همان چرخه پس از حکم REJECT بازرس (checkpoint 13، فقط commit محلی و بدون push): سهمیه plan با یک شمارنده مشترک در هر 3 مسیر HTTP و NATS عمومی و آپلود cdn اعمال می‌شود و عوض‌کردن transport سقف free برابر 30 یا pro برابر 600 در دقیقه را دور نمی‌زند (QUOTA-01 و QUOTA-02)؛ پس از بستن مسیر قدیمی هیچ رکورد قدیمی، داخل یا بیرون ایندکس یا نوشته‌شده پس از بستن، کار نمی‌کند و مهاجرت با همان مقدار قدیمی رد است (AUTH-06)؛ نوشتن نماد و هر نوشتن داخلی بدون هویت اپراتور و audit ماندگار پیش و پس انجام نمی‌شود و خواندن config هم audit پیش و پس دارد و شکست audit پس از عمل موفقیت گزارش نمی‌شود (ADMIN-14). قرارداد مصرف‌کننده فقط سخت‌گیرانه‌تر شده است (429 سهمیه روی NATS و آپلود cdn هم برمی‌گردد) و وضعیت گیرنده‌ها در laws/PROPAGATION.md همان pending قبلی می‌ماند؛ ACL سمت سرور NATS کار باز P0 و بسته‌نشده است.

اصلاحیه نسخه 1 در چرخه ارسال گزارش مصرف 2026-12-31 (فقط commit محلی و بدون push): LAW-BASEPROG-TRAFFIC-14 (قرارداد ارسال گزارش مصرف دانلود و آپلود با report_id یکتا و outbox ماندگار و ارسال دوباره با همان شناسه و خواندن مصرف خود و رزرو fail-closed) اضافه شد و جمع رجیستری 292 قانون شد (253 approved و 39 draft). سمت baseprog ساخته و تست شد: بایت payload واقعی در HTTP و NATS و آپلود و سرو CDN و فچ بیرونی شمرده می‌شود، دانلود بیرونی و تحویل leg جدا هستند و کش hit فقط تحویل دارد. قرارداد گیرنده CreatorBot (کسر یک‌باره با report_id و رزرو و تسویه) در همین سند ثبت است ولی در مخزن CreatorBot اعمال‌شده فرض نمی‌شود و در laws/PROPAGATION.md pending می‌ماند؛ تا اعمال گیرنده، اندازه‌گیری سایه و کسر از حساب مشتری خاموش است.

وضعیت اعمال پروژه‌ها در این نسخه در laws/PROPAGATION.md مرجع است و این سند آن را تکرار نمی‌کند؛ هر گیرنده آنجا وضعیت applied یا pending یا blocked با دلیل و کار باز خودش را دارد.

شناسه قوانین نسخه 1 به تفکیک بخش:

- بخش CORE (5 قانون): LAW-BASEPROG-CORE-01 (approved), LAW-BASEPROG-CORE-02 (approved), LAW-BASEPROG-CORE-03 (approved), LAW-BASEPROG-CORE-04 (approved), LAW-BASEPROG-CORE-07 (approved)
- بخش AGENT (3 قانون): LAW-BASEPROG-AGENT-01 (approved), LAW-BASEPROG-AGENT-02 (approved), LAW-BASEPROG-AGENT-03 (approved)
- بخش HTTP (4 قانون): LAW-BASEPROG-HTTP-01 (approved), LAW-BASEPROG-HTTP-02 (approved), LAW-BASEPROG-HTTP-03 (approved), LAW-BASEPROG-HTTP-04 (approved)
- بخش NATS (4 قانون): LAW-BASEPROG-NATS-01 (approved), LAW-BASEPROG-NATS-02 (approved), LAW-BASEPROG-NATS-03 (approved), LAW-BASEPROG-NATS-04 (draft)
- بخش AUTH (7 قانون): LAW-BASEPROG-AUTH-01 (approved), LAW-BASEPROG-AUTH-02 (approved), LAW-BASEPROG-AUTH-03 (approved), LAW-BASEPROG-AUTH-04 (approved), LAW-BASEPROG-AUTH-05 (approved), LAW-BASEPROG-AUTH-06 (approved), LAW-BASEPROG-AUTH-07 (approved)
- بخش QUOTA (3 قانون): LAW-BASEPROG-QUOTA-01 (approved), LAW-BASEPROG-QUOTA-02 (approved), LAW-BASEPROG-QUOTA-03 (approved)
- بخش ADMIN (18 قانون): LAW-BASEPROG-ADMIN-01 (approved), LAW-BASEPROG-ADMIN-02 (approved), LAW-BASEPROG-ADMIN-03 (approved), LAW-BASEPROG-ADMIN-04 (draft), LAW-BASEPROG-ADMIN-05 (approved), LAW-BASEPROG-ADMIN-06 (approved), LAW-BASEPROG-ADMIN-07 (approved), LAW-BASEPROG-ADMIN-08 (approved), LAW-BASEPROG-ADMIN-09 (approved), LAW-BASEPROG-ADMIN-10 (approved), LAW-BASEPROG-ADMIN-11 (approved), LAW-BASEPROG-ADMIN-12 (approved), LAW-BASEPROG-ADMIN-13 (approved), LAW-BASEPROG-ADMIN-14 (approved), LAW-BASEPROG-ADMIN-15 (approved), LAW-BASEPROG-ADMIN-16 (approved), LAW-BASEPROG-ADMIN-17 (approved), LAW-BASEPROG-ADMIN-18 (approved)
- بخش SAFEHTTP (4 قانون): LAW-BASEPROG-SAFEHTTP-01 (approved), LAW-BASEPROG-SAFEHTTP-02 (approved), LAW-BASEPROG-SAFEHTTP-03 (approved), LAW-BASEPROG-SAFEHTTP-04 (approved)
- بخش CONFIG (9 قانون): LAW-BASEPROG-CONFIG-01 (approved), LAW-BASEPROG-CONFIG-02 (approved), LAW-BASEPROG-CONFIG-03 (approved), LAW-BASEPROG-CONFIG-04 (approved), LAW-BASEPROG-CONFIG-05 (approved), LAW-BASEPROG-CONFIG-06 (approved), LAW-BASEPROG-CONFIG-07 (approved), LAW-BASEPROG-CONFIG-08 (approved), LAW-BASEPROG-CONFIG-09 (approved)
- بخش DEPLOY (5 قانون): LAW-BASEPROG-DEPLOY-01 (approved), LAW-BASEPROG-DEPLOY-02 (approved), LAW-BASEPROG-DEPLOY-03 (approved), LAW-BASEPROG-DEPLOY-04 (approved), LAW-BASEPROG-DEPLOY-05 (approved)
- بخش CURRENCY (31 قانون): LAW-BASEPROG-CURRENCY-01 (approved), LAW-BASEPROG-CURRENCY-02 (approved), LAW-BASEPROG-CURRENCY-03 (approved), LAW-BASEPROG-CURRENCY-04 (approved), LAW-BASEPROG-CURRENCY-05 (approved), LAW-BASEPROG-CURRENCY-06 (approved), LAW-BASEPROG-CURRENCY-07 (approved), LAW-BASEPROG-CURRENCY-08 (approved), LAW-BASEPROG-CURRENCY-09 (approved), LAW-BASEPROG-CURRENCY-10 (approved), LAW-BASEPROG-CURRENCY-11 (approved), LAW-BASEPROG-CURRENCY-12 (approved), LAW-BASEPROG-CURRENCY-13 (approved), LAW-BASEPROG-CURRENCY-14 (draft), LAW-BASEPROG-CURRENCY-15 (approved), LAW-BASEPROG-CURRENCY-16 (approved), LAW-BASEPROG-CURRENCY-17 (approved), LAW-BASEPROG-CURRENCY-18 (approved), LAW-BASEPROG-CURRENCY-19 (approved), LAW-BASEPROG-CURRENCY-20 (approved), LAW-BASEPROG-CURRENCY-21 (approved), LAW-BASEPROG-CURRENCY-22 (approved), LAW-BASEPROG-CURRENCY-23 (approved), LAW-BASEPROG-CURRENCY-24 (approved), LAW-BASEPROG-CURRENCY-25 (approved), LAW-BASEPROG-CURRENCY-26 (draft), LAW-BASEPROG-CURRENCY-27 (approved), LAW-BASEPROG-CURRENCY-28 (approved), LAW-BASEPROG-CURRENCY-29 (approved), LAW-BASEPROG-CURRENCY-30 (approved), LAW-BASEPROG-CURRENCY-31 (approved)
- بخش CDN (10 قانون): LAW-BASEPROG-CDN-01 (approved), LAW-BASEPROG-CDN-02 (approved), LAW-BASEPROG-CDN-03 (approved), LAW-BASEPROG-CDN-04 (approved), LAW-BASEPROG-CDN-05 (approved), LAW-BASEPROG-CDN-06 (approved), LAW-BASEPROG-CDN-07 (approved), LAW-BASEPROG-CDN-08 (approved), LAW-BASEPROG-CDN-09 (draft), LAW-BASEPROG-CDN-10 (approved)
- بخش CHART (12 قانون): LAW-BASEPROG-CHART-01 (approved), LAW-BASEPROG-CHART-02 (approved), LAW-BASEPROG-CHART-03 (approved), LAW-BASEPROG-CHART-04 (approved), LAW-BASEPROG-CHART-05 (approved), LAW-BASEPROG-CHART-06 (approved), LAW-BASEPROG-CHART-07 (approved), LAW-BASEPROG-CHART-08 (approved), LAW-BASEPROG-CHART-09 (approved), LAW-BASEPROG-CHART-10 (approved), LAW-BASEPROG-CHART-11 (approved), LAW-BASEPROG-CHART-12 (approved)
- بخش TELEGRAM (15 قانون): LAW-BASEPROG-TELEGRAM-02 (approved), LAW-BASEPROG-TELEGRAM-03 (approved), LAW-BASEPROG-TELEGRAM-04 (approved), LAW-BASEPROG-TELEGRAM-05 (approved), LAW-BASEPROG-TELEGRAM-06 (approved), LAW-BASEPROG-TELEGRAM-07 (approved), LAW-BASEPROG-TELEGRAM-08 (approved), LAW-BASEPROG-TELEGRAM-09 (approved), LAW-BASEPROG-TELEGRAM-10 (approved), LAW-BASEPROG-TELEGRAM-11 (draft), LAW-BASEPROG-TELEGRAM-12 (draft), LAW-BASEPROG-TELEGRAM-13 (draft), LAW-BASEPROG-TELEGRAM-14 (draft), LAW-BASEPROG-TELEGRAM-15 (draft), LAW-BASEPROG-TELEGRAM-16 (draft)
- بخش NEWS (21 قانون): LAW-BASEPROG-NEWS-01 (approved), LAW-BASEPROG-NEWS-02 (approved), LAW-BASEPROG-NEWS-03 (approved), LAW-BASEPROG-NEWS-04 (approved), LAW-BASEPROG-NEWS-05 (approved), LAW-BASEPROG-NEWS-06 (approved), LAW-BASEPROG-NEWS-07 (approved), LAW-BASEPROG-NEWS-08 (approved), LAW-BASEPROG-NEWS-09 (approved), LAW-BASEPROG-NEWS-10 (approved), LAW-BASEPROG-NEWS-11 (approved), LAW-BASEPROG-NEWS-12 (approved), LAW-BASEPROG-NEWS-13 (approved), LAW-BASEPROG-NEWS-14 (approved), LAW-BASEPROG-NEWS-15 (approved), LAW-BASEPROG-NEWS-16 (approved), LAW-BASEPROG-NEWS-17 (approved), LAW-BASEPROG-NEWS-18 (approved), LAW-BASEPROG-NEWS-19 (approved), LAW-BASEPROG-NEWS-20 (approved), LAW-BASEPROG-NEWS-21 (approved)
- بخش TRANSLATION (14 قانون): LAW-BASEPROG-TRANSLATION-01 (approved), LAW-BASEPROG-TRANSLATION-02 (approved), LAW-BASEPROG-TRANSLATION-03 (approved), LAW-BASEPROG-TRANSLATION-04 (approved), LAW-BASEPROG-TRANSLATION-05 (approved), LAW-BASEPROG-TRANSLATION-06 (approved), LAW-BASEPROG-TRANSLATION-07 (approved), LAW-BASEPROG-TRANSLATION-08 (approved), LAW-BASEPROG-TRANSLATION-09 (approved), LAW-BASEPROG-TRANSLATION-10 (approved), LAW-BASEPROG-TRANSLATION-11 (approved), LAW-BASEPROG-TRANSLATION-12 (approved), LAW-BASEPROG-TRANSLATION-13 (approved), LAW-BASEPROG-TRANSLATION-14 (approved)
- بخش DICTIONARY (15 قانون): LAW-BASEPROG-DICTIONARY-01 (approved), LAW-BASEPROG-DICTIONARY-02 (approved), LAW-BASEPROG-DICTIONARY-03 (approved), LAW-BASEPROG-DICTIONARY-04 (approved), LAW-BASEPROG-DICTIONARY-05 (approved), LAW-BASEPROG-DICTIONARY-06 (approved), LAW-BASEPROG-DICTIONARY-07 (approved), LAW-BASEPROG-DICTIONARY-08 (approved), LAW-BASEPROG-DICTIONARY-09 (approved), LAW-BASEPROG-DICTIONARY-10 (approved), LAW-BASEPROG-DICTIONARY-11 (approved), LAW-BASEPROG-DICTIONARY-12 (approved), LAW-BASEPROG-DICTIONARY-13 (approved), LAW-BASEPROG-DICTIONARY-14 (approved), LAW-BASEPROG-DICTIONARY-15 (approved)
- بخش MOVIES (10 قانون): LAW-BASEPROG-MOVIES-01 (approved), LAW-BASEPROG-MOVIES-02 (approved), LAW-BASEPROG-MOVIES-03 (approved), LAW-BASEPROG-MOVIES-04 (approved), LAW-BASEPROG-MOVIES-05 (approved), LAW-BASEPROG-MOVIES-06 (approved), LAW-BASEPROG-MOVIES-07 (approved), LAW-BASEPROG-MOVIES-08 (approved), LAW-BASEPROG-MOVIES-09 (approved), LAW-BASEPROG-MOVIES-10 (approved)
- بخش MUSIC (10 قانون): LAW-BASEPROG-MUSIC-01 (approved), LAW-BASEPROG-MUSIC-02 (approved), LAW-BASEPROG-MUSIC-03 (approved), LAW-BASEPROG-MUSIC-04 (approved), LAW-BASEPROG-MUSIC-05 (approved), LAW-BASEPROG-MUSIC-06 (approved), LAW-BASEPROG-MUSIC-07 (approved), LAW-BASEPROG-MUSIC-08 (approved), LAW-BASEPROG-MUSIC-09 (approved), LAW-BASEPROG-MUSIC-10 (approved)
- بخش JOKES (10 قانون): LAW-BASEPROG-JOKES-01 (approved), LAW-BASEPROG-JOKES-02 (approved), LAW-BASEPROG-JOKES-03 (approved), LAW-BASEPROG-JOKES-04 (approved), LAW-BASEPROG-JOKES-05 (approved), LAW-BASEPROG-JOKES-06 (approved), LAW-BASEPROG-JOKES-07 (approved), LAW-BASEPROG-JOKES-08 (approved), LAW-BASEPROG-JOKES-09 (approved), LAW-BASEPROG-JOKES-10 (approved)
- بخش FORTUNE (9 قانون): LAW-BASEPROG-FORTUNE-01 (approved), LAW-BASEPROG-FORTUNE-02 (approved), LAW-BASEPROG-FORTUNE-03 (approved), LAW-BASEPROG-FORTUNE-04 (approved), LAW-BASEPROG-FORTUNE-05 (approved), LAW-BASEPROG-FORTUNE-06 (approved), LAW-BASEPROG-FORTUNE-07 (approved), LAW-BASEPROG-FORTUNE-08 (approved), LAW-BASEPROG-FORTUNE-09 (approved)
- بخش WEATHER (10 قانون): LAW-BASEPROG-WEATHER-01 (approved), LAW-BASEPROG-WEATHER-02 (approved), LAW-BASEPROG-WEATHER-03 (approved), LAW-BASEPROG-WEATHER-04 (approved), LAW-BASEPROG-WEATHER-05 (approved), LAW-BASEPROG-WEATHER-06 (approved), LAW-BASEPROG-WEATHER-07 (approved), LAW-BASEPROG-WEATHER-08 (approved), LAW-BASEPROG-WEATHER-09 (approved), LAW-BASEPROG-WEATHER-10 (approved)
- بخش USE (11 قانون): LAW-BASEPROG-USE-01 (approved), LAW-BASEPROG-USE-02 (approved), LAW-BASEPROG-USE-03 (approved), LAW-BASEPROG-USE-04 (approved), LAW-BASEPROG-USE-05 (draft), LAW-BASEPROG-USE-06 (approved), LAW-BASEPROG-USE-07 (approved), LAW-BASEPROG-USE-08 (approved), LAW-BASEPROG-USE-09 (approved), LAW-BASEPROG-USE-10 (approved), LAW-BASEPROG-USE-11 (approved)
- بخش TRAFFIC (14 قانون): LAW-BASEPROG-TRAFFIC-01 (approved), LAW-BASEPROG-TRAFFIC-02 (approved), LAW-BASEPROG-TRAFFIC-03 (approved), LAW-BASEPROG-TRAFFIC-04 (approved), LAW-BASEPROG-TRAFFIC-05 (draft), LAW-BASEPROG-TRAFFIC-06 (draft), LAW-BASEPROG-TRAFFIC-07 (draft), LAW-BASEPROG-TRAFFIC-08 (approved), LAW-BASEPROG-TRAFFIC-09 (draft), LAW-BASEPROG-TRAFFIC-10 (approved), LAW-BASEPROG-TRAFFIC-11 (draft), LAW-BASEPROG-TRAFFIC-12 (approved), LAW-BASEPROG-TRAFFIC-13 (approved), LAW-BASEPROG-TRAFFIC-14 (approved)
- بخش STT (12 قانون): LAW-BASEPROG-STT-01 (approved), LAW-BASEPROG-STT-02 (approved), LAW-BASEPROG-STT-03 (approved), LAW-BASEPROG-STT-04 (approved), LAW-BASEPROG-STT-05 (approved), LAW-BASEPROG-STT-06 (approved), LAW-BASEPROG-STT-07 (draft), LAW-BASEPROG-STT-08 (draft), LAW-BASEPROG-STT-09 (draft), LAW-BASEPROG-STT-10 (draft), LAW-BASEPROG-STT-11 (draft), LAW-BASEPROG-STT-12 (approved)
- بخش INTERNAL (10 قانون): LAW-BASEPROG-INTERNAL-01 (approved), LAW-BASEPROG-INTERNAL-02 (approved), LAW-BASEPROG-INTERNAL-03 (approved), LAW-BASEPROG-INTERNAL-04 (approved), LAW-BASEPROG-INTERNAL-05 (approved), LAW-BASEPROG-INTERNAL-06 (draft), LAW-BASEPROG-INTERNAL-07 (approved), LAW-BASEPROG-INTERNAL-08 (approved), LAW-BASEPROG-INTERNAL-09 (approved), LAW-BASEPROG-INTERNAL-10 (approved)
- بخش API (16 قانون): LAW-BASEPROG-API-01 (draft), LAW-BASEPROG-API-02 (draft), LAW-BASEPROG-API-03 (draft), LAW-BASEPROG-API-04 (draft), LAW-BASEPROG-API-05 (draft), LAW-BASEPROG-API-06 (draft), LAW-BASEPROG-API-07 (draft), LAW-BASEPROG-API-08 (draft), LAW-BASEPROG-API-09 (draft), LAW-BASEPROG-API-10 (draft), LAW-BASEPROG-API-11 (draft), LAW-BASEPROG-API-12 (draft), LAW-BASEPROG-API-13 (draft), LAW-BASEPROG-API-14 (draft), LAW-BASEPROG-API-15 (draft), LAW-BASEPROG-API-16 (draft)
