# MiniERP

MiniERP یک monorepo شخصی برای یک Mini ERP است؛ با هدف رزومه‌ای و آموزشی ساخته می‌شود تا معماری میکروسرویس با Go، ارتباط gRPC، PostgreSQL و یک UI راست‌چین React در یک پروژه‌ی قابل‌اجرا کنار هم دیده شود.

## معماری

`gateway` تنها سطح HTTP عمومی پروژه است و قراردادهای دامنه از طریق gRPC به `ledger` (سرویس داخلی حسابداری) منتقل می‌شوند. PostgreSQL به‌عنوان دیتابیس زیرساخت در اختیار سرویس‌ها قرار می‌گیرد و migrationهای هر سرویس به‌صورت صریح مدیریت می‌شوند.

```mermaid
flowchart LR
    Browser([مرورگر]) -->|HTTP :3000| Web[web nginx]
    Web -->|/v1 و /healthz| Gateway[gateway]
    Client([کلاینت API]) -->|HTTP :18080| Gateway
    Gateway -->|gRPC :18081| Ledger[ledger]
    Gateway --> Postgres[(Postgres :5432)]
    Ledger --> Postgres
```

- **web**: UI راست‌چین React که با nginx سرو می‌شود؛ مسیرهای `/v1` و `/healthz` را به gateway proxy می‌کند
- **gateway**: سرور HTTP با `chi` روی پورت `18080` (احراز هویت، JWT/RBAC، مدیریت کاربران، APIهای حسابداری از طریق gRPC به ledger و `GET /healthz`)
- **ledger**: سرور gRPC روی پورت `18081` با health check و reflection
- **Postgres**: دیتابیس روی پورت `5432` (در compose با volume نام‌دار و healthcheck)
- **migrate-ledger / migrate-gateway**: ابزار golang-migrate زیر profile `tools` برای اجرای migrationهای هر سرویس

## تکنولوژی‌ها

- Go (هر سرویس یک module جداگانه)، `log/slog`
- gRPC + Protocol Buffers، Buf برای lint و codegen
- PostgreSQL 16، golang-migrate
- احراز هویت: argon2id برای رمز عبور، JWT با EdDSA (Ed25519)، نشست PostgreSQL و RBAC سه‌نقشه
- هسته حسابداری: دفتر کل دوطرفه با حساب‌ها، سند تغییرناپذیر، idempotency، قفل دوره و گزارش‌های تراز آزمایشی/دفتر کل حساب
- Docker / Docker Compose
- React 18 + TypeScript + Vite + Tailwind CSS در پوشه `web/` و nginx برای سرو تولید

## ساختار پوشه‌ها

- `proto/`: قراردادهای proto نسخه v1 (`common.v1` و `ledger.v1`)
- `gen/go/`: کد Go تولیدشده از proto (کامیت می‌شود)
- `services/gateway/`: سرویس HTTP عمومی
- `services/ledger/`: سرویس داخلی gRPC
- `migrations/ledger/` و `migrations/gateway/`: migrationهای schema هر سرویس
- `deploy/`: `docker-compose.yml` و تنظیمات استقرار
- `docs/adr/`: تصمیم‌های معماری (ADR)
- `web/`: UI راست‌چین React به‌همراه `Dockerfile` و `nginx.conf` برای build و سرو استاتیک

## پیش‌نیازها

- Go 1.27+ (نسخه‌ها در `go.mod` هر module مشخص شده‌اند؛ برای `gen/go` حداقل Go 1.26)
- Docker و Docker Compose v2
- Node.js 22+ و npm (برای توسعه/تست فرانت‌اند؛ در تصویر Docker از `node:22-alpine` استفاده می‌شود)
- `buf` (نسخه 1.x؛ در CI نسخه 1.76.0 استفاده می‌شود)
- `make` (اختیاری، برای اهداف migration)
- برای codegen: `protoc-gen-go` و `protoc-gen-go-grpc`
- برای نمونه‌های `curl` در بخش احراز هویت و نمونه smoke حسابداری: `curl`، `grpcurl` و `jq` (برای استخراج توکن‌ها و شناسه‌ها؛ نصب `grpcurl`: `go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest`)

## Quickstart

### ۱) اجرای کل استک با Compose

```bash
cp .env.example .env
# پیش از اجرا GATEWAY_ADMIN_PASSWORD را در .env تغییر دهید و در صورت نیاز
# GATEWAY_JWT_PRIVATE_KEY را با یک کلید ثابت مقداردهی کنید.
docker compose -f deploy/docker-compose.yml --env-file .env up -d postgres
make migrate-up ENV_FILE=.env   # migrationهای gateway و ledger باید قبل از شروع gateway اجرا شوند
docker compose -f deploy/docker-compose.yml --env-file .env up --build -d
curl http://localhost:18080/healthz   # {"status":"ok"}
# UI در مرورگر: http://localhost:3000  (یا WEB_PORT در .env)
# proxy از همان origin: curl -I http://localhost:3000/healthz
```

بررسی وضعیت و توقف:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env ps
docker compose -f deploy/docker-compose.yml --env-file .env down
# برای حذف volume دیتابیس:
docker compose -f deploy/docker-compose.yml --env-file .env down -v
```

### ۲) اجرای تست‌ها و build

```bash
for dir in services/gateway services/ledger gen/go; do
  (cd "$dir" && go vet ./... && go test ./... && go build ./...)
done
```

### ۳) Proto و Buf

```bash
buf lint
buf generate
cd gen/go && go build ./...
```

### ۴) Migrationها

migrationهای هر سرویس در مسیر جداگانه‌ای قرار دارند و در startup سرویس‌ها به‌صورت خودکار اجرا نمی‌شوند:

| سرویس | مسیر migrationها | محتوای فعلی |
| --- | --- | --- |
| gateway | `migrations/gateway/` | `000001_users_sessions`: schema `gateway` و جدول‌های `gateway.users` و `gateway.sessions` |
| ledger | `migrations/ledger/` | `000001_baseline`: schema `ledger`؛ `000002_core`: جدول‌های `ledger.accounts`، `ledger.journals`، `ledger.journal_lines`، `ledger.period_locks` و `ledger.audit_logs` همراه با CHECKها و indexهای یکتایی |

```bash
make help
make migrate-up             # اعمال همه migrationهای ledger و gateway
make migrate-down           # برگرداندن آخرین migration هر دو سرویس
make migrate-up-ledger      # فقط migrationهای ledger
make migrate-up-gateway     # فقط migrationهای gateway
make migrate-down-ledger    # برگرداندن آخرین migration ledger
make migrate-down-gateway   # برگرداندن آخرین migration gateway
```

به‌صورت پیش‌فرض از `.env.example` استفاده می‌شود؛ برای فایل env دیگر: `make migrate-up ENV_FILE=.env`. اجرای migration وابسته به سالم‌بودن Postgres در compose است. چون هر دو سرویس از یک دیتابیس مشترک استفاده می‌کنند، هر کدام جدول tracking مستقل خود را دارند تا شماره‌گذاری نسخه‌ها تداخل نکند: سرویس‌های compose برای ledger از `x-migrations-table=ledger_schema_migrations` و برای gateway از `x-migrations-table=gateway_schema_migrations` استفاده می‌کنند. برای اجرای مستقیم golang-migrate بیرون از compose نیز مسیر هر سرویس با `-path migrations/<service>` و آدرس دیتابیس با `-database` (به‌همراه پارامتر جدول tracking) داده می‌شود؛ مثلاً با `DATABASE_URL` نمونهٔ `.env.example`:

```bash
migrate -path migrations/gateway -database "${DATABASE_URL}&x-migrations-table=gateway_schema_migrations" up
migrate -path migrations/ledger -database "${DATABASE_URL}&x-migrations-table=ledger_schema_migrations" up
```

اگر `DATABASE_URL` شما پارامتر query ندارد، به‌جای `&` از `?` پیش از `x-migrations-table` استفاده کنید.

`gateway` برای اتصال به PostgreSQL از `DATABASE_URL` استفاده می‌کند؛ در compose با host `postgres` تنظیم شده و در `.env.example` نمونه‌ای برای اجرای لوکال روی `localhost` قرار دارد. اگر اتصال یا Ping در startup برقرار نشود، `gateway` با پیام خطای روشن خارج می‌شود. اجرای migration مربوط به `gateway` پیش از بالا آمدن آن لازم است، چون seed کاربر ادمین به جدول `gateway.users` نیاز دارد.

### ۵) داده نمونه (Demo seed)

برای پر کردن استک با چند حساب و سند نمونه (مناسب دمو/رزومه) بعد از بالا آمدن و migrate کردن استک:

```bash
node scripts/seed-demo.mjs
```

اسکریپت فقط به Node.js 18+ و `fetch` سراسری نیاز دارد و وابستگی npm ندارد. به‌صورت پیش‌فرض به `http://localhost:18080` وصل می‌شود و با `admin`/`admin123` وارد می‌شود؛ حساب‌ها و اسناد با کد و `Idempotency-Key` ثابت ساخته می‌شوند، بنابراین اجرای دوباره سند یا حساب تکراری نمی‌سازد و replayها را گزارش می‌کند. متغیرهای اختیاری: `MINIERP_API_URL`، `MINIERP_ADMIN_USERNAME`، `MINIERP_ADMIN_PASSWORD` و `MINIERP_SEED_DATE` (پیش‌فرض `2026-12-15`). خروجی فقط شمارش‌ها/شناسه‌ها و شماره اسناد را نشان می‌دهد و هیچ رمز یا توکنی چاپ نمی‌شود.

