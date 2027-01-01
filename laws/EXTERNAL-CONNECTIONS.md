# رجیستری اتصال خارجی baseprog — هسته و currency و news و translation و dictionary و cdn و chart و telegram

- کلیدواژه: رجیستری اتصال خارجی، استثنای امضا | external connection registry, signature exception
- مبنا: LAW-BASEPROG-USE-13 و حکم C5 دادگاه بررسی کل کد 2026-12-31؛ موج 0 اصلاح مجوز بازنشر خبر. هیچ secret واقعی در این سند نیست؛ فقط نام env کلید آمده است. مدل درآمد اشتراک است و مالک واسطه پول نمی‌شود. اعمال در مخزن دیگری فرض نمی‌شود.

هر اتصال خارجی این سه بخش اینجا ثبت است: مالک، هدف، مقصد، داده ورودی و خروجی، credential و چرخش، سقف اندازه و timeout و retry و سیاست redirect. اتصال ثبت‌نشده ممنوع است. برای منبع عمومی و URL ناشر که امضا و replay ممکن نیست، استثنای امضا با قالب دادگاه معتبر است: دلیل ناممکن بودن امضا (منبع عمومی طرف قرارداد امضا نیست)، تصویب حکم دادگاه بررسی کل کد، کنترل جبرانی https و safehttp و سقف بدنه و اعتبارسنجی پاسخ و robots و مجوز بازنشر NEWS-22، حداکثر مدت تا پایان چرخه اصلاح همین بخش و بازبینی در دادگاه بعدی همین بخش.

## news

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| فید Google News و RSS ناشر و GDELT | news؛ کشف تیتر و خلاصه و لینک | URL کاتالوگ `config/news-feeds.json` فقط https؛ ورودی ندارد، خروجی candidate متادیتا | ندارد؛ استثنای امضا قالب بالا | safehttp، بدنه حداکثر 5 MiB، timeout پیکربندی، بدون retry خودکار، redirect فقط safehttp با اعتبارسنجی دوباره مقصد |
| صفحه ناشر و robots.txt و عکس og:image | news؛ استخراج فقط با سیاست ثبت‌شده ناشر و grant صریح | URL مقاله و میزبان عکس؛ خروجی متن و عکس فقط در سقف NEWS-22 | ندارد؛ استثنای امضا قالب بالا | safehttp، robots روی URL نهایی و میزبان عکس، سقف بدنه و عکس 10 MiB، ادب میزبان، عکس decodeناشدنی رد |
| provider مجوزدار Guardian و NewsAPI و Event Registry | news؛ متادیتا و متن فقط طبق شرایط حساب و grant | URL کاتالوگ https؛ کلید در query طبق API provider و هرگز در لاگ و خطا | نام env در config (`GUARDIAN_API_KEY` و `NEWSAPI_API_KEY` و `EVENT_REGISTRY_API_KEY`)؛ چرخش عملیات مالک در پنل provider | safehttp، سقف بدنه 5 MiB، بدون scraping صفحه ناشر برای دور زدن شرایط حساب |
| Hacker News Firebase API | news؛ discovery تیتر و لینک | `NEWS_URL` پیش‌فرض https؛ خروجی متادیتا | ندارد؛ استثنای امضا قالب بالا | safehttp مشترک، بدنه حداکثر 1 MiB، سقف آیتم از config |
| MongoDB و Redis و رویداد NATS | news؛ ذخیره مقاله و کش پاسخ و رویداد summary | شبکه خصوصی infra و باس با هویت جدا (موج باس)؛ رویداد بدون متن کامل و با license_mode و انتساب | credential جدا هر سرویس؛ چرخش با bundle هویت | کلید کش هش‌شده بدون متن جست‌وجو و پاسخ کش در هر خواندن دوباره enforce مجوز می‌شود؛ سقف skip و q و limit در search؛ نگهداری مقاله 90 روز و رسانه سقف‌دار و diskcap در نوشتن |

