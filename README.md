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
- هسته حسابداری: دفتر کل دوطرفه با حساب‌ها، سند تغییرناپذیر، idempotency، قفل دوره و گزارش‌های تراز آزمایشی/دفتر کل حساب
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

## CI

ورک‌فلو `.github/workflows/ci.yml` روی هر push و pull_request اجرا می‌شود و این‌ها را بررسی می‌کند:

- `buf lint`
- `go vet ./...`، `go test ./...` و `go build ./...` برای `services/gateway`، `services/ledger` و `gen/go`
- اجرای تست‌های integration ledger با PostgreSQL 16: `go test -tags=integration -count=1 ./...` در `services/ledger` با `LEDGER_TEST_DATABASE_URL`
- اعتبارسنجی compose با `docker compose -f deploy/docker-compose.yml --env-file .env.example config -q`

## نقشه راه

- **فاز ۱ (انجام‌شده):** اسکلت monorepo، سرویس‌های gateway و ledger، قراردادهای proto، Docker Compose، migration پایه، CI و مستندات
- **فاز ۲ (انجام‌شده):** احراز هویت و مجوزها: ورود، refresh با چرخش، logout، تغییر رمز، نشست PostgreSQL، JWT EdDSA، هش argon2id، RBAC سه‌نقشه و مدیریت کاربران توسط ادمین (ADR `0002-auth-and-access`)
- **فاز ۳ (انجام‌شده):** هسته حسابداری در ledger: حساب‌ها، اسناد دوطرفه تغییرناپذیر، برگشت سند، idempotency، قفل دوره، گزارش‌های تراز آزمایشی و دفتر کل حساب همراه با تست‌های integration (ADR `0003-ledger-core`)
- **فاز ۴:** سناریوی بین‌سرویسی gateway ↔ ledger روی gRPC
- **فاز ۵:** UI راست‌چین React در `web/`
- **فاز ۶:** تست‌های تکمیلی و مستندات