## رابط کاربری وب

UI در پوشهٔ `web/` با React 18، TypeScript، Vite و Tailwind CSS ساخته شده و کاملاً راست‌چین و فارسی است (جزئیات تصمیم‌های معماری در ADR `0005-frontend-architecture`). API به‌صورت هم‌مبدأ (same-origin) از طریق proxy فراخوانی می‌شود و `VITE_API_BASE_URL` اختیاری است.

### اجرای development

پیش‌نیاز: Node.js 22+ و npm و اجرای `gateway` روی پورت `18080` (مثلاً با Compose یا اجرای محلی):

```bash
cd web
npm ci
npm run dev
```

Vite روی `http://localhost:5173` بالا می‌آید و مسیرهای `/v1` و `/healthz` را به `http://localhost:18080` proxy می‌کند. برای تغییر مقصد proxy در dev از `VITE_PROXY_TARGET` استفاده کنید. برای تست UI در مقابل استک Compose کافی است پورت `gateway` (`18080`) در دسترس باشد.

### اسکریپت‌ها و متغیرها

| دستور | توضیح |
| --- | --- |
| `npm run dev` | سرور توسعه Vite با proxy به gateway |
| `npm run build` | build تولید در `web/dist` |
| `npm run preview` | سرو محلی خروجی build |
| `npm run typecheck` | بررسی نوع‌ها با `tsc --noEmit` |
| `npm test` | اجرای تست‌های Vitest |
| `npm run e2e` | اجرای تست‌های E2E با Playwright روی UI واقعی |

| متغیر | محل استفاده | پیش‌فرض | توضیح |
| --- | --- | --- | --- |
| `VITE_PROXY_TARGET` | dev (Vite) | `http://localhost:18080` | مقصد proxy مسیرهای `/v1` و `/healthz` در حالت توسعه |
| `VITE_API_BASE_URL` | build/runtime کلاینت | خالی (same-origin) | base اختیاری API؛ در حالت عادی خالی بماند |
| `WEB_PORT` | Compose | `3000` | پورت میزبان برای سرویس `web` |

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

### دسترسی UI در Compose

پس از `docker compose ... up --build -d` (با migrationهای اجراشده)، UI روی `http://localhost:3000` (یا مقدار `WEB_PORT` در `.env`) در دسترس است. سرویس `web` از `web/Dockerfile` (build چندمرحله‌ای با `node:22-alpine` و اجرا با `nginx:alpine`) ساخته می‌شود، پس از healthy شدن `gateway` بالا می‌آید و `/v1` و `/healthz` را با حفظ مسیر به `http://gateway:18080` proxy می‌کند.

بررسی سریع سرو شدن UI و proxy از همان origin (در صورت نبود `curl` از `wget` استفاده کنید):

```bash
curl -I http://localhost:3000/           # HTML 200
curl -s http://localhost:3000/healthz    # {"status":"ok"}
curl -s -X POST http://localhost:3000/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}'
```

### تست‌های E2E (Playwright)

تست‌های E2E در `web/e2e/` روی UI واقعی و استک Compose اجرا می‌شوند (پیش‌فرض `E2E_BASE_URL=http://localhost:3000`). ابتدا استک را با `docker compose ... up -d --build` بالا بیاورید تا UI و `/healthz` در دسترس باشند، سپس:

```bash
cd web
npm ci
npx playwright install chromium   # در CI با --with-deps نصب می‌شود
npm run e2e
# آدرس دیگر:
E2E_BASE_URL=http://localhost:3000 npm run e2e
```

تست‌ها با کاربر پیش‌فرض dev (`admin`/`admin123` یا مقادیر `E2E_ADMIN_USERNAME` و `E2E_ADMIN_PASSWORD`) وارد می‌شوند، کدها/نام‌های یکتا می‌سازند و حساب‌های فعال ساخته‌شده را در پایان غیرفعال می‌کنند تا اجرای مکرر روی دیتابیس موجود هم تکرارپذیر باشد. مستندات کامل‌تر در issue #84 تکمیل می‌شود.

### چک‌لیست smoke دستی UI

- [ ] `http://localhost:3000` باز می‌شود و در صورت نبود نشست به `/login` هدایت می‌شود.
- [ ] ورود با کاربر ادمین (مقدار `GATEWAY_ADMIN_USERNAME` / `GATEWAY_ADMIN_PASSWORD`) موفق است و نام/نقش کاربر در هدر دیده می‌شود.
- [ ] داشبورد KPIها، اسناد اخیر و بخش قفل دوره‌ها را نشان می‌دهد و قفل کردن یک دوره برای `admin` کار می‌کند.
- [ ] صفحهٔ حساب‌ها فهرست را نشان می‌دهد و ساخت/غیرفعال‌سازی حساب برای `admin`/`accountant` کار می‌کند؛ دفتر کل حساب باز می‌شود.
- [ ] ثبت سند جدید با سطرهای بدهکار/بستانکار متوازن انجام می‌شود و با `Idempotency-Key` ثابت، ارسال دوباره سند تکراری نمی‌سازد.
- [ ] فهرست و جزئیات سند نمایش داده می‌شود و برگشت سند برای `admin`/`accountant` کار می‌کند.
- [ ] گزارش تراز آزمایشی نمایش داده می‌شود و تاریخ‌ها جلالی و ارقام فارسی هستند.
- [ ] با نقش `viewer` دکمه‌های ساخت/ثبت/برگشت/قفل دوره پنهان هستند.
- [ ] خروج از حساب کاربر را به `/login` برمی‌گرداند و مسیر محافظت‌شده پس از خروج قابل دسترسی نیست.
- [ ] رفرش صفحه روی یک مسیر داخلی (مثلاً `/journals`) خطای 404 نمی‌دهد (SPA fallback).

## احراز هویت و کنترل دسترسی

### نمای کلی

- **رمز عبور:** با `argon2id` هش و در `gateway.users.password_hash` ذخیره می‌شود؛ رمز خام هرگز ذخیره یا برگردانده نمی‌شود.
- **توکن دسترسی:** JWT کوتاه‌مدت با الگوریتم `EdDSA` (Ed25519). هر درخواست محافظت‌شده علاوه بر اعتبارسنجی توکن، نشست `sid` را در دیتابیس بررسی می‌کند؛ بنابراین خروج، تغییر رمز یا غیرفعال‌شدن کاربر بلافاصله توکن را بی‌اثر می‌کند.
- **توکن تازه‌سازی:** رشته تصادفی است و فقط هش SHA-256 آن در `gateway.sessions` ذخیره می‌شود. در هر `refresh` توکن تازه‌سازی در همان نشست می‌چرخد و توکن قبلی نامعتبر می‌شود.
- **نقش‌ها:** `admin`، `accountant` و `viewer`. مسیرهای `/v1/users` فقط برای نقش `admin` مجاز هستند؛ نقش غیرمجاز `403` می‌گیرد.
- **پاکت خطا:** همه خطاها با ساختار یکسان `{success, message, code, fields?, request_id}` و هدر `X-Request-ID` برگردانده می‌شوند.

### متغیرهای محیطی

| متغیر | پیش‌فرض | توضیح |
| --- | --- | --- |
| `GATEWAY_HTTP_ADDR` | `:18080` | آدرس شنود HTTP |
| `DATABASE_URL` | — (در compose مقداردهی می‌شود) | آدرس اتصال PostgreSQL |
| `GATEWAY_JWT_PRIVATE_KEY` | خالی | seed ۳۲ بایتی Ed25519 با کدگذاری base64 (استاندارد یا بدون padding). اگر خالی باشد کلید موقت ساخته می‌شود و هشدار داده می‌شود؛ با هر restart توکن‌های دسترسی باطل می‌شوند. برای محیط عملیاتی کلید ثابت تنظیم کنید؛ مثلاً `openssl rand -base64 32` |
| `GATEWAY_ACCESS_TOKEN_TTL` | `15m` | عمر توکن دسترسی (باید مثبت باشد) |
| `GATEWAY_REFRESH_TOKEN_TTL` | `168h` | عمر توکن تازه‌سازی (باید مثبت باشد) |
| `GATEWAY_ADMIN_USERNAME` | `admin` | نام کاربری ادمین اولیه |
| `GATEWAY_ADMIN_PASSWORD` | `admin123` | رمز ادمین اولیه؛ **پیش از استقرار عملیاتی حتماً تغییر دهید** |
| `GATEWAY_ADMIN_DISPLAY_NAME` | `Administrator` | نام نمایشی ادمین اولیه |