## translation

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| LibreTranslate خودمیزبان یا اپراتور | translation؛ ترجمه و تشخیص و زبان‌ها | base از config؛ https یا http فقط loopback؛ متن کاربر فقط به همین مقصد تنظیم‌شده می‌رود و ذخیره و رویداد ندارد | نام env در config؛ چرخش عملیات مالک | timeout و retry محدود config، پاسخ حداکثر 2 MiB، redirect فقط هم‌میزبان، خطا redact |
| Google Cloud Translation | translation؛ فقط با انتخاب صریح اپراتور | base فقط https روی translation.googleapis.com؛ متن کاربر به Google می‌رود | نام env در config، کلید در query طبق API و هرگز در لاگ و خطا؛ چرخش عملیات مالک | همان سقف‌ها؛ redirect فقط هم‌میزبان |
| DeepL | translation؛ فقط با انتخاب صریح اپراتور؛ detect از راه ترجمه به EN و متن دور ریخته می‌شود | base فقط https روی api.deepl.com یا api-free.deepl.com؛ متن کاربر به DeepL می‌رود | نام env در config، کلید در هدر Authorization؛ چرخش عملیات مالک | همان سقف‌ها؛ redirect فقط هم‌میزبان |
| Redis کش ترجمه | translation؛ کش opt-in نتیجه | فقط با override صریح و secret HMAC حداقل 32 نویسه از env نام‌برده در config؛ کلید HMAC با دامنه مالک و کلید صدا‌زننده، بدون هویت صدا‌زننده کش خوانده و نوشته نمی‌شود | secret فقط در env؛ چرخش آن کش قبلی را بی‌اعتبار می‌کند | TTL از config؛ پیش‌فرض خاموش |

## dictionary

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| MediaWiki و Wiktionary | dictionary؛ مدخل با مجوز و انتساب CC BY-SA | base فقط https روی *.wiktionary.org (http فقط loopback fixture)؛ واژه در مسیر درخواست | ندارد؛ استثنای امضا قالب بالا | پاسخ سقف‌دار، retry محدود، redirect فقط هم‌میزبان |
| dictionaryapi.dev | dictionary؛ fallback انگلیسی با انتساب | base فقط https روی api.dictionaryapi.dev؛ URL تلفظ و منبع پاسخ فقط https روی میزبان‌های شناخته‌شده Wiktionary و Wikimedia و dictionaryapi.dev ذخیره و عرضه می‌شود | ندارد؛ استثنای امضا قالب بالا | پاسخ حداکثر 2 MiB، retry محدود، redirect فقط هم‌میزبان |
| MongoDB و Redis و رویداد NATS | dictionary؛ ذخیره مدخل و کش و رویداد | شبکه خصوصی infra و باس با هویت جدا | credential جدا هر سرویس | سقف نتیجه و کش کوتاه با کلید هش‌دار دامنه مالک از credential و بدون واژه متن ساده در کلید |

## هسته (موج 1 دسته هسته)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| Redis/Dragonfly مشترک | هسته؛ کلید و سهمیه و ترافیک و audit | شبکه خصوصی infra؛ فقط هش کلید و شمارنده و گزارش و audit، هرگز کلید خام | رمز از env در URL؛ چرخش عملیات مالک؛ URL هرگز در لاگ | یک کلاینت مشترک از main؛ مهلت هر عمل؛ نبودن fail-closed و readiness قرمز |
| MongoDB و Elasticsearch | هسته و سرویس‌ها؛ داده سرویس | شبکه خصوصی infra؛ نقش runtime جدا از root/migration در compose | کاربر app کم‌دسترسی؛ چرخش عملیات مالک؛ URL هرگز در لاگ | scheme اعتبارسنجی مرکزی؛ credential جدا هر سرویس روی سرور واقعی باز است |
| NATS باس | هسته و سرویس‌ها و پنل و مصرف‌کننده نام‌برده | فقط subjectهای رجیستری یال busid؛ envelope امضاشده | credential جدا هر هویت؛ چرخش با bundle هویت | سقف بدنه و مهلت هر یال در رجیستری؛ publish/subscribe دلخواه ممنوع |
| safehttp فچ URL کاربر | cdn و news؛ فچ امن | فقط http/https پورت استاندارد، مقصد عمومی | ندارد؛ استثنای امضای قالب‌دار USE-13 | سقف سخت 25 MiB، حداکثر 5 redirect بدون downgrade، IP خصوصی و رزروشده بسته |
| HTTP ورودی مصرف‌کننده | هسته؛ API مشتری | bind پیش‌فرض loopback و پشت TLS اپراتور | کلید فقط در هدر؛ ترمز تلاش ناموفق | timeout کامل، مهلت handler، سقف بدنه 1 MiB، خطای عمومی با شناسه پیگیری |

