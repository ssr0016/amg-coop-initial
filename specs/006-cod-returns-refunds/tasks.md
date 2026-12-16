# Tasks for COD Returns and Refunds

## Phase 1: Setup

- [X] T001 Verify the active feature and quality checklist in `.specify/feature.json` and `specs/006-cod-returns-refunds/checklists/requirements.md`.

## Phase 2: Foundation

- [X] T002 Add `backend/pkg/market/storage/postgres/migrations/007_cod_returns_refunds.sql` for the [Return case](./data-model.md#return-case) fields `id`, `order_id`, `reason`, `details`, `submitted_at`, `status`, `rejection_reason` and `version`, and the [Refund record](./data-model.md#refund-record) and [Audit event](./data-model.md#audit-event) keys, constraints and indexes.
- [X] T003 Wire the return window in `backend/cmd/market/app/server.go` and common transaction/replay handling in `backend/pkg/market/protocol/rest/returns.go` using the [Order](./data-model.md#order) eligibility and [Audit event](./data-model.md#audit-event) fields `case_id`, `version`, `actor_id`, `action`, `occurred_at`, `request_id`, `input`, and `evidence`.

## Phase 3: US1 Request a return (P1)

- [X] T004 [US1] Cover ownership, eligibility, history privacy and replay in `backend/pkg/market/protocol/rest/returns_integration_test.go`.
- [X] T005 [US1] Add member submission and the order projection in `backend/pkg/market/protocol/rest/returns.go` and `backend/pkg/market/protocol/rest/orders.go`, using [Return case](./data-model.md#return-case) reason, details and submission time.
- [X] T006 [US1] Wire the live member form in `frontend/components/shop.tsx` and `frontend/components/live-returns.tsx`. Read eligibility and display case status across sessions.

## Phase 4: US2 Decide a return (P1)

- [X] T007 [US2] Cover competing decisions and audit visibility in `backend/pkg/market/protocol/rest/returns_integration_test.go`.
- [X] T008 [US2] Add admin queue, detail and decisions in `backend/pkg/market/protocol/rest/admin_returns.go` and `backend/pkg/market/protocol/rest/returns_read.go`. Set [Refund record](./data-model.md#refund-record) `approved_amount_cents` from the stored order total.
- [X] T009 [US2] Add the Returns view and decision form in `frontend/components/admin.tsx` and `frontend/components/admin-returns.tsx`.

## Phase 5: US3 Record and reconcile payment (P1)

- [X] T010 [US3] Cover amount and reference conflicts, correction and reconciliation races, and retries in `backend/pkg/market/protocol/rest/returns_integration_test.go`.
- [X] T011 [US3] Implement payment, correction and reconciliation in `backend/pkg/market/protocol/rest/admin_returns.go` using [Refund record](./data-model.md#refund-record) `paid_amount_cents`, `method`, `reference`, `paid_at` and `reconciled_at`.
- [X] T012 [US3] Add exact amount input and audit display to `frontend/components/admin-returns.tsx` with typed transport in `frontend/lib/api.ts` and `frontend/lib/returns.ts`.

## Phase 6: Verification and documentation

- [X] T013 [P] Verify migration 007 against data created through 006 in `backend/pkg/market/storage/postgres/migrations/catalog_upgrade_test.go`.
- [X] T014 [P] Add the live browser journey in `frontend/tests/commerce.mjs`.
- [X] T015 [P] Document setup and examples in `README.md` and `backend/docs/amg-market-local.postman_collection.json`.
- [X] T016 Run the backend and frontend checks in `specs/006-cod-returns-refunds/quickstart.md`.

## Dependencies and execution order

Setup and foundation precede US1. US2 uses the case created by US1. US3 uses the approval created by US2. Stories can be tested independently with eligible-order, pending-case, or approved-case fixtures respectively. Each story pairs browser work and HTTP coverage on distinct files once the shared transport contract is available. The upgrade test, browser suite, and operator documentation can proceed independently once the feature is wired.

## Implementation strategy

Deliver member submission and status first, add administrator decisions, then add external payment and reconciliation. Run the focused PostgreSQL checks through the HTTP router and exercise the full browser flow before marking verification complete.

## Verification

PostgreSQL-backed Go race and integration tests, Go vet and build, frontend typecheck and production build, and the membership and commerce browser suites passed locally. The Postman collection and return request bodies were checked as JSON.