> **هشدار امنیتی:** مقدار پیش‌فرض `admin123` فقط برای توسعه محلی است. اگر `GATEWAY_ADMIN_PASSWORD` پیش‌فرض باشد، gateway در لاگ هشدار می‌دهد. seed ادمین idempotent است و اگر کاربر ادمین از قبل وجود داشته باشد آن را تغییر نمی‌دهد؛ برای تغییر رمز بعدی از `PUT /v1/me/password` استفاده کنید.

### نقاط انتهایی فاز ۲

| متد | مسیر | دسترسی | توضیح |
| --- | --- | --- | --- |
| `GET` | `/healthz` | عمومی | بررسی سلامت سرویس: `{"status":"ok"}` |
| `POST` | `/v1/auth/login` | عمومی | ورود با `{username, password}` و دریافت `access_token`، `refresh_token` و اطلاعات کاربر |
| `POST` | `/v1/auth/refresh` | عمومی | چرخش توکن تازه‌سازی با `{refresh_token}` و دریافت توکن‌های جدید |
| `POST` | `/v1/auth/logout` | Bearer | ابطال نشست فعلی؛ پاسخ `{"status":"ok"}` |
| `GET` | `/v1/me` | Bearer | اطلاعات کاربر جاری: `id`، `username`، `display_name`، `role`، `is_active` |
| `PUT` | `/v1/me/password` | Bearer | تغییر رمز با `{current_password, new_password}` و ابطال سایر نشست‌های کاربر |
| `GET` | `/v1/users` | admin | لیست کاربران با `limit` (پیش‌فرض ۵۰، حداکثر ۱۰۰) و `offset` (پیش‌فرض ۰)؛ بدون `password_hash` |
| `POST` | `/v1/users` | admin | ساخت کاربر با `{username, password, display_name, role}`؛ پاسخ `201`؛ نام کاربری تکراری `409` |
| `PATCH` | `/v1/users/{id}` | admin | به‌روزرسانی جزئی `{display_name?, role?, is_active?}`؛ id نامعتبر `400`، کاربر ناموجود `404`، غیرفعال‌سازی حساب خود ادمین `400` |

### نمونه سناریوی curl

پیش‌فرض این نمونه‌ها اجرای استک روی `http://localhost:18080` و استفاده از کاربر ادمین پیش‌فرض `admin/admin123` است. در محیط واقعی رمز را تغییر دهید. برای استخراج فیلدهای JSON از `jq` استفاده شده است.

```bash
BASE=http://localhost:18080
```

**۱) ورود و ذخیره توکن‌ها:**

```bash
LOGIN=$(curl -sS -X POST "$BASE/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}')

ACCESS=$(printf '%s' "$LOGIN" | jq -r .access_token)
REFRESH=$(printf '%s' "$LOGIN" | jq -r .refresh_token)
```

**۲) دریافت کاربر جاری با توکن دسترسی:**

```bash
curl -sS "$BASE/v1/me" -H "Authorization: Bearer $ACCESS"
```

**۳) چرخش توکن تازه‌سازی و دریافت توکن دسترسی جدید:**

```bash
REFRESHED=$(curl -sS -X POST "$BASE/v1/auth/refresh" \
  -H 'Content-Type: application/json' \
  -d "{\"refresh_token\":\"$REFRESH\"}")

ACCESS=$(printf '%s' "$REFRESHED" | jq -r .access_token)
REFRESH=$(printf '%s' "$REFRESHED" | jq -r .refresh_token)

curl -sS "$BASE/v1/me" -H "Authorization: Bearer $ACCESS"
```

**۴) ساخت کاربر توسط ادمین:**

```bash
curl -sS -X POST "$BASE/v1/users" \
  -H "Authorization: Bearer $ACCESS" \
  -H 'Content-Type: application/json' \
  -d '{"username":"accountant1","password":"secret123","display_name":"Accountant","role":"accountant"}'
```

نمونه‌های تکمیلی مدیریت کاربران:

```bash
# لیست کاربران (خروجی بدون password_hash است)
curl -sS "$BASE/v1/users?limit=50&offset=0" -H "Authorization: Bearer $ACCESS"

# به‌روزرسانی نام نمایشی و نقش کاربر (USER_ID را از خروجی ساخت کاربر بردارید)
curl -sS -X PATCH "$BASE/v1/users/USER_ID" \
  -H "Authorization: Bearer $ACCESS" \
  -H 'Content-Type: application/json' \
  -d '{"display_name":"Accountant 1","role":"viewer"}'
```

**۵) تغییر رمز کاربر جاری (اختیاری):**

```bash
curl -sS -X PUT "$BASE/v1/me/password" \
  -H "Authorization: Bearer $ACCESS" \
  -H 'Content-Type: application/json' \
  -d '{"current_password":"admin123","new_password":"new-admin-password"}'
```

**۶) خروج و بررسی `401` بعد از ابطال نشست:**

```bash
curl -sS -X POST "$BASE/v1/auth/logout" -H "Authorization: Bearer $ACCESS"
# {"status":"ok"}

curl -i -sS "$BASE/v1/me" -H "Authorization: Bearer $ACCESS"
# HTTP/1.1 401 Unauthorized
# Content-Type: application/json
# X-Request-ID: ...
#
# {"success":false,"message":"احراز هویت نامعتبر یا منقضی است.","code":401,"request_id":"..."}
```

توکن تازه‌سازی قبلی پس از چرخش و همچنین نشست باطل‌شده پس از `logout` با `401` رد می‌شوند. مستند تصمیم‌های معماری این بخش در `docs/adr/0002-auth-and-access.md` قرار دارد.

## هسته حسابداری (Ledger)

سرویس `ledger` یک سرویس داخلی gRPC روی پورت `18081` است که حساب‌ها، اسناد دوطرفه تغییرناپذیر، برگشت سند، قفل دوره و گزارش‌های حسابداری را ارائه می‌کند. تصمیم‌های معماری و دامنه در `docs/adr/0003-ledger-core.md` ثبت شده‌اند.

### متغیرهای محیطی ledger

| متغیر | پیش‌فرض | توضیح |
| --- | --- | --- |
| `LEDGER_GRPC_ADDR` | `:18081` | آدرس شنود gRPC |
| `DATABASE_URL` | — (در compose مقداردهی می‌شود) | آدرس اتصال PostgreSQL؛ در startup با ping بررسی می‌شود و در صورت خطا سرویس خارج می‌شود |
| `LEDGER_BASE_CURRENCY` | `IRR` | ارز پایه واحد؛ trim و uppercase می‌شود و ارز همه اسناد و گزارش‌ها باید با آن هم‌خوان باشد |

نمونهٔ مقادیر در `.env.example` قرار دارد و compose همان `DATABASE_URL` را با host `postgres` و `LEDGER_BASE_CURRENCY` را از env به سرویس می‌دهد. سرویس ledger به‌جز اتصال دیتابیس در startup، وابستگی خارجی دیگری ندارد و health check و reflection استاندارد gRPC روی آن فعال است.

### RPCهای LedgerService

| متد | ورودی کلیدی | خروجی و رفتار |
| --- | --- | --- |
| `CreateAccount` | `code` (یکتا، حداکثر ۳۲ کاراکتر)، `name` (حداکثر ۱۲۸)، `type` | حساب فعال جدید؛ `type` یکی از `ACCOUNT_TYPE_ASSET/LIABILITY/EQUITY/INCOME/EXPENSE`؛ کد تکراری `ACCOUNT_CODE_EXISTS` |
| `GetAccount` | `id` | حساب یا `ACCOUNT_NOT_FOUND` |
| `ListAccounts` | `limit` (پیش‌فرض ۱۰۰، حداکثر ۲۰۰)، `offset`، `include_inactive` | حساب‌ها به ترتیب `code` صعودی؛ به‌طور پیش‌فرض فقط فعال‌ها |
| `DeactivateAccount` | `id` | غیرفعال‌سازی idempotent حساب؛ حساب از قبل غیرفعال بدون تغییر و audit تکراری برمی‌گردد |
| `PostJournal` | `posting_date` (`YYYY-MM-DD`)، `description`، `currency` (برابر ارز پایه)، `lines` (۲ تا ۱۰۰ سطر با `account_id`، `side`، `amount_minor > 0`)، `idempotency_key` اختیاری | سند متوازن جدید همراه `idempotent_replay`؛ حساب باید فعال باشد؛ دوره نباید قفل باشد؛ سند نامتوازن `UNBALANCED_JOURNAL` |
| `ReverseJournal` | `journal_id`، `posting_date`، `description` اختیاری، `idempotency_key` اختیاری | سند برگشتی جدید با سطرهای برعکس و `reversal_of_id`؛ سند اصلی تغییر نمی‌کند؛ هر سند حداکثر یک بار برگشت می‌شود |
| `GetJournal` | `id` | سند همراه سطرها یا `NOT_FOUND` |
| `ListJournals` | `limit` (پیش‌فرض ۵۰، حداکثر ۲۰۰)، `offset`، `from_date`، `to_date` | اسناد مرتب بر اساس `number` نزولی همراه سطرها |
| `LockPeriod` | `period` (`YYYY-MM`) | قفل idempotent دوره؛ `locked_at` قفل موجود یا جدید؛ audit فقط هنگام ایجاد قفل جدید |
| `ListPeriodLocks` | — | دوره‌های قفل‌شده به ترتیب `period` صعودی |
| `GetTrialBalance` | `as_of_date` اختیاری (`YYYY-MM-DD`) | سطرهای حساب‌های دارای سطر سند تا آن تاریخ شامل `debit_minor`، `credit_minor`، `balance_minor = debit - credit`، جمع کل بدهکار/بستانکار و ارز پایه؛ ترتیب بر اساس `code` |
| `GetAccountLedger` | `account_id`، `from_date` و `to_date` اختیاری | مانده ابتدایی پیش از `from_date`، سطرها به ترتیب تاریخ ثبت/شماره سند/شماره سطر با `running_balance_minor = debit - credit`، مانده پایانی و ارز پایه؛ حساب ناموجود `NOT_FOUND` و بازه نامعتبر `INVALID_ARGUMENT` |

