# MiniERP

**MiniERP** یک نمونه‌کار (portfolio) و monorepo شخصی برای تمرین و نمایش مهندسی یک Mini ERP است: هستهٔ حسابداری دوطرفه با Go (gateway HTTP با `chi` + سرویس داخلی gRPC به نام `ledger`)، PostgreSQL 16، رابط کاربری فارسی و راست‌چین با React/TypeScript و تقویم جلالی، Docker Compose و CI کامل تا تست‌های Playwright E2E.

> **English summary:** MiniERP is a personal portfolio mini-ERP monorepo built with Go, gRPC, Protocol Buffers, PostgreSQL 16 and React/TypeScript. A public HTTP gateway handles JWT/EdDSA authentication, PostgreSQL-backed sessions, RBAC and REST APIs while an internal gRPC ledger service enforces double-entry invariants, idempotency, reversals, period locks, audit logging and trial-balance/account-ledger reports. The Persian RTL web UI uses Jalali dates and Persian numerals. The full stack runs with Docker Compose and is verified by Go unit/integration tests, Vitest and Playwright E2E tests in CI.

**مستندات:** [مرجع API](docs/API.md) · [توسعه و تست](docs/DEVELOPMENT.md) · [راهنمای دمو](docs/DEMO.md) · [نکات رزومه](docs/RESUME-HIGHLIGHTS.md) · [ADRها](docs/adr/) · [تغییرات](CHANGELOG.md) · [گزارش تأیید نسخهٔ ۰.۱.۰](docs/VERIFICATION.md)

<a id="screenshots"></a>
## تصاویر و دمو

<p align="center">
  <img src="docs/screenshots/demo.gif" alt="دمو کوتاه MiniERP: ورود، داشبورد، ثبت سند و تراز آزمایشی" width="880">
</p>
<p align="center"><sub>دمو کوتاه: ورود، داشبورد، ثبت سند جدید و تراز آزمایشی</sub></p>

| داشبورد | ثبت سند |
| --- | --- |
| ![داشبورد MiniERP](docs/screenshots/dashboard.png) | ![ثبت سند جدید](docs/screenshots/journal-create.png) |
| **تراز آزمایشی** | **جزئیات سند** |
| ![تراز آزمایشی](docs/screenshots/trial-balance.png) | ![جزئیات سند](docs/screenshots/journal-detail.png) |

<a id="toc"></a>
## فهرست مطالب

