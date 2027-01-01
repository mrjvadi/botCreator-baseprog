# baseProg

پلتفرم سرویس‌محور در Go: هر قابلیت (قیمت ارز، خبر، فیلم، …) یک **سرویس** خودکفاست که
منطقش یک بار نوشته می‌شه و از دو درگاه در دسترسه:

- **HTTP** — برای مشتریان خارجی (فروش وب‌سرویس)
- **NATS** (request-reply با [micro](https://pkg.go.dev/github.com/nats-io/nats.go/micro)) — برای سرویس‌های داخلی روی زیرساخت خودت

هر سرویس می‌تونه چند **ایجنت** (worker پس‌زمینه) داشته باشه که داده رو تازه نگه می‌دارن
و تغییرات رو روی NATS منتشر می‌کنن. یک ایجنت می‌تونه دوره‌ای (REST polling) باشه یا
یک اتصال دائمی (WebSocket) که همیشه روشنه و push دریافت می‌کنه — هر دو یک اینترفیس‌ان
(`core.Agent`)، `Scheduler` فرقی بینشون نمی‌ذاره.

**هر سرویس کانفیگ خودشو از env می‌خونه** — نه اینکه `main.go` مقداری رو از یک
struct مشترک بگیره و دستی به سرویس پاس بده. اضافه‌کردن سرویس جدید یعنی یک
`reg.Register(...)`؛ چیزی درباره‌ی متغیرهای env اون سرویس لازم نیست در `main.go` یا
`internal/platform/config` دونسته بشه.

مرجع کامل endpoint ها (درخواست/پاسخ/کدهای خطا، هم HTTP هم NATS) در
**[API.md](API.md)**. اگه فقط با **NATS** کار می‌کنی، برای هر سرویس یک
راهنمای مستقل و متمرکز روی NATS هم هست: **[docs/README.md](docs/README.md)**.

## اجرا

فایل `.env` آماده در مخزن نیست و secret نمونه‌ای هم نیست؛ از
`.env.example` بسازش و مقدارهای قوی خودت را بگذار —
`go run ./cmd/server` خودکار می‌خونتش، نیازی به export دستی نیست. متغیرهای محیط واقعی همیشه اولویت دارن (اگه از قبل `HTTP_ADDR` رو
export کرده باشی، مقدار `.env` نادیده گرفته می‌شه).

```sh
go run ./cmd/server
```

### زیرساخت توسعه (Docker Compose)

پیش از compose، `bash scripts/bus-provision.sh` هویت‌های جدا و TLS و
کانفیگ ACL باس را در `bus-secrets/` می‌سازد (gitignored؛ app فقط bundle
`identities/app` را می‌گیرد). `docker compose up -d` باس TLS با هویت
per-service، Dragonfly، MongoDB و Elasticsearch احراز هویت‌دار را فقط
روی شبکه‌های خصوصی compose بالا می‌آورد؛ رمزهای زیرساخت در `.env`
اجباری‌اند. برای توسعه:

```sh
docker compose --profile local up -d
go run ./cmd/server
```

پروفایل `local` یعنی nats و elasticsearch فقط محلی‌اند؛ روی سرور
با `docker-compose.server.yml` هرگز بالا نمی‌آیند و URL آن‌ها هم
به کانتینر غایب اشاره نمی‌کند. پورت‌های محلی فقط روی 127.0.0.1
هستند: app روی 8090 و 8095، باس روی 4422 و پنل روی 8091. هر
سرویس healthcheck واقعی و restart یکدست `unless-stopped` و لاگ
چرخان سقف‌دار زیر سقف دیسک 2000000000 بایت دارد.

`docker compose down -v` هم همه‌چیز رو (همراه با volume ها) پاک می‌کنه.

متغیرهای پلتفرمی (`internal/platform/config`):

| متغیر | پیش‌فرض | توضیح |
|---|---|---|
| `HTTP_ADDR` | `:8090` در compose | آدرس HTTP |
| `NATS_URL` | `tls://127.0.0.1:4422` محلی | باس TLS با هویت جدا؛ اتصال بی‌هویت ممنوع است |
| `ROLE` | `all` | `all` \| `worker` \| `api` — پایین توضیح داده شده |

بقیه‌ی متغیرها مال خودِ سرویس currency‌ان (جدول پایین) — هر سرویس جدیدی که اضافه بشه
متغیرهای خودشو همون‌جا مستند می‌کنه، نه اینجا.

### مقیاس‌پذیری: جدا کردن worker از api

با `ROLE` می‌شه یک باینری رو به دو نقش مجزا تقسیم کرد — چون Store روی Redis
مشترکه (نه in-memory)، این تقسیم امن و درسته:

- **`ROLE=worker`** — فقط agent ها رو اجرا می‌کنه (fetch از tgju، اتصال WS به
  Wallex/Tabdeal) و می‌نویسه تو Redis. هیچ HTTP/NATS سرو نمی‌کنه. این رو
  **تک‌نمونه** نگه دار — چندتاش کردن فقط بار اضافه رو صرافی‌ها می‌ذاره
  (هر نمونه یک اتصال WS جدا و مستقل به Wallex/Tabdeal می‌زنه)، بدون هیچ
  فایده‌ای، چون همه دارن یک داده رو تو یک Redis می‌نویسن.
- **`ROLE=api`** — فقط HTTP gateway و NATS رو اجرا می‌کنه، فقط از Redis
  می‌خونه، هیچ اتصال خروجی به منابع نداره. **این رو هر چقدر لازم شد
  چندنمونه بالا ببر** (پشت لود بالانسر برای HTTP؛ برای NATS خودِ
  `nats.go/micro` با queue group بین نمونه‌ها بار رو پخش می‌کنه).
- **`ROLE=all`** (پیش‌فرض) — همون رفتار تک‌پروسه‌ی قبلی؛ برای dev محلی یا
  دیپلوی‌های کوچیک که نیازی به مقیاس جدا نداره.

```sh
# یک worker، چند api پشت یک Redis مشترک
ROLE=worker REDIS_URL=redis://redis:6379/0 go run ./cmd/server &
ROLE=api HTTP_ADDR=:8080 REDIS_URL=redis://redis:6379/0 go run ./cmd/server &
ROLE=api HTTP_ADDR=:8081 REDIS_URL=redis://redis:6379/0 go run ./cmd/server &
```

این تقسیم فقط برای سرویس‌هایی درسته که state‌شون خارجی و مشترکه (مثل
currency روی Redis) — سرویسی که هنوز state رو in-memory نگه می‌داره، بین
نمونه‌های `api` دیتای متفاوت نشون می‌ده.

### دیپلوی روی سرور (Docker Compose)

`Dockerfile` یک build دو مرحله‌ایه (کامپایل داخل `golang:1.25-alpine`،
باینری نهایی روی `alpine`، بدون نیاز به نصب Go روی هاست) و `docker-compose.yml`
یک سرویس `app` هم داره که همون ایمیج رو با بقیه‌ی زیرساخت (nats/dragonfly/mongo/
elasticsearch) بالا میاره:

```sh
docker compose up -d --build
```

**روی سرور تولید** app به شبکه پروژه دیگری وصل نمی‌شود:
`docker-compose.server.yml` فقط دو شبکه خارجی اختصاصی `baseprog_bus`
(فقط endpoint باس TLS و هویت‌های نام‌برده) و `baseprog_edge` (فقط
reverse proxy برای CDN) را می‌گیرد؛ Mongo و Dragonfly فقط روی شبکه
خصوصی `infra` با احراز هویت‌اند و Elasticsearch روی سرور شروع نمی‌شود.
ساخت شبکه‌ها، credential و گواهی واقعی و NATS سرور با کانفیگ ACL
تولیدشده عملیات صریح مالک است؛ تا اثبات آن روی سرور واقعی انتشار روی
باس و شبکه مشترک بسته می‌ماند. `scripts/deploy.sh` این override را
اعمال می‌کند، NATS محلی compose را بالا نمی‌آورد (`--no-deps`) و پیش از
build، URL برابر `tls://`، bundle دقیق app و نبود توکن‌های حذف‌شده و
plaintext override را روی سرور چک می‌کند. استقرار اتمیک است
(ADMIN-20): tar با checksum sha256 روی سرور تایید و در
`releases/<id>` باز می‌شود، زیر قفل deploy از volumeها backup
سقف‌دار گرفته می‌شود، `current` با symlink عوض می‌شود، سلامت
`/readyz` چک می‌شود و در شکست، release و ایمیج قبلی خودکار
برمی‌گردد. فایل حذف‌شده نسخه تازه روی سرور نمی‌ماند و
`.env.example` همراه release می‌رود ولی `.env` هرگز نه.
`scripts/backup.sh` و `scripts/restore.sh` پشتیبان و بازیابی
volumeها را با checksum و prune سقف‌دار انجام می‌دهند. backup
ناموفق یا گمشده deploy را پیش از چرخش `current` می‌بندد و
بلعیده نمی‌شود؛ `backup.sh` پیش از نوشتن اندازه volume و
backupهای نگه‌داشته و برآورد archive تازه را با سقف
2000000000 بایت هر سرویس چک می‌کند و نزدیک سقف (مثل mongo در
97.8 درصد) fail-closed رد می‌کند و چیزی نمی‌نویسد؛ `restore.sh`
بدون فایل sidecar checksum archive را رد می‌کند. `/readyz`
فقط Redis را چک می‌کند و در پاسخ صریح می‌گوید Mongo و NATS
چک نشده‌اند؛ سلامت کل پلتفرم از healthcheck هر سرویس است.

```sh
DEPLOY_SSH_WRAPPER=~/.deploy/ssh_XXXXX.sh \
DEPLOY_REMOTE_DIR=/opt/baseprog \
bash scripts/deploy.sh
```

این اسکریپت — دقیقاً مثل معادلش تو پروژه‌ی antispam — **هیچ‌وقت `.env` رو
sync نمی‌کنه**، نه موقع پک‌کردن، نه موقع extract روی سرور؛ فقط چک می‌کنه
`.env` سمت سرور از قبل هست و کلیدهای لازم (`API_KEYS` قوی، `NATS_URL` با TLS، `BASEPROG_BUS_IDENTITY_DIR_HOST` و رمزهای زیرساخت قوی) درستن؛ مقدار نمونه یا کوتاه deploy را پیش از build رد می‌کنه (LAW-BASEPROG-AUTH-08). اولین بار که روی یک سرور جدید دیپلوی
می‌کنی، باید همون `.env` واقعی رو یک‌بار، خارج از این اسکریپت، مستقیم از
stdin به سرور پایپ کنی (نه به‌عنوان آرگومان command، که تو تاریخچه/process
list می‌مونه):

```sh
cat .env | bash ~/.deploy/ssh_XXXXX.sh "cat > /opt/baseprog/.env"
```

بعدش هر دیپلوی بعدی همون `.env` سرور رو دست‌نخورده نگه می‌داره.

## HTTP Gateway (auth، rate limit، متر مصرف)

هر endpoint‌ی HTTP (به‌جز `/healthz`) نیاز به هدر `X-API-Key` داره — بدون
کلید یا با کلید نامعتبر، `401` برمی‌گرده. کلیدهای قدیمی از `API_KEYS` خونده می‌شن
(فرمت `key:plan,key:plan`؛ هیچ مقدار نمونه‌ای در `.env.example` نیست و هر کلید
دست‌کم 32 نویسه تصادفی است — مقدار نمونه یا کوتاه شروع را رد می‌کند). هر پلن یک سقف درخواست در دقیقه داره (`free`: 30، `pro`:
600) که با Redis (`REDIS_URL`) اجرا می‌شه — رد شدن از سقف `429` با هدر
`Retry-After` برمی‌گردونه. هر درخواست مجاز هم در Redis شمارش می‌شه
(`usage:{key}:{service}/{endpoint}:{تاریخ}`) برای صورتحساب آینده.

**اگه Redis در دسترس نباشه**: auth همچنان اجرا می‌شه (به Redis وابسته
نیست)؛ فقط rate limit و متر مصرف غیرفعال می‌شن (fail-open) — یک قطعی
Redis نباید ترافیک واقعی رو مسدود کنه، وقتی auth از قبل کنترل دسترسی رو
انجام داده.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/latest"
```

روی NATS هم همین کلید و scope و سهمیه اعمال می‌شود، به‌علاوه هویت
credential جدا و envelope امضاشده مصرف‌کننده نام‌برده
(LAW-BASEPROG-INTERNAL-12)؛ endpoint داخلی و admin فقط delegation
امضاشده پنل را می‌پذیرند و اتصال بی‌هویت ممنوع است.

## سرویس currency

> این سرویس اولین دامنه‌ی «Data Hub»ـه — رجیستریِ منابع، سلامتِ زنده،
> کیفیتِ داده، و تجمیعِ چندمنبعی، جدا از توضیحِ معماریِ پایه‌ای زیر، در
> [ARCHITECTURE.md](ARCHITECTURE.md)، [PROVIDERS.md](PROVIDERS.md)، و
> [DATA_QUALITY.md](DATA_QUALITY.md) مستند شدن.

سه ایجنت مستقل روی یک **cache مشترک روی Redis** می‌نویسن (`REDIS_URL`، پیش‌فرض
`redis://127.0.0.1:6379/0`) — هر کدوم با پیشوند خودشون تا با هم تداخل نکنن — و
قیمت‌های تغییرکرده رو روی `currency.symbol.price_changed.v1` منتشر می‌کنن. درخواست‌ها
همیشه از cache جواب می‌گیرن، نه مستقیم از منبع. چون سه ایجنت هم‌زمان روی یک
کلید می‌تونن بنویسن، مقایسه‌ی «قیمت عوض شده یا نه» با یک **اسکریپت Lua اتمیک**
داخل خودِ Redis انجام می‌شه (نه GET-سپس-مقایسه-سپس-SET از سمت Go، که بین دو تا
call یک race window داره) — جزئیاتش تو `internal/services/currency/store.go`
مستنده. این یعنی Redis رو بین چند نمونه از این سرویس هم می‌شه مشترک کرد؛ داده
هم با ری‌استارت پروسه از بین نمی‌ره.

| ایجنت | نوع | منبع | پیشوند کلید | متغیر(های) env |
|---|---|---|---|---|
| `tgju-fetcher` | REST polling | [tgju.org](https://www.tgju.org/) — دلار، ارزها، طلا، سکه، انس، چند کریپتوی مرجع (~963 قلم، یک‌جا) | بدون پیشوند (مثلاً `price_dollar_rl`) | `TGJU_URL`, `FETCH_INTERVAL` |
| `wallex-ws` | **اتصال دائمی (Socket.IO)** | [Wallex](https://developers.wallex.ir/) — کانال `all@price`: یک subscribe، push لحظه‌ای برای همه‌ی جفت‌ارزهای کریپتو | `wallex_` (مثلاً `wallex_btctmn`) | `WALLEX_WS_URL` |
| `tabdeal-ws` | **اتصال دائمی (WebSocket)** | [Tabdeal](https://docs.tabdeal.org/) — یک اتصال، یک SUBSCRIBE دسته‌جمعی برای همه‌ی `TABDEAL_SYMBOLS` (این صرافی stream همه‌بازاره نداره) | `tabdeal_` (مثلاً `tabdeal_btcirt`) | `TABDEAL_WS_URL`, `TABDEAL_SYMBOLS` |

اگه اتصال WS قطع بشه، همون ایجنت با تأخیر `WS_RECONNECT_DELAY` (پیش‌فرض `5s`) دوباره
وصل می‌شه — این رفتار مستقیماً از طراحی `core.Agent`/`Scheduler` میاد: وقتی `Run` به
هر دلیلی برگرده، Scheduler دوباره صداش می‌زنه؛ نیازی به منطق reconnect جدا نبود.

> **محدودیت داده‌ی هر منبع** — tgju همه‌چی رو (high/low/تغییر روزانه) می‌ده. Wallex از
> طریق WS فقط قیمت لحظه‌ای + درصد تغییر 24ساعته می‌فرسته (بدون high/low، برخلاف
> REST قبلی‌اش). Tabdeal از طریق WS فقط اردربوک می‌ده (بدون معامله‌ی واقعی) —
> قیمتش میانگینِ بهترین bid/ask ـه، نه آخرین معامله. این trade-off آگاهانه‌ست: در ازای
> داده‌ی لحظه‌ای و همیشه‌روشن، بعضی فیلدهای فرعی از دست می‌رن.

### واحد پول هر قیمت (`currency` روی `Quote`)

هر `Quote`ای که ذخیره می‌شه یک فیلد `currency` هم داره — `"IRT"` (تومان)،
`"IRR"` (ریال)، یا `"USD"` — وقتی با اطمینان معلومه، وگرنه غایب می‌مونه
(هیچ‌وقت حدس زده نمی‌شه). **هر قیمتِ بازار ایران، از هر منبعی، همیشه به
تومان ذخیره می‌شه** — این یک تصمیم معماریه، نه فقط رفتار پیش‌فرضِ
تبدیل در لایه‌ی API: چون یک عدد خام به‌تنهایی مبهمه (قیمت‌های ریالیِ خامِ
tgju و قیمت‌های تومانیِ صرافی‌ها برای یک دارایی یکسان دقیقاً 10 برابر با
هم فرق دارن)، این نرمال‌سازی همون لحظه‌ی دریافت از منبع انجام می‌شه، نه
اینکه هر مصرف‌کننده مجبور باشه خودش یادش بمونه تبدیل کنه.

- کلیدهای tgju: `currencyForKey` (در `tgju.go`) اول واحد خام رو تشخیص
  می‌ده — از `config/currency-symbols.yaml` (اگه کلید منبعِ یکی از 178
  نماد دسته‌بندی‌شده باشه)، وگرنه سه الگوی نام‌گذاریِ تأییدشده: پسوند
  `-irr`/`_irr` یعنی ریال، پیشوند `crypto-` بدون پسوند irr یعنی دلار،
  پیشوند `price_` یعنی ریال. بعد `normalizeRialToToman` هر چیزی که
  «ریال» تشخیص داده شده رو ÷10 می‌کنه و به `"IRT"` تغییر تگ می‌ده — از
  جمله نرخ‌های ارزهای جهانی مثل `price_dollar_rl` که `convert.go` هم
  به‌عنوان مبنای تبدیل ازشون استفاده می‌کنه. باقی کلیدها (کالاهای
  جهانی، ...) بدون `currency` می‌مونن.
- کلیدهای `wallex_*`، `tabdeal_*`، `nobitex_*`، `bitpin_*`: همیشه
  `"IRT"` — همه‌ی این منابع همه‌چی رو تومانی گزارش می‌کنن (نوبیتکس با
  اینکه اسمِ نمادش `...IRT`ـه، مقدار خامش واقعاً ریاله و باید تقسیم بر
  10 بشه — با مقایسه‌ی زنده‌ی این جلسه در برابر نرخِ همزمانِ tgju تأیید
  شده، نه فرض‌شده).

`convert.go` هم به همین ترتیب روی **تومان** به‌عنوان مبنای تبدیل (hub)
حساب می‌کنه، نه ریال (`converter.rateToIRT`) — تبدیل بین هر دو ارز از
مسیر «هر دو طرف به تومان» رد می‌شه. `"IRR"` و `"IRT"` نسبت ثابت 1به10
دارن و همیشه در دسترسن، حتی بدون داده‌ی زنده.

این `currency` واحدِ **خامِ ذخیره‌شده**‌ست، نه لزوماً چیزی که `item`/`latest`
برمی‌گردونن: هر دو اندپوینت به‌صورت پیش‌فرض قیمت رو زنده به
`CURRENCY_DEFAULT_CURRENCY` (پیش‌فرض `IRT`) تبدیل می‌کنن — دقیقاً مثل
`/symbol` — مگر این‌که واحد خامِ کلید معلوم نباشه (اون‌وقت دست‌نخورده
برمی‌گرده) یا خودِ درخواست یک `currency` دیگه (یا یک `country` که به یک
`currency` تبدیل می‌شه) خواسته باشه؛ توضیح کامل و مثال‌ها در
[API.md](API.md#getpost-v1currencyitem) و
[API.md](API.md#getpost-v1currencylatest).

### چیدمان کلیدها در Redis (دسته‌بندی + تجمیع نمادها)

هر Quote یک فیلد روی یک هش Redis‌ـه، نه لزوماً یک هشِ کامل برای خودش —
`redisLocation` در `store.go` تصمیم می‌گیره کجا فیزیکی ذخیره بشه:

- **کلیدهایی که جزو کاتالوگ نماد هستن** (یکی از منابعِ یک نماد توی
  `config/currency-symbols.yaml`، مثلاً `crypto-bitcoin`/`wallex_btctmn`/`tabdeal_btcirt`
  هر سه‌شون منبع نماد `bitcoin`ان) روی **یک هشِ مشترک** می‌شینن:
  `currency:{دسته}:{SYMBOL}` — با یک جفت فیلدِ `{منبع}_price`/`{منبع}_json`
  به‌ازای هر منبع. یعنی `HGETALL currency:crypto:bitcoin` هر سه‌تا قیمتِ
  tgju/Wallex/Tabdealِ بیت‌کوین رو با هم نشون می‌ده، نه سه‌تا کلیدِ جدا. برای
  نمادهای تک‌منبعی (مثلاً `gold18`) هم همین اتفاق می‌افته — فقط با یک جفت
  فیلد، و اسمِ هش از کلید خام (`geram18`) به کد نماد (`gold18`) عوض می‌شه.
- **بقیه‌ی کلیدهای خام** (~600 کلید tgju که جزو هیچ نمادی نیستن — نرخ‌های
  صلیبی جهانی، فیوچرز/آپشن/صندوق IME، ...) هر کدوم یک هشِ جدا دارن، مثل
  قبل: `currency:{دسته}:{کلید خام}`.

دسته از `categoryForKey` (در `category.go`) میاد، دقیقاً به همون شکلی که
`currency` روی `Quote` تعیین می‌شه: اول یک نگاشتِ تولیدشده (`tgjuKeyCategory`
در `categories.go`، از دسته‌های واقعیِ جست‌وجوی tgju — `internal_gold`,
`internal_currency`, `internal_coin`, `global_base_metals`,
`global_precious_metals`, `global_commodity`)، بعد چند الگوی نام‌گذاریِ
تأییدشده برای بقیه‌ی کلیدها. برای نمادهای تجمیع‌شده، دسته از منبعِ اولش
مشتق می‌شه (`symbol_index.go`).

با ~970+ قیمتِ واقعی، یک `SCAN --pattern 'currency:*'` بدون این دو لایه یک
دیوار یک‌دست از کلیدهاست که چیزی از هم تشخیص نمی‌ده و هر دارایی چندمنبعی
(کریپتو) هم تیکه‌تیکه پخش شده. **این چیدمان کاملاً داخلیه** — هیچ اندپوینتی
(`item`/`latest`/`keys`/رویدادها) این پیشوندِ دسته یا تجمیعِ نماد رو
نمی‌بینه، همه‌جا هنوز با اسم خامِ کلید کار می‌کنی (`item?key=wallex_btctmn`
عادی جواب می‌ده)؛ فقط محل فیزیکیِ داده توی Redis عوض شده.

```sh
# همه‌چیزِ بیت‌کوین (سه منبع) در یک هش
redis-cli -h 127.0.0.1 -p 6479 HGETALL currency:crypto:bitcoin

# به‌جای یک لیست 970تایی یک‌دست، حالا می‌شه هر دسته رو جدا مرور کرد
redis-cli -h 127.0.0.1 -p 6479 --scan --pattern 'currency:gold:*'
redis-cli -h 127.0.0.1 -p 6479 --scan --pattern 'currency:crypto:*'
redis-cli -h 127.0.0.1 -p 6479 --scan --pattern 'currency:fx:*' | wc -l
```

دسته‌های موجود (بر اساس دادهٔ واقعیِ tgju):

| دسته | یعنی چی | تعداد نمونه |
|---|---|---|
| `fx` | ارز/فارکس (ریالی) | ~292 |
| `option` | آپشن‌های IME | ~107 |
| `other` | هیچ الگوی معتبری تطبیق نداشت (حدس زده نشده) | ~260 |
| `crypto` | کریپتو (tgju + Wallex + Tabdeal) | ~84 |
| `commodity` | کالای جهانی (غیرفلز) | ~53 |
| `metal` | فلزات پایه/گران‌بها (غیر طلای ایران) | ~46 |
| `fund` | صندوق‌های IME | ~40 |
| `coin` | سکه | ~27 |
| `gold` | طلا (گرم 18/24، مثقال، انس) | ~21 |
| `index` | شاخص‌های بورس جهانی/داخلی | ~18 |
| `future` | فیوچرزهای IME | ~15 |
| `energy` | نفت/انرژی | ~3 |

> `other` این‌جا خیلی بزرگ‌تر از قبل شده (~67 → ~260) چون خودِ tgju از وقتی
> این جدول اولین بار نوشته شد نمادهای زیادی اضافه کرده (~756 → ~963 قلم)
> که با الگوهای نام‌گذاریِ فعلیِ `categoryForKey` (در `category.go`) تطبیق
> نمی‌کنن — دسته‌بندی‌شون فقط برای نمایش/مرور Redis‌ـه (بخش بعدی)، رو خروجیِ
> هیچ endpoint‌ای اثر نمی‌ذاره.

### HTTP

هر درخواست به هدر `X-API-Key` نیاز داره — به بخش "HTTP Gateway" بالا نگاه کن.

```sh
# قیمت دلار
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/item?key=price_dollar_rl"

# چند قلم انتخابی
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/latest?items=price_dollar_rl,price_eur,geram18,sekee"

# همه‌ی قیمت‌ها
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/latest"

# فهرست کلیدهای خام (هر منبع با کلید خودش)
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/keys"
```

### نمادها (یک قیمت تمیز، به هر واحدی که بخوای)

کلیدهای خام هر منبع اسم خودشونو دارن (`crypto-bitcoin` در tgju،
`wallex_btctmn` در Wallex، `tabdeal_btcirt` در Tabdeal). یک **کاتالوگ
نماد** — **`config/currency-symbols.yaml`، نه کد Go** — هر دارایی رو
زیر یک اسم یکسان (`bitcoin`, `ethereum`, `tether`, `usd`, ...) به کلید هر منبع وصل
می‌کنه. این فایل رو مستقیم دستی هم می‌شه ویرایش کرد (فقط ری‌استارت سرویس
لازمه، نه build) — جزئیات کامل هر فیلد بالای خودِ فایل مستنده.

**تبدیل واحد، زنده، نه یک ضریب ثابت** — این سرویس برای جاهای مختلف با
واحدهای مختلف استفاده می‌شه (یه جا دلار، یه جا یوان، یه جا تومان)، پس
هیچ نمادی یک واحد خروجیِ قفل‌شده نداره. هر منبع فقط واحد **خودش** رو در
YAML اعلام می‌کنه؛ وقتی درخواست میاد، قیمت هر منبع زنده به هر واحدی که
خواسته شده تبدیل می‌شه — با نرخ ارز *زنده‌ی خودِ همین پلتفرم*، نه یک
ضریب دستی: هر ارز جهانی که این سرویس دنبال می‌کنه (`USD`, `CNY`, `EUR`,
...) خودش یک نماد با یک منبع ریالیه، و همون قیمتِ زنده‌ش به‌عنوان نرخ
تبدیل استفاده می‌شه. یعنی همین یک نماد رو می‌شه یک‌جا دلاری خواست، یک‌جا
یوانی، بدون این‌که کسی مجبور باشه نرخ تبدیل رو دستی به‌روز نگه داره.

```sh
# فهرست نمادها (فقط تعداد منبع، بدون اسم منبع)
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbols"

# bitcoin به تومان (پیش‌فرض همین نماد) — {"symbol":"bitcoin","price":...,"currency":"IRT",...}
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbol?symbol=bitcoin"

# همون bitcoin، این‌بار به دلار — بدون هیچ تنظیم اضافه
curl -H "X-API-Key: <your-api-key>" -d '{"symbol":"bitcoin","currency":"USD"}' "localhost:8080/v1/currency/symbol"

# یا به یوان
curl -H "X-API-Key: <your-api-key>" -d '{"symbol":"bitcoin","currency":"CNY"}' "localhost:8080/v1/currency/symbol"

# حتی یک کلید خام تکی هم قابل تبدیله (نه فقط نمادهای چندمنبعی)
curl -H "X-API-Key: <your-api-key>" -d '{"key":"price_dollar_rl","currency":"USD"}' "localhost:8080/v1/currency/item"
```

منابعی که واحد بومی‌شون فرق داره (مثلاً bitcoin: tgju دلاری، Wallex/Tabdeal
تومانی) قبل از میانگین‌گیری همه به همون یک واحدِ درخواستی تبدیل می‌شن —
نه این‌که یکی‌شون کنار گذاشته بشه. `aggregate` هر نماد (توی YAML) هم
مشخص می‌کنه بعد از تبدیل چطور جمع بشن: `average` (پیش‌فرض)، `max`
(بالاترین)، یا `min` (پایین‌ترین).

**178 نماد** — تقریباً همه‌چیزِ tgju (طلا، سکه، تقریباً همه‌ی ارزهای دنیا) به‌علاوه
6 نماد کریپتوی چندمنبعی (`bitcoin`, `ethereum`, `tether`, `tron`, `paxg`, `ounce`).
فهرست کامل: `curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/symbols"`.

بخش tgju‌ی این کاتالوگ **دستی نوشته نشده** — قبلاً همین‌جوری بود (12 تا
نماد که خودم یکی‌یکی از سر کلیدهای tgju حدس زده بودم، مثلاً برای طلا فقط
3 تا از ~10 نوع واقعیش)، ولی معلوم شد خودِ tgju یک API رسمیِ
دسته‌بندی‌شده و برچسب‌دار داره (همونی که وب‌سایت خودشون هم استفاده می‌کنه):

```
https://api.tgju.org/v1/newsearch?module=markets.internal&batch=internal_gold
https://api.tgju.org/v1/newsearch?module=markets.internal&batch=internal_currency
https://api.tgju.org/v1/newsearch?module=markets.internal&batch=internal_coin
```

`internal/services/currency/gen` این سه دسته رو کامل (با صفحه‌بندی) می‌گیره،
با فید زنده‌ی قیمت (`ajax.json`) چک می‌کنه که واقعاً موجودن، و
`config/currency-symbols.yaml` رو خودکار می‌سازه — برچسب فارسی هر نماد
هم واقعیِ خودِ tgju‌ـه، نه چیزی که من حدس زده باشم. برای به‌روزرسانی (اگه
tgju نماد جدید اضافه کرد):

```sh
go run ./internal/services/currency/gen
```

نمادهای کریپتو (`bitcoin`/`ethereum`/`tether`/`tron`/`paxg`) دستی می‌مونن — چون
این‌که کدوم کلیدهای Wallex/Tabdeal «همون دارایی» یک کلید tgju‌ان، چیزی
نیست که از API دسته‌بندیِ tgju قابل استخراج باشه؛ generator اون‌ها رو
دست‌نخورده نگه می‌داره و فقط انتهای فایل اضافه‌شون می‌کنه. **توجه:
regenerate کردن کل فایل رو (شامل بخش دستی) از نو می‌نویسه** — هر
ویرایش دستی روی فایل (چه در بخش تولیدشده، چه در بخش کریپتو) با اجرای
بعدی از بین می‌ره؛ برای override دائمی، خودِ `internal/services/currency/gen/main.go`
رو ویرایش کن، نه فقط YAML خروجی رو.

داده‌ی خام هر منبع (برای تحلیل/مقایسه‌ی دستی) هنوز از `item`/`latest` با
کلید اصلی در دسترسه؛ `symbol` فقط خروجیِ نهاییِ آماده برای مشتریه.

### NATS (request-reply)

```sh
nats request svc.v1.currency.item '{"key":"price_dollar_rl"}'
nats request svc.v1.currency.latest '{"items":"price_dollar_rl,geram18"}'
nats request svc.v1.currency.symbol '{"symbol":"bitcoin"}'

# دریافت خودکار تغییر قیمت‌ها (push به‌جای pull)
nats subscribe currency.symbol.price_changed.v1
```

از Go:

```go
resp, _ := nc.Request("svc.v1.currency.item",
    []byte(`{"key":"price_dollar_rl"}`), 2*time.Second)
```

کلیدهای پرکاربرد از tgju: `price_dollar_rl` (دلار)، `price_eur`، `price_gbp`،
`price_aed`، `geram18`، `geram24`، `mesghal`، `sekee`، `nim`، `rob`، `ons`،
`crypto-bitcoin`، `crypto-tether-irr`.

کلیدهای Wallex نمونه: `wallex_btctmn`، `wallex_usdttmn`، `wallex_ethtmn` —
فهرست کامل با `curl localhost:8080/v1/currency/keys` (فیلتر با `grep wallex_`).
چون این‌ها push-based‌ان، فقط کلیدهایی که واقعاً یک بار تیک خوردن در `/keys` دیده
می‌شن — بلافاصله بعد از boot ممکنه بعضی‌ها هنوز نیومده باشن.

کلیدهای Tabdeal: `tabdeal_btcirt`، `tabdeal_ethirt`، `tabdeal_usdtirt`،
`tabdeal_trxirt`، `tabdeal_paxgirt`، `tabdeal_btcusdt`، `tabdeal_ethusdt`
(قابل تنظیم با `TABDEAL_SYMBOLS`).

### متغیرهای env این سرویس

| متغیر | پیش‌فرض |
|---|---|
| `TGJU_URL` | `https://call1.tgju.org/ajax.json` |
| `FETCH_INTERVAL` | `1m` |
| `WALLEX_WS_URL` | `wss://api.wallex.ir/socket.io/?EIO=4&transport=websocket` |
| `TABDEAL_WS_URL` | `wss://api1.tabdeal.org/stream/` |
| `TABDEAL_SYMBOLS` | `BTCIRT,ETHIRT,USDTIRT,TRXIRT,PAXGIRT,BTCUSDT,ETHUSDT` |
| `WS_RECONNECT_DELAY` | `5s` |
| `REDIS_URL` | `redis://127.0.0.1:6379/0` — **الزامی**؛ اگه در دسترس نباشه سرویس بالا نمیاد |
| `MONGO_URL` | `mongodb://127.0.0.1:27017/baseprog` — اختیاری، فقط برای تاریخچه (پایین) |

### تاریخچه‌ی قیمت (MongoDB)

Redis فقط «آخرین قیمت» هر کلید رو نگه می‌داره — قیمت‌های قبلی جای نوشتن جدید
پاک می‌شن. برای اینکه تاریخچه‌ی تغییرات از بین نره، `UpsertAll` به‌ازای هر
قیمتِ واقعاً تغییرکرده یک رکورد هم توی MongoDB (`price_history` collection)
می‌نویسه — کاملاً best-effort: اگه Mongo در دسترس نباشه، فقط این ویژگی
غیرفعال می‌شه (لاگ می‌شه)، سرویس اصلی (که به Redis وابسته‌ست، نه Mongo)
عادی کار می‌کنه.

تاریخچه از HTTP و NATS هم قابل خواندنه؛ خروجی از جدید به قدیمه، `limit`
پیش‌فرض 100 و حداکثر 1000 است:

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/currency/history?key=tabdeal_btcirt&limit=20"
nats request svc.v1.currency.history '{"key":"tabdeal_btcirt","limit":20}'
```

```sh
docker exec baseprog-mongo-1 mongosh baseprog --eval 'db.price_history.find({symbol:"tabdeal_btcirt"}).sort({recorded_at:-1}).limit(5)'
```

## سرویس news

این سرویس خبرها را در پس‌زمینه از Google News RSS، GDELT، RSSهای رسمی و
providerهای لایسنس‌دار اختیاری کشف می‌کند. کاتالوگ اولیه در
`config/news-feeds.json` است و قابل گسترش است؛ «جهانی» به معنی مجموعه‌ای
چندزبانه و قابل تنظیم است، نه تضمین پوشش تمام خبرهای اینترنت.

لینک provider فقط برای discovery است. crawler صفحه عمومی ناشر را با کنترل
robots، محدودیت SSRF/redirect/حجم و فاصله درخواست هر host واکشی می‌کند و متن
و HTML پاک‌سازی‌شده را در collection `articles` ذخیره می‌کند. تصویر JPEG، PNG
یا WebP تا 10 MiB با SHA-256 در GridFS bucket `news_media` deduplicate می‌شود.
paywall، login، CAPTCHA یا robots هرگز دور زده نمی‌شوند؛ در این موارد metadata
با وضعیت صریح ذخیره می‌شود. نگهداری یا بازنشر متن و تصویر همچنان تابع مجوز و
شرایط ناشر است.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/latest?limit=5"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/search?q=economy&language=en&limit=20"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/news/item?id=<sha256-id>"
```

```sh
nats request svc.v1.news.latest '{"limit":5}'
nats request svc.v1.news.search '{"q":"economy","language":"en","limit":20}'
nats request svc.v1.news.item '{"id":"<sha256-id>"}'
nats subscribe events.news.updated
```

`latest` و `search` فقط MongoDB محلی را query می‌کنند و هیچ provider خارجی در
مسیر درخواست کاربر فراخوانی نمی‌شود. خروجی list/search از نوع summary است و
`content_text`/`content_html` فقط از `item` برمی‌گردد. پاسخ‌های summary ده ثانیه
در Redis cache می‌شوند.

وضعیت‌های استخراج: `metadata_only`، `extracted`، `robots_denied`، `paywalled`،
`unsupported` و `failed`.

### کش Redis جلوی خواندن‌ها

`latest` هر بار یک `Find`+`sort`+`limit` روی Mongo می‌زنه — چون مقاله‌ها
فقط هر `NEWS_FETCH_INTERVAL` عوض می‌شن، پاسخ این endpoint به مدت 10 ثانیه
(`cacheTTL` در `service.go`) توی Redis کش می‌شه (کلید `news:latest:{limit}`).
مثل rate limiter، این هم best-effort: بدون Redis فقط کش غیرفعال می‌شه، هر
درخواست مستقیم می‌ره سراغ Mongo.

### متغیرهای env این سرویس

| متغیر | پیش‌فرض |
|---|---|
| `MONGO_URL` | `mongodb://127.0.0.1:27017/baseprog` — **الزامی**؛ اگه در دسترس نباشه سرویس بالا نمیاد |
| `NEWS_PROVIDERS` | `google,rss,gdelt`؛ گزینه‌ها: `google,rss,gdelt,guardian,newsapi,eventregistry,hackernews` |
| `NEWS_FEEDS_FILE` | `config/news-feeds.json` |
| `NEWS_FETCH_INTERVAL` | `5m` |
| `NEWS_CYCLE_TIMEOUT` | `4m` |
| `NEWS_MAX_ITEMS_PER_FEED` | `100` |
| `NEWS_FETCH_CONCURRENCY` | `8` |
| `NEWS_HOST_DELAY` | `1s` |
| `NEWS_HTTP_TIMEOUT` | `15s` |
| `NEWS_USER_AGENT` | شناسه crawler؛ در تولید با URL تماس واقعی تنظیم شود |
| `GUARDIAN_API_KEY` / `NEWSAPI_API_KEY` / `EVENT_REGISTRY_API_KEY` | فقط برای provider اختیاری متناظر |
| `NEWS_URL` | endpoint قدیمی Hacker News، فقط با `NEWS_PROVIDERS=hackernews` |
| `REDIS_URL` | `redis://127.0.0.1:6379/0` — اختیاری، فقط برای کش `latest` |

## سرویس movies

سرویس movies کاتالوگ metadata فیلم را از TMDB در agent پس‌زمینه sync می‌کند:
trending، now-playing، upcoming و movie changes با cursor پایدار Mongo و overlap
پیش‌فرض 48 ساعت. هر چرخه snapshot محدود refresh می‌شود تا پرچم‌های trending و
upcoming stale نمانند. اگر token تنظیم نشده باشد ingestion خاموش است، ولی
endpointهای local روی داده موجود همچنان کار می‌کنند.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/movies/latest?region=US&limit=10"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/movies/search?q=matrix&person=Keanu"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/movies/item?id=603"
nats request svc.v1.movies.trending '{"region":"US","limit":10}'
nats subscribe events.movies.updated
```

`latest`، `upcoming`، `trending`، `search` و `changes` summary برمی‌گردانند؛
`item` شامل overview و JSON canonical ژانر/credits است. تمام searchها از Mongo
local انجام می‌شوند و هیچ provider خارجی در request path نیست. URL پوستر و
backdrop متعلق به TMDB است و فایل تصویر یا فیلم در این plan mirror نمی‌شود.

> This product uses the TMDB API but is not endorsed or certified by TMDB.

| متغیر | پیش‌فرض |
|---|---|
| `TMDB_READ_ACCESS_TOKEN` | خالی؛ برای ingestion لازم است و نباید log/commit شود |
| `TMDB_API_URL` | `https://api.themoviedb.org/3` |
| `MOVIES_REGION` | `US` |
| `MOVIES_LANGUAGE` | `en-US` |
| `MOVIES_FETCH_INTERVAL` | `30m` |
| `MOVIES_PAGE_LIMIT` | `3` برای هر feed/changes |
| `MOVIES_CYCLE_TIMEOUT` | `5m` |
| `MOVIES_CHANGE_OVERLAP` | `48h` |
| `MOVIES_HTTP_TIMEOUT` | `15s` |
| `MOVIES_ENABLED_SOURCES` | `tmdb` |

## سرویس music

سرویس music کاتالوگ metadata موسیقی (release، recording/track، artist) را با
شناسه‌های پایدار MusicBrainz (MBID) در agent پس‌زمینه sync می‌کند: جست‌وجوی
release در یک پنجره‌ی تاریخ با هم‌پوشانی پیش‌فرض 72 ساعته، جزئیات هر release
(هنرمندان، لیبل، trackها) و متادیتای کاور از Cover Art Archive. cursor چرخه
در Mongo نگه‌داری می‌شود تا restart یا چند instance API پنجره را گم نکنند.
اگر `MUSIC_PROVIDER` خالی/`none` باشد، ingestion خاموش است ولی endpointهای
local روی داده موجود همچنان کار می‌کنند.

MusicBrainz یک کاتالوگ community-maintained با نرخ محدود (پیش‌فرض مؤدبانه
1 درخواست بر ثانیه، غیرقابل تنظیم) است، نه یک stream کامل و real-time همه‌ی
موسیقی جهان؛ این سرویس به‌صراحت افزایشی (incremental) و محدود به scope
تنظیم‌شده (`MUSIC_RELEASE_SCOPE`) عمل می‌کند. هیچ صدا، متن ترانه یا تصویر
کاور baینری دانلود/mirror نمی‌شود — فقط URL متادیتا از Cover Art Archive ذخیره
می‌شود.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/music/latest?country=US&limit=10"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/music/search?q=fixture&artist=Fixture"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/music/release?id=<mbid>"
nats request svc.v1.music.artist '{"id":"<mbid>"}'
nats subscribe events.music.updated
```

`latest` و `search` خلاصه‌ی release (عنوان، هنرمندان، تاریخ، کشور، زبان،
لیبل، URL کاور) را با فیلترهای `q`/`title`/`album`، `artist`، `label`،
`isrc`، `country`، `language`، `from`/`to` و حداکثر `limit=200` برمی‌گردانند؛
`release` علاوه بر آن لیست trackهای کامل را هم می‌دهد. `recording` و
`artist` رکورد کامل با MBID می‌خواهند. تمام این handlerها فقط MongoDB/Redis
محلی را می‌خوانند — هیچ‌کدام هنگام درخواست کاربر به MusicBrainz وصل نمی‌شوند.
`changes` تاریخچه‌ی خلاصه‌ی تغییرات ingestion را برمی‌گرداند. رویداد
`events.music.updated` فقط `ReleaseSummary`های تغییریافته را منتشر می‌کند.

> Metadata از MusicBrainz (CC0 با attribution) و Cover Art Archive تأمین
> می‌شود؛ این محصول توسط MusicBrainz یا Cover Art Archive تأیید نشده است.

| متغیر | پیش‌فرض |
|---|---|
| `MUSIC_PROVIDER` | `musicbrainz`؛ خالی یا `none` ingestion را خاموش می‌کند |
| `MUSICBRAINZ_BASE_URL` | `https://musicbrainz.org/ws/2` |
| `MUSIC_COVERART_BASE_URL` | `https://coverartarchive.org` |
| `MUSIC_USER_AGENT` | الزامی برای ingestion؛ باید توصیفی و شامل contact باشد |
| `MUSIC_RELEASE_SCOPE` | خالی؛ فیلتر اختیاری Lucene روی جست‌وجوی release |
| `MUSIC_FETCH_INTERVAL` | `30m` |
| `MUSIC_CYCLE_TIMEOUT` | `5m` |
| `MUSIC_DATE_OVERLAP` | `72h` |
| `MUSIC_MAX_PAGES` | `1` صفحه‌ی 100تایی در هر چرخه |
| `MUSIC_HTTP_TIMEOUT` | `15s` |

## سرویس jokes

سرویس jokes جوک‌های چندزبانه (فارسی/انگلیسی) با مدیریت محتوا (moderation)،
شناسه‌ی پایدار (SHA-256 روی محتوا) و attribution منبع ارائه می‌کند: یک corpus
محلی فارسی (`data/jokes/fa.json`، مجوز/provenance مشخص) به‌علاوه دو provider
اختیاری انگلیسی (JokeAPI، icanhazdadjoke) که در agent پس‌زمینه sync می‌شوند و
روی محتوای تکراری (بین providerها یا بین چرخه‌ها) با شناسه‌ی محتوایی دیدوپ
می‌کنند. محتوای ناامن (`safe:false`) پیش‌فرض غیرقابل ذخیره و غیرقابل بازیابی
است — حتی با شناسه‌ی مستقیم — مگر `JOKES_ALLOW_UNSAFE=true` صراحتاً تنظیم شود.

**نکته‌ی معماری**: بر خلاف news/movies/music که search را هم از Mongo محلی
می‌خوانند، `search` در این سرویس Elasticsearch را می‌خواند، نه Mongo —
تصمیمی که بعد از plan 009 گرفته شد تا از موتور جست‌وجوی متن کامل واقعی
(از‌جمله تحلیل‌گر داخلی `persian` الاستیک برای stemming/stopword فارسی)
استفاده شود. Mongo همچنان منبع اصلی و کامل رکورد برای `item`/`random`/
`categories` است؛ هر بار sync، جوک‌های پذیرفته‌شده هم در Mongo upsert و هم
(با bulk API) در ایندکس Elasticsearch به‌روزرسانی می‌شوند. Elasticsearch یک
وابستگی اختیاری best-effort است (مثل تاریخچه‌ی Mongo سرویس currency): اگر
موقع بالا آمدن سرویس در دسترس نباشد، سرویس همچنان کامل بالا می‌آید و فقط
`search` خطای واضح (نه panic، نه سکوت) برمی‌گرداند تا وصل شود؛ `item`/
`random`/`categories` بدون تغییر کار می‌کنند چون فقط Mongo می‌خوانند.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/random?language=en&count=3"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/search?q=chicken&language=en"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/item?id=<content-id>"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/jokes/categories"
nats request svc.v1.jokes.random '{"language":"fa","count":1}'
nats subscribe events.jokes.updated
```

`random` و `search` هر دو `{"count": N, "jokes": [...]}` برمی‌گردانند و
با `language`، `category`، `safe` فیلتر می‌شوند؛ `search` علاوه بر آن `q`
(متن آزاد، روی Elasticsearch) و `limit`/`skip` (حداکثر 200) هم می‌پذیرد.
پاسخ‌های `random`/`search` به مدت کوتاهی (10 ثانیه، با هر ترکیب فیلتر در
کلید کش) در Redis کش می‌شوند. رویداد `events.jokes.updated` فقط جوک‌های
جدید/تغییریافته‌ی هر چرخه را منتشر می‌کند.

| متغیر | پیش‌فرض |
|---|---|
| `JOKES_PROVIDERS` | `corpus,jokeapi,icanhazdadjoke` |
| `JOKES_CORPUS_FILE` | `data/jokes/fa.json` |
| `JOKES_DEFAULT_LANGUAGE` | `en` (زبان پیش‌فرض وقتی `random` زبان نخواهد) |
| `JOKES_ALLOW_UNSAFE` | `false`؛ `true` تنها گزینه‌ی خاموش‌کردن فیلتر امنیتی |
| `JOKES_FETCH_INTERVAL` | `30m` |
| `JOKES_CYCLE_TIMEOUT` | `3m` |
| `JOKES_HTTP_TIMEOUT` | `15s` |
| `JOKES_USER_AGENT` | برای icanhazdadjoke الزامی؛ باید توصیفی باشد |
| `JOKEAPI_URL` | `https://v2.jokeapi.dev` |
| `JOKES_JOKEAPI_LANGUAGES` | `en` |
| `JOKES_JOKEAPI_AMOUNT` | `10` در هر چرخه |
| `ICANHAZDADJOKE_URL` | `https://icanhazdadjoke.com` |
| `JOKES_DADJOKE_PAGES` | `5` |
| `ELASTICSEARCH_URL` | `http://127.0.0.1:9250`؛ فقط `search` از آن می‌خواند |

## سرویس fortune

فال حافظ — یک قابلیت فرهنگی/سرگرمی، نه پیش‌بینی. کل دیوان حافظ از Ganjoor
(`api.ganjoor.net`، رایگان و بدون کلید) در یک agent پس‌زمینه sync می‌شه و
توی MongoDB می‌مونه؛ `hafez`/`daily`/`item`/`about` فقط از Mongo/Redis
محلی می‌خونن، هیچ‌کدوم وسط درخواست کاربر به Ganjoor وصل نمی‌شن. غزل خودِ
حافظ متن اصیل و public domain‌ـه؛ تفسیر (`Interpretation`) عمداً همیشه
خالیه — Ganjoor فیلدهای `poemSummary`/`coupletSummary` رو داره ولی مجوز
روشنی براشون معلوم نیست، پس طبق شرط STOP پلن 010 نادیده گرفته شدن به‌جای
اینکه بی‌مجوز کپی بشن.

هر پاسخ (`hafez`/`daily`/`item`) یک فیلد `disclaimer` ثابت داره: صراحتاً
می‌گه این یک قابلیت فرهنگی/سرگرمیه، نه توصیه‌ی پزشکی/مالی/حقوقی یا هر
تصمیم سرنوشت‌سازی. این فیلد هیچ‌وقت حذف نمی‌شه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/hafez"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/daily" -d '{"seed":"my-anon-id"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/item?id=ganjoor-1"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/fortune/about"
nats request svc.v1.fortune.hafez '{}'
```

- **`hafez`**: یک غزل کاملاً تصادفی (`crypto/rand`، بدون seed) — این
  انتخاب هیچ‌جا ذخیره یا منتشر نمی‌شه.
- **`daily`**: برای یک جفت (`seed`، تاریخ تقویمِ تهران) همیشه یک غزل
  ثابت برمی‌گردونه — دترمینیستیک، ولی `seed` (اختیاری، حداکثر 128 کاراکتر)
  فقط برای محاسبه‌ی ایندکس همون یک پاسخ به‌کار می‌ره؛ هیچ‌جا ذخیره
  نمی‌شه. بدون `seed`، فال روزانه‌ی مشترک (public) همه برمی‌گرده.
- **`item`**: یک غزل مشخص با `id` (مثل `ganjoor-1`).
- **`about`**: اطلاعات ثابت درباره‌ی منبع/مجوز/تعداد غزل‌ها/دلیل نبودِ
  تفسیر.

فقط sync (نه انتخاب‌های کاربر) روی `events.fortune.updated` منتشر می‌شه —
هر بار که محتوای دیوان واقعاً عوض بشه (با content-hash کانونی تشخیص داده
می‌شه، نه مقایسه‌ی مستقیم چون verses یک slice‌ـه)، نه هر انتخاب تصادفی.

| متغیر | پیش‌فرض |
|---|---|
| `FORTUNE_SOURCE_URL` | `https://api.ganjoor.net` |
| `FORTUNE_TIMEZONE` | `Asia/Tehran` (تاریخ `daily` روی همین تقویم محاسبه می‌شه) |
| `FORTUNE_SYNC_INTERVAL` | `24h` |
| `FORTUNE_SYNC_TIMEOUT` | `5m` |
| `FORTUNE_SYNC_CONCURRENCY` | `8` |
| `FORTUNE_HTTP_TIMEOUT` | `15s` |

## سرویس weather

سرویس درخواست‌محور، **بدون ایجنت پس‌زمینه** — بر خلاف بقیه‌ی سرویس‌ها، هیچ
sync/cache-warming‌ای در کار نیست: هر `geocode`/`current`/`forecast`
مستقیم Open-Meteo (رایگان، بدون کلید) رو صدا می‌زنه، و فقط پاسخ رو کوتاه
در Redis کش می‌کنه (نه یک کپی محلی مثل news/movies/music). قطعیِ Redis
fail-open است: بدون کش، هر درخواست مستقیم و تازه از provider جواب می‌گیره،
فقط کندتر.

> این سرویس داده‌ی پیش‌بینی/جوی عمومیه، نه منبع گواهی‌شده‌ی اضطراری —
> برای تصمیمات هوانوردی/دریایی/بحرانی مناسب نیست (`disclaimer` روی
> `current`/`forecast`).

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/geocode?name=Tehran"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/current?lat=35.7&lon=51.4"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/weather/forecast?lat=35.7&lon=51.4&days=5"
nats request svc.v1.weather.current '{"lat":35.7,"lon":51.4}'
```

- **`geocode`**: جست‌وجوی مکان با `name` (اجباری)، `count` (پیش‌فرض 10،
  سقف 50)، `language`. پاسخش شامل `id`‌ست که به‌جای `lat`/`lon` می‌شه
  مستقیم به `current`/`forecast` داد (`location_id`).
- **`current`**/**`forecast`**: یا `lat`+`lon` (محدوده‌ی معتبر) یا
  `location_id` (از `geocode`) — دقیقاً یکی از این دو، نه هردو نه هیچ‌کدوم.
  واحدها صریح و همیشه در پاسخ echo می‌شن: `temperature_unit`
  (`celsius`/`fahrenheit`)، `wind_speed_unit` (`kmh`/`mph`/`ms`/`kn`)،
  `precipitation_unit` (`mm`/`inch`)، `timezone`. `forecast` علاوه بر این
  `days` (پیش‌فرض 7، سقف 16 — محدودیت خودِ Open-Meteo) و لیست صریح
  فیلدهای `hourly`/`daily` می‌پذیره.
- **`air-quality`**: فقط وقتی `WEATHER_ENABLE_AIR_QUALITY=true` باشه
  اصلاً ثبت می‌شه (نه فقط غیرفعال — endpoint اصلاً وجود نداره).

کش: `geocode` 24 ساعت (مکان‌ها به‌ندرت عوض می‌شن)، `current` 5 دقیقه،
`forecast` 15 دقیقه — کلید کش شامل مختصات، واحدها، `timezone`، و
فیلدهای درخواستی است، پس دو درخواست با تنظیمات متفاوت هیچ‌وقت قاطی
نمی‌شن.

| متغیر | پیش‌فرض |
|---|---|
| `WEATHER_PROVIDER` | `open-meteo` (تنها provider پیاده‌شده) |
| `OPEN_METEO_BASE_URL` | `https://api.open-meteo.com/v1` |
| `OPEN_METEO_GEOCODING_URL` | `https://geocoding-api.open-meteo.com/v1` |
| `OPEN_METEO_AIR_QUALITY_URL` | `https://air-quality-api.open-meteo.com/v1` |
| `WEATHER_HTTP_TIMEOUT` | `10s` |
| `WEATHER_ENABLE_AIR_QUALITY` | `false` |

## سرویس dictionary

سرویس معنای واژه، چندزبانه — تعریف، مثال، تلفظ، و واژه‌های مرتبط، نه ترجمه.
منبع اصلی Wiktionary (از طریق REST API خودِ MediaWiki،
`/api/rest_v1/page/definition/<word>`) است که برای هر واژه، بلوک‌هایی به
ازای زبان‌های مختلف برمی‌گرداند؛ این سرویس فقط بلوکی رو می‌پذیره که دقیقاً
با زبانِ درخواستی یکی باشه — یک زبان بدون بلوک متناظر، یعنی «پیدا نشد»، نه
جایگزینیِ بی‌صدا با یک زبان دیگه (طبق نیاز صریح پلن 012: هیچ‌وقت ترجمه‌ی
بی‌صدا). dictionaryapi.dev یک fallback اختیاریِ فقط-انگلیسیه، وقتی
Wiktionary چیزی برای یک واژه‌ی انگلیسی نداشته باشه.

> **ایمنی sanitization**: تعریف/مثال‌ها از HTML واقعیِ Wiktionary
> (Parsoid) میان — `sanitizePlainText` این‌ها رو به‌عنوان HTML parse
> می‌کنه و فقط متنِ گره‌های متنی رو نگه می‌داره؛ هر element (و برای
> `<script>`/`<style>` محتواشون هم) کامل حذف می‌شه، نه escape برای نمایش.
> یعنی هیچ تگی برای reinterpret شدن به‌جا نمی‌مونه — نه فقط `<script>`، بلکه
> attributeهایی مثل `onerror=`/`javascript:` هم چون اصلاً هیچ تگی سروسالم
> نمی‌مونه، ناپدید می‌شن. تست‌های `sanitize_test.go` این رو مستقیماً با
> payloadهای واقعی (`<script>`، `onerror=`، `javascript:`) اثبات می‌کنن.

sync پس‌زمینه اختیاریه (`DICTIONARY_SYNC_WORDS` خالی یعنی خاموش) و فقط یک
مجموعه‌ی از پیش تعریف‌شده از واژه‌های پرکاربرد رو گرم نگه می‌داره؛ منبع
اصلیِ محتوا lookup درخواست‌محورِ محدود (bounded) روی `DICTIONARY_HTTP_TIMEOUT`ه
— یک واژه‌ی تازه هم وقتی هیچ‌وقت sync نشده باشه، لحظه‌ی درخواست از provider
گرفته و در Mongo/Redis ذخیره می‌شه. قطعیِ Redis fail-open است.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/lookup" -d '{"word":"cat","language":"en"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/lookup" -d '{"word":"گربه","language":"fa"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/search?q=cat&limit=10"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/languages"
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/dictionary/related" -d '{"word":"cat","language":"en"}'
nats request svc.v1.dictionary.lookup '{"word":"cat","language":"en"}'
nats subscribe events.dictionary.updated
```

- **`lookup`**: `word` (اجباری، حداکثر 64 کاراکتر، NFC-normalize می‌شه تا
  شکل‌های ترکیبی/غیرترکیبیِ یونیکد فارسی/عربی به یک کلید برسن)، `language`
  (اجباری، کد دو‌حرفی از فهرستِ `languages`)، `provider` (اختیاری —
  `mediawiki` یا `dictionaryapi`؛ نبودش یعنی هر provider پیکربندی‌شده به
  ترتیب امتحان می‌شه). واژه/زبانِ ناشناخته `404`ـه، نه حدس از یک زبان دیگه.
- **`related`**: مثل `lookup` ولی فقط واژه‌های مرتبط (مترادف/متضاد، هر جا
  منبع داشته باشه) رو، دیدوپ‌شده روی همه‌ی حس‌های واژه، برمی‌گردونه —
  واژه‌ی پیدانشده `404`ـه؛ واژه‌ی پیداشده بدون related، لیست خالیه، نه خطا.
- **`search`**: `q` (اجباری) روی action رسمی `list=search` خودِ MediaWiki
  (نه scraping صفحه)، با `limit`/`skip` صفحه‌بندی می‌شه (سقف 50) — فقط
  provider `mediawiki` رو لازم داره؛ اگه غیرفعال باشه `400` واضح می‌ده.
- **`languages`**: فهرست کدها/نام‌های زبانِ پیکربندی‌شده
  (`DICTIONARY_LANGUAGES`) — دقیقاً همون مجموعه‌ای که `lookup`/`related`
  قبول می‌کنن.

پاسخ‌های موفق `lookup`/`related`/`search` کوتاه (30 ثانیه) در Redis کش
می‌شن، با کلیدِ جدا برای هر ترکیب kind/زبان/واژه/provider — یعنی کش یک
lookup هیچ‌وقت با کش یک related یا یک provider دیگه قاطی نمی‌شه. رویداد
`events.dictionary.updated` — چه از چرخه‌ی sync، چه از یک lookup
درخواست‌محورِ تازه — فقط وقتی منتشر می‌شه که محتوای واقعیِ یک entry عوض
شده باشه (با مقایسه‌ی کانونیِ فیلدهای معنایی، نه SourceRevision/زمان).

| متغیر | پیش‌فرض |
|---|---|
| `DICTIONARY_PROVIDERS` | `mediawiki,dictionaryapi` |
| `DICTIONARY_LANGUAGES` | زیرمجموعه‌ی کوچیک پرکاربرد (`en,fa,ar,fr,...`)؛ `all` یعنی همه‌ی زبان‌های شناخته‌شده |
| `DICTIONARY_USER_AGENT` | برای MediaWiki/dictionaryapi.dev الزامی؛ باید توصیفی باشه |
| `DICTIONARY_HTTP_TIMEOUT` | `10s` |
| `MEDIAWIKI_BASE_URL` | `https://en.wiktionary.org` |
| `DICTIONARYAPI_BASE_URL` | `https://api.dictionaryapi.dev/api/v2/entries` |
| `DICTIONARY_SYNC_WORDS` | خالی؛ لیستِ کاما-جدا از واژه‌های پرکاربرد برای گرم نگه‌داشتنِ sync — خالی یعنی sync غیرفعال |
| `DICTIONARY_SYNC_LANGUAGES` | `en` |
| `DICTIONARY_FETCH_INTERVAL` | `12h` |
| `DICTIONARY_CYCLE_TIMEOUT` | `5m` |

## سرویس translation

ترجمه‌ی متن با حریم‌خصوصی به‌عنوان اصل طراحی، نه یک ویژگی اضافه —
بدون Config.Publish استفاده‌شده (هیچ‌وقت رویدادی منتشر نمی‌شه، چون هر
رویداد یعنی متن کاربر جایی نشسته)، بدون sync/ایجنت پس‌زمینه، و **هیچ‌جا
متنِ درخواست/پاسخ یا کلید API لاگ یا ذخیره نمی‌شه** مگر با override
صریح.

> این سرویس یک مترجم رسمی/حقوقی/پزشکی نیست — فقط یک API ترجمه‌ی متن.

- **provider پیش‌فرض LibreTranslate است، ولی `TRANSLATION_LIBRETRANSLATE_URL`
  عمداً خالیه** — یک instance عمومیِ حساب‌نشده به‌صورت پیش‌فرض یعنی
  فرستادن متن کاربر جایی بدون تصمیم مکتوب درباره‌ی نگهداری داده؛ باید
  صریحاً یک endpoint (ترجیحاً self-hosted) تنظیم کنی. Google Translate و
  DeepL هم فقط با کلید API صریح فعال می‌شن.
- **خطاهای provider هیچ‌وقت بدنه‌ی پاسخ خام provider رو echo نمی‌کنن** —
  فقط پیام redact-شده؛ همین برای لاگ‌ها هم صدق می‌کنه.
- **کش Redis پیش‌فرض غیرفعاله** (`TRANSLATION_CACHE_SENSITIVE=true`) —
  حتی کلید هش‌شده (SHA-256 متن+زبان‌ها) روی متن‌های کوتاه/حدس‌زدنی
  قابل brute-force معکوس‌سازیه. فقط با override صریح
  (`TRANSLATION_CACHE_SENSITIVE=false`) فعال می‌شه، اون‌وقت هم فقط
  metadata (نه متن خام) کش می‌شه.

```sh
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/translate" \
  -d '{"text":"Hello","source":"en","target":"fa"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/translate" \
  -d '{"texts":["Hello","Goodbye"],"target":"fa"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/detect" -d '{"text":"Bonjour"}'
curl -H "X-API-Key: <your-api-key>" "localhost:8080/v1/translation/languages"
```

- **`translate`**: دقیقاً یکی از `text` (تکی) یا `texts` (دسته‌ای) —
  نه هردو، نه هیچ‌کدوم. `source` اختیاریه (`auto`/خالی یعنی provider
  خودش تشخیص بده)، `target` اجباریه. محدودیت‌ها:
  `TRANSLATION_MAX_SEGMENTS` تعداد قطعه، `TRANSLATION_MAX_INPUT_BYTES`
  حجم کل. UTF-8 نامعتبر رد می‌شه (حتی چیزی که encoding/json خودش خاموش
  با `U+FFFD` جایگزین کرده باشه). `TRANSLATION_TARGET_ALLOWLIST` (اگه
  خالی نباشه) زبان مقصد رو محدود می‌کنه.
- **`detect`**: فقط تشخیص زبان، بدون ترجمه.
- **`languages`**: فهرست زبان‌های پشتیبانی‌شده‌ی provider فعلی —
  metadata عمومیه (نه متن کاربر)، پس با TTL خودش
  (`TRANSLATION_LANGUAGES_TTL`) در حافظه کش می‌شه.

| متغیر | پیش‌فرض |
|---|---|
| `TRANSLATION_PROVIDER` | `libretranslate` |
| `TRANSLATION_LIBRETRANSLATE_URL` | خالی — باید صریح تنظیم بشه |
| `TRANSLATION_LIBRETRANSLATE_API_KEY` | خالی |
| `GOOGLE_TRANSLATE_API_KEY` | خالی — نبودش یعنی provider `google` غیرفعاله |
| `DEEPL_API_KEY` | خالی — نبودش یعنی provider `deepl` غیرفعاله |
| `DEEPL_API_TIER` | `free` |
| `TRANSLATION_HTTP_TIMEOUT` | `10s` |
| `TRANSLATION_MAX_RETRIES` | `2` |
| `TRANSLATION_MAX_INPUT_BYTES` | `102400` |
| `TRANSLATION_MAX_SEGMENTS` | `25` |
| `TRANSLATION_TARGET_ALLOWLIST` | خالی — یعنی هر BCP-47 معتبر پذیرفته می‌شه |
| `TRANSLATION_LANGUAGES_TTL` | `1h` |
| `TRANSLATION_CACHE_SENSITIVE` | `true` — `false` یعنی opt-in آگاهانه به کش |
| `TRANSLATION_CACHE_TTL` | `24h` |

## سرویس telegram

نوتیفایر تک‌منظوره — **بدون HTTP/NATS API خودش** (`Endpoints()` خالیه)،
فقط یک ایجنت پس‌زمینه که روی `currency.symbol.price_changed.v1` (رویداد
تمیزِ سطح-نماد که `symbol-change-notifier` تو سرویس currency تولید
می‌کنه — نه رویداد خامِ per-source) subscribe می‌کنه و برای هر نمادِ
کانونیِ لیست‌شده تو `TELEGRAM_SYMBOLS` (پیش‌فرض: دلار/یورو/طلای 18
عیار/سکه امامی)، هر بار قیمتِ ترکیبی‌اش واقعاً عوض بشه، یک پیام به یک
چت/کانال ثابت تلگرام می‌فرسته (Bot API رسمی، `sendMessage`) — با یک
فلش ↑/↓ بسته به جهتِ تغییر.

- **بدون `TELEGRAM_BOT_TOKEN`/`TELEGRAM_CHAT_ID`، بدون NATS، یا بدون
  هیچ نمادی تو `TELEGRAM_SYMBOLS`، این سرویس کامل خاموشه** — نه خطا، نه
  crash؛ فقط لاگ می‌کنه و agentـش رو ثبت نمی‌کنه.
- به‌جای poll کردن، subscribe واقعی روی NATS می‌زنه — دقیقاً همون
  الگوی WS agentهای currency (یک اتصال/subscription پایدار؛ اگه قطع
  بشه، `Scheduler` بعد از `TELEGRAM_RECONNECT_DELAY` دوباره امتحان
  می‌کنه).
- توکن ربات فقط داخل URL درخواست به Telegram API می‌ره — هیچ‌جای دیگه
  (لاگ، خطا، پاسخ) ظاهر نمی‌شه.
- مثل هر سرویس دیگه، `internal/services/currency` رو مستقیم import
  نمی‌کنه — فقط شکل JSON عمومیِ `currency.symbol.price_changed.v1` رو
  می‌خونه (سرویس‌ها از داخل همدیگه دیکوپل می‌مونن). چون اون رویداد
  خودش از قبل به `CURRENCY_DEFAULT_CURRENCY` (پیش‌فرض تومان) تبدیل و
  برچسب‌گذاری شده، این سرویس دیگه هیچ تبدیل واحدی محلی انجام نمی‌ده.

| متغیر | پیش‌فرض |
|---|---|
| `TELEGRAM_BOT_TOKEN` | خالی — نبودش یعنی سرویس خاموشه |
| `TELEGRAM_CHAT_ID` | خالی — نبودش یعنی سرویس خاموشه (می‌تونه chat/کانال/گروه باشه؛ برای کانال معمولاً یک عدد منفی) |
| `TELEGRAM_API_BASE_URL` | `https://api.telegram.org` — اگه از شبکه‌ای وصل می‌شی که تلگرام فیلتره، به آدرس یک [Local Bot API Server](https://github.com/tdlib/telegram-bot-api) خودت عوضش کن |
| `TELEGRAM_SYMBOLS` | `usd,eur,gold18,coin_emami` — لیستِ نمادهای کانونی (نه ticker قدیمی)، با کاما جدا؛ id دقیقِ هر نماد از `svc.v1.currency.symbols` یا پنل ادمین |
| `TELEGRAM_HTTP_TIMEOUT` | `10s` |
| `TELEGRAM_RECONNECT_DELAY` | `5s` |

## سرویس chart

تولید تصویر نمودار قیمت (PNG) و میزبانی‌اش روی CDN همین پلتفرم. دلیل
وجودش این بود که دو سرویس مصرف‌کننده به یک چیز نیاز داشتن؛ به‌جای اینکه
هرکدوم rasterizer و کش و مسیر آپلودِ خودش رو بسازه، یکی این‌جا هست و
بقیه فقط یک نماد می‌فرستن و یک لینک می‌گیرن. سطح API در
[API.md](API.md#سرویس-chart).

- **قیمت‌ها کارِ خودشه.** روی `currency.symbol.price_changed.v1`
  subscribe می‌کنه — همون رویدادی که از قبل هفت روز کندل OHLC همراه داره،
  یعنی دقیقاً چیزی که یک نمودار لازم داره — و هر نمادی که هنوز روی این
  جریان نیومده باشه رو مستقیم از `svc.v1.currency.symbol` و
  `svc.v1.currency.history` می‌پرسه. مثل بقیه، `internal/services/currency`
  رو import نمی‌کنه؛ فقط شکل JSON عمومی رو می‌خونه.
- **کش یک‌دقیقه‌ای.** قیمت‌ها مدام تکون می‌خورن ولی هیچ‌کس به یک rasterize
  به‌ازای هر درخواست نیاز نداره. یک دقیقه‌ست نه 15 ثانیه چون هر رندر یک URL
  تازه می‌سازه و تلگرام پیش‌نمایشِ لینکی رو که تا حالا ندیده به‌موقع واکشی
  نمی‌کنه — پس تازه‌ترین تنظیم، همونی بود که بیشتر «هیچ نموداری» نشون می‌داد.
- **پرطرفدارها گرم می‌مونن.** هر درخواست یک hit می‌شه و
  `chart-refresher` هر یک دقیقه پرتقاضاترین 20 نماد رو دوباره بررسی
  می‌کنه. **اگر قیمت تکون نخورده باشه، هیچ رندر و آپلودی انجام نمی‌شه** —
  تصویر قبلی هنوز درسته و فقط تاریخ کشش تازه می‌شه. رتبه‌بندی به‌مرور افت
  می‌کنه، پس «محبوبیت» یعنی تقاضای همین حالا نه مجموعِ از ابتدای پروسه.
  هر دور صبر می‌کنه تا کل لیست تموم بشه و بعد دور بعدی شروع می‌شه.
- **اولویت با درخواستِ زنده‌ست.** کارِ پس‌زمینه و کارِ on-demand دو صفِ جدا
  دارن و هر worker تا وقتی صفِ اولویت خالی نشده اصلاً به صفِ پس‌زمینه نگاه
  نمی‌کنه؛ پس یک نمادِ کش‌نشده از بیست تا گرم‌کردن جلو می‌زنه. چند
  درخواستِ هم‌زمان برای یک نماد هم فقط یک رندر می‌شن.
- **فایل قبلی از CDN حذف می‌شه — ولی نه بلافاصله.** هر تصویر که جایگزین
  بشه، فایلِ جایگزین‌شده بعد از **پنج دقیقه** پاک می‌شه (مگر
  `chart.retain_on_replace`). بدون حذف، رفرشِ هر 15 ثانیه روزی هزاران
  فایلِ مرده به‌جا می‌ذاشت؛ ولی حذفِ فوری هم غلط بود و در عمل شکست:
  مصرف‌کننده لینک رو موقع گرفتنش fetch نمی‌کنه — تلگرام وقتی fetch می‌کنه
  که کاربر نتیجه رو انتخاب کنه، که می‌تونه یک دقیقه بعد باشه. روی
  bitcoin/ethereum/tether که قیمتشون تقریباً هر رفرش تکون می‌خوره، نمودار
  ظرف چند ثانیه 404 می‌شد. نمادهای سرد هم با فایل‌هاشون حذف می‌شن، با
  فاصله‌ی امنِ ده دقیقه از آخرین درخواست.
- **رویداد `chart.image.updated.v1`** فقط وقتی منتشر می‌شه که تصویر واقعاً
  عوض شده باشه، و قیمتِ تازه رو هم با خودش می‌بره — مصرف‌کننده‌ای که
  می‌خواد عدد رو کنار تصویر چاپ کنه به تماس دوم نیاز نداره.

rasterizer برنامه‌ی `resvg` است که در ایمیج نصب می‌شه (به Dockerfile نگاه
کن: باینریِ منتشرشده‌اش glibc-linked است و روی musl هم `gcompat` لازم داره
هم `libgcc`؛ فونت‌ها هم لازم‌ان وگرنه هر برچسبی مربع خالی رندر می‌شه).
چون رندر داخل همین کانتینر اتفاق می‌افته، سقف منابع `app` در
`docker-compose.yml` به `768m`/`1.5` رفته؛ با `CHART_WORKERS=1` می‌شه
برش گردوند به `512m`/`1.0`.

| متغیر | پیش‌فرض |
|---|---|
| `CHART_CACHE_TTL` | `1m` |
| `CHART_REFRESH_INTERVAL` | `1m` |
| `CHART_HOT_SET_SIZE` | `20` — صفر یعنی رفرشر اصلاً اجرا نشه (فقط on-demand) |
| `CHART_WORKERS` | `2` — سقف رندرهای هم‌زمان |
| `CHART_RENDER_TIMEOUT` | `20s` — بودجه‌ی کل یک تصویر: قیمت + رسترایز + آپلود |
| `CHART_RESVG_PATH` | `resvg` |
| `CHART_WIDTH` / `CHART_HEIGHT` | `800` / `450` |
| `CHART_RETAIN_ON_REPLACE` | `false` — `true` یعنی فایل‌های قدیمی نمونن و CDN بی‌مرز رشد کنه |

## افزودن سرویس جدید

1. یک پوشه در `internal/services/<name>/` بساز و اینترفیس `core.Service` رو پیاده کن
   (متدهای `Name`، `Version`، `Endpoints`، `Agents`). هر متغیر env که لازم داری رو
   مستقیم داخل `New()` همون پکیج با `internal/platform/env` بخون — مثل
   `internal/services/currency/service.go`.
2. در `cmd/server/main.go` با `reg.Register(<name>.New(...))` ثبتش کن — فقط
   وابستگی‌های واقعاً مشترک (مثل `Publisher` که از اتصال NATS میاد) از بیرون پاس داده
   می‌شن، نه تنظیمات خودِ سرویس.

همین — endpoint ها خودکار روی HTTP (`/v1/<name>/<endpoint>`) و NATS
(`svc.v1.<name>.<endpoint>`) منتشر می‌شن، و `reg.Run(ctx)` (توی `main.go`) همه‌ی
ایجنت‌های همه‌ی سرویس‌های ثبت‌شده رو خودکار پیدا و اجرا می‌کنه.

## ساختار

```
cmd/server/          بوت‌استرپ: کانفیگ پلتفرمی، NATS، ثبت سرویس‌ها
internal/core/       اینترفیس Service/Agent، Registry (با reg.Run)، Scheduler
internal/core/transport/httpapi/   آداپتور HTTP
internal/core/transport/natsapi/   آداپتور NATS (micro)
internal/platform/config/          کانفیگ پلتفرمی از env (فقط HTTP_ADDR/NATS_URL)
internal/platform/env/             هلپر خوندن env، هر سرویس خودش ازش استفاده می‌کنه
internal/services/currency/        سرویس قیمت ارز (tgju + Wallex WS + Tabdeal WS) — Redis + تاریخچه‌ی Mongo
internal/services/news/            سرویس خبر جهانی — Mongo/GridFS + کش Redis
internal/services/movies/          کاتالوگ metadata فیلم — TMDB ingestion + Mongo/Redis
internal/services/music/           کاتالوگ metadata موسیقی — MusicBrainz + Cover Art Archive ingestion + Mongo/Redis
internal/services/jokes/           جوک چندزبانه — corpus محلی + JokeAPI/icanhazdadjoke + Mongo/Redis + search روی Elasticsearch
internal/services/fortune/         فال حافظ — sync دیوان از Ganjoor + Mongo/Redis، بدون تفسیر بی‌مجوز
internal/services/weather/         هواشناسی — درخواست‌محور، بدون ایجنت، Open-Meteo + کش Redis
internal/services/dictionary/      معنای واژه‌ی چندزبانه — MediaWiki/Wiktionary + dictionaryapi.dev، Mongo/Redis
internal/services/translation/     ترجمه‌ی متن — LibreTranslate/Google/DeepL، بدون ذخیره/رویداد پیش‌فرض
internal/services/telegram/        نوتیفایر تلگرام — چند نماد (دلار/طلا/سکه/...) رو روی currency.symbol.price_changed.v1 به یک چت می‌فرسته، بدون HTTP/NATS API خودش
internal/services/cdn/             هاب کش فایل/CDN — آپلود مستقیم + کش pull-through برای URLهای خارجی
internal/services/chart/           تولید تصویر نمودار قیمت — resvg + کش 15ثانیه + گرم‌نگه‌داشتنِ پرطرفدارها، آپلود روی cdn و حذف فایل جایگزین‌شده
```

Backup settings (`scripts/backup.sh`): `BACKUP_DIR`, `BACKUP_KEEP`, `BACKUP_VOLUMES`, `BACKUP_DISK_CAP_BYTES` (default 2000000000), `BACKUP_MAX_BYTES` and `BACKUP_MIN_FREE_BYTES` are documented in `.env.example`; a backup that would pass the per-service disk cap is refused before writing, and a failed backup aborts deploy before the switch.