## currency (موج 1 currency و پول)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| tgju و bitpin و alanchand poll | currency؛ قیمت بازار و طلا و کریپتو | URL از config تایپ‌دار؛ فقط خواندن، خروجی quote با واحد allowlist | ندارد؛ استثنای امضای قالب‌دار USE-13 | بدنه حداکثر 8 MiB، سقف تعداد کلید و شکل کلید، timeout config، redirect پیش‌فرض کلاینت بدون هدر کلید |
| coinmarketcap poll | currency؛ پوشش پهن کریپتو و fallback gram | URL از config؛ حداکثر 5000 دارایی در هر fetch | کلید فقط از env با نام COINMARKETCAP_API_KEY در هدر؛ چرخش عملیات مالک؛ کلید در redirect بین‌host حذف و در خطا و لاگ ماسک می‌شود | بدنه حداکثر 16 MiB، سقف آیتم 5000، interval ساعتی config، نبود کلید یعنی ایجنت ساخته نمی‌شود؛ سقف هزینه و quota و توقف خودکار coinmarketcap (بخشی از B2-P1-12) صریح باز چرخه بعد است و بسته ادعا نمی‌شود |
| wallex و tabdeal و nobitex و binance و kraken websocket | currency؛ قیمت زنده | URL از config؛ اشتراک فقط نمادهای config (binance all-market صریح و سقف‌دار)؛ نماد اشتراک‌نشده یا بدشکل ذخیره نمی‌شود | ندارد؛ استثنای امضای قالب‌دار | پیام حداکثر 8 MiB، مهلت خواندن اتصال ساکت 90 ثانیه و reconnect با scheduler، واحد فقط از جفت واقعی allowlist |
| biquote SignalR websocket و negotiate | currency؛ کالا و شاخص | hub از config؛ اشتراک فقط نمادهای config | token اتصال از negotiate، فقط در URL سوکت و هرگز در خطا و لاگ و last_error (ماسک و سقف 512) | negotiate حداکثر 64 KiB، پیام حداکثر 8 MiB، مهلت خواندن 90 ثانیه، keepalive و reassert بدون تازه‌سازی ظاهری |
| Redis و Mongo و رویداد NATS | currency؛ quote و کاتالوگ و تاریخچه و رویداد قیمت | شبکه خصوصی infra و باس با هویت جدا؛ رویداد بدون هویت منبع برای مصرف‌کننده | credential جدا هر سرویس؛ چرخش با bundle هویت | TTL و pruning و chunk انتشار 200تایی؛ کاتالوگ اتمیک و version-checked |

## کار باز صریح این رجیستری

- نشانی تماس واقعی خزنده news و dictionary تصمیم مالک است (تصمیم مالک 9 دادگاه) و تا آن زمان مقدار پیش‌فرض example.invalid می‌ماند.
- چرخش هر کلیدی که ممکن است در لاگ یا env نمونه واقعی نشسته باشد عملیات مالک است.
- بقیه بخش‌های baseprog رجیستری اتصال خودشان را در چرخه اصلاح همان بخش می‌گیرند؛ این سند هسته و currency و سه بخش خبر و ترجمه و لغت‌نامه را پوشش می‌دهد و کامل‌بودن کل پلتفرم ادعا نمی‌شود.
- credential و نقش جدا هر سرویس روی Redis و Mongo و Elasticsearch سرور واقعی و backup با restore آزموده عملیات مالک و صریح باز است.
- B2-P1-12 باقی‌مانده صریح: سقف هزینه و quota coinmarketcap با شمارش credit و توقف خودکار، سیاست robots و licence و rate limit اختصاصی alanchand و retry و backoff اختصاصی منبع‌ها چرخه بعد است؛ فقط scheme مقصد منبع‌های currency (https و wss و plaintext فقط به میزبان خصوصی) در دور 2 موج 1 بسته شد.

