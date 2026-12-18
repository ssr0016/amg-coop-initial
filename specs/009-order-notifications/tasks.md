# Tasks for COD Order Confirmation Email

## Foundation

- [x] T001 Add additive migration for `email_notifications` and `local_email_inbox` per [data model](data-model.md) in `backend/pkg/market/storage/postgres/migrations/013_email_notifications.sql`.

## User story 1 — Order confirmation

- [x] T002 [US1] Test new, duplicate, concurrent and rejected checkout requests in `backend/pkg/market/protocol/rest/notifications_integration_test.go`.
- [x] T003 [US1] Queue immutable order confirmation payload and unique event key in `backend/pkg/notifications/notifications.go` and `backend/pkg/market/protocol/rest/order_notifications.go` and `orders.go`.

## User story 2 — Delivery recovery

- [x] T004 [US2] Test temporary failure, lost acceptance response, restart, concurrent workers and permanent recipient rejection in `backend/pkg/market/protocol/rest/notifications_integration_test.go`.
- [x] T005 [US2] Implement bounded worker processing, persisted retry schedule and terminal outcomes per [data model](data-model.md) in `backend/pkg/notifications/notifications.go`.
- [x] T006 [US2] Implement idempotent local inbox delivery per [delivery contract](contracts/delivery.md) in `backend/pkg/notifications/local.go`.
- [x] T007 [US2] Wire optional local delivery and graceful worker shutdown in `backend/cmd/market/app/server.go`.

## Verification

- [x] T008 Run PostgreSQL race tests, vet and build, document the local mode in `README.md`, and update `specs/roadmap.md` with actual verification status.

T001 precedes both stories. US1 is independently testable by placing orders and inspecting queued requests. US2 depends on the immutable request and is independently testable by driving the worker. The integration test tasks precede their corresponding implementation. Verification follows both stories.