نرمال‌بالانس ستون جداگانه ندارد و از نوع حساب مشتق می‌شود: دارایی/هزینه بدهکار-نرمال و بدهی/سهام/درآمد بستانکار-نرمال هستند. در خروجی گزارش‌ها علامت ثابت `debit - credit` است، بنابراین مانده حساب‌های بستانکار-نرمال منفی نمایش داده می‌شود. در `PostJournal` مبالغ در واحد خرد (مثلاً ریال) و از نوع عدد صحیح هستند و مبلغ صفر یا منفی رد می‌شود.

### کدهای خطای دامنه

خطاهای دامنه در پاسخ gRPC جزئیات `google.rpc.ErrorInfo` با `domain="ledger"` و فیلد `reason` پایدار دارند. نگاشت `Kind` دامنه به کد gRPC: `InvalidArgument → InvalidArgument`، `NotFound → NotFound`، `AlreadyExists → AlreadyExists`، `FailedPrecondition → FailedPrecondition` و `Conflict → Aborted`. خطاهای غیرمنتظره/داخلی با کد `Internal` و پیام عمومی `internal error` برگردانده می‌شوند.

| Reason | کد gRPC | توضیح |
| --- | --- | --- |
| `INVALID_ARGUMENT` | `InvalidArgument` | ورودی نامعتبر (شناسه/تاریخ/دوره/طول فیلد/تعداد سطر/مبلغ غیرمثبت و مانند آن) |
| `UNBALANCED_JOURNAL` | `InvalidArgument` | جمع بدهکار و بستانکار سند برابر نیست یا جمع صفر است |
| `INVALID_CURRENCY` | `InvalidArgument` | ارز سند خالی است یا با `LEDGER_BASE_CURRENCY` برابر نیست |
| `ACCOUNT_CODE_EXISTS` | `AlreadyExists` | کد حساب تکراری است |
| `ACCOUNT_NOT_FOUND` | `NotFound` | حساب در `GetAccount` یا سطرهای سند پیدا نشد |
| `NOT_FOUND` | `NotFound` | سند پیدا نشد یا حساب در `GetAccountLedger` وجود ندارد |
| `ACCOUNT_INACTIVE` | `FailedPrecondition` | حساب غیرفعال در سند استفاده شده است |
| `PERIOD_LOCKED` | `FailedPrecondition` | دورهٔ `posting_date` سند یا برگشت قفل است |
| `JOURNAL_ALREADY_REVERSED` | `FailedPrecondition` | سند قبلاً برگشت خورده است |
| `CANNOT_REVERSE_REVERSAL` | `FailedPrecondition` | برگشت سند برگشتی مجاز نیست |
| `IDEMPOTENCY_KEY_CONFLICT` | `Aborted` | کلید idempotency برای سند/هدف دیگری استفاده شده است |

### احراز هویت و actor

`ledger` در فاز ۳ یک سرویس داخلی است و احراز هویت یا ACL ندارد؛ نباید مستقیماً در معرض کلاینت بیرونی قرار بگیرد. در فاز ۴ actor احراز هویت‌شده از gateway به ledger منتقل می‌شود. تا آن زمان metadata ورودی `x-actor-id` اختیاری است: مقدار آن trim می‌شود، در صورت خالی یا نبودن `system` در `ledger.audit_logs.actor_id` ثبت می‌شود و طول آن به ۱۲۸ کاراکتر محدود می‌شود. audit هر mutation (ایجاد/غیرفعال‌سازی حساب، ثبت/برگشت سند و ایجاد قفل دوره) در همان تراکنش تغییر نوشته می‌شود و replay یا عملیات idempotent بدون تغییر، audit تکراری نمی‌سازد.

### نمونه smoke با grpcurl

این نمونه کل سناریوی هسته را روی دیتابیس تازه اجرا می‌کند: ساخت حساب بدهکار و بستانکار، ثبت سند متوازن، رد سند نامتوازن، replay با idempotency key، تراز آزمایشی، دفتر کل حساب، قفل دوره و رد ثبت در دوره قفل‌شده، برگشت سند و صفر شدن مانده‌ها در تراز آزمایشی. پیش‌نیاز اجرای آن `grpcurl` و `jq` است و باید `ledger` روی `localhost:18081` در حال اجرا و migrationها اعمال شده باشند:

```bash
cp .env.example .env
docker compose -f deploy/docker-compose.yml --env-file .env up -d postgres
make migrate-up ENV_FILE=.env
docker compose -f deploy/docker-compose.yml --env-file .env up --build -d ledger
```

چون reflection فعال است، `grpcurl` بدون فایل proto کار می‌کند. متغیرها و شناسه‌ها را در همین shell نگه دارید:

```bash
LEDGER=localhost:18081
```

**۱) ساخت حساب بدهکار (دارایی) و بستانکار (درآمد):**

```bash
ASSET=$(grpcurl -plaintext -H 'x-actor-id: smoke-user' \
  -d '{"code":"1001","name":"Cash","type":"ACCOUNT_TYPE_ASSET"}' \
  "$LEDGER" ledger.v1.LedgerService/CreateAccount | jq -r .account.id)

INCOME=$(grpcurl -plaintext -H 'x-actor-id: smoke-user' \
  -d '{"code":"4001","name":"Sales Revenue","type":"ACCOUNT_TYPE_INCOME"}' \
  "$LEDGER" ledger.v1.LedgerService/CreateAccount | jq -r .account.id)
```

هر دو پاسخ یک حساب با `isActive: true` و شناسه UUID برمی‌گردانند؛ `ASSET` و `INCOME` شناسه‌های آن‌ها هستند.

**۲) ثبت سند متوازن با idempotency key:**

```bash
POSTED=$(grpcurl -plaintext -H 'x-actor-id: smoke-user' \
  -d "{\"postingDate\":\"2026-12-15\",\"description\":\"Smoke sale\",\"currency\":\"IRR\",\"lines\":[{\"accountId\":\"$ASSET\",\"side\":\"ENTRY_SIDE_DEBIT\",\"amountMinor\":100000,\"description\":\"Cash received\"},{\"accountId\":\"$INCOME\",\"side\":\"ENTRY_SIDE_CREDIT\",\"amountMinor\":100000,\"description\":\"Sales\"}],\"idempotencyKey\":\"smoke-post-1\"}" \
  "$LEDGER" ledger.v1.LedgerService/PostJournal)

printf '%s' "$POSTED" | jq '{journal: (.journal | {id, number, postingDate, currency, totalDebitMinor, totalCreditMinor, idempotencyKey, lines: (.lines | length)}), idempotentReplay: (.idempotentReplay // false)}'
JOURNAL=$(printf '%s' "$POSTED" | jq -r .journal.id)
```

خروجی نمونه: شماره سند `"1"`، `totalDebitMinor` و `totalCreditMinor` برابر `"100000"`، `lines: 2` و `idempotentReplay: false`.

**۳) رد سند نامتوازن:**

```bash
grpcurl -plaintext \
  -d "{\"postingDate\":\"2026-12-16\",\"description\":\"Broken\",\"currency\":\"IRR\",\"lines\":[{\"accountId\":\"$ASSET\",\"side\":\"ENTRY_SIDE_DEBIT\",\"amountMinor\":100000},{\"accountId\":\"$INCOME\",\"side\":\"ENTRY_SIDE_CREDIT\",\"amountMinor\":90000}]}" \
  "$LEDGER" ledger.v1.LedgerService/PostJournal
```

خروجی مورد انتظار (با کد خروج غیرصفر):

```text
ERROR:
  Code: InvalidArgument
  Message: journal debits and credits must be equal and greater than zero
  Details:
  1) {
       "@type": "type.googleapis.com/google.rpc.ErrorInfo",
       "domain": "ledger",
       "reason": "UNBALANCED_JOURNAL"
     }
```

**۴) Replay همان سند با idempotency key تکراری:**

```bash
grpcurl -plaintext \
  -d "{\"postingDate\":\"2026-12-15\",\"description\":\"Smoke sale\",\"currency\":\"IRR\",\"lines\":[{\"accountId\":\"$ASSET\",\"side\":\"ENTRY_SIDE_DEBIT\",\"amountMinor\":100000},{\"accountId\":\"$INCOME\",\"side\":\"ENTRY_SIDE_CREDIT\",\"amountMinor\":100000}],\"idempotencyKey\":\"smoke-post-1\"}" \
  "$LEDGER" ledger.v1.LedgerService/PostJournal | jq '{id: .journal.id, number: .journal.number, idempotentReplay}'
```