## cdn و chart و telegram (موج 1 این بخش)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| fetch-external cdn | cdn؛ کش pull-through URL کاربر | فقط http/https عمومی از safehttp؛ خروجی فایل مالک درخواست‌کننده | ندارد؛ استثنای امضای قالب‌دار USE-13 | سقف حجم آپلود، رزرو ترافیک تکه‌ای، redirect فقط safehttp، خطا بدون URL و کوئری |
| آپلود و سرو خام cdn | cdn؛ بایت فایل | listener خام؛ آپلود با کلید و scope cdn/upload و سرو عمومی با شناسه غیرقابل‌حدس | کلید API فقط هدر؛ مالک از credential | quota ذخیره هر مالک، سقف هم‌زمانی آپلود، timeout خواندن و نوشتن و بیکار، ترافیک سرو به مالک فایل |
| آیکون chart | chart داخل currency؛ آیکون نماد | جدول آیکون فقط https از safehttp؛ داده داخل SVG | ندارد؛ استثنای امضای قالب‌دار | حداکثر 256KiB، allowlist نوع تصویر، شکست با TTL و تلاش محدود؛ مجوز و provenance آیکون باز و تصمیم مالک است |
| resvg chart | chart داخل currency؛ رستر SVG به PNG | باینری محلی پیکربندی‌شده، بدون شبکه | ندارد | سقف workers و timeout رندر جدا از مسیر قیمت؛ نسخه و هش و مجوز resvg و فونت سند عملیات باز است |
| گرم‌کردن sendPhoto و sendMessage telegram | chart و telegram؛ پیش‌نمایش و نوتیفایر قیمت | Bot API https؛ http فقط میزبان داخلی تک‌برچسب یا loopback ثبت‌شده | توکن فقط از env نام‌برده و هرگز در خطا و لاگ؛ چرخش عملیات مالک | سقف پاسخ و نرخ و retry محدود 429، مهلت جدا گرم‌کردن، فقط variant پیش‌فرض گرم می‌شود |
| اکانت تلگرامی | telegram؛ اجاره انحصاری و مدت‌دار | هیچ اتصال واقعی در این موج؛ هسته فقط داده تستی | credential و session فقط مهرشده و هرگز متن ساده یا بیرون baseprog | اکانت واقعی و MTProto و تحویل تا تصمیم مالک 1 و 2 و اثبات امن‌سازی ممنوع |

