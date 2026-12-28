# Changelog

همه تغییرات قابل توجه MiniERP در این فایل ثبت می‌شوند. قالب سادهٔ الهام‌گرفته از Keep a Changelog است و نسخه‌گذاری از SemVer پیروی می‌کند.

## [0.1.0] - 2026-12-28

اولین نسخهٔ قابل ارائه: فازهای ۱ تا ۶ (پایه، احراز هویت، هستهٔ حسابداری، یکپارچگی gateway ↔ ledger، رابط کاربری وب و کیفیت/مستندات).

### Added

#### فاز ۱ — پایه و زیرساخت
- monorepo با سه ماژول Go مستقل: `services/gateway`، `services/ledger` و `gen/go`
- قراردادهای Protocol Buffers نسخهٔ `v1` در `proto/` (`common.v1` و `ledger.v1`)، پیکربندی Buf (`buf.yaml`، `buf.gen.yaml`) و کد تولیدشدهٔ کامیت‌شده در `gen/go/`
- `deploy/docker-compose.yml` برای Postgres 16، gateway، ledger، web و سرویس‌های migration زیر profile `tools`
- migrationهای صریح golang-migrate با جدول‌های tracking مستقل برای `gateway` و `ledger` و اهداف `Makefile`
- CI اولیه و ADR معماری monorepo و مرز سرویس‌ها ([ADR 0001](docs/adr/0001-monorepo-and-service-boundaries.md))

#### فاز ۲ — احراز هویت و کنترل دسترسی
- ورود، چرخش توکن تازه‌سازی، خروج و تغییر رمز با ابطال نشست‌های دیگر
- هش رمز عبور با `argon2id` (PHC)، توکن دسترسی JWT با `EdDSA` (Ed25519) و بررسی نشست PostgreSQL در هر درخواست
- ذخیره‌سازی فقط هش SHA-256 توکن تازه‌سازی و چرخش آن در هر refresh
- RBAC سه‌نقشه (`admin`، `accountant`، `viewer`) و APIهای مدیریت کاربران فقط برای ادمین
- seed ادمین idempotent، هشدار رمز پیش‌فرض توسعه و پاکت خطای واحد `xerror` همراه با `request_id`
- مستندات و ADR احراز هویت ([ADR 0002](docs/adr/0002-auth-and-access.md))

#### فاز ۳ — هستهٔ حسابداری (Ledger)
- سرویس gRPC `ledger.v1.LedgerService` با health check و reflection
- مدیریت حساب‌ها (ایجاد، دریافت، فهرست و غیرفعال‌سازی idempotent) با کد یکتا
- ثبت اسناد دوطرفهٔ تغییرناپذیر با invariant برابری بدهکار/بستانکار در سرویس و CHECKهای PostgreSQL، مبالغ عدد صحیح در واحد خرد و تراکنش اتمیک هدر/سطرها/audit
- برگشت سند با سطرهای معکوس، `reversal_of_id` یکتا و جلوگیری از برگشت دوباره یا برگشتِ برگشت
- idempotency اختیاری با partial unique index، replay بدون مصرف شماره/audit جدید و مدیریت race روی unique violation
- قفل دورهٔ `YYYY-MM` به‌صورت idempotent و جلوگیری از ثبت/برگشت در دورهٔ قفل‌شده
- گزارش‌های تراز آزمایشی (با `as_of_date`) و دفتر کل حساب (مانده ابتدایی/جاری/پایانی و فیلتر تاریخ)
- ثبت `ledger.audit_logs` در همان تراکنش تغییر با پشتیبانی از actor از metadata `x-actor-id`
- تست‌های integration روی PostgreSQL واقعی شامل هم‌زمانی ۲۰ worker، برگشت/تراز و audit
- مستندات و ADR هستهٔ حسابداری ([ADR 0003](docs/adr/0003-ledger-core.md))