خروجی همان `id` و `number: "1"` را با `idempotentReplay: true` برمی‌گرداند و سند یا شماره جدیدی ساخته نمی‌شود.

**۵) تراز آزمایشی:**

```bash
grpcurl -plaintext -d '{"asOfDate":"2026-12-31"}' "$LEDGER" ledger.v1.LedgerService/GetTrialBalance | \
  jq '{rows: [.rows[] | {accountCode, accountName, accountType, debitMinor: (.debitMinor // "0"), creditMinor: (.creditMinor // "0"), balanceMinor: (.balanceMinor // "0")}], totalDebitMinor, totalCreditMinor, currency}'
```

خروجی نمونه:

```json
{
  "rows": [
    {"accountCode": "1001", "accountName": "Cash", "accountType": "ACCOUNT_TYPE_ASSET", "debitMinor": "100000", "creditMinor": "0", "balanceMinor": "100000"},
    {"accountCode": "4001", "accountName": "Sales Revenue", "accountType": "ACCOUNT_TYPE_INCOME", "debitMinor": "0", "creditMinor": "100000", "balanceMinor": "-100000"}
  ],
  "totalDebitMinor": "100000",
  "totalCreditMinor": "100000",
  "currency": "IRR"
}
```

**۶) دفتر کل حساب دارایی:**

```bash
grpcurl -plaintext \
  -d "{\"accountId\":\"$ASSET\",\"fromDate\":\"2026-12-01\",\"toDate\":\"2026-12-31\"}" \
  "$LEDGER" ledger.v1.LedgerService/GetAccountLedger | \
  jq '{openingBalanceMinor: (.openingBalanceMinor // "0"), entries: [.entries[] | {journalNumber, postingDate, side, amountMinor, runningBalanceMinor}], closingBalanceMinor, currency}'
```

خروجی نمونه: مانده ابتدایی `"0"`، یک سطر بدهکار `100000` با `runningBalanceMinor: "100000"`، مانده پایانی `"100000"` و `currency: "IRR"`.

**۷) قفل دوره و رد ثبت در دوره قفل‌شده:**

```bash
grpcurl -plaintext -H 'x-actor-id: smoke-user' \
  -d '{"period":"2026-12"}' \
  "$LEDGER" ledger.v1.LedgerService/LockPeriod
```

قفل دورهٔ `2026-12` با `lockedAt` برمی‌گردد. اکنون ثبت در همان ماه رد می‌شود:

```bash
grpcurl -plaintext \
  -d "{\"postingDate\":\"2026-12-20\",\"description\":\"Blocked by lock\",\"currency\":\"IRR\",\"lines\":[{\"accountId\":\"$ASSET\",\"side\":\"ENTRY_SIDE_DEBIT\",\"amountMinor\":5000},{\"accountId\":\"$INCOME\",\"side\":\"ENTRY_SIDE_CREDIT\",\"amountMinor\":5000}],\"idempotencyKey\":\"smoke-locked-1\"}" \
  "$LEDGER" ledger.v1.LedgerService/PostJournal
```

خروجی مورد انتظار:

```text
ERROR:
  Code: FailedPrecondition
  Message: accounting period is locked
  Details:
  1) {
       "@type": "type.googleapis.com/google.rpc.ErrorInfo",
       "domain": "ledger",
       "reason": "PERIOD_LOCKED"
     }
```

**۸) برگشت سند و صفر شدن مانده‌ها در تراز آزمایشی:**

چون دورهٔ `2026-12` قفل است، تاریخ برگشت در دورهٔ باز بعدی انتخاب می‌شود:

```bash
grpcurl -plaintext -H 'x-actor-id: smoke-user' \
  -d "{\"journalId\":\"$JOURNAL\",\"postingDate\":\"2027-01-05\",\"description\":\"Smoke reversal\",\"idempotencyKey\":\"smoke-reverse-1\"}" \
  "$LEDGER" ledger.v1.LedgerService/ReverseJournal | \
  jq '{journal: (.journal | {id, number, postingDate, reversalOfId, totalDebitMinor, totalCreditMinor, lines: [.lines[] | {side, amountMinor, accountId}]}), idempotentReplay: (.idempotentReplay // false)}'
```

سند برگشتی شماره `"2"`، `reversalOfId` برابر شناسهٔ سند اصلی، تاریخ `2027-01-05` و سطرهای برعکس (بستانکار برای حساب دارایی و بدهکار برای حساب درآمد) دارد.

```bash
grpcurl -plaintext -d '{"asOfDate":"2027-01-31"}' "$LEDGER" ledger.v1.LedgerService/GetTrialBalance | \
  jq '{rows: [.rows[] | {accountCode, accountName, debitMinor: (.debitMinor // "0"), creditMinor: (.creditMinor // "0"), balanceMinor: (.balanceMinor // "0")}], totalDebitMinor, totalCreditMinor, currency}'
```

خروجی نمونه:

```json
{
  "rows": [
    {"accountCode": "1001", "accountName": "Cash", "debitMinor": "100000", "creditMinor": "100000", "balanceMinor": "0"},
    {"accountCode": "4001", "accountName": "Sales Revenue", "debitMinor": "100000", "creditMinor": "100000", "balanceMinor": "0"}
  ],
  "totalDebitMinor": "200000",
  "totalCreditMinor": "200000",
  "currency": "IRR"
}
```

مانده هر دو حساب صفر شده و جمع بدهکار و بستانکار برابر است؛ جمع‌های تجمعی `200000` شامل سند اصلی و برگشتی است. در protojson فیلدهای دارای مقدار پیش‌فرض (صفر یا `false`) حذف می‌شوند؛ به همین دلیل در نمونه‌ها برای نمایش صفر از `// "0"` در `jq` استفاده شده است.

> برای اجرای تمیز همین سناریو روی یک volume تازه، پیش از شروع `docker compose -f deploy/docker-compose.yml --env-file .env down -v` را اجرا کنید یا کد حساب‌ها، تاریخ‌ها و کلیدهای idempotency را تغییر دهید. هدر `x-actor-id` اختیاری است و حذف آن actor را `system` می‌کند.

## حسابداری از طریق gateway

سرویس `gateway` تنها سطح عمومی HTTP حسابداری را ارائه می‌دهد و همهٔ عملیات را از طریق gRPC و کد تولیدشدهٔ `gen/go` به `ledger` می‌سپارد؛ `gateway` دسترسی مستقیمی به جدول‌های `ledger` ندارد. تصمیم‌های معماری این یکپارچگی در `docs/adr/0004-gateway-ledger-integration.md` ثبت شده است.

### متغیرهای محیطی یکپارچگی gateway ↔ ledger

| متغیر | پیش‌فرض | توضیح |
| --- | --- | --- |
| `LEDGER_GRPC_ADDR` | `localhost:18081` | آدرس gRPC سرویس `ledger` برای `gateway`؛ در `deploy/docker-compose.yml` برای سرویس gateway مقدار `ledger:18081` تنظیم شده است |
| `LEDGER_RPC_TIMEOUT` | `5s` | مهلت هر فراخوانی gRPC به ledger؛ باید duration مثبت باشد و مقدار نامعتبر باعث خطای پیکربندی و خروج gateway در startup می‌شود |

`gateway` در compose پس از healthy شدن `ledger` بالا می‌آید و اتصال gRPC آن lazy است؛ اگر `ledger` در دسترس نباشد، درخواست‌های حسابداری با `503 SERVICE_UNAVAILABLE` پاسخ می‌گیرند. نمونهٔ `LEDGER_RPC_TIMEOUT=5s` در `.env.example` قرار دارد.

### نقش‌ها و دسترسی (RBAC)

همهٔ مسیرهای زیر به هدر `Authorization: Bearer <access_token>` نیاز دارند؛ توکن نامعتبر یا غایب `401` و نقش غیرمجاز `403` می‌گیرد. نقش‌های مجاز:

- **خواندن** حساب‌ها، اسناد، قفل‌های دوره و گزارش‌ها: `admin`، `accountant`، `viewer`
- **ایجاد/غیرفعال‌سازی حساب و ثبت/برگشت سند**: `admin`، `accountant`
- **قفل کردن دوره مالی**: فقط `admin`

### نقاط انتهایی حسابداری

