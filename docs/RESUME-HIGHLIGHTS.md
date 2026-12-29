# MiniERP — Resume Highlights

MiniERP is a **personal portfolio project** (not company code): a mini-ERP monorepo built with Go, gRPC, PostgreSQL 16, React/TypeScript and Docker Compose. Every bullet below maps to code, tests, or docs in this repository.

## Resume / LinkedIn bullets

- **Full-stack ERP architecture (personal project):** Designed and built a mini-ERP monorepo with a Go HTTP gateway (`chi`), an internal gRPC ledger service with versioned Protobuf contracts checked by Buf, PostgreSQL 16, a Persian RTL React/TypeScript UI, and Docker Compose packaging with multi-stage non-root containers, an nginx-served SPA and healthchecks.
- **Double-entry accounting core with idempotency:** Enforced balanced journals at both service and database layers (CHECK constraints, positive line amounts, integer minor units), immutable posted journals, single-use reversals, and monthly period locks, with idempotent posting/reversal via an optional `Idempotency-Key`, partial unique index, replay semantics and unique-violation race handling covered by 20-worker concurrency tests.
- **Authentication, RBAC and auditability:** Implemented `argon2id` password hashing, short-lived EdDSA JWT access tokens backed by PostgreSQL session validation, SHA-256-hashed rotating refresh tokens with immediate revocation, three-role RBAC (`admin`, `accountant`, `viewer`), and authenticated actor propagation over gRPC metadata into atomic audit logs for every mutation.
- **Persian RTL UX, reporting and design system:** Delivered a fully right-to-left Persian UI with Jalali dates, Persian numeral parsing, single-flight token refresh, trial-balance and account-ledger reports, and a dark glass design system with accessible contrast; wrote five ADRs plus API/development references.
- **Testing and CI quality gates:** Covered the stack with Go unit/handler tests, real-PostgreSQL integration tests under the race detector, 175 Vitest tests and 10 Playwright E2E tests on the full Compose stack, gated by an 8-job GitHub Actions CI (`buf lint`, `gofmt`, `go vet`, integration tests, compose config, ESLint, typecheck, build and E2E), plus an idempotent demo seed script and step-by-step demo guide.

## Skills demonstrated

Go · gRPC · Protocol Buffers / Buf · PostgreSQL · SQL transactions and constraints · Idempotency and concurrency control · JWT (EdDSA) · argon2id · RBAC · REST API design · React · TypeScript · Vite · Tailwind CSS · RTL/Jalali UX · Playwright · Vitest · Docker Compose · GitHub Actions · ADR documentation

## Evidence in this repository

- Screenshots and demo GIF: [docs/screenshots/](screenshots/)
- Architecture and ADRs: [docs/adr/](adr/)
- Ledger invariants and idempotency design: [ADR 0003](adr/0003-ledger-core.md)
- Gateway ↔ ledger integration, errors and actor propagation: [ADR 0004](adr/0004-gateway-ledger-integration.md)
- Frontend architecture and token refresh: [ADR 0005](adr/0005-frontend-architecture.md)
- Concurrency and PostgreSQL integration tests: [services/ledger/integration/ledger_integration_test.go](../services/ledger/integration/ledger_integration_test.go)
- Playwright E2E specs: [web/e2e/](../web/e2e/)
- CI workflow and quality gates: [.github/workflows/ci.yml](../.github/workflows/ci.yml)
- Demo script and walkthrough: [docs/DEMO.md](DEMO.md)