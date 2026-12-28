# MiniERP — Resume Highlights

MiniERP is a portfolio mini-ERP monorepo built with Go, gRPC, PostgreSQL 16, React/TypeScript and Docker Compose. These bullets are based only on features implemented and verified in this repository.

## Resume / LinkedIn bullets

- **Full-stack ERP architecture:** Designed and built a mini-ERP monorepo with a Go HTTP gateway (`chi`), an internal gRPC ledger service, PostgreSQL 16, and a Persian RTL React 18/TypeScript UI, orchestrated with Docker Compose and versioned Protocol Buffer contracts checked with Buf.
- **Double-entry accounting core:** Implemented double-entry invariants at both the service and database layers (balanced journal CHECK constraints, positive line amounts, integer minor units), immutable posted journals, single-use reversals, and atomic header + lines + audit transactions with database-generated identity numbering.
- **Idempotency and concurrency:** Built idempotent journal posting and reversal around an optional `Idempotency-Key`, partial unique index, replay semantics, and unique-violation race handling; covered with 20-worker concurrency tests for idempotent replay and journal numbering.
- **Accounting reports and period control:** Implemented idempotent monthly period locks enforced on posting and reversal, plus trial-balance (as-of date) and account-ledger (opening, running and closing balances with date filters) reporting over PostgreSQL.
- **Authentication and session security:** Implemented `argon2id` password hashing, short-lived EdDSA JWT access tokens backed by PostgreSQL session validation, SHA-256-hashed rotating refresh tokens, immediate revocation on logout/password change/deactivation, and three-role RBAC (`admin`, `accountant`, `viewer`).
- **Actor propagation and audit trail:** Propagated authenticated actor identity from gateway to ledger over gRPC metadata and recorded audit logs atomically for mutations (`account.create`, `account.deactivate`, `journal.post`, `journal.reverse`, `period.lock`), without duplicate audit entries on replays or rejected requests.
- **Error handling without leaks:** Built a centralized error catalog and consistent HTTP error envelope (`success`, `message`, `code`, `fields`, `request_id`) that maps gRPC `ErrorInfo` reasons to HTTP statuses and localized Persian messages with safe fallbacks, never leaking raw gRPC/SQL errors.
- **RTL Persian frontend:** Delivered a fully right-to-left React UI with Jalali date conversion (`jalaali-js`), Persian numeral parsing/formatting, same-origin nginx reverse proxy, single-flight token refresh, and server-authoritative RBAC across dashboard, accounts, journals, reversals, trial balance and account ledger.
- **Testing and CI quality gates:** Built a layered test strategy with Go unit/handler tests, real-PostgreSQL integration tests under the race detector, a Vitest/Testing Library frontend suite, and 10 Playwright E2E tests running on the full Compose stack in CI, alongside `buf lint`, `gofmt`, `go vet`, Compose config validation, ESLint, typecheck and build jobs.
- **Migrations and developer experience:** Managed explicit `golang-migrate` migrations with per-service tracking tables in a shared database, and added an idempotent, dependency-free demo seed script plus five ADRs documenting architecture, auth, ledger, service integration and frontend decisions.
- **Production-style packaging:** Packaged Go services with multi-stage non-root container images and served the frontend build from nginx with SPA fallback, gzip, asset caching, baseline security headers and healthchecks across Compose services.

## Skills demonstrated

Go · gRPC · Protocol Buffers / Buf · PostgreSQL · SQL transactions and constraints · Idempotency and concurrency control · JWT (EdDSA) · argon2id · RBAC · REST API design · React · TypeScript · Vite · Tailwind CSS · RTL/Jalali UX · Playwright · Vitest · Docker Compose · GitHub Actions · ADR documentation

## Evidence in this repository

- Architecture and ADRs: [docs/adr/](adr/)
- Ledger invariants and idempotency design: [ADR 0003](adr/0003-ledger-core.md)
- Gateway ↔ ledger integration, errors and actor propagation: [ADR 0004](adr/0004-gateway-ledger-integration.md)
- Frontend architecture and token refresh: [ADR 0005](adr/0005-frontend-architecture.md)
- Concurrency and PostgreSQL integration tests: [services/ledger/integration/ledger_integration_test.go](../services/ledger/integration/ledger_integration_test.go)
- Playwright E2E specs: [web/e2e/](../web/e2e/)
- CI workflow and quality gates: [.github/workflows/ci.yml](../.github/workflows/ci.yml)
- Demo script and walkthrough: [docs/DEMO.md](DEMO.md)