| متد | مسیر | نقش مجاز | status موفق | توضیح |
| --- | --- | --- | --- | --- |
| `GET` | `/v1/accounts` | هر سه نقش | `200` | فهرست حساب‌ها؛ queryهای `limit` (پیش‌فرض ۵۰، حداکثر ۱۰۰)، `offset` (پیش‌فرض ۰) و `include_inactive` (bool)؛ پاسخ `{items: [...]}` |
| `GET` | `/v1/accounts/{id}` | هر سه نقش | `200` | یک حساب با UUID معتبر؛ UUID نامعتبر `400` و حساب ناموجود `404` (`ACCOUNT_NOT_FOUND`) |
| `POST` | `/v1/accounts` | `admin`، `accountant` | `201` | ساخت حساب با `{code, name, type}`؛ `type` یکی از `asset`/`liability`/`equity`/`income`/`expense`؛ کد تکراری `409` (`ACCOUNT_CODE_EXISTS`) |
| `POST` | `/v1/accounts/{id}/deactivate` | `admin`، `accountant` | `200` | غیرفعال‌سازی idempotent حساب و بازگشت حساب با `is_active: false` |
| `GET` | `/v1/journals` | هر سه نقش | `200` | فهرست اسناد همراه سطرها؛ queryهای `limit` (۵۰/۱۰۰)، `offset`، `from_date` و `to_date` (`YYYY-MM-DD`)؛ پاسخ `{items: [...]}` |
| `GET` | `/v1/journals/{id}` | هر سه نقش | `200` | یک سند همراه سطرها؛ UUID نامعتبر `400` و سند ناموجود `404` (`NOT_FOUND`) |
| `POST` | `/v1/journals` | `admin`، `accountant` | `201` | ثبت سند متوازن؛ هدر اختیاری `Idempotency-Key`؛ پاسخ `{journal, idempotent_replay}`؛ در replay همان سند با `201` و `idempotent_replay: true` برمی‌گردد |
| `POST` | `/v1/journals/{id}/reverse` | `admin`، `accountant` | `201` | برگشت سند با `{posting_date, description?}` و هدر اختیاری `Idempotency-Key`؛ پاسخ `{journal, idempotent_replay}` |
| `GET` | `/v1/period-locks` | هر سه نقش | `200` | فهرست دوره‌های قفل‌شده صعودی: `{items: [{period, locked_at}]}` |
| `POST` | `/v1/period-locks` | `admin` | `200` | قفل idempotent دوره با `{period: "YYYY-MM"}` و پاسخ `{period, locked_at}` |
| `GET` | `/v1/reports/trial-balance` | هر سه نقش | `200` | تراز آزمایشی با فیلتر اختیاری `as_of_date=YYYY-MM-DD`؛ پاسخ شامل `rows`، جمع‌ها و `currency` |
| `GET` | `/v1/accounts/{id}/ledger` | هر سه نقش | `200` | دفتر کل حساب با فیلترهای اختیاری `from_date` و `to_date`؛ پاسخ شامل `entries`، مانده ابتدایی/پایانی و `currency` |

خطاهای بدنه/اعتبارسنجی/دامنه همگی با پاکت یکسان `xerror` برمی‌گردند: `{success: false, message, code, fields?, request_id}` که `code` همان status HTTP عددی است. هدر `Idempotency-Key` پس از trim حداکثر ۱۲۸ کاراکتر است و مقدار بلندتر `400` می‌دهد. فیلدهای بدون مقدار در پاسخ‌های JSON به‌صورت رشتهٔ خالی (`""`) یا صفر برگردانده می‌شوند (مثلاً `reversal_of_id` برای سند عادی `""` است).

### نمونه‌های JSON درخواست و پاسخ

**ساخت حساب (`POST /v1/accounts`):**

```json
{
  "code": "1001",
  "name": "Cash",
  "type": "asset"
}
```

پاسخ `201`:

```json
{
  "id": "1060ac9e-0df2-475b-bc87-c5a86e2816c4",
  "code": "1001",
  "name": "Cash",
  "type": "asset",
  "is_active": true,
  "created_at": "2026-12-27T12:53:34.94363Z",
  "updated_at": "2026-12-27T12:53:34.94363Z"
}
```

فهرست حساب‌ها (`GET /v1/accounts`) و پاسخ `POST /v1/accounts/{id}/deactivate` به‌ترتیب `{ "items": [ <account>, ... ] }` و همان شیء حساب با `is_active: false` هستند.

**ثبت سند (`POST /v1/journals`) با هدر `Idempotency-Key: smoke-post-1`:**

```json
{
  "posting_date": "2026-12-15",
  "description": "Smoke sale",
  "currency": "IRR",
  "lines": [
    {
      "account_id": "1060ac9e-0df2-475b-bc87-c5a86e2816c4",
      "side": "debit",
      "amount_minor": 100000,
      "description": "Cash received"
    },
    {
      "account_id": "6deb2cd9-a4b3-4d29-906e-a963dba5a8ed",
      "side": "credit",
      "amount_minor": 100000,
      "description": "Sales"
    }
  ]
}
```

پاسخ `201`:

```json
{
  "journal": {
    "id": "f97de6a4-6ee9-44e9-9361-66dde6a42446",
    "number": 1,
    "posting_date": "2026-12-15",
    "description": "Smoke sale",
    "currency": "IRR",
    "total_debit_minor": 100000,
    "total_credit_minor": 100000,
    "idempotency_key": "smoke-post-1",
    "reversal_of_id": "",
    "created_at": "2026-12-27T12:53:35.072918Z",
    "lines": [
      {
        "id": "1a82e1a1-6b21-4d0f-a854-ad9592bf85c0",
        "account_id": "1060ac9e-0df2-475b-bc87-c5a86e2816c4",
        "side": "debit",
        "amount_minor": 100000,
        "description": "Cash received",
        "line_no": 1
      },
      {
        "id": "df507857-7160-404d-a0b1-c62f82615021",
        "account_id": "6deb2cd9-a4b3-4d29-906e-a963dba5a8ed",
        "side": "credit",
        "amount_minor": 100000,
        "description": "Sales",
        "line_no": 2
      }
    ]
  },
  "idempotent_replay": false
}
```

تکرار همان درخواست با همان `Idempotency-Key` همان `journal` (همان `id` و `number: 1`) را برمی‌گرداند و فقط `idempotent_replay` برابر `true` می‌شود. `GET /v1/journals/{id}` همان شیء `journal` را برمی‌گرداند و `GET /v1/journals` پاسخ `{ "items": [ <journal>, ... ] }` دارد.

**برگشت سند (`POST /v1/journals/{id}/reverse`) با هدر `Idempotency-Key: smoke-reverse-1`:**

```json
{
  "posting_date": "2027-01-05",
  "description": "Smoke reversal"
}
```

پاسخ `201` (سطرها با سمت برعکس و `reversal_of_id` برابر سند اصلی):

```json
{
  "journal": {
    "id": "9b947540-1179-4af8-8c62-ad0f477ebae0",
    "number": 2,
    "posting_date": "2027-01-05",
    "description": "Smoke reversal",
    "currency": "IRR",
    "total_debit_minor": 100000,
    "total_credit_minor": 100000,
    "idempotency_key": "smoke-reverse-1",
    "reversal_of_id": "f97de6a4-6ee9-44e9-9361-66dde6a42446",
    "created_at": "2026-12-27T12:53:35.228989Z",
    "lines": [
      {
        "id": "6ae4ba58-03fc-4907-840a-2e935272e677",
        "account_id": "1060ac9e-0df2-475b-bc87-c5a86e2816c4",
        "side": "credit",
        "amount_minor": 100000,
        "description": "Cash received",
        "line_no": 1
      },
      {
        "id": "5d0ed6c1-1d2b-4edf-a1c9-f61be5f20cb5",
        "account_id": "6deb2cd9-a4b3-4d29-906e-a963dba5a8ed",
        "side": "debit",
        "amount_minor": 100000,
        "description": "Sales",
        "line_no": 2
      }
    ]
  },
  "idempotent_replay": false
}
```

**قفل دوره (`POST /v1/period-locks`):**

```json
{
  "period": "2026-12"
}
```

پاسخ `200`:

```json
{
  "period": "2026-12",
  "locked_at": "2026-12-27T12:53:35.195368Z"
}
```

`GET /v1/period-locks` پاسخ `{ "items": [ { "period": "2026-12", "locked_at": "..." } ] }` برمی‌گرداند.

**تراز آزمایشی (`GET /v1/reports/trial-balance?as_of_date=2026-12-31`):**

```json
{
  "rows": [
    {
      "account_id": "1060ac9e-0df2-475b-bc87-c5a86e2816c4",
      "account_code": "1001",
      "account_name": "Cash",
      "account_type": "asset",
      "debit_minor": 100000,
      "credit_minor": 0,
      "balance_minor": 100000
    },
    {
      "account_id": "6deb2cd9-a4b3-4d29-906e-a963dba5a8ed",
      "account_code": "4001",
      "account_name": "Sales Revenue",
      "account_type": "income",
      "debit_minor": 0,
      "credit_minor": 100000,
      "balance_minor": -100000
    }
  ],
  "total_debit_minor": 100000,
  "total_credit_minor": 100000,
  "currency": "IRR"
}
```

**دفتر کل حساب (`GET /v1/accounts/{id}/ledger?from_date=2026-12-01&to_date=2026-12-31`):**

```json
{
  "entries": [
    {
      "journal_id": "f97de6a4-6ee9-44e9-9361-66dde6a42446",
      "journal_number": 1,
      "posting_date": "2026-12-15",
      "journal_description": "Smoke sale",
      "line_description": "Cash received",
      "side": "debit",
      "amount_minor": 100000,
      "running_balance_minor": 100000
    }
  ],
  "opening_balance_minor": 0,
  "closing_balance_minor": 100000,
  "currency": "IRR"
}
```

