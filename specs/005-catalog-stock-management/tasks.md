---
description: "Implementation tasks for Catalog and Stock Management"
---

# Tasks for Catalog and Stock Management

Use the [specification](./spec.md), [technical plan](./plan.md), [research](./research.md), [data model](./data-model.md), [API contract](./contracts/catalog-and-stock.md), and [verification guide](./quickstart.md).

Each checkbox identifies the files to change or verify. `[P]` marks tasks with separate files that can run concurrently after their prerequisites. `[US1]`, `[US2]`, and `[US3]` refer to the user stories in the specification.

## Phase 1 — Setup

- [X] T001 Establish a baseline on a disposable PostgreSQL database using the local setup in `README.md`. Run the backend suite from `backend/go.mod` with `MARKET_TEST_DATABASE_URL` set, and run the existing membership and commerce browser checks from `frontend/package.json`. Use a separate disposable database for the running app.

## Phase 2 — Foundation

- [X] T002 [P] Add the embedded migration `backend/pkg/market/storage/postgres/migrations/006_catalog_stock_management.sql`. Add the product availability column and adjustment table with account and product foreign keys, request uniqueness, and the history cursor index. Add the product-first order-item index for checking cancellable stock. Apply the [Product rules](./data-model.md#product) for `Product.is_active` and the [Stock adjustment rules](./data-model.md#stock-adjustment) for `Stock adjustment.id`, `Stock adjustment.product_id`, `Stock adjustment.actor_id`, `Stock adjustment.request_id`, `Stock adjustment.delta`, `Stock adjustment.resulting_stock`, `Stock adjustment.reason`, and `Stock adjustment.created_at`.
- [X] T003 [P] Add the catalog management permission for the existing administrator role in `backend/pkg/identity/accesscontrol/accesscontrol.go` for reuse by every admin catalog route.

## Phase 3 — US1 Publish and edit products (P1)

**Goal** — Publish and edit live products from Admin Products and keep shopper and order data consistent.

**Independent check** — Create a product and see it at zero stock in a separate shopper session. Use an in-stock seed product to verify that a name and price edit is visible on the storefront, a stale checkout total is rejected, and an existing order keeps its original snapshot. Exercise invalid writes and unauthorized access.

- [X] T004 [P] [US1] Add HTTP integration coverage for product list, create, and edit in `backend/pkg/market/protocol/rest/catalog_integration_test.go`. Exercise anonymous, member, and admin access, invalid writes, exact-centavo price validation, unauthorized writes leaving saved values intact, and public list and detail reads. Exercise both lock orders for price edits racing checkout, matching checkout replay after repricing, and edits to a cart with an unrepresentable total.
- [X] T005 [P] [US1] Add the separate admin and shopper browser scenario for product creation, storefront edits, stale-price checkout with retained address and explicit resubmission, and unchanged order snapshots in `frontend/tests/commerce.mjs`.
- [X] T006 [US1] Implement admin list, create, and edit in `backend/pkg/market/protocol/rest/admin_products.go` and mount the three routes in `backend/pkg/market/protocol/rest/server.go` behind the catalog permission. Use the [Product rules](./data-model.md#product) for `Product.id`, `Product.name`, `Product.description`, `Product.category`, `Product.price_cents`, `Product.image`, `Product.unit`, `Product.stock`, `Product.is_active`, and `Product.display_order`. Keep the existing public JSON shape and ordering.
- [X] T007 [US1] Keep current cart price and total computation in `backend/pkg/market/protocol/rest/cart.go` and the locked reviewed-total check and order snapshots in `backend/pkg/market/protocol/rest/orders.go`. Implement exact total handling at the browser integer limit, a checkout conflict for unrepresentable totals, and a cart response that keeps all lines editable. Apply the [Cart and order rules](./data-model.md#cart-and-order) and the [consistency rules](./data-model.md#migration-and-consistency-rules).
- [X] T008 [US1] Add typed admin product requests in `frontend/lib/api.ts` and `frontend/lib/models.ts`. Replace the local demo product list and create/edit actions with live API reads and writes in `frontend/components/admin-products.tsx`, mounted from `frontend/components/admin.tsx`. Use an image reference and decimal price field with server validation feedback. Keep product metadata writes independent of stock and availability.
- [X] T009 [US1] Bind the public product detail to the requested product ID in `frontend/components/market.tsx`. Handle unrepresentable cart totals and prevent checkout while preserving cart controls in `frontend/components/shop.tsx` and `frontend/lib/models.ts`. On a stale-total conflict, refresh the cart, keep the delivery address, and require another explicit submit.
- [X] T010 [US1] Run the US1 checks in `backend/pkg/market/protocol/rest/catalog_integration_test.go` and `frontend/tests/commerce.mjs`. Confirm the public edits, stale checkout conflict, and preserved order snapshots using a seeded in-stock product.

## Phase 4 — US2 Adjust stock with a record of the change (P1)

**Goal** — Apply manual stock deltas atomically, with an administrator-attributed history that survives retries.

**Independent check** — Starting with 10 units, record +5 and then −3. Confirm 12 units and two history entries. Replay the first adjustment with its original request ID, verify the original result is returned, and confirm stock and history stay unchanged.

- [X] T011 [P] [US2] Add HTTP integration coverage for adjustment and history access, malformed changes and cursors, negative stock, cancellation headroom, request replay and mismatch, cursor page boundaries, and concurrent duplicates, removals, checkout, and cancellation in `backend/pkg/market/protocol/rest/stock_adjustments_integration_test.go`. Use transaction barriers where the order of operations matters.
- [X] T012 [P] [US2] Add the browser adjustment and history scenarios to `frontend/tests/commerce.mjs`. Suppress a committed success response, reload the same admin tab, and verify the original submission is retried once. Verify current stock after replay and member cart cleanup after a stock drop.
- [X] T013 [US2] Implement manual adjustment and cursor-based history handlers in `backend/pkg/market/protocol/rest/stock_adjustments.go`. Under the product lock, check for replay before evaluating the current stock, account for cancellable units before positive adjustments, and commit the delta and history entry together. Apply the [Stock adjustment rules](./data-model.md#stock-adjustment) for `Stock adjustment.id`, `Stock adjustment.product_id`, `Stock adjustment.actor_id`, `Stock adjustment.request_id`, `Stock adjustment.delta`, `Stock adjustment.resulting_stock`, `Stock adjustment.reason`, and `Stock adjustment.created_at`, and the [Product rules](./data-model.md#product) for `Product.stock`.
- [X] T014 [US2] Mount both stock adjustment routes in `backend/pkg/market/protocol/rest/server.go` behind the catalog permission, using the [API contract](./contracts/catalog-and-stock.md#admin-endpoints) for replay responses and history pagination.
- [X] T015 [US2] Add adjustment and history types and requests in `frontend/lib/models.ts` and `frontend/lib/api.ts`. In `frontend/components/admin-products.tsx`, add adjustment and history controls, persist the pending request ID and payload across ambiguous retries and same-tab reloads, and refresh authoritative stock and history on success or replay.
- [X] T016 [US2] Verify and wire stock-conflict recovery in `backend/pkg/market/protocol/rest/cart.go`, `backend/pkg/market/protocol/rest/orders.go`, and `frontend/components/shop.tsx`. Keep strict reductions and removal available when stock falls below a saved quantity, and reject insufficient stock without changing the cart or inventory.

## Phase 5 — US3 Discontinue and relist products (P2)

**Goal** — Control whether a product can be sold while preserving its identity, carts, stock history, and order snapshots.

**Independent check** — Discontinue a product that appears in a placed order and a saved cart. Confirm public detail returns 404, remove the unavailable line without losing other lines, and cancel the order twice to verify a single restoration. Relist the same ID and confirm its stock and history.

- [X] T017 [P] [US3] Add HTTP integration coverage in `backend/pkg/market/protocol/rest/catalog_availability_integration_test.go` for role denial, repeated availability assignment, public detail and list filtering, discontinued cart cleanup, both lock orders for checkout versus discontinuation, committed checkout replay after discontinuation, one-time cancellation restoration, and relisting the same ID with its history.
- [X] T018 [P] [US3] Add browser coverage for discontinuing a product, removing an unavailable line from a mixed cart, preserving and cancelling its order, and relisting the same product in `frontend/tests/commerce.mjs`.
- [X] T019 [US3] Implement the availability assignment in `backend/pkg/market/protocol/rest/admin_products.go` and mount it behind the catalog permission in `backend/pkg/market/protocol/rest/server.go`. Filter public list and detail through `Product.is_active` and preserve `Product.id` as defined by the [Product rules](./data-model.md#product).
- [X] T020 [US3] In `backend/pkg/market/protocol/rest/cart.go` and `backend/pkg/market/protocol/rest/orders.go`, expose live sale availability on saved lines, reject positive cart updates to inactive products, permit removal, and validate availability under the existing checkout product locks. Preserve order replay and the availability-independent restock in `backend/pkg/market/protocol/rest/fulfillment.go`. Apply the [Cart and order rules](./data-model.md#cart-and-order) and [transaction invariants](./data-model.md#migration-and-consistency-rules).
- [X] T021 [US3] Add the availability request in `frontend/lib/api.ts` and the cart line availability flag in `frontend/lib/models.ts`. Add Discontinue and Relist controls in `frontend/components/admin-products.tsx`, and show discontinued cart lines as unavailable and removable in `frontend/components/shop.tsx`.

## Phase 6 — Cross-cutting verification and documentation

- [X] T022 [P] Verify an upgrade from migration 005 in `backend/pkg/market/storage/postgres/migrations/catalog_upgrade_test.go` with existing products, cart rows, and an eligible order. Confirm identity, current stock, prices, cart rows, and snapshots survive, with products active and manual adjustment history empty.
- [X] T023 [P] Add admin catalog, stock retry, and availability examples to `backend/docs/amg-market-local.postman_collection.json`. Update `backend/docs/local-order-flow.md` and `backend/docs/auth-rbac.md` for the changed cart contract and admin permission and validate the collection JSON and links.
- [X] T024 [P] Update the live catalog workflow in `README.md` and remove the product editing demo notice in `frontend/components/market.tsx`.
- [X] T025 Run the scenarios and commands in `specs/005-catalog-stock-management/quickstart.md`, including PostgreSQL-backed race tests, Go vet and build, frontend typecheck and build, and both browser suites. Verify PostgreSQL tests execute with `MARKET_TEST_DATABASE_URL` set.
- [X] T026 Apply the storefront-wide refinement requested during implementation in `frontend/app/globals.css`, `frontend/app/not-found.tsx`, `frontend/components/market.tsx`, `frontend/components/shop.tsx`, `frontend/components/account.tsx`, `frontend/components/admin.tsx`, `frontend/components/admin-products.tsx`, and `frontend/components/shared.tsx`. Review desktop and mobile renders across the storefront, product details, cart, checkout, account, orders, and admin.

## Dependencies and execution order

| Stage | Dependency |
| --- | --- |
| Setup | T001 establishes the baseline. |
| Foundation | T002 and T003 can run together after T001. |
| US1 | Starts after foundation. T004 and T005 can be prepared together. Finish the live product path and price review before extending the admin and cart screens. |
| US2 | Follows US1 to extend its admin screen and cart conflict behavior. T011 and T012 can be prepared together. Complete the stock transaction before mounting its APIs and wiring the form. |
| US3 | Follows US2 to integrate availability with the existing live admin list, cart recovery, and history checks. T017 and T018 can be prepared together. |
| Cross-cutting | T022, T023, and T024 can run together after the stories. T025 verifies the assembled feature. T026 reviews its storefront and management surfaces across viewport widths. |

## Requirements coverage

| Requirements | Tasks |
| --- | --- |
| FR-001, SC-005 | T003, T004, T006, T011, T014, T017, T019 |
| FR-002, FR-003, SC-001 | T004–T006, T008–T010, T019 |
| FR-004, SC-002 | T002, T011–T015 |
| FR-005, SC-003 | T017–T021 |
| FR-006, SC-004 | T005, T007, T009–T012, T016–T021 |
| FR-007, SC-001, SC-003 | T005, T007, T010–T011, T017–T018, T020, T022 |

## Parallel examples

- **US1** — Prepare the Go catalog request checks (T004) while preparing the separate browser sessions and price-review flow (T005).
- **US2** — Prepare the PostgreSQL concurrency cases (T011) alongside the browser lost-response case (T012).
- **US3** — Prepare the API availability and cancellation cases (T017) alongside the browser mixed-cart flow (T018).

## Implementation strategy

Implement and validate US1 first as the initial demo increment. Use a seeded in-stock product for checkout checks at that checkpoint. Complete both P1 stories for the first usable catalog and stock management release, then add US3 and run the full verification guide.