## movies و music و jokes و fortune و weather (موج 1 این بخش)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| TMDB | movies؛ snapshot و changes و detail فیلم | base فقط https روی api.themoviedb.org (http فقط loopback fixture)؛ خروجی metadata فیلم و poster فقط path و URL روی image.tmdb.org هنگام خواندن | نام env در config؛ توکن فقط هدر Authorization و هرگز به مصرف‌کننده و لاگ و خطا نمی‌رسد؛ چرخش عملیات مالک | بدنه حداکثر 5 MiB، retry محدود و Retry-After سقف‌دار، redirect فقط هم‌میزبان، چرخه ناقص cursor را جلو نمی‌برد |
| MusicBrainz و Cover Art Archive | music؛ کاتالوگ release و recording و artist و URL کاور | base فقط https روی musicbrainz.org و coverartarchive.org (http فقط loopback fixture)؛ کاور فقط URL https روی coverartarchive.org یا *.archive.org | ندارد؛ User-Agent الزامی و نبودش ingestion را خاموش می‌کند؛ استثنای امضا قالب دادگاه | بدنه 5 MiB و کاور 1 MiB، throttle 1 درخواست در ثانیه و throttle کاور، retry و Retry-After سقف‌دار، redirect فقط هم‌میزبان |
| JokeAPI و icanhazdadjoke و corpus محلی | jokes؛ جوک با دروازه ایمنی | base فقط https روی v2.jokeapi.dev و icanhazdadjoke.com (http فقط loopback fixture)؛ corpus فایل محلی سقف‌دار با attribution و license | ندارد؛ استثنای امضا قالب دادگاه | بدنه حداکثر 2 MiB، وضعیت HTTP چک و retry محدود، redirect فقط هم‌میزبان، محدودکننده‌ترین safe در هر ترتیب برنده، corpus خالی و چرخه شکست‌خورده حذف اعمال نمی‌کند، حذف موفق از Mongo و Elasticsearch و نسخه کش search بالا می‌رود |
| Ganjoor | fortune؛ غزل حافظ بدون تفسیر | base فقط https روی api.ganjoor.net (http فقط loopback fixture)؛ source_url فقط https روی ganjoor.net و در هر خواندن دوباره اعتبارسنجی می‌شود | ندارد؛ استثنای امضا قالب دادگاه | بدنه حداکثر 5 MiB، retry و throttle و concurrency سقف‌دار، redirect فقط هم‌میزبان، sync ناقص خطاست، حذف و جابه‌جایی order هم‌زمان بدون قفل و حذف‌تنها کش را باطل می‌کند |
| Open-Meteo | weather؛ geocode و current و forecast و air-quality | base فقط https روی api.open-meteo.com و geocoding-api.open-meteo.com و air-quality-api.open-meteo.com (http فقط loopback fixture)؛ فقط lat و lon یا location_id | ندارد؛ استثنای امضا قالب دادگاه | بدنه حداکثر 2 MiB، retry محدود و Retry-After سقف‌دار، redirect فقط هم‌میزبان، reason خام به مشتری نمی‌رسد |
| MongoDB و Redis و Elasticsearch و رویداد NATS | هر 5 سرویس؛ کاتالوگ و کش و search جوک و رویداد updated | شبکه خصوصی infra و باس با هویت جدا؛ کش weather مختصات جاری را echo می‌کند و کلید کش search جوک هش‌دار است | credential جدا هر سرویس؛ چرخش با bundle هویت؛ نقش جدا روی سرور واقعی باز صریح است | diskcap سقف 2000000000 بایت در هر نوشتن، TTL changes فیلم و موسیقی 90 روز، خطای Elasticsearch عمومی و سقف‌دار |
| music به stt مرکزی | music؛ جست‌وجوی صوتی | فقط یال svc.v1.stt.transcribe در نقشه ارتباط داخلی و endpoint مشتری‌محور music.voice-search؛ stt محلی ساخته شد و روی سرور مستقر نیست و اتصال بیرونی تازه‌ای ندارد | credential جدا music و stt و واگذاری امضاشده scope برابر stt.transcribe و instance از credential کلید API؛ چرخش با bundle هویت | همه‌به‌همه ممنوع؛ creatorbot و admin-panel و بقیه سرویس‌ها یال ندارند؛ سقف صدا 716800 بایت و مدت 180000 میلی‌ثانیه و worker حداکثر هسته واقعی و صف حداکثر 64 و هر instance حداکثر 4 و مدت واقعی قابل اعتماد با رد هدر جعلی و تسویه هرگز زیر اعلام معتبر و لغو فوری worker و scope دقیق music/voice-search و سهمیه fail-closed؛ relay و ack گیرنده CreatorBot باز صریح؛ مدل و بایندینگ GPL فقط سرور پلتفرم و هرگز کانتینر مشتری |