**نمونهٔ پاکت خطا (`403` و `409`):**

```json
{
  "success": false,
  "message": "دسترسی به این عملیات مجاز نیست.",
  "code": 403,
  "request_id": "b236f888-7057-4512-b4e2-04fdc6a7a3e4"
}
```

در خطای اعتبارسنجی `400`، فیلد `fields` نیز اضافه می‌شود؛ مثلاً `{"fields":{"lines":"تعداد آیتم‌های این فیلد نباید کمتر از 2 باشد."}}`.

### نگاشت خطاهای ledger به HTTP

`xerror.FromLedgerError` ابتدا `ErrorInfo` با `Domain="ledger"` و Reason شناخته‌شده را نگاشت می‌کند و در غیر این صورت بر اساس کد gRPC تصمیم می‌گیرد. پیام خام gRPC هرگز در پاسخ HTTP قرار نمی‌گیرد و متن پاسخ همیشه از کاتالوگ پیام‌های `xerror` است.

| Reason در `ErrorInfo` | کد gRPC | کد `xerror` | HTTP | پیام پاسخ |
| --- | --- | --- | --- | --- |
| `ACCOUNT_CODE_EXISTS` | `AlreadyExists` | `ACCOUNT_CODE_EXISTS` | `409` | حسابی با این کد از قبل وجود دارد. |
| `ACCOUNT_NOT_FOUND` | `NotFound` | `ACCOUNT_NOT_FOUND` | `404` | حساب مورد نظر یافت نشد. |
| `ACCOUNT_INACTIVE` | `FailedPrecondition` | `ACCOUNT_INACTIVE` | `409` | استفاده از حساب غیرفعال مجاز نیست. |
| `PERIOD_LOCKED` | `FailedPrecondition` | `PERIOD_LOCKED` | `409` | دوره مالی قفل شده است. |
| `UNBALANCED_JOURNAL` | `InvalidArgument` | `UNBALANCED_JOURNAL` | `400` | جمع بدهکار و بستانکار سند برابر نیست. |
| `JOURNAL_ALREADY_REVERSED` | `FailedPrecondition` | `JOURNAL_ALREADY_REVERSED` | `409` | این سند قبلاً برگشت خورده است. |
| `CANNOT_REVERSE_REVERSAL` | `FailedPrecondition` | `CANNOT_REVERSE_REVERSAL` | `409` | امکان برگشت سند برگشتی وجود ندارد. |
| `INVALID_CURRENCY` | `InvalidArgument` | `INVALID_CURRENCY` | `400` | ارز سند با ارز پایه هم‌خوانی ندارد. |
| `IDEMPOTENCY_KEY_CONFLICT` | `Aborted` | `IDEMPOTENCY_KEY_CONFLICT` | `409` | کلید یکتایی درخواست قبلاً برای سند دیگری استفاده شده است. |

Reasonهای `INVALID_ARGUMENT` و `NOT_FOUND` در جدول بالا نیستند و از طریق fallback کد gRPC نگاشت می‌شوند. جدول fallback:

| کد gRPC | کد `xerror` | HTTP | توضیح |
| --- | --- | --- | --- |
| `InvalidArgument` | `BAD_REQUEST` | `400` | ورودی نامعتبر در سطح gRPC |
| `NotFound` | `NOT_FOUND` | `404` | مورد درخواستی یافت نشد |
| `AlreadyExists` / `FailedPrecondition` / `Aborted` | `CONFLICT` | `409` | تعارض یا پیش‌شرط ناموفق |
| `Unavailable` / `DeadlineExceeded` | `SERVICE_UNAVAILABLE` | `503` | ledger در دسترس نیست یا مهلت `LEDGER_RPC_TIMEOUT` تمام شده است |
| سایر کدها / خطای غیر gRPC | `INTERNAL_ERROR` | `500` | خطای داخلی؛ علت خام فقط در cause برای لاگ نگه داشته می‌شود |

### نمونه smoke کامل حسابداری از طریق gateway

این سناریوی کامل روی استک تازه اجرا می‌شود: ورود ادمین، ساخت و ورود کاربران `accountant` و `viewer`، ساخت حساب‌های `asset`/`expense`/`equity`/`income`، بررسی `403` برای viewer، ثبت سند متوازن و replay با `Idempotency-Key`، سند نامتوازن `400`، تراز آزمایشی و دفتر کل، تلاش accountant برای قفل دوره `403`، قفل دوره توسط admin، ثبت در دوره قفل‌شده `409`، برگشت سند، برگشت دوم `409`، برگشتِ برگشت `409`، تراز آزمایشی خنثی بعد از برگشت، غیرفعال‌سازی حساب و بررسی actor در `ledger.audit_logs`. پیش‌نیازها `curl` و `jq` هستند.

راه‌اندازی استک تازه (migrationها با سرویس‌های ابزار compose اجرا می‌شوند):

```bash
cp .env.example .env
docker compose -f deploy/docker-compose.yml --env-file .env down -v
docker compose -f deploy/docker-compose.yml --env-file .env up -d postgres
docker compose -f deploy/docker-compose.yml --env-file .env --profile tools run --rm migrate-ledger up
docker compose -f deploy/docker-compose.yml --env-file .env --profile tools run --rm migrate-gateway up
docker compose -f deploy/docker-compose.yml --env-file .env up --build -d --wait
```

```bash
BASE=http://localhost:18080
```

**۱) ورود ادمین پیش‌فرض:**

```bash
ADMIN_LOGIN=$(curl -sS -X POST "$BASE/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}')
ADMIN_TOKEN=$(printf '%s' "$ADMIN_LOGIN" | jq -r .access_token)
ADMIN_ID=$(printf '%s' "$ADMIN_LOGIN" | jq -r .user.id)
```

**۲) ساخت کاربران accountant و viewer و ورود آن‌ها:**

```bash
curl -sS -X POST "$BASE/v1/users" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"username":"accountant1","password":"accountant123","display_name":"Accountant","role":"accountant"}'

curl -sS -X POST "$BASE/v1/users" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"username":"viewer1","password":"viewer123","display_name":"Viewer","role":"viewer"}'

ACCOUNTANT_LOGIN=$(curl -sS -X POST "$BASE/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"accountant1","password":"accountant123"}')
ACCOUNTANT_TOKEN=$(printf '%s' "$ACCOUNTANT_LOGIN" | jq -r .access_token)
ACCOUNTANT_ID=$(printf '%s' "$ACCOUNTANT_LOGIN" | jq -r .user.id)

VIEWER_LOGIN=$(curl -sS -X POST "$BASE/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"username":"viewer1","password":"viewer123"}')
VIEWER_TOKEN=$(printf '%s' "$VIEWER_LOGIN" | jq -r .access_token)
```

**۳) ساخت حساب‌های asset/expense/equity/income:**

```bash
create_account() {
  curl -sS -X POST "$BASE/v1/accounts" \
    -H "Authorization: Bearer $ADMIN_TOKEN" \
    -H 'Content-Type: application/json' \
    -d "{\"code\":\"$1\",\"name\":\"$2\",\"type\":\"$3\"}" | jq -r .id
}

ASSET=$(create_account 1001 'Cash' asset)
EXPENSE=$(create_account 5001 'Rent Expense' expense)
EQUITY=$(create_account 3001 'Owner Capital' equity)
INCOME=$(create_account 4001 'Sales Revenue' income)
```

**۴) بررسی RBAC برای viewer (خواندن `200`، نوشتن `403`):**

```bash
curl -sS "$BASE/v1/accounts?limit=10" \
  -H "Authorization: Bearer $VIEWER_TOKEN" | jq '.items | length'

curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/accounts" \
  -H "Authorization: Bearer $VIEWER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"code":"9999","name":"Forbidden","type":"asset"}'
# {"success":false,"message":"دسترسی به این عملیات مجاز نیست.","code":403,"request_id":"..."}
# HTTP 403
```

**۵) ثبت سند متوازن با `Idempotency-Key` و تکرار همان کلید:**

```bash
JOURNAL_BODY="{\"posting_date\":\"2026-12-15\",\"description\":\"Smoke sale\",\"currency\":\"IRR\",\"lines\":[{\"account_id\":\"$ASSET\",\"side\":\"debit\",\"amount_minor\":100000,\"description\":\"Cash received\"},{\"account_id\":\"$INCOME\",\"side\":\"credit\",\"amount_minor\":100000,\"description\":\"Sales\"}]}"

POSTED=$(curl -sS -X POST "$BASE/v1/journals" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: smoke-post-1' \
  -d "$JOURNAL_BODY")
JOURNAL=$(printf '%s' "$POSTED" | jq -r .journal.id)
printf '%s' "$POSTED" | jq '{journal: (.journal | {id, number, posting_date, total_debit_minor, total_credit_minor, idempotency_key}), idempotent_replay}'
# number: 1, idempotent_replay: false

REPLAYED=$(curl -sS -X POST "$BASE/v1/journals" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: smoke-post-1' \
  -d "$JOURNAL_BODY")
printf '%s' "$REPLAYED" | jq '{id: .journal.id, number: .journal.number, idempotent_replay}'
# همان id سند قبلی، number: 1، idempotent_replay: true
```

