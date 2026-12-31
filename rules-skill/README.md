# RulesSkill — بسته کلی قوانین و اسکیل‌ها برای هر پروژه

> نسخه vendored داخل پروژه baseprog (botCreator-baseprog)، از https://github.com/mrjvadi/RulesSkill روی commit `6660b44de96419d8ac51a21369bfaa8de10a0e3c` در تاریخ 2026-12-31. پروژه با همین پوشه خودبسنده است و به مخزن جدا نیاز ندارد.
> به‌روزرسانی قوانین عمومی 2026-12-31: فایل‌های `laws/` (5 فایل، 56 قانون) و دو اسکیل اجرایی آن‌ها (`skills/pack-panel-uiux/` و `skills/pack-database-security/`) و `VERSION` از بسته رسمی محلی RulesSkill نسخه 1.1.0 آمدند؛ بقیه اسکیل‌ها و قالب‌ها هنوز از commit `6660b44` هستند و این اختلاف نسخه صریح است. ثبت و تناقض‌های دادگاه در `../laws/LAWS.md` بخش «قوانین عمومی حاکم» است.
> قوانین خاص همین پروژه در `../laws/` است: `PROJECT.md` و `LAWS.md` و قرارداد استفاده `USAGE.md` و گراف `GRAPH.md`/`GRAPH.json` و گزارش‌ها در `../laws/reports/`. هر سرویس یا پروژه‌ای که از baseprog استفاده می‌کند فقط طبق `../laws/USAGE.md` و قوانین مصوب می‌تواند استفاده کند.
> ساخت گراف این پروژه: `python3 rules-skill/tools/graph_build.py --project laws --skills rules-skill/skills` از ریشه مخزن. پرس‌وجوی گراف: `python3 rules-skill/tools/graph_query.py --project laws "<پرس‌وجو>"`.
> تغییر محلی نسبت به مبدأ: `tools/graph_build.py` عنوان و کلیدواژه fa/en هر قانون را هم در گره می‌آورد و فقط قانون تعریف‌شده با تیتر را گره می‌کند (ارجاع در متن گره نمی‌شود) و `tools/graph_query.py` برای اثبات پرس‌وجوی fa/en اضافه شد و گراف قالب `templates/project-laws/GRAPH.json` و `GRAPH.md` با سازنده اصلاح‌شده بازسازی شد (همان شمار 10 گره و 0 قانون و 9 اسکیل و 9 یال، با عنوان گره‌ها) و در نسخه baseprog سازنده، قوانین عمومی `rules-skill/laws/` را هم گره قانون می‌کند (عنوان و کلیدواژه فارسی و انگلیسی و یال executed_by به اسکیل اجرایی) و سند قرارداد استفاده `laws/USAGE.md` را هم گره سند می‌کند و به هر قانون ارجاع‌شده در آن یال می‌دهد و هر بخش «نسخه N» سند را گره نسخه جدا با یال به قوانین همان نسخه و نسخه قبل می‌کند؛ طبق pack-graph نتیجه اشتباه جست‌وجو نقص گراف است و سازنده اصلاح و دوباره اثبات می‌شود.

این بسته جدا از هر برنامه و پروژه مشخص است: قوانین کلی پلتفرم، روش گراف، منشی‌ها، دادگاه، هیئت مدیره، متخصص‌ها و بازرس، تا برای پروژه بعدی هم بدون توضیح از اول استفاده شود.

قانون خاص هر پروژه داخل مخزن همان پروژه ثبت می‌شود، نه اینجا. این بسته فقط بیس مشترک و قالب ثبت قانون خاص را می‌دهد.

## ساختار

- `laws/GENERAL-LAWS.md` — قوانین کلی همه پروژه‌ها (LAW-GEN-01 تا LAW-GEN-16)
- `laws/PANEL-UIUX-LAWS.md` — قوانین عمومی سخت UI/UX هر پنل (LAW-PANELGEN-01 تا LAW-PANELGEN-25)
- `laws/FILE-PACKAGE-LAWS.md` — استاندارد فایل و package هر پروژه (LAW-FILEPKG-01 تا LAW-FILEPKG-04)
- `laws/DATABASE-SECURITY-LAWS.md` — بررسی امنیتی SQL و دیتابیس (LAW-DBSEC-01 تا LAW-DBSEC-06)
- `laws/SECURITY-LAWS.md` — هکر دفاعی همیشه‌حاضر و امنیت هر گونه اتصال خارجی (LAW-SEC-01 تا LAW-SEC-02 و LAW-EXTCONN-01 تا LAW-EXTCONN-03)
- `skills/pack-rules/` — قوانین، ترتیب خواندن، ثبت قانون تازه، no-gap
- `skills/pack-graph/` — گراف و روش جست‌وجو و اثبات ثبت
- `skills/pack-secretaries/` — منشی‌های تحقیق و برگه استخراج کامل
- `skills/pack-court/` — دادگاه، قاضی‌ها، هیئت، رای و اعمال همان چرخه
- `skills/pack-board/` — هیئت مدیره هر بخش و حدود اختیار
- `skills/pack-specialists/` — متخصص‌ها چطور بالا می‌آیند
- `skills/pack-inspector/` — بازرس بعد از هر بخش، تا تایید
- `skills/pack-project-onboarding/` — گرفتن پروژه تازه با این بسته
- `skills/pack-models/` — مدل ربات، وب/پنل، بک‌اند و پروژه کامل
- `skills/pack-panel-uiux/` — ساخت هر پنل وب/موبایل/داشبورد/کنسول مشتری با قوانین سخت UI/UX
- `skills/pack-database-security/` — بررسی امنیتی SQL و دیتابیس با متخصص امنیت و متخصص دیتابیس
- `templates/project-laws/` — قالب خالی رجیستری قوانین و گراف هر پروژه
- `templates/reports/` — قالب گزارش منشی، دادگاه، بازرس و تصمیم مالک
- `tools/graph_build.py` — سازنده گراف از رجیستری قوانین و اسکیل‌ها
- `tools/graph_query.py` — پرس‌وجوی گراف با فارسی و انگلیسی برای اثبات ثبت
- `tools/test_graph_build.py` — تست جستجوی fa/en قوانین عمومی و سلامت گراف

## ترتیب خواندن

1. `laws/GENERAL-LAWS.md` و `laws/FILE-PACKAGE-LAWS.md` و `laws/SECURITY-LAWS.md` و برای پنل `laws/PANEL-UIUX-LAWS.md` و برای دیتابیس `laws/DATABASE-SECURITY-LAWS.md`
2. `skills/pack-rules/SKILL.md` و `skills/pack-graph/SKILL.md` و برای پنل `skills/pack-panel-uiux/SKILL.md` و برای دیتابیس `skills/pack-database-security/SKILL.md`
3. مدل پروژه از `skills/pack-models/SKILL.md`
4. منشی‌ها، دادگاه، هیئت مدیره، متخصص‌ها و بازرس به ترتیب کار

## ساخت گراف قالب

```bash
python3 tools/graph_build.py --project templates/project-laws
```

برای پروژه واقعی، پوشه `templates/project-laws/` در مخزن همان پروژه کپی و قانون‌های خاص همان پروژه داخلش ثبت می‌شود، بعد سازنده گراف روی همان پوشه اجرا می‌شود.

## قاعده‌ها

- مثال مالک قانون نیست.
- secret، توکن، کلید و داده واقعی در این بسته و گزارش‌ها نمی‌آید.
- نمونه دیگران فقط الهام است؛ بازاستفاده بدون مجوز ممنوع.
- گزارش مرحله‌ای در هر مرحله معنادار و گزارش کامل در پایان.