## panel و deploy و build (موج 1 پنل و استقرار و اسناد)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| دانلود build فونت Vazirmatn و Inter و باینری resvg | chart داخل currency؛ رستر و فونت کارت | github.com/google/fonts و github.com/linebender/resvg فقط هنگام build؛ داده کاربر ندارد | ندارد؛ استثنای امضای قالب‌دار USE-13 با checksum ثابت sha256 در Dockerfile و شکست build در ناهمخوانی | نسخه دقیق resvg و checksum هر 3 فایل؛ به‌روزرسانی فقط با تغییر آگاهانه checksum و تست |
| ایمیج‌های پایه compose و Dockerfile | عملیات؛ runtime و build | registry ایمیج هر سرویس؛ تگ نسخه دقیق و هرگز latest | credential registry عملیات مالک | digest ایمیج پایه تا خواندن از registry با تایید مالک باز صریح است و حدس زده نمی‌شود |
| صفحه پنل | اپراتور مالک؛ عملیات | فقط همان origin پنل؛ هیچ درخواست بیرونی و فونت بیرونی ندارد | نشست سروری و CSRF در ADMIN-19 و ADMIN-21 | CSP بدون منبع بیرونی و بدون unsafe-inline برای script |
| استقرار SSH و backup | عملیات مالک؛ انتشار نسخه و پشتیبان volume | سرور مالک با wrapper مصوب؛ tar بدون .env و secret و checksum sha256 روی سرور | کلید SSH عملیات مالک؛ secret هرگز در tar و لاگ نیست | قفل deploy، مسیر موقت تصادفی، backup سقف‌دار زیر سقف دیسک 2000000000 بایت هر سرویس و prune |
| backup و restore volume (دور 2) | عملیات مالک؛ پشتیبان پیش از switch | همان سرور مالک؛ archive و sidecar sha256 در backups | secret در archive لاگ نمی‌شود | backup ناموفق deploy را پیش از چرخش current می‌بندد؛ backup.sh پیش از نوشتن اندازه volume و backupهای نگه‌داشته را با سقف 2000000000 بایت هر سرویس و بودجه backup و کف فضای آزاد چک و fail-closed رد می‌کند؛ restore بدون sidecar checksum یا با archive دست‌کاری‌شده رد است؛ digest ایمیج پایه باز صریح تا خواندن از registry با تایید مالک |
| موج 2 currency provider quota و cost | currency؛ منبع‌های poll و websocket و coinmarketcap و alanchand | همان مقصدهای ثبت‌شده هر منبع؛ scheme و میزبان در اعتبارسنجی مرکزی | credential هر provider فقط در header یا query همان مقصد و هرگز در لاگ و خطا و پاسخ مصرف‌کننده | سقف هزینه و شمارش credit و circuit breaker و سقف نرخ scraping و chunk پیام batch و خطای publish شمرده‌شده؛ معنای timestamp هر منبع در همین رجیستری و اثبات زنده منطقه زمانی باز صریح |
| موج 2 کلاینت مشترک تلگرام | telegram و chart؛ ارسال پیام و گرم‌کردن | Bot API با https جز استثنای شبکه داخلی ثبت‌شده | توکن بات فقط داخل کلاینت مشترک platform و هرگز در خطا و لاگ | تکرارزدایی و retry و سقف نرخ و سقف پاسخ در کلاینت مشترک؛ چرخش کلید احتمالی لاگ تصمیم مالک و باز صریح |
| دور 2 موج 2 سقف credit و redact | currency coinmarketcap و کلاینت مشترک تلگرام | همان مقصدهای ثبت‌شده؛ شمارش credit ماندگار در Redis داخلی و breaker ماندگار | credential هر provider فقط در مقصد خودش و توکن بات در هیچ فرم raw و percent بزرگ و کوچک در خطا و لاگ نمی‌آید | سقف ماهانه credit با restart صفر نمی‌شود؛ CURRENCY_CMC_MONTHLY_CREDIT_CAP نامعتبر fatal یا رد صریح با نام متغیر و بدون مقدار؛ circuit breaker سهمیه و 429 حفظ است |
| موج 2 بخش D و E و F outbox و اسکن اتصال | news و dictionary و movies و music و jokes و fortune؛ رویداد updated و کش منفی و singleflight | همان مقصدهای ثبت‌شده هر provider؛ outbox فقط Mongo داخلی و رویداد فقط باس با هویت جدا | credential جدا هر سرویس؛ کلید provider هرگز در رویداد و پاسخ و لاگ نیست | publish ackدار با event_id یکتا و relay pending و backoff؛ اسکن CI هر اتصال بیرونی تازه بدون مدخل این رجیستری را fail می‌کند؛ diskcap سقف 2000000000 بایت هر نوشتن |
| موج 2 پنل رجیستری زنده و کنترل ایجنت | baseprog-admin؛ فهرست سرویس و ایجنت و provider و probe و trigger و pause و resume | فقط باس با هویت پنل و delegation اپراتور؛ هیچ درخواست بیرونی صفحه | نشست سروری و CSRF و نقش admin و readonly؛ دلیل pause در audit | پاسخ ack با وضعیت paused، allowlist رجیستری زنده، تاریخچه سقف‌دار و ماندگار با ADMIN_HISTORY_FILE |
| موج 2 اسکن CI میزبان‌های موجود | currency و news و translation و telegram و cdn؛ منبع‌های ثبت‌شده قبلی با نام میزبان صریح | alanchand.com و api.bitpin.market و api.bitpin.org و api.telegram.org و biquote.io و call1.tgju.org و cdn.ir404.site و cloud.google.com و developers.deepl.com و hacker-news.firebaseio.com و libretranslate.com و news.ycombinator.com و pro-api.coinmarketcap.com | credential هر provider فقط در مقصد خودش و هرگز در لاگ و خطا و پاسخ | اسکن CI هر میزبان https تازه در کد بدون مدخل این رجیستری را fail می‌کند |
| دور 2 موج 2 outbox و رجیستری زنده و اسکن دقیق | news و dictionary و movies و music و jokes و fortune و baseprog-admin | همان مقصدهای ثبت‌شده هر provider و فایل config خبر؛ outbox فقط Mongo داخلی و رجیستری فقط باس با هویت پنل | credential جدا هر سرویس و delegation اپراتور؛ کلید provider هرگز در رویداد و پاسخ و لاگ نیست | هر sync رویداد جدا و relay مسموم از سالم عبور و dead-letter سقف‌دار و ایندکس TTL؛ اسکن CI http و https و config را با تطبیق دقیق میزبان می‌خواند و زیررشته قبول نیست؛ رجیستری زنده تنها منبع پنل و خطای آن صریح است؛ diskcap سقف 2000000000 بایت هر نوشتن |
| دور 2 موج 2 میزبان‌های config خبر و لفظ‌های غیراتصال | news catalog و jokes و chart؛ فید و provider ثبت‌شده در config/news-feeds.json | api.gdeltproject.org و api.tgju.org و content.guardianapis.com و feeds.bbci.co.uk و jokeapi.dev و news.google.com و newsapi.org و rss.dw.com و www.aljazeera.com و www.france24.com؛ www.w3.org فقط لفظ xmlns در SVG است و اتصال شبکه‌ای نیست | کلید provider خبر فقط در مقصد خودش و هرگز در لاگ و رویداد و پاسخ؛ فید بدون grant فقط discovery و metadata است | اسکن CI هر میزبان http و https در کد و config را با تطبیق دقیق یا wildcard ثبت‌شده می‌خواند و زیررشته قبول نیست؛ grant واقعی خبر تصمیم مالک و باز صریح است |
| ساخت stt مرکزی TinyASR | stt و music؛ تبدیل ویس و جست‌وجوی صوتی | هیچ مقصد بیرونی تازه‌ای نیست؛ مدل و worker فقط روی سرور پلتفرم و دانلود مدل انجام نشد | credential جدا stt در bundle app و واگذاری امضاشده music؛ هش کامل مدل و شارژ سهمیه تصمیم مالک | سقف دیسک سرویس 2000000000 بایت و مدل بالای سقف رد و threads=1 و worker جدا حداکثر هسته واقعی و صف حداکثر 64 و هر instance حداکثر 4 و لغو فوری و حذف ویس و متن بی‌لاگ و بی‌کش؛ اثبات یکی بودن فایل هش‌شده با fa حل‌شده بایندینگ باز صریح؛ موتور fake فقط شبیه‌ساز محلی و در production رد |
| دور 2 stt پس از REJECT checkpoint 100 | stt و music؛ مدت و سقف و لغو | هیچ مقصد بیرونی تازه‌ای نیست و دانلود مدل انجام نشد | credential جدا stt و واگذاری امضاشده music و scope دقیق music/voice-search؛ هش کامل مدل و شارژ سهمیه تصمیم مالک | مدت واقعی از نمونه WAV سازگار یا بسته Opus یا فریم MP3 و رد هدر جعلی و تسویه هرگز زیر اعلام معتبر و worker حداکثر هسته واقعی و صف 64 و هر instance 4 و لغو فوری worker و آزادسازی رزرو؛ relay و ack CreatorBot و بایندینگ fa باز صریح |

