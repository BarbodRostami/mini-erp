# گزارش تأیید نهایی نسخه ۰.۱.۰ (MiniERP)

- **تاریخ بررسی:** 2026-12-28
- **برنچ بررسی:** `feat/issue-85-final-verification`
- **مبنای بررسی (`main`):** `a9b27bf4832869d366341c0422bfb66f430e587c` — Merge PR #90 (Issue #84)
- **دامنه:** Issue #85 — تأیید نهایی، پاک‌سازی و چک‌لیست انتشار؛ بدون تغییر قابلیت، معماری یا قراردادها.
- **نتیجهٔ کلی:** همهٔ بررسی‌های الزامی موفق بودند. باگ عملکردی در بررسی یافت نشد. تنها نکات غیرمسدودکننده در بخش [ریسک‌ها و پیگیری‌ها](#ریسکها-و-پیگیرها) آمده است.

## مرجع تغییرات فاز ۶ روی `main`

| Issue | PR | Merge commit | زمان merge (UTC) | عنوان |
| --- | --- | --- | --- | --- |
| #80 | #86 | `989e51df735a42e2ca44e6a5aa2e90060410830b` | 2026-12-28T10:08:36Z | test(web): add Playwright E2E setup, auth/accounts specs and CI job |
| #81 | #87 | `23addd2f6742becbba00585d7371d2f5cdedb6ce` | 2026-12-28T10:21:21Z | test(web): افزودن تست‌های E2E سند، گزارش‌ها، دوره‌ها و RBAC |
| #82 | #88 | `98ca0dc6cec15d85544d9058b55627b7014cf9fe` | 2026-12-28T10:41:50Z | ci: add web ESLint and Go gofmt/race quality gates |
| #83 | #89 | `04106cda446183235d38708142b796193f166fd4` | 2026-12-28T10:57:39Z | feat(seed): add idempotent demo seed script |
| #84 | #90 | `a9b27bf4832869d366341c0422bfb66f430e587c` | 2026-12-28T11:39:46Z | docs: finalize README, changelog, demo guide and resume highlights |

## محیط اجرا

| ابزار | نسخه |
| --- | --- |
| Go | `go1.27.5 linux/amd64` |
| Node.js / npm | `v22.24.0` / `10.9.9` |
| Docker / Docker Compose | `29.1.3` / `2.40.3` |
| buf (محلی) | `1.47.2` (در CI: `1.76.0` طبق `ci.yml`) |
| PostgreSQL | `16.16` (`postgres:16-alpine`) |

> روی میزبان `curl` نصب نبود؛ بررسی‌های HTTP با `fetch` در Node 22 روی همان endpointها انجام و خروجی آن ثبت شد.

## خلاصهٔ نتایج

| بررسی | نتیجه |
| --- | --- |
| Go (`gofmt`، `vet`، `test`، `test -race`، `build`) برای هر سه ماژول | ✅ موفق |
| `buf lint` | ✅ موفق (exit 0) |
| تست‌های integration دفتر کل با PostgreSQL واقعی (با و بدون `-race`) | ✅ موفق (۹ تست) |
| وب (`npm ci`، `lint`، `typecheck`، `test`، `build`) | ✅ موفق (۲۶ فایل / ۱۷۵ تست Vitest) |
| Playwright E2E روی استک Compose تمیز | ✅ موفق (۱۰ تست در ۳ spec) |
| استک کامل Compose (config، migration، up --build، health، UI، proxy) | ✅ موفق |
| اجرای دوبارهٔ `scripts/seed-demo.mjs` | ✅ idempotent (۶ حساب و ۵ سند، بدون تکرار) |
| بررسی secret و ارجاع برند/شرکت در فایل‌های tracked | ✅ موردی یافت نشد |
| CI روی `main` | ✅ سبز — [run 52287276137](https://github.com/BarbodRostami/minierp/actions/runs/52287276137) |

## ۱) بررسی‌های Go

برای هر سه ماژول `services/gateway`، `services/ledger` و `gen/go` دستورهای زیر اجرا شد:

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

خلاصهٔ خروجی:

| ماژول | `gofmt -l .` | `go vet` | `go test` | `go test -race` | `go build` |
| --- | --- | --- | --- | --- | --- |
| `services/gateway` | خالی | exit 0 | exit 0 — ۱۶ پکیج ok، ۱ پکیج بدون تست (۱۹۱ تابع Test) | exit 0 — ۱۶ پکیج ok | exit 0 |
| `services/ledger` | خالی | exit 0 | exit 0 — ۵ پکیج ok، ۳ پکیج بدون تست (۷۶ تابع Test) | exit 0 — ۵ پکیج ok | exit 0 |
| `gen/go` | خالی | exit 0 | exit 0 — ۲ پکیج بدون تست (کد تولیدشده) | exit 0 | exit 0 |

## ۲) Proto / buf

```bash
buf --version   # 1.47.2
buf lint        # exit 0
```

job `Buf lint` در CI نیز با نسخهٔ `1.76.0` (متغیر `BUF_VERSION` در workflow) روی `main` موفق است.

## ۳) تست‌های integration دفتر کل با PostgreSQL

**روش اجرا:** یک کانتینر موقت `postgres:16-alpine` (PostgreSQL 16.16) با دیتابیس آزمایشی `minierp_test` روی پورت محلی `55432` اجرا شد. تست‌ها با متغیر محیطی `LEDGER_TEST_DATABASE_URL` به آن متصل شدند و خودشان schema `ledger` را بازنشانی و migrationهای `migrations/ledger/*.up.sql` را اعمال می‌کنند. رمز استفاده‌شده فقط مقدار آزمایشی همان کانتینر محلی بود.

```bash
cd services/ledger
export LEDGER_TEST_DATABASE_URL='postgres://minierp:<test-password>@localhost:55432/minierp_test?sslmode=disable'

go test -tags=integration -count=1 ./...
# ok github.com/BarbodRostami/minierp/services/ledger/integration 0.689s
# exit 0

go test -race -tags=integration -count=1 ./...
# ok github.com/BarbodRostami/minierp/services/ledger/integration 1.914s
# exit 0
```

۹ تست integration (شامل هم‌زمانی ۲۰ worker، شماره‌گذاری هم‌زمان، قفل دوره، برگشت سند و audit) همگی پاس شدند:

`TestAccountCreationDuplicateCodeAndDeactivation`، `TestPostJournalPersistsAndValidates`، `TestConcurrentIdempotentPostJournal`، `TestConcurrentJournalNumbering`، `TestLockedPeriodRejectsPostingAndOtherPeriodSucceeds`، `TestReversalReversesSidesAndNeutralizesTrialBalance`، `TestTrialBalanceAndAccountLedgerWithSampleData`، `TestAuditLogRecordsActorForMutations`، `TestAuditEntityAndTimestampSanity`.

## ۴) بررسی‌های وب

```bash
cd web
npm ci
npm run lint
npm run typecheck
npm test
npm run build
```

خلاصهٔ خروجی:

- `npm ci`: exit 0 (هشدار `npm audit`: ۱ moderate و ۳ high — در بخش ریسک‌ها).
- `npm run lint`: exit 0 (ESLint).
- `npm run typecheck`: exit 0 (`tsc --noEmit`).
- `npm test`: **۲۶ فایل تست / ۱۷۵ تست** پاس شد (`vitest run`, حدود ۲.۴ ثانیه).
- `npm run build`: exit 0 — Vite 7.3.8، ۶۹ ماژول، خروجی در `dist/` (JS حدود `247.77 kB` / gzip `74.63 kB`، CSS حدود `14.79 kB` / gzip `3.84 kB`).

## ۵) تست E2E با Playwright روی استک تمیز

استک با `.env.example` از volume خالی ساخته شد:

```bash
docker compose -f deploy/docker-compose.yml --env-file .env.example down -v
docker compose -f deploy/docker-compose.yml --env-file .env.example up -d postgres
make migrate-up ENV_FILE=.env.example
docker compose -f deploy/docker-compose.yml --env-file .env.example up --build -d --wait

cd web
E2E_BASE_URL=http://localhost:3000 npm run e2e
```

نتیجه: **۱۰ تست پاس در ۳ spec** (`Running 10 tests using 3 workers`، `10 passed (3.1s)`):

- `web/e2e/auth-accounts.spec.ts` — ۵ تست (ورود/خروج و خطای فارسی، هدایت مسیر محافظت‌شده، ساخت/غیرفعال‌سازی حساب، نقش viewer)
- `web/e2e/journal-flow.spec.ts` — ۲ تست (ثبت سند چندسطری با Idempotency-Key پایدار و retry، برگشت سند و جلوگیری از برگشت دوباره)
- `web/e2e/reports-periods-rbac.spec.ts` — ۳ تست (تراز آزمایشی و فیلتر جلالی، داشبورد و قفل دوره، رد ثبت در دورهٔ قفل‌شده و RBAC)

## ۶) استک کامل Docker Compose

```bash
docker compose -f deploy/docker-compose.yml --env-file .env.example config -q
# exit 0 — سرویس‌های config: gateway, ledger, postgres, web (به‌علاوهٔ migrate-ledger و migrate-gateway زیر profile tools)

docker compose -f deploy/docker-compose.yml --env-file .env.example down -v --remove-orphans
docker compose -f deploy/docker-compose.yml --env-file .env.example up -d postgres
make migrate-up ENV_FILE=.env.example
docker compose -f deploy/docker-compose.yml --env-file .env.example up --build -d --wait
```

- **Migrationها:** ledger → `1/u baseline`، `2/u core`؛ gateway → `1/u users_sessions`؛ همگی موفق (exit 0).
- **ساخت و بالا آمدن:** `gateway`، `ledger`، `web` ساخته شدند و هر چهار کانتینر (`postgres`، `ledger`، `gateway`، `web`) در وضعیت `healthy` قرار گرفتند (`up --wait` exit 0).
- **بررسی‌های HTTP از طریق `http://localhost:3000` (proxy وب) و مستقیم gateway:**
  - `GET http://localhost:18080/healthz` → `200` با بدنهٔ `{"status":"ok"}`
  - `GET http://localhost:3000/healthz` → `200` با بدنهٔ `{"status":"ok"}` (proxy `/healthz`)
  - `GET http://localhost:3000/` → `200 text/html`، دارای `lang="fa" dir="rtl"` و عنوان `سامانه حسابداری مینی‌ERP`
  - `GET http://localhost:3000/accounts` → `200 text/html` (SPA fallback)
  - `POST http://localhost:3000/v1/auth/login` با اعتبارنامهٔ نمونهٔ مستند در `.env.example` → `200` (کلیدهای پاسخ: `access_token, expires_in, refresh_token, token_type, user`؛ توکن چاپ نشد)
  - `GET http://localhost:3000/v1/me` با Bearer token → `200`، کاربر `admin` با نقش `admin` (proxy `/v1`)
  - `GET http://localhost:3000/v1/accounts?limit=5` → `200`، `items=0` روی دیتابیس تمیز

## ۷) بررسی idempotency اسکریپت seed نمونه

پس از E2E، استک دوباره با `down -v` و migration تمیز ساخته شد و سپس اسکریپت با تاریخ پایهٔ پیش‌فرض `2026-12-15` دو بار اجرا شد:

```bash
node scripts/seed-demo.mjs   # اجرای اول
node scripts/seed-demo.mjs   # اجرای دوم
```

| مرحله | حساب‌ها | اسناد | journal_lines | audit_logs |
| --- | --- | --- | --- | --- |
| پس از اجرای اول | ۶ ساخته‌شده، ۰ موجود | ۵ ثبت‌شده، ۰ replay | ۱۰ | ۱۱ |
| پس از اجرای دوم | ۰ ساخته‌شده، ۶ موجود | ۰ ثبت‌شده، ۵ replay | ۱۰ | ۱۱ |

- شناسهٔ حساب‌ها و اسناد در اجرای دوم دقیقاً با اجرای اول یکسان بود (`replay` شدند).
- بررسی دیتابیس پس از اجرای دوم: `dup_account_codes=0`، `dup_seed_journal_descriptions=0`، `seed_journals_with_idempotency=5`.
- تعداد audit logها در اجرای دوم تغییر نکرد (replay سند یا audit جدیدی نساخت).

## ۸) بررسی امنیت، secret و برند/شرکت

- **Secret:** هر ۱۹۰ فایل tracked (به‌جز `web/package-lock.json`) با الگوهای private key block، GitHub token، AWS access key، OpenAI/Slack/Google API key، JWT literal، مقدار ۳۲ بایتی `GATEWAY_JWT_PRIVATE_KEY` و Bearer literal بلند اسکن شدند: **هیچ موردی یافت نشد**.
- تنها فایل env در repo، `.env.example` است؛ `.env` واقعی tracked نیست و در `.gitignore` قرار دارد.
- مقادیر رمز موجود در `.env.example`، `deploy/docker-compose.yml` و تست‌ها صرفاً مقادیر نمونهٔ توسعه/آزمایشی و مستندشده هستند؛ `GATEWAY_JWT_PRIVATE_KEY` به‌صورت پیش‌فرض خالی است و gateway در کاربرد واقعی باید مقدار امن بگیرد.
- **برند/کد شرکت:** جست‌وجوی tracked فایل‌ها برای `behinmed` / `بهین‌مد` / `erp-mainservice` / `erp-accounting` / `erp-inventory` / `erp-protos` / `erp-ui` بدون نتیجه بود. تنها ارجاع‌های repo به مسیر ماژول `github.com/BarbodRostami/minierp` است.

## ۹) وضعیت CI روی `main`

آخرین run روی `main` در HEAD `a9b27bf4832869d366341c0422bfb66f430e587c`:

- **Run ID:** [52287276137](https://github.com/BarbodRostami/minierp/actions/runs/52287276137) — وضعیت: `success` (workflow `CI`، event `push`، زمان ایجاد `2026-12-28T11:39:48Z`)
- **Jobها (همگی `success`):**
  - `Buf lint`
  - `Go (services/gateway)`
  - `Go (services/ledger)`
  - `Go (gen/go)`
  - `Ledger integration (Postgres)`
  - `Compose config`
  - `Web`
  - `E2E (Playwright)`

## ۱۰) پاک‌سازی و `.gitignore`

- `.gitignore` بررسی شد: `*.exe`/`*.test`/`*.out`/`coverage.out`، `node_modules/`، `dist/`، `test-results/`، `playwright-report/`، `.env` و `.env.*` (به‌جز `.env.example`) را پوشش می‌دهد.
- فایل موقت یا ناخواسته‌ای در فایل‌های tracked وجود نداشت؛ `git ls-files` فقط کد، مستندات، migrationها، proto/کد تولیدشده، تست‌ها و فایل‌های پیکربندی را نشان می‌دهد.
- فایل‌های ignored محلی (`.env`، `web/dist/`، `web/node_modules/`، `web/test-results/`) در repo نیستند. تغییر در `.gitignore` لازم نبود؛ در پایان استک Compose با `down -v` جمع شد.

## ریسک‌ها و پیگیری‌ها

- **هیچ باگ عملکردی یا شکست تستی در بررسی یافت نشد.**
- **هشدارهای `npm audit`:** ۴ مورد (۱ moderate، ۳ high) در وابستگی‌های `jsdom`، `parse5`، `react-router` و `react-router-dom` گزارش شد؛ رفع آن‌ها نیازمند ارتقای major (`jsdom` 31.3.0 و `react-router-dom` 7.18.8) است و در دامنهٔ این ایشو (فقط گزارش) نیست. پیشنهاد می‌شود به‌عنوان Issue جداگانه برای نسخهٔ بعدی بررسی شود.
- **نسخهٔ پکیج وب:** `web/package.json` همچنان `version: "0.0.0"` دارد (پکیج private) در حالی که `CHANGELOG.md` نسخهٔ محصول را `0.1.0` ثبت کرده است؛ برای انتشار v0.1.0 مسدودکننده نیست و در صورت تمایل در ایشوی جداگانه هم‌راستا شود.
- **تفاوت نسخهٔ buf محلی و CI:** بررسی محلی با `buf 1.47.2` و CI با `buf 1.76.0` موفق بود؛ job `Buf lint` روی `main` سبز است.

## انتشار نسخهٔ v0.1.0 (فقط دستورالعمل — اجرا با کاربر)

ساخت tag و GitHub Release در این ایشو انجام نشد و باید توسط کاربر پس از merge شدن PR همین ایشو انجام شود.

- [ ] PR ایشو #85 merge شده و آخرین CI روی `main` سبز است (run مرجع بالا و در صورت تغییر `main`، run جدید تأیید شود).
- [ ] `CHANGELOG.md` بخش `[0.1.0] - 2026-12-28` را دارد و `main` محلی با `origin/main` همگام و تمیز است.
- [ ] ساخت tag روی commit هدف (`main` پس از merge):
  ```bash
  git checkout main
  git pull --ff-only origin main
  git tag -a v0.1.0 -m "MiniERP v0.1.0"
  git push origin v0.1.0
  ```
- [ ] ساخت GitHub Release برای tag `v0.1.0` (نه pre-release):
  - روش UI: `Releases → Draft a new release`، انتخاب tag `v0.1.0`، عنوان `MiniERP v0.1.0`، متن انتشار از بخش `[0.1.0]` فایل `CHANGELOG.md`، سپس `Publish release`.
  - یا با CLI (پس از آماده کردن فایل متن انتشار از `CHANGELOG.md`):
    ```bash
    gh release create v0.1.0 --title "MiniERP v0.1.0" --notes-file <release-notes.md>
    ```
- [ ] پس از انتشار: صفحهٔ Release و tag را بررسی کنید، وجود source archives را ببینید و سبز بودن CI اجراشده برای tag/commit را تأیید کنید.