- [تصاویر و دمو](#screenshots)
- [معماری](#architecture)
- [قابلیت‌ها](#features)
- [تکنولوژی‌ها](#stack)
- [Quickstart](#quickstart)
- [رابط کاربری وب](#web-ui)
- [نقاط انتهایی API](#endpoints)
- [تصمیم‌های مهندسی مهم](#engineering)
- [تست و CI](#ci)
- [محدودیت‌ها و کارهای آینده](#limitations)
- [نقشه راه](#roadmap)
- [مستندات و ADRها](#docs)

<a id="architecture"></a>
## معماری

`gateway` تنها سطح HTTP عمومی پروژه است و قراردادهای دامنه از طریق gRPC به `ledger` (سرویس داخلی حسابداری) منتقل می‌شوند. PostgreSQL به‌عنوان دیتابیس زیرساخت در اختیار سرویس‌ها قرار می‌گیرد و migrationهای هر سرویس به‌صورت صریح مدیریت می‌شوند.

```mermaid
flowchart LR
    Browser([مرورگر]) -->|HTTP :3000| Web["web<br/>nginx + React build"]
    Web -->|"/v1, /healthz"| Gateway["gateway<br/>Go HTTP :18080"]
    Client([کلاینت API]) -->|HTTP :18080| Gateway
    Gateway -->|gRPC :18081| Ledger["ledger<br/>Go gRPC :18081"]
    Gateway -->|schema gateway| Postgres[(PostgreSQL 16 :5432)]
    Ledger -->|schema ledger| Postgres
    Migrate["migrate-ledger / migrate-gateway"] -.->|migrations| Postgres
```

| مؤلفه | مسئولیت | مالکیت داده |
| --- | --- | --- |
| **web** | UI راست‌چین React که با nginx سرو می‌شود؛ proxy مسیرهای `/v1` و `/healthz` به gateway و SPA fallback | — |
| **gateway** | تنها سطح HTTP عمومی روی پورت `18080`: احراز هویت، JWT/RBAC، مدیریت کاربران، APIهای حسابداری از طریق gRPC به ledger و `GET /healthz` | schema `gateway` (کاربران و نشست‌ها) |
| **ledger** | سرویس داخلی gRPC روی پورت `18081` با health check و reflection: منطق دامنه حسابداری، invariantها، idempotency و audit | schema `ledger` (حساب‌ها، اسناد، قفل دوره‌ها، audit) |
| **Postgres** | دیتابیس مشترک PostgreSQL 16 روی پورت `5432` (در compose با volume نام‌دار و healthcheck) | — |
| **migrate-ledger / migrate-gateway** | ابزار golang-migrate زیر profile `tools` برای اجرای migrationهای هر سرویس با جدول tracking مستقل | — |

<a id="features"></a>
## قابلیت‌ها به تفکیک فاز

### فاز ۱ — پایه و زیرساخت
- monorepo با ماژول‌های Go مستقل (`services/gateway`، `services/ledger`، `gen/go`)
- قراردادهای protobuf نسخه `v1` در `proto/`، تولید کد با Buf در `gen/go/` و `buf lint` در CI
- Docker Compose برای Postgres، gateway، ledger، web و سرویس‌های migration؛ CI و مستندات پایه

### فاز ۲ — احراز هویت، نشست و RBAC
- ورود، refresh با چرخش توکن، logout و تغییر رمز؛ نشست‌های قابل ابطال در PostgreSQL
- هش رمز عبور با `argon2id` و توکن دسترسی کوتاه‌مدت JWT با `EdDSA` (Ed25519)
- ذخیره فقط هش SHA-256 توکن تازه‌سازی و ابطال فوری نشست با بررسی دیتابیس در هر درخواست
- RBAC سه‌نقشه `admin` / `accountant` / `viewer` و مدیریت کاربران توسط ادمین

### فاز ۳ — هسته حسابداری (Ledger)
- حساب‌ها: ایجاد، مشاهده، فهرست و غیرفعال‌سازی idempotent با کد یکتا
- اسناد دوطرفه **تغییرناپذیر** با invariant برابری بدهکار/بستانکار در سرویس و CHECKهای دیتابیس
- برگشت سند به‌صورت سند جدید با سطرهای معکوس و `reversal_of_id` یکتا (حداکثر یک برگشت برای هر سند)
- idempotency با کلید اختیاری، replay و مدیریت race روی unique index
- قفل دوره `YYYY-MM` و جلوگیری از ثبت/برگشت در دورهٔ قفل‌شده
- گزارش تراز آزمایشی و دفتر کل حساب با مانده ابتدایی/جاری/پایانی
- ثبت `ledger.audit_logs` در همان تراکنش تغییر، همراه با تست‌های integration روی PostgreSQL واقعی

### فاز ۴ — یکپارچگی gateway ↔ ledger روی gRPC
- کلاینت gRPC با پوشش هر ۱۲ متد `LedgerService` و مهلت قابل تنظیم (`LEDGER_RPC_TIMEOUT`)
- APIهای HTTP حساب‌ها، اسناد، برگشت، قفل دوره و گزارش‌ها با اعمال RBAC
- نگاشت خطاهای دامنه ledger (`google.rpc.ErrorInfo`) به کاتالوگ `xerror` و HTTP بدون نشت پیام خام
- انتقال actor احراز هویت‌شده با metadata `x-actor-id` برای audit و پشتیبانی از هدر `Idempotency-Key`

### فاز ۵ — رابط کاربری وب
- React 18 + TypeScript + Vite + Tailwind CSS، کاملاً راست‌چین و فارسی
- ورود و مسیرهای محافظت‌شده، داشبورد KPIها/اسناد اخیر/قفل دوره‌ها، حساب‌ها، اسناد (فهرست/جزئیات/ثبت/برگشت)، تراز آزمایشی و دفتر کل حساب
- تاریخ‌های جلالی، ارقام فارسی، Parse ورودی‌های فارسی/لاتین و نمایش خطاهای فارسی
- کلاینت API با refresh چرخشی single-flight و `Idempotency-Key` پایدار برای هر فرم
- سرو تولید با nginx در Compose و proxy هم‌مبدأ `/v1` و `/healthz`

### فاز ۶ — کیفیت، تست E2E، داده نمونه و مستندات
- تست‌های E2E با Playwright روی استک واقعی: احراز هویت/حساب‌ها، جریان سند و برگشت، گزارش‌ها/قفل دوره/RBAC (۱۰ تست در سه spec)
- quality gateها در CI: `gofmt`، `go vet`، `go test -race`، integration tests با PostgreSQL، `buf lint`، ESLint، typecheck، build و Compose config
- اسکریپت seed نمونهٔ idempotent و بدون وابستگی (`scripts/seed-demo.mjs`)
- مستندات نهایی: این README، `CHANGELOG.md`، مرجع API و توسعه، `docs/DEMO.md`، `docs/RESUME-HIGHLIGHTS.md` و `docs/VERIFICATION.md`

<a id="stack"></a>
## تکنولوژی‌ها

| لایه | تکنولوژی‌ها |
| --- | --- |
| بک‌اند | Go 1.27 (هر سرویس یک module جداگانه)، `log/slog`، `chi` v5، `validator/v10`، `pgx/v5` |
| ارتباط داخلی | gRPC، Protocol Buffers، Buf (نسخه CI: 1.76.0)، `google.rpc.ErrorInfo` |
| دیتابیس | PostgreSQL 16، golang-migrate (`migrate/migrate:v4.20.1`) |
| امنیت | `argon2id`، JWT `EdDSA` (Ed25519)، نشست PostgreSQL، هش SHA-256 توکن تازه‌سازی، RBAC سه‌نقشه |
| حسابداری | دفتر دوطرفه، سند تغییرناپذیر، برگشت، idempotency، قفل دوره، تراز آزمایشی، دفتر کل حساب، audit |
| فرانت‌اند | React 18، TypeScript 5.9، Vite 7، Tailwind CSS 3، react-router-dom 6، `jalaali-js` |
| تست | `go test` (unit/handler/integration با build tag)، Vitest 4 + Testing Library، Playwright |
| زیرساخت | Docker / Docker Compose، nginx (`nginx:alpine`)، GitHub Actions |

<a id="prereqs"></a>
## پیش‌نیازها

- **Docker Engine و Docker Compose v2** برای اجرای کامل استک
- **Node.js 22+ و npm** برای توسعه/تست فرانت‌اند (اسکریپت seed فقط به Node.js 18+ نیاز دارد)
- **Go 1.27+** (نسخه هر module در `go.mod` همان module مشخص شده است) برای توسعه/تست سرویس‌ها
- **Buf 1.x** (در CI نسخه `1.76.0`) برای `buf lint` و `buf generate`؛ برای codegen پلاگین‌های `protoc-gen-go` و `protoc-gen-go-grpc` لازم‌اند
- **make** فقط اختیاری است؛ اگر نصب نباشد از دستورهای مستقیم `docker compose ... --profile tools run --rm migrate-*` استفاده کنید
- برای نمونه‌های smoke موجود در مرجع تفصیلی: `curl`، `jq` و `grpcurl` (اختیاری؛ نصب `grpcurl`: `go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest`)

<a id="quickstart"></a>
## Quickstart

### ۱) آماده‌سازی محیط

```bash
cp .env.example .env
```

پیش از اجرای جدی (یا هر اجرای خارج از توسعهٔ محلی) این مقادیر را در `.env` بررسی کنید:

- **`GATEWAY_ADMIN_PASSWORD`**: مقدار پیش‌فرض `admin123` فقط برای توسعهٔ محلی است و باید تغییر کند. اگر مقدار پیش‌فرض بماند، gateway در لاگ هشدار می‌دهد. seed ادمین idempotent است و کاربر موجود را تغییر نمی‌دهد.
- **`GATEWAY_JWT_PRIVATE_KEY`**: اختیاری؛ یک seed ۳۲ بایتی Ed25519 با کدگذاری base64 (مثلاً خروجی `openssl rand -base64 32`). اگر خالی باشد کلید موقت ساخته می‌شود و با هر restart توکن‌های دسترسی باطل می‌شوند.
- متغیرهای پورت (`POSTGRES_PORT`، `GATEWAY_PORT`، `LEDGER_PORT`، `WEB_PORT`) در صورت تداخل پورت قابل تغییرند.

> `.env` در `.gitignore` است؛ مقادیر واقعی/محرمانه را در آن قرار دهید و `.env.example` را با رمز واقعی ویرایش نکنید.

### ۲) بالا آوردن Postgres، اجرای migrationها و سپس استک

ترتیب مهم است: migrationهای `gateway` باید **قبل از شروع gateway** اجرا شوند چون seed کاربر ادمین به جدول `gateway.users` نیاز دارد؛ web نیز پس از healthy شدن gateway بالا می‌آید.

```bash
docker compose -f deploy/docker-compose.yml --env-file .env up -d postgres
make migrate-up ENV_FILE=.env
docker compose -f deploy/docker-compose.yml --env-file .env up --build -d --wait
```

اگر `make` نصب نیست، دو migration را مستقیماً با سرویس‌های compose اجرا کنید:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env --profile tools run --rm migrate-ledger up
docker compose -f deploy/docker-compose.yml --env-file .env --profile tools run --rm migrate-gateway up
docker compose -f deploy/docker-compose.yml --env-file .env up --build -d --wait
```

بررسی سلامت و آدرس‌ها:

```bash
curl -s http://localhost:18080/healthz   # {"status":"ok"}
curl -s http://localhost:3000/healthz    # {"status":"ok"} از طریق proxy وب
```

- **UI:** در مرورگر `http://localhost:3000` را باز کنید (یا مقدار `WEB_PORT` در `.env`).
- **ورود ادمین توسعه:** نام کاربری `admin` و رمز `admin123` (یا مقادیر `GATEWAY_ADMIN_USERNAME` / `GATEWAY_ADMIN_PASSWORD` که در `.env` گذاشته‌اید).

> **هشدار امنیتی:** رمز پیش‌فرض `admin123` فقط برای development است. برای هر استقرار واقعی `GATEWAY_ADMIN_PASSWORD` را تغییر دهید و `GATEWAY_JWT_PRIVATE_KEY` ثابت تنظیم کنید.

### ۳) داده نمونه (Demo seed)

پس از بالا آمدن استک و اعمال migrationها:

```bash
node scripts/seed-demo.mjs
```

اسکریپت فقط به Node.js 18+ و `fetch` سراسری نیاز دارد و وابستگی npm ندارد. به‌صورت پیش‌فرض به `http://localhost:18080` وصل می‌شود و با `admin`/`admin123` وارد می‌شود؛ ۶ حساب فارسی و ۵ سند متوازن (جمع کل ۷۴۰٬۰۰۰٬۰۰۰ ریال در هر طرف) با کد و `Idempotency-Key` ثابت می‌سازد. اجرای دوباره سند یا حساب تکراری نمی‌سازد و replayها را گزارش می‌کند. متغیرهای اختیاری:

| متغیر | پیش‌فرض | توضیح |
| --- | --- | --- |
| `MINIERP_API_URL` | `http://localhost:18080` | آدرس gateway |
| `MINIERP_ADMIN_USERNAME` | `admin` | نام کاربری ادمین |
| `MINIERP_ADMIN_PASSWORD` | `admin123` | رمز ادمین (اگر در `.env` تغییر داده‌اید همین‌جا هم بدهید) |
| `MINIERP_SEED_DATE` | `2026-12-15` | تاریخ پایهٔ اسناد (`YYYY-MM-DD`)؛ اسناد در ۵ روز متوالی از این تاریخ ثبت می‌شوند |

خروجی فقط شمارش‌ها/شناسه‌ها و شماره اسناد را نشان می‌دهد و هیچ رمز یا توکنی چاپ نمی‌شود. سناریوی کامل ارائه در [docs/DEMO.md](docs/DEMO.md) آمده است.

### ۴) بررسی وضعیت و توقف

```bash
docker compose -f deploy/docker-compose.yml --env-file .env ps
docker compose -f deploy/docker-compose.yml --env-file .env down
docker compose -f deploy/docker-compose.yml --env-file .env down -v   # حذف volume دیتابیس
```

<a id="web-ui"></a>
## رابط کاربری وب

UI در پوشهٔ `web/` با React 18، TypeScript، Vite و Tailwind CSS ساخته شده و کاملاً راست‌چین و فارسی است (جزئیات تصمیم‌های معماری در [ADR 0005](docs/adr/0005-frontend-architecture.md)). API به‌صورت هم‌مبدأ (same-origin) از طریق proxy فراخوانی می‌شود و `VITE_API_BASE_URL` اختیاری است.

### صفحات و نقش‌ها

| مسیر | صفحه | دسترسی |
| --- | --- | --- |
| `/login` | ورود | عموم |
| `/` | داشبورد (KPIها، اسناد اخیر، قفل دوره‌ها) | همهٔ نقش‌ها؛ قفل دوره فقط `admin` |
| `/accounts` | فهرست/ساخت/غیرفعال‌سازی حساب‌ها | مشاهده همه؛ ساخت/غیرفعال‌سازی `admin` و `accountant` |
| `/accounts/:id/ledger` | دفتر کل حساب | همهٔ نقش‌ها |
| `/journals` | فهرست اسناد | همه؛ ثبت سند جدید `admin` و `accountant` |
| `/journals/new` | ثبت سند با سطرهای پویا و `Idempotency-Key` | `admin` و `accountant` |
| `/journals/:id` | جزئیات سند و برگشت آن | مشاهده همه؛ برگشت `admin` و `accountant` |
| `/reports/trial-balance` | گزارش تراز آزمایشی | همهٔ نقش‌ها |

نقش `viewer` فقط صفحات خواندنی را می‌بیند و دکمه‌های عملیات برایش پنهان است؛ با این حال مرجع نهایی مجوزها سرور (`gateway`) است و UI فقط تجربهٔ کاربری را ساده می‌کند.

جزئیات توسعهٔ فرانت‌اند (اجرای محلی، دسترسی در Compose و چک‌لیست smoke دستی) در [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md#web-ui) آمده است. سناریوی کامل و گام‌به‌گام ارائه در [docs/DEMO.md](docs/DEMO.md) است.

<a id="endpoints"></a>
## نقاط انتهایی API

همهٔ مسیرها به‌جز `GET /healthz`، `POST /v1/auth/login` و `POST /v1/auth/refresh` به هدر `Authorization: Bearer <access_token>` نیاز دارند؛ توکن نامعتبر/غایب `401` و نقش غیرمجاز `403` می‌گیرد.

| گروه | مسیرها |
| --- | --- |
| سلامت | `GET /healthz` |
| احراز هویت | `POST /v1/auth/login` · `POST /v1/auth/refresh` · `POST /v1/auth/logout` · `GET /v1/me` · `PUT /v1/me/password` |
| مدیریت کاربران (`admin`) | `GET /v1/users` · `POST /v1/users` · `PATCH /v1/users/{id}` |
| حساب‌ها | `GET /v1/accounts` · `POST /v1/accounts` · `GET /v1/accounts/{id}` · `POST /v1/accounts/{id}/deactivate` · `GET /v1/accounts/{id}/ledger` |
| اسناد | `GET /v1/journals` · `POST /v1/journals` · `GET /v1/journals/{id}` · `POST /v1/journals/{id}/reverse` |
| دوره‌های مالی | `GET /v1/period-locks` · `POST /v1/period-locks` (فقط `admin`) |
| گزارش‌ها | `GET /v1/reports/trial-balance` |
| gRPC داخلی | `ledger.v1.LedgerService` با ۱۲ متد روی پورت `18081` (فقط شبکهٔ داخلی، بدون احراز هویت) |

پاکت خطای همهٔ endpointهای HTTP یکسان است: `{success: false, message, code, fields?, request_id}` به‌همراه هدر `X-Request-ID`. جدول کامل ورودی/خروجی/خطاها، ماتریس RBAC، نمونه‌های JSON و curl و سناریوهای smoke در [docs/API.md](docs/API.md) آمده است.

<a id="engineering"></a>
## تصمیم‌های مهندسی مهم

این بخش خلاصهٔ تصمیم‌هایی است که برای بازبینی کد/رزومه اهمیت دارند؛ جزئیات بیشتر در ADRها و [docs/RESUME-HIGHLIGHTS.md](docs/RESUME-HIGHLIGHTS.md) آمده است.

- **Double-entry به‌عنوان invariant واقعی:** برابری جمع بدهکار و بستانکار هم در سرویس `ledger` و هم با CHECKهای PostgreSQL تضمین می‌شود؛ مبالغ همیشه عدد صحیح در واحد خرد هستند، سند ثبت‌شده تغییرناپذیر است و اصلاح فقط با سند برگشتی (`reversal_of_id` یکتا) انجام می‌شود. درج هدر، سطرها و audit در یک تراکنش اتمیک انجام می‌شود و شماره سند از identity دیتابیس می‌آید. ([ADR 0003](docs/adr/0003-ledger-core.md))
- **Idempotency و هم‌زمانی:** کلید اختیاری `Idempotency-Key` (حداکثر ۱۲۸ کاراکتر) با partial unique index فقط برای کلیدهای غیرخالی یکتاست؛ replay همان سند را با `idempotent_replay=true` برمی‌گرداند، شماره جدید مصرف نمی‌کند و audit تازه نمی‌نویسد. race روی unique violation با rollback و بازخوانی سند موجود مدیریت می‌شود و با تست‌های ۲۰ worker هم‌زمان برای ثبت idempotent و شماره‌گذاری پوشش داده شده است. در سمت UI نیز برای هر فرم کلید پایدار تولید می‌شود تا retry شبکه سند تکراری نسازد. ([ADR 0003](docs/adr/0003-ledger-core.md)، [ADR 0004](docs/adr/0004-gateway-ledger-integration.md))
- **Actor propagation و audit:** هویت actor از context کاربر احراز هویت‌شده در gateway گرفته می‌شود (نه از هدر ورودی کلاینت) و از طریق metadata `x-actor-id` به ledger می‌رود؛ هر mutation همراه با رکورد `ledger.audit_logs` در همان تراکنش ثبت می‌شود و replay/درخواست ردشده audit تکراری نمی‌سازد. ([ADR 0004](docs/adr/0004-gateway-ledger-integration.md))
- **پاکت خطای واحد بدون نشت جزئیات:** خطاهای دامنه ledger با `google.rpc.ErrorInfo` (`domain="ledger"` و `reason` پایدار) برمی‌گردند و `xerror.FromLedgerError` آن‌ها را به کد/http و پیام فارسی کاتالوگ نگاشت می‌کند؛ fallback بر اساس کد gRPC برای Reasonهای ناشناخته است و پیام خام gRPC/SQL هرگز در پاسخ HTTP قرار نمی‌گیرد. ([ADR 0004](docs/adr/0004-gateway-ledger-integration.md))
- **امنیت توکن و نشست:** رمزها با `argon2id` هش می‌شوند، توکن دسترسی JWT کوتاه‌مدت `EdDSA` است و هر درخواست علاوه بر امضا، اعتبار نشست را از PostgreSQL بررسی می‌کند؛ توکن تازه‌سازی فقط به‌صورت هش SHA-256 ذخیره و در هر refresh چرخانده می‌شود. logout، تغییر رمز یا غیرفعال‌شدن کاربر بلافاصله نشست‌ها را بی‌اثر می‌کند و RBAC سه‌نقشه در gateway اعمال می‌شود. ([ADR 0002](docs/adr/0002-auth-and-access.md))
- **RTL/Jalali و مرجعیت سرور:** UI کاملاً راست‌چین با ویژگی‌های منطقی Tailwind است؛ تاریخ‌ها با `jalaali-js` به جلالی تبدیل و با ارقام فارسی نمایش داده می‌شوند و ورودی‌ها ارقام فارسی/عربی/لاتین را می‌پذیرند. refresh در کلاینت single-flight است و مجوزها نهایتاً در سرور اعمال می‌شوند. ([ADR 0005](docs/adr/0005-frontend-architecture.md))
- **تست و کیفیت:** تست‌های integration روی PostgreSQL واقعی با `-race` اجرا می‌شوند؛ Vitest/Testing Library رفتار UI را پوشش می‌دهد و ۱۰ تست Playwright E2E کل استک Compose را در CI آزمایش می‌کنند. CI شامل `buf lint`، `gofmt`، `go vet`، `go test -race`، integration tests، اعتبارسنجی compose، ESLint، typecheck، build و E2E است.

<a id="ci"></a>
## تست و CI

- **Go:** `gofmt -l`، `go vet`، `go test -race` و `go build` برای سه ماژول `services/gateway` (۱۹۱ تابع تست)، `services/ledger` (۷۶ تابع تست) و `gen/go`.
- **Ledger integration:** تست‌های integration روی PostgreSQL واقعی با `-race` و build tag (شامل ۲۰ worker هم‌زمان برای idempotency و شماره‌گذاری، قفل دوره، برگشت و audit).
- **وب:** ESLint، `tsc --noEmit`، ۱۷۵ تست Vitest در ۲۶ فایل و build؛ **E2E:** ۱۰ تست Playwright روی استک کامل Compose.
- **قرارداد و استقرار:** `buf lint` و اعتبارسنجی `docker compose config`.

ورک‌فلو `.github/workflows/ci.yml` این بررسی‌ها را در ۸ job روی هر `push` و `pull_request` اجرا می‌کند. دستورهای محلی و جزئیات jobها در [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md#ci) آمده است.

<a id="limitations"></a>
## محدودیت‌ها و کارهای آینده

- **ACL ریزدانه:** مجوزها فعلاً فقط RBAC سه‌نقشه در `gateway` هستند؛ حالت‌های ACL به شکل `off`/`shadow`/`enforce`، مجوز سطح منبع و `ledger` مستقل از احراز هویت پیاده نشده‌اند.
- **تک‌ارزی:** فقط یک ارز پایه (`LEDGER_BASE_CURRENCY`، پیش‌فرض `IRR`) پشتیبانی می‌شود؛ تبدیل ارز، نرخ تسعیر و چندارزی وجود ندارد.
- **چرخهٔ حیات سند و دوره:** سند فقط ثبت می‌شود و قابل ویرایش/حذف نیست (تغییرناپذیری عمدی)؛ پیش‌نویس (draft)، گردش تأیید، بازکردن دوره و سند اختتامیه سالانه وجود ندارد و قفل دوره فقط ثبت/برگشت در آن ماه را می‌بندد.
- **دامنهٔ ماژول‌ها:** فقط هستهٔ حسابداری (حساب‌ها، اسناد، برگشت، قفل دوره، تراز آزمایشی و دفتر کل حساب) پیاده شده است؛ فروش/فاکتور، موجودی کالا/انبار، حقوق و دستمزد، مالیات و صورت‌های مالی (سود و زیان/ترازنامه) در دامنه نیستند.
- **سخت‌سازی تولید:** gRPC داخلی `insecure` است و پورت `18081` در compose برای توسعه منتشر می‌شود؛ TLS/mTLS، حذف انتشار عمومی پورت ledger، محدودسازی نرخ تلاش ورود، reuse detection توکن تازه‌سازی، انتقال توکن‌ها از `localStorage` به کوکی `HttpOnly` و observability (متریک/ترِیسینگ) از کارهای آینده‌اند.
- **کارهای بعدی پیشنهادی:** پیاده‌سازی ACL با حالت‌های off/shadow/enforce، چندارزی و نرخ تسعیر، پیش‌نویس و گردش تأیید سند، ماژول‌های فروش/موجودی، صورت‌های مالی و سخت‌سازی امنیتی/عملیاتی بالا.

<a id="roadmap"></a>
## نقشه راه

فازهای ۱ تا ۶ (پایه و زیرساخت، احراز هویت و RBAC، هستهٔ ledger، یکپارچگی gateway ↔ ledger، رابط کاربری وب، و تست/E2E/مستندات) پیاده‌سازی و در نسخهٔ `v0.1.0` تأیید شده‌اند. تاریخچهٔ هر فاز در [CHANGELOG.md](CHANGELOG.md) و تصمیم‌های معماری در ADRها آمده است. فازهای بعدی پیشنهادی: ACL ریزدانه، چندارزی، پیش‌نویس و گردش تأیید سند، ماژول‌های فروش و موجودی، صورت‌های مالی و سخت‌سازی امنیتی/عملیاتی.

<a id="docs"></a>
## مستندات و ADRها

| سند | محتوا |
| --- | --- |
| [README.md](README.md) | نمای کلی، تصاویر و دمو، Quickstart، تصمیم‌های مهندسی و نقشه راه |
| [docs/API.md](docs/API.md) | مرجع تفصیلی API: احراز هویت/RBAC، سرویس gRPC ledger، حسابداری از طریق gateway، خطاها، نمونه‌های JSON/curl و smoke |
| [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) | ساختار پروژه، توسعهٔ محلی، تست‌های integration و E2E، migrationها، Proto/Buf، CI و چک‌لیست smoke |
| [docs/DEMO.md](docs/DEMO.md) | سناریوی دمو گام‌به‌گام برای ارائه (اجرا، seed، ثبت/برگشت سند، قفل دوره، نقش‌ها) |
| [docs/RESUME-HIGHLIGHTS.md](docs/RESUME-HIGHLIGHTS.md) | بولت‌های انگلیسی آماده برای رزومه/لینکدین بر اساس پیاده‌سازی واقعی |
| [docs/VERIFICATION.md](docs/VERIFICATION.md) | گزارش تأیید نهایی نسخهٔ ۰.۱.۰ و چک‌لیست انتشار |
| [CHANGELOG.md](CHANGELOG.md) | تاریخچهٔ تغییرات نسخهٔ `0.1.0` به تفکیک فازها |
| [docs/screenshots/](docs/screenshots/) | اسکرین‌شات‌ها و دموی کوتاه README |
| [LICENSE](LICENSE) | مجوز MIT |

| ADR | موضوع |
| --- | --- |
| [ADR 0001 — Monorepo و مرزهای سرویس‌ها](docs/adr/0001-monorepo-and-service-boundaries.md) | مرز gateway/ledger، مالکیت داده، proto و Buf، استقرار |
| [ADR 0002 — احراز هویت و کنترل دسترسی](docs/adr/0002-auth-and-access.md) | argon2id، JWT EdDSA، نشست، چرخش refresh، RBAC و خارج از دامنه |
| [ADR 0003 — هسته حسابداری ledger](docs/adr/0003-ledger-core.md) | حساب‌ها، invariant دوطرفه، تغییرناپذیری، شماره‌گذاری، idempotency، قفل دوره، گزارش‌ها |
| [ADR 0004 — یکپارچگی gateway و ledger](docs/adr/0004-gateway-ledger-integration.md) | کلاینت gRPC، نگاشت خطا، actor/audit، ماتریس RBAC، Idempotency-Key |
| [ADR 0005 — معماری فرانت‌اند وب](docs/adr/0005-frontend-architecture.md) | پشته React، RTL، proxy هم‌مبدأ، توکن و refresh، جلالی، nginx |

<a id="license"></a>
## مجوز

این پروژه تحت مجوز [MIT](LICENSE) منتشر شده است.