## موج 1 APIهای تازه (toolkit و validation و links و صف telegram)

| اتصال | مالک و هدف | مقصد و داده | credential و چرخش | سقف و redirect |
|---|---|---|---|---|
| toolkit | toolkit؛ محاسبه قطعی ایرانی و تقویم | هیچ مقصد بیرونی ندارد؛ ورودی فقط همان درخواست و ذخیره نمی‌شود | credential مصرف‌کننده از کلید API؛ کلید provider ندارد | سهمیه واحد روزانه جدا و fail-closed، سقف ورودی هر endpoint، ترافیک یک‌بار با report_id یکتا |
| DNS MX validation | validation؛ بررسی وجود MX دامنه ایمیل | resolver سیستم فقط برای نام دامنه ایمیل؛ ایمیل کامل و شماره و IP به بیرون نمی‌رود | ندارد؛ استثنای امضای قالب‌دار USE-13 برای DNS عمومی | MXTimeout حداکثر 10 ثانیه و CacheTTL حداکثر 1 ساعت در config مرکزی، کش کوتاه هش‌دار بدون داده خام، خطای DNS نشانه نامشخص است نه مسدودسازی |
| فهرست CIDR validation | validation؛ نشانه VPN و پروکسی و دیتاسنتر | فایل یا config نگهداری‌شده اپراتور، بدون دانلود و ثبت‌نام | ندارد | فهرست خالی یعنی unknown صریح؛ سقف تعداد CIDR در validation config |
| links و تغییر مسیر عمومی | links؛ لینک کوتاه و QR و آمار کلیک | مقصد فقط https ثبت‌شده مالک لینک؛ سرور مقصد را fetch نمی‌کند و فقط 302 می‌دهد | مالکیت از credential؛ endpoint داخلی قطع فقط اپراتور پنل | ضد فیشینگ شامل نقطه پایانی و زیر دامنه کوتاه‌کننده و میزبان hex و octal و برچسب نامعتبر و گزارش تخلف با گزارشگر مالک و قطع سریع، آمار تجمیعی بدون IP و User-Agent خام، TTL انقضا و آمار 90 روزه، diskcap شامل آمار و سقف رکورد هر مالک و دامنه عمومی فقط https دامنه عمومی بدون مسیر و query و fragment |
| صف ارسال telegram | telegram؛ ارسال مشترک ربات‌های مصرف‌کننده | Bot API دقیقاً https روی api.telegram.org یا http فقط میزبان داخلی تک‌برچسب یا loopback ثبت‌شده، با گیت مرکزی در config و ساخت sender و پیش از ارسال و رد هر هاست و credential و مسیر و query و fragment و پورت دیگر؛ متن مهرشده تا پایان کار | توکن بات هر مصرف‌کننده write-only و مهرشده AES-GCM با کلید env اپراتور و هرگز به هاست دلخواه و در پاسخ و لاگ و خطا نمی‌رود؛ چرخش با ثبت دوباره بات | سقف پاسخ 1 MiB و timeout و retry فقط با retry_after سقف‌دار و بات‌سراسری، تلاش دقیقاً 5، اولویت و سقف نرخ چت و گروه و سقف ستاره روزانه و سهمیه واحد جدا و ادعای idempotency پیش از شارژ و fail-closed؛ fake فقط شبیه‌ساز محلی برچسب‌دار و در production رد و پیش‌فرض صف خاموش |
| Redis و Mongo موج 1 | هر 4 بخش؛ سهمیه و رکورد لینک و اعتراض و صف | شبکه خصوصی infra و باس با هویت جدا toolkit و validation و links و telegram | credential جدا هر هویت؛ چرخش با bundle هویت | diskcap سقف 2000000000 بایت، TTL و retention هر رکورد، داده حساس خام ذخیره نمی‌شود |
