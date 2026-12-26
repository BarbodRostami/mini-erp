# MiniERP

MiniERP یک monorepo شخصی برای یک Mini ERP است؛ با هدف رزومه‌ای و آموزشی ساخته می‌شود تا معماری میکروسرویس با Go، ارتباط gRPC، PostgreSQL و یک UI راست‌چین React در یک پروژه‌ی قابل‌اجرا کنار هم دیده شود.

## معماری

`gateway` تنها سطح HTTP عمومی پروژه است و قراردادهای دامنه از طریق gRPC به `ledger` (سرویس داخلی حسابداری) منتقل می‌شوند. PostgreSQL به‌عنوان دیتابیس زیرساخت در اختیار سرویس‌ها قرار می‌گیرد و migrationهای هر سرویس به‌صورت صریح مدیریت می‌شوند.

```mermaid
flowchart LR
    Client([کلاینت]) -->|HTTP :18080| Gateway[gateway]
    Gateway -->|gRPC :18081| Ledger[ledger]
    Gateway --> Postgres[(Postgres :5432)]
    Ledger --> Postgres
```

- **gateway**: سرور HTTP با `chi` روی پورت `18080` (احراز هویت، JWT/RBAC، مدیریت کاربران و `GET /healthz`)
- **ledger**: سرور gRPC روی پورت `18081` با health check و reflection
- **Postgres**: دیتابیس روی پورت `5432` (در compose با volume نام‌دار و healthcheck)
- **migrate-ledger / migrate-gateway**: ابزار golang-migrate زیر profile `tools` برای اجرای migrationهای هر سرویس

## تکنولوژی‌ها

- Go (هر سرویس یک module جداگانه)، `log/slog`
- gRPC + Protocol Buffers، Buf برای lint و codegen
- PostgreSQL 16، golang-migrate
- احراز هویت: argon2id برای رمز عبور، JWT با EdDSA (Ed25519)، نشست PostgreSQL و RBAC سه‌نقشه
- Docker / Docker Compose
- React + TypeScript + Vite (فازهای بعدی، پوشه `web/`)

## ساختار پوشه‌ها

- `proto/`: قراردادهای proto نسخه v1 (`common.v1` و `ledger.v1`)
- `gen/go/`: کد Go تولیدشده از proto (کامیت می‌شود)
- `services/gateway/`: سرویس HTTP عمومی
- `services/ledger/`: سرویس داخلی gRPC
- `migrations/ledger/` و `migrations/gateway/`: migrationهای schema هر سرویس
- `deploy/`: `docker-compose.yml` و تنظیمات استقرار
- `docs/adr/`: تصمیم‌های معماری (ADR)
- `web/`: محل UI راست‌چین در فازهای بعدی

## پیش‌نیازها

- Go 1.27+ (نسخه‌ها در `go.mod` هر module مشخص شده‌اند؛ برای `gen/go` حداقل Go 1.26)
- Docker و Docker Compose v2
- `buf` (نسخه 1.x؛ در CI نسخه 1.76.0 استفاده می‌شود)
- `make` (اختیاری، برای اهداف migration)
- برای codegen: `protoc-gen-go` و `protoc-gen-go-grpc`
- برای نمونه‌های `curl` در بخش احراز هویت: `curl` و `jq` (برای استخراج توکن‌ها)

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
| ledger | `migrations/ledger/` | `000001_baseline`: schema `ledger` |

```bash
make help
make migrate-up             # اعمال همه migrationهای ledger و gateway
make migrate-down           # برگرداندن آخرین migration هر دو سرویس
make migrate-up-ledger      # فقط migrationهای ledger
make migrate-up-gateway     # فقط migrationهای gateway
make migrate-down-ledger    # برگرداندن آخرین migration ledger
make migrate-down-gateway   # برگرداندن آخرین migration gateway
```

به‌صورت پیش‌فرض از `.env.example` استفاده می‌شود؛ برای فایل env دیگر: `make migrate-up ENV_FILE=.env`. اجرای migration وابسته به سالم‌بودن Postgres در compose است. برای اجرای مستقیم golang-migrate بیرون از compose نیز مسیر هر سرویس با `-path migrations/<service>` و آدرس دیتابیس با `-database "$DATABASE_URL"` داده می‌شود؛ مثلاً:

```bash
migrate -path migrations/gateway -database "$DATABASE_URL" up
migrate -path migrations/ledger -database "$DATABASE_URL" up
```

`gateway` برای اتصال به PostgreSQL از `DATABASE_URL` استفاده می‌کند؛ در compose با host `postgres` تنظیم شده و در `.env.example` نمونه‌ای برای اجرای لوکال روی `localhost` قرار دارد. اگر اتصال یا Ping در startup برقرار نشود، `gateway` با پیام خطای روشن خارج می‌شود. اجرای migration مربوط به `gateway` پیش از بالا آمدن آن لازم است، چون seed کاربر ادمین به جدول `gateway.users` نیاز دارد.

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

## CI

ورک‌فلو `.github/workflows/ci.yml` روی هر push و pull_request اجرا می‌شود و این‌ها را بررسی می‌کند:

- `buf lint`
- `go vet ./...`، `go test ./...` و `go build ./...` برای `services/gateway`، `services/ledger` و `gen/go`
- اعتبارسنجی compose با `docker compose -f deploy/docker-compose.yml --env-file .env.example config -q`

## نقشه راه

- **فاز ۱ (انجام‌شده):** اسکلت monorepo، سرویس‌های gateway و ledger، قراردادهای proto، Docker Compose، migration پایه، CI و مستندات
- **فاز ۲ (انجام‌شده):** احراز هویت و مجوزها: ورود، refresh با چرخش، logout، تغییر رمز، نشست PostgreSQL، JWT EdDSA، هش argon2id، RBAC سه‌نقشه و مدیریت کاربران توسط ادمین (ADR `0002-auth-and-access`)
- **فاز ۳:** هسته حسابداری در ledger (حساب‌ها، اسناد، ترازنامه)
- **فاز ۴:** سناریوی بین‌سرویسی gateway ↔ ledger روی gRPC
- **فاز ۵:** UI راست‌چین React در `web/`
- **فاز ۶:** تست‌های تکمیلی و مستندات
