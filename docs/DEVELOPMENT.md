# راهنمای توسعه و کیفیت MiniERP

این سند جزئیات فنی توسعهٔ MiniERP را پوشش می‌دهد: ساختار پروژه، اجرای محلی سرویس‌ها و تست‌ها، migrationها، قراردادهای Proto، رابط کاربری و smoke دستی، و jobهای CI. برای نمای کلی، تصاویر و Quickstart به [README](../README.md) مراجعه کنید.

- [ساختار پوشه‌ها](#layout)
- [توسعه محلی](#local-dev)
- [رابط کاربری وب](#web-ui)
- [CI](#ci)

سایر مستندات: [مرجع API](API.md) · [راهنمای دمو](DEMO.md) · [ADRها](adr/) · [نکات رزومه](RESUME-HIGHLIGHTS.md)

---

<a id="layout"></a>
## ساختار پوشه‌ها

```text
.
├── proto/                     # قراردادهای proto نسخه v1 (common.v1 و ledger.v1)
├── gen/go/                    # کد Go تولیدشده از proto (کامیت می‌شود)
├── services/
│   ├── gateway/               # سرویس HTTP عمومی: app، controllers، auth، xerror، ledgerclient
│   └── ledger/                # سرویس gRPC حسابداری: api، pkg/ledger، pkg/ledgerstore، integration
├── migrations/
│   ├── gateway/               # users و sessions
│   └── ledger/                # baseline و 000002_core (accounts/journals/lines/period_locks/audit_logs)
├── deploy/docker-compose.yml  # Postgres، migrate-*، ledger، gateway، web
├── web/
│   ├── src/                   # pages، api، auth، components، lib (jalali/format/amount)
│   ├── e2e/                   # Playwright specs و helperها
│   ├── Dockerfile / nginx.conf
│   └── package.json
├── scripts/seed-demo.mjs      # seed نمونهٔ idempotent (Node 18+، بدون وابستگی)
├── docs/
│   ├── adr/                   # ADRهای 0001 تا 0005
│   ├── API.md                 # مرجع تفصیلی API، خطاها و smoke
│   ├── DEVELOPMENT.md         # همین راهنمای توسعه، تست و CI
│   ├── DEMO.md                # سناریوی دمو گام‌به‌گام
│   ├── RESUME-HIGHLIGHTS.md   # نکات انگلیسی رزومه
│   ├── VERIFICATION.md        # گزارش تأیید نسخهٔ ۰.۱.۰
│   └── screenshots/           # اسکرین‌شات‌ها و دموی README
├── .github/workflows/ci.yml   # Buf، Go، integration، compose، web، E2E
├── .env.example
├── buf.yaml / buf.gen.yaml
├── Makefile                   # اهداف migration
├── CHANGELOG.md
└── README.md
```

---

<a id="local-dev"></a>
## توسعه محلی

### Go: فرمت، vet، تست‌های واحد و build

```bash
for dir in services/gateway services/ledger gen/go; do
  (cd "$dir" && test -z "$(gofmt -l .)" && go vet ./... && go test -race ./... && go build ./...)
done
```

CI همین بررسی‌ها را برای هر سه module جداگانه اجرا می‌کند (`gofmt -l`، `go vet`، `go test -race` و `go build`). برای اجرای فقط یک ماژول وارد پوشهٔ آن شوید؛ مثلاً `cd services/ledger && go test -race ./...`.

### تست‌های integration سرویس ledger

تست‌های integration با build tag `integration` در `services/ledger/integration` هستند و بدون متغیر `LEDGER_TEST_DATABASE_URL` skip می‌شوند. این تست‌ها در دیتابیس هدف schema `ledger` را DROP و با migrationهای `migrations/ledger/*.up.sql` از نو می‌سازند؛ بنابراین از یک دیتابیس جدا (مثل `minierp_test`) استفاده کنید، نه دیتابیس توسعه:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env.example up -d postgres
docker compose -f deploy/docker-compose.yml --env-file .env.example exec -T postgres \
  psql -U minierp -d postgres -c 'CREATE DATABASE minierp_test;'   # فقط بار اول

cd services/ledger
LEDGER_TEST_DATABASE_URL='postgres://minierp:minierp_dev_password@localhost:5432/minierp_test?sslmode=disable' \
  go test -race -tags=integration -count=1 ./...
```

پوشش تست‌ها شامل ساخت/تکرار کد حساب و غیرفعال‌سازی، اعتبارسنجی ثبت سند، ۲۰ worker هم‌زمان برای idempotency و شماره‌گذاری اسناد، قفل دوره، برگشت و خنثی‌شدن تراز آزمایشی، گزارش‌های نمونه و ثبت actor در `ledger.audit_logs` است.

### وب: اجرای development و اسکریپت‌ها

پیش‌نیاز: Node.js 22+ و npm و در دسترس بودن `gateway` روی پورت `18080` (مثلاً با Compose):

```bash
cd web
npm ci
npm run dev
```

Vite روی `http://localhost:5173` بالا می‌آید و مسیرهای `/v1` و `/healthz` را به `http://localhost:18080` proxy می‌کند (`VITE_PROXY_TARGET` برای تغییر مقصد).

| دستور | توضیح |
| --- | --- |
| `npm run dev` | سرور توسعه Vite با proxy به gateway |
| `npm run build` | build تولید در `web/dist` |
| `npm run preview` | سرو محلی خروجی build |
| `npm run lint` | ESLint (flat config) |
| `npm run typecheck` | بررسی نوع‌ها با `tsc --noEmit` |
| `npm test` | اجرای تست‌های Vitest |
| `npm run e2e` | اجرای تست‌های Playwright E2E روی UI واقعی |

| متغیر | محل استفاده | پیش‌فرض | توضیح |
| --- | --- | --- | --- |
| `VITE_PROXY_TARGET` | dev (Vite) | `http://localhost:18080` | مقصد proxy مسیرهای `/v1` و `/healthz` در حالت توسعه |
| `VITE_API_BASE_URL` | build/runtime کلاینت | خالی (same-origin) | base اختیاری API؛ در حالت عادی خالی بماند |
| `WEB_PORT` | Compose | `3000` | پورت میزبان برای سرویس `web` |

### تست‌های E2E (Playwright)

تست‌های E2E در `web/e2e/` روی UI واقعی و استک Compose (با API و PostgreSQL واقعی) اجرا می‌شوند. ابتدا استک را با migration و build بالا بیاورید تا `http://localhost:3000/healthz` در دسترس باشد (بخش [Quickstart](../README.md#quickstart))، سپس:

```bash
cd web
npm ci
npx playwright install chromium          # در CI با --with-deps نصب می‌شود
npm run e2e
# آدرس دیگر:
E2E_BASE_URL=http://localhost:3000 npm run e2e
```

- تست‌ها با کاربر پیش‌فرض dev (`admin`/`admin123` یا `E2E_ADMIN_USERNAME` / `E2E_ADMIN_PASSWORD`) وارد می‌شوند، داده‌های یکتا با API می‌سازند و حساب‌ها/کاربران آزمایشی را در پایان غیرفعال می‌کنند تا روی دیتابیس موجود هم تکرارپذیر باشند.
- سه spec موجود: `auth-accounts.spec.ts` (ورود/خروج، مسیر محافظت‌شده، ساخت/غیرفعال‌سازی حساب، محدودیت viewer)، `journal-flow.spec.ts` (سند چندسطری با ارقام فارسی/لاتین، تراز زنده، retry با `Idempotency-Key` ثابت، برگشت سند و خطای برگشت دوباره) و `reports-periods-rbac.spec.ts` (تراز آزمایشی با فیلتر جلالی، دفتر کل، داشبورد، قفل دوره و خطای `PERIOD_LOCKED`، تفاوت نقش accountant/viewer).
- در صورت شکست، trace و screenshot در `web/test-results` ذخیره و در CI به‌عنوان artifact آپلود می‌شوند.

### Proto و Buf

```bash
buf lint
buf generate
cd gen/go && go build ./...
```

منبع حقیقت قراردادها `proto/` است و کد تولیدشده در `gen/go/` کامیت می‌شود؛ تغییر قرارداد بدون به‌روزرسانی کد تولیدشده قابل قبول نیست و `buf lint` در CI بررسی می‌شود.

### Migrationها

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

---

<a id="web-ui"></a>
## رابط کاربری وب

UI در پوشهٔ `web/` با React 18، TypeScript، Vite و Tailwind CSS ساخته شده و کاملاً راست‌چین و فارسی است (جزئیات تصمیم‌های معماری در [ADR 0005](adr/0005-frontend-architecture.md)). API به‌صورت هم‌مبدأ (same-origin) از طریق proxy فراخوانی می‌شود و `VITE_API_BASE_URL` اختیاری است.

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

### چک‌لیست سریع smoke دستی UI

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

سناریوی کامل و گام‌به‌گام دمو در [docs/DEMO.md](DEMO.md) قرار دارد.

---

<a id="ci"></a>
## CI

ورک‌فلو `.github/workflows/ci.yml` روی هر `push` و `pull_request` اجرا می‌شود و این jobها را بررسی می‌کند:

- **`buf`**: نصب Buf 1.76.0 و اجرای `buf lint`
- **`go` (matrix روی `services/gateway`، `services/ledger` و `gen/go`)**: بررسی `gofmt -l`، `go vet ./...`، `go test -race ./...` و `go build ./...`
- **`integration`**: سرویس PostgreSQL 16 و اجرای `go test -race -tags=integration -count=1 ./...` در `services/ledger` با `LEDGER_TEST_DATABASE_URL`
- **`compose`**: اعتبارسنجی `docker compose -f deploy/docker-compose.yml --env-file .env.example config -q`
- **`web`**: `npm ci`، `npm run lint`، `npm run typecheck`، `npm test` و `npm run build` در پوشهٔ `web/`
- **`e2e`**: نصب Playwright Chromium، بالا آوردن Postgres و اجرای migrationها، build و اجرای `ledger`/`gateway`/`web` با Compose، انتظار سلامت `http://localhost:3000/healthz`، اجرای `npm run e2e`؛ در صورت شکست آپلود `web/test-results` و نمایش لاگ کانتینرها، و در پایان `docker compose ... down -v`
