# botCreator-baseprog

| Module | Documentation |
| --- | --- |
| [baseProg](baseProg) | [Setup](baseProg/README.md) · [API](baseProg/API.md) · [Service guides](baseProg/docs/README.md) |
| [baseprog-admin](baseprog-admin) | [Operations panel](baseprog-admin/README.md) |

Use Go 1.25.7 and run `go test ./...` from each module directory. Configure each service separately using its .env.example as a starting point. Supply local credentials and set DEPLOY_SSH_WRAPPER before using the deployment scripts. Server addresses in deployment comments are examples.

## قوانین baseprog

baseprog خانه مشترک سرویس‌های همه پروژه‌های مالک است و 14 سرویس قانونی دارد (12 سرویس فعلی به‌علاوه stt مرکزی ساخته‌نشده و nil ایجنت مشترک). ترتیب خواندن پیش از هر کار و هر اتصال تازه:

1. [برگه پروژه](laws/PROJECT.md) — وضعیت واقعی هر 14 سرویس
2. [سند رسمی قرارداد استفاده](laws/USAGE.md) — مسیر مجاز هر مصرف‌کننده و قوانین نسخه 1
3. [رجیستری قوانین](laws/LAWS.md) — 322 قانون نسخه 1 (286 approved و 36 draft)
4. [رجیستری انتشار](laws/PROPAGATION.md) — وضعیت اعمال نسخه 1 در هر گیرنده
5. [گزارش‌ها](laws/reports/) — منشی‌ها و دادگاه‌ها و تصمیم‌های مالک و نقص‌ها
6. [گراف قوانین](laws/GRAPH.md) — پرس‌وجوی fa/en پیش از هر کار؛ بازسازی با `python3 rules-skill/tools/graph_build.py --project laws --skills rules-skill/skills`

قانون مصوب به همه پروژه‌های استفاده‌کننده داده و در آن‌ها اعمال می‌شود و وضعیت هر گیرنده در رجیستری انتشار ثبت می‌شود. قوانین هر نسخه جدا نگه داشته می‌شوند و تاریخچه نسخه‌ها پاک نمی‌شود.
