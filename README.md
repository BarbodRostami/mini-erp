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

- **gateway**: سرور HTTP با `chi` روی پورت `18080` (در حال حاضر `GET /healthz`)
- **ledger**: سرور gRPC روی پورت `18081` با health check و reflection
- **Postgres**: دیتابیس روی پورت `5432` (در compose با volume نام‌دار و healthcheck)
- **migrate-ledger / migrate-gateway**: ابزار golang-migrate زیر profile `tools` برای اجرای migrationهای هر سرویس

## تکنولوژی‌ها

- Go (هر سرویس یک module جداگانه)، `log/slog`
- gRPC + Protocol Buffers، Buf برای lint و codegen
- PostgreSQL 16، golang-migrate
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

## Quickstart

### ۱) اجرای کل استک با Compose

```bash
cp .env.example .env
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

```bash
make help
make migrate-up             # اعمال همه migrationهای ledger و gateway
make migrate-down           # برگرداندن آخرین migration هر دو سرویس
make migrate-up-ledger      # فقط migrationهای ledger
make migrate-up-gateway     # فقط migrationهای gateway
make migrate-down-ledger    # برگرداندن آخرین migration ledger
make migrate-down-gateway   # برگرداندن آخرین migration gateway
```

به‌صورت پیش‌فرض از `.env.example` استفاده می‌شود؛ برای فایل env دیگر: `make migrate-up ENV_FILE=.env`. اجرای migration وابسته به سالم‌بودن Postgres در compose است و به‌صورت خودکار در startup سرویس‌ها اجرا نمی‌شود.

`gateway` برای اتصال به PostgreSQL از `DATABASE_URL` استفاده می‌کند؛ در compose با host `postgres` تنظیم شده و در `.env.example` نمونه‌ای برای اجرای لوکال روی `localhost` قرار دارد. اگر اتصال یا Ping در startup برقرار نشود، `gateway` با پیام خطای روشن خارج می‌شود.

## CI

ورک‌فلو `.github/workflows/ci.yml` روی هر push و pull_request اجرا می‌شود و این‌ها را بررسی می‌کند:

- `buf lint`
- `go vet ./...`، `go test ./...` و `go build ./...` برای `services/gateway`، `services/ledger` و `gen/go`
- اعتبارسنجی compose با `docker compose -f deploy/docker-compose.yml --env-file .env.example config -q`

## نقشه راه

- **فاز ۱ (انجام‌شده):** اسکلت monorepo، سرویس‌های gateway و ledger، قراردادهای proto، Docker Compose، migration پایه، CI و مستندات
- **فاز ۲:** احراز هویت و مجوزها (JWT/RBAC)
- **فاز ۳:** هسته حسابداری در ledger (حساب‌ها، اسناد، ترازنامه)
- **فاز ۴:** سناریوی بین‌سرویسی gateway ↔ ledger روی gRPC
- **فاز ۵:** UI راست‌چین React در `web/`
- **فاز ۶:** تست‌های تکمیلی و مستندات