**۶) رد سند نامتوازن با `400`:**

```bash
curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/journals" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"posting_date\":\"2026-12-16\",\"description\":\"Broken\",\"currency\":\"IRR\",\"lines\":[{\"account_id\":\"$ASSET\",\"side\":\"debit\",\"amount_minor\":100000},{\"account_id\":\"$INCOME\",\"side\":\"credit\",\"amount_minor\":90000}]}"
# {"success":false,"message":"جمع بدهکار و بستانکار سند برابر نیست.","code":400,"request_id":"..."}
# HTTP 400
```

**۷) تراز آزمایشی و دفتر کل حساب با viewer:**

```bash
curl -sS "$BASE/v1/reports/trial-balance?as_of_date=2026-12-31" \
  -H "Authorization: Bearer $VIEWER_TOKEN" | jq .
# دو سطر Cash و Sales Revenue؛ جمع بدهکار = جمع بستانکار = 100000

curl -sS "$BASE/v1/accounts/$ASSET/ledger?from_date=2026-12-01&to_date=2026-12-31" \
  -H "Authorization: Bearer $VIEWER_TOKEN" | jq .
# یک سطر بدهکار 100000، opening=0 و closing=100000
```

**۸) تلاش accountant برای قفل دوره (`403`) و قفل دوره توسط admin (`200`):**

```bash
curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/period-locks" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"period":"2026-12"}'
# {"success":false,"message":"دسترسی به این عملیات مجاز نیست.","code":403,"request_id":"..."}
# HTTP 403

curl -sS -X POST "$BASE/v1/period-locks" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"period":"2026-12"}' | jq .
# {"period":"2026-12","locked_at":"..."}
```

**۹) رد ثبت سند در دوره قفل‌شده (`409`):**

```bash
curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/journals" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: smoke-locked-1' \
  -d "{\"posting_date\":\"2026-12-20\",\"description\":\"Blocked by lock\",\"currency\":\"IRR\",\"lines\":[{\"account_id\":\"$ASSET\",\"side\":\"debit\",\"amount_minor\":5000},{\"account_id\":\"$INCOME\",\"side\":\"credit\",\"amount_minor\":5000}]}"
# {"success":false,"message":"دوره مالی قفل شده است.","code":409,"request_id":"..."}
# HTTP 409
```

**۱۰) برگشت سند در دوره باز بعدی (`201`):**

```bash
REVERSED=$(curl -sS -X POST "$BASE/v1/journals/$JOURNAL/reverse" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: smoke-reverse-1' \
  -d '{"posting_date":"2027-01-05","description":"Smoke reversal"}')
REVERSAL=$(printf '%s' "$REVERSED" | jq -r .journal.id)
printf '%s' "$REVERSED" | jq '{journal: (.journal | {id, number, posting_date, reversal_of_id, idempotency_key}), idempotent_replay}'
# number: 2, reversal_of_id برابر JOURNAL، idempotent_replay: false
```

**۱۱) برگشت دوم سند و برگشتِ سند برگشتی (هر دو `409`):**

```bash
curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/journals/$JOURNAL/reverse" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"posting_date":"2027-01-06","description":"Second reversal"}'
# {"success":false,"message":"این سند قبلاً برگشت خورده است.","code":409,"request_id":"..."}
# HTTP 409

curl -sS -w '\nHTTP %{http_code}\n' -X POST "$BASE/v1/journals/$REVERSAL/reverse" \
  -H "Authorization: Bearer $ACCOUNTANT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"posting_date":"2027-01-06","description":"Reverse reversal"}'
# {"success":false,"message":"امکان برگشت سند برگشتی وجود ندارد.","code":409,"request_id":"..."}
# HTTP 409
```

**۱۲) تراز آزمایشی خنثی بعد از برگشت:**

```bash
curl -sS "$BASE/v1/reports/trial-balance?as_of_date=2027-01-31" \
  -H "Authorization: Bearer $VIEWER_TOKEN" \
  | jq '{rows: [.rows[] | {account_code, debit_minor, credit_minor, balance_minor}], total_debit_minor, total_credit_minor, currency}'
# balance_minor هر دو حساب 0؛ total_debit_minor = total_credit_minor = 200000 (اثر سند اصلی و برگشتی خنثی)
```

**۱۳) غیرفعال‌سازی حساب expense (نمایش endpoint):**

```bash
curl -sS -X POST "$BASE/v1/accounts/$EXPENSE/deactivate" \
  -H "Authorization: Bearer $ADMIN_TOKEN" | jq '{id, code, is_active}'
# is_active: false
```

**۱۴) بررسی actor در `ledger.audit_logs`:**

```bash
docker compose -f deploy/docker-compose.yml --env-file .env exec -T postgres \
  psql -U minierp -d minierp -P pager=off \
  -c "SELECT actor_id, action, entity_type, entity_id, metadata->>'idempotency_key' AS idempotency_key FROM ledger.audit_logs ORDER BY id;"
```

خروجی مورد انتظار (۸ ردیف؛ مقادیر `actor_id` با `$ADMIN_ID` و `$ACCOUNTANT_ID` جلسهٔ جاری برابرند):

```text
               actor_id               |       action       | entity_type |              entity_id               | idempotency_key
--------------------------------------+--------------------+-------------+--------------------------------------+-----------------
 <admin-id>                           | account.create     | account     | <account-id>                         |
 <admin-id>                           | account.create     | account     | <account-id>                         |
 <admin-id>                           | account.create     | account     | <account-id>                         |
 <admin-id>                           | account.create     | account     | <account-id>                         |
 <accountant-id>                      | journal.post       | journal     | <journal-id>                         | smoke-post-1
 <admin-id>                           | period.lock        | period_lock | 2026-12                              |
 <accountant-id>                      | journal.reverse    | journal     | <reversal-id>                        | smoke-reverse-1
 <admin-id>                           | account.deactivate | account     | <expense-id>                         |
(8 rows)
```

`account.create`، `period.lock` و `account.deactivate` با actor ادمین و `journal.post` و `journal.reverse` با actor کاربر accountant ثبت شده‌اند؛ replayها و درخواست‌های ردشده ردیف audit جدیدی نساخته‌اند. برای اجرای دوبارهٔ smoke روی همان volume، تاریخ‌ها/کدها/کلیدها را عوض کنید یا با `down -v` از volume تازه شروع کنید.

## CI

ورک‌فلو `.github/workflows/ci.yml` روی هر push و pull_request اجرا می‌شود و این‌ها را بررسی می‌کند:

- `buf lint`
- `go vet ./...`، `go test ./...` و `go build ./...` برای `services/gateway`، `services/ledger` و `gen/go`
- اجرای تست‌های integration ledger با PostgreSQL 16: `go test -tags=integration -count=1 ./...` در `services/ledger` با `LEDGER_TEST_DATABASE_URL`
- اعتبارسنجی compose با `docker compose -f deploy/docker-compose.yml --env-file .env.example config -q`
- job `web`: `npm ci`، `npm run typecheck`، `npm test` و `npm run build` در پوشهٔ `web/`
- job `e2e`: بالا آوردن Postgres + migrationها + `ledger`/`gateway`/`web` با Compose، انتظار سلامت `http://localhost:3000/healthz` و اجرای `npm run e2e` (Playwright Chromium) با پاک‌سازی `docker compose ... down -v`

## نقشه راه

- **فاز ۱ (انجام‌شده):** اسکلت monorepo، سرویس‌های gateway و ledger، قراردادهای proto، Docker Compose، migration پایه، CI و مستندات
- **فاز ۲ (انجام‌شده):** احراز هویت و مجوزها: ورود، refresh با چرخش، logout، تغییر رمز، نشست PostgreSQL، JWT EdDSA، هش argon2id، RBAC سه‌نقشه و مدیریت کاربران توسط ادمین (ADR `0002-auth-and-access`)
- **فاز ۳ (انجام‌شده):** هسته حسابداری در ledger: حساب‌ها، اسناد دوطرفه تغییرناپذیر، برگشت سند، idempotency، قفل دوره، گزارش‌های تراز آزمایشی و دفتر کل حساب همراه با تست‌های integration (ADR `0003-ledger-core`)
- **فاز ۴ (انجام‌شده):** سناریوی بین‌سرویسی gateway ↔ ledger روی gRPC: APIهای HTTP حساب‌ها، اسناد، برگشت، قفل دوره و گزارش‌ها، نگاشت خطای ledger به `xerror`، انتقال actor با `x-actor-id` و `Idempotency-Key` (ADR `0004-gateway-ledger-integration`)
- **فاز ۵ (انجام‌شده):** UI راست‌چین React در `web/` شامل ورود/احراز هویت، سیستم طراحی RTL، صفحات حساب‌ها، اسناد (فهرست/جزئیات/ثبت/برگشت)، گزارش‌ها و داشبورد، به‌همراه سرو در Compose با nginx (ADR `0005-frontend-architecture`)
- **فاز ۶:** تست‌های تکمیلی (از جمله E2E) و مستندات