#### فاز ۴ — یکپارچگی gateway ↔ ledger
- کلاینت gRPC در `services/gateway/pkg/ledgerclient` با پوشش هر ۱۲ متد `LedgerService`، مهلت قابل تنظیم و پیکربندی `LEDGER_GRPC_ADDR` / `LEDGER_RPC_TIMEOUT`
- APIهای HTTP حساب‌ها، اسناد، برگشت، قفل دوره‌ها و گزارش‌ها با اعمال RBAC و پشتیبانی از هدر `Idempotency-Key`
- نگاشت خطاهای دامنهٔ ledger (`google.rpc.ErrorInfo`) به کاتالوگ `xerror` و HTTP بدون نشت پیام خام gRPC/SQL
- انتقال actor احراز هویت‌شده به ledger از طریق metadata `x-actor-id` برای ثبت در audit
- مستندات و ADR یکپارچگی ([ADR 0004](docs/adr/0004-gateway-ledger-integration.md))

#### فاز ۵ — رابط کاربری وب
- اپلیکیشن React 18 + TypeScript + Vite + Tailwind CSS کاملاً راست‌چین و فارسی (`lang="fa" dir="rtl"`)
- سیستم طراحی با توکن‌های رنگ/فاصله/فونت، کامپوننت‌های مشترک و `AppShell`
- ورود و مسیرهای محافظت‌شده، کلاینت API با refresh چرخشی single-flight و ذخیرهٔ توکن
- صفحات داشبورد (KPIها، اسناد اخیر، قفل دوره‌ها)، حساب‌ها، اسناد (فهرست/جزئیات/ثبت چندسطری/برگشت)، تراز آزمایشی و دفتر کل حساب
- تاریخ جلالی با `jalaali-js`، ارقام فارسی و پذیرش ورودی ارقام فارسی/عربی/لاتین
- تولید `Idempotency-Key` پایدار برای فرم ثبت سند و برگشت سند
- تصویر چندمرحله‌ای Docker برای `web` با nginx، proxy هم‌مبدأ `/v1` و `/healthz`، SPA fallback و هدرهای امنیتی پایه
- مستندات و ADR فرانت‌اند ([ADR 0005](docs/adr/0005-frontend-architecture.md))

#### فاز ۶ — کیفیت، تست E2E، داده نمونه و مستندات
- تست‌های Playwright E2E روی استک واقعی: `web/e2e/auth-accounts.spec.ts`، `web/e2e/journal-flow.spec.ts` و `web/e2e/reports-periods-rbac.spec.ts` (۱۰ تست) همراه با job `e2e` و آپلود artifact در شکست
- کیفیت‌گیت‌های CI: `gofmt`، `go test -race`، `go test -race -tags=integration`، ESLint برای وب و `npm run lint`
- اسکریپت idempotent و بدون وابستگی `scripts/seed-demo.mjs` برای ساخت ۶ حساب و ۵ سند نمونه
- مستندات نهایی: README بازنویسی‌شده، `CHANGELOG.md`، `docs/DEMO.md` و `docs/RESUME-HIGHLIGHTS.md`

### Security
- رمز عبور با `argon2id` هش می‌شود و هرگز در پاسخ‌ها یا لاگ‌ها برنگردانده نمی‌شود
- توکن دسترسی کوتاه‌مدت `EdDSA` است و ابطال نشست (logout، تغییر رمز، غیرفعال‌شدن کاربر) بلافاصله اعمال می‌شود
- توکن تازه‌سازی فقط به‌صورت هش SHA-256 ذخیره و در هر refresh چرخانده می‌شود
- خطاهای داخلی gRPC/SQL در پاسخ‌های HTTP نشت نمی‌کنند و متن خطاها از کاتالوگ فارسی `xerror` می‌آید
- مقدار پیش‌فرض `admin123` صرفاً برای توسعهٔ محلی است و gateway در صورت استفاده از آن هشدار می‌دهد
