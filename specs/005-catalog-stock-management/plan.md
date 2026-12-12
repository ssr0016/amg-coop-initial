# Implementation Plan for Catalog and Stock Management

**Feature** — `005-catalog-stock-management`
**Working branch** — `main` (active Spec Kit feature selected in `.specify/feature.json`)
**Date** — 2026-12-12
**Spec** — [spec.md](./spec.md)

## Summary

Connect Admin Products to the PostgreSQL catalog through the existing Go API. Administrators can publish and edit products, record manual stock changes with a reason, and discontinue or relist products. Members keep editable carts that reflect current selling conditions, and placed orders continue to show their recorded names, prices, and quantities.

## Technical Context

| Area | Design |
| --- | --- |
| Language and dependencies | Go 1.25, existing `database/sql` and pgx driver, Next.js, React, and TypeScript. No additional runtime dependency is planned. |
| Storage | Existing PostgreSQL database and embedded migration runner. Add availability and manual adjustment history. |
| Target and project type | Existing Go HTTP service and Next.js web app in one repository. |
| Testing | Go unit and PostgreSQL-backed integration tests, existing membership and commerce browser checks, and browser scenarios for the live admin workflow. |
| Performance and consistency | Public edits are visible on the next load. Index history by product, return bounded history pages, and keep stock-changing transactions short. The specification defines no latency or throughput target. |
| Constraints | Existing admin authorization, categories, and single stock count per product. Scope covers catalog, carts, and COD. |

## Constitution Check

The constitution file is the stock Spec Kit template. The pre-design and post-design checks use the repository conventions and provided engineering instructions.

| Gate | Post-design result |
| --- | --- |
| Reuse the existing architecture | The plan extends the existing market handlers, access control, embedded migrations, API client, and admin screen. |
| Preserve persisted data and normal entry points | The migration preserves IDs, stock, and snapshots. The existing public catalog, cart, COD checkout, cancellation, and order endpoints remain in use. |
| Authorize operations and preserve consistency | Every admin route uses the shared permission guard. Stock adjustments are atomic and retry-safe. Checkout and cancellation keep their existing transaction boundaries. |
| Verify acceptance criteria | The [quickstart](./quickstart.md) covers all three user stories, permissions, migration compatibility, and concurrent operations. |

## Project Structure

| Area | Files and responsibilities |
| --- | --- |
| Schema | Add `006_catalog_stock_management.sql` under [embedded migrations](../../backend/pkg/market/storage/postgres/migrations/). |
| Backend | Extend [market REST handlers](../../backend/pkg/market/protocol/rest/) with admin catalog operations and update the catalog, cart, and checkout handlers. Reuse fulfillment restocking. Extend [identity access control](../../backend/pkg/identity/accesscontrol/). |
| Frontend | Update [admin.tsx](../../frontend/components/admin.tsx), [market.tsx](../../frontend/components/market.tsx), [shop.tsx](../../frontend/components/shop.tsx), [api.ts](../../frontend/lib/api.ts), and [models.ts](../../frontend/lib/models.ts). |
| Verification | Extend the PostgreSQL-backed coverage in the market REST package and add focused catalog scenarios under [browser tests](../../frontend/tests/). Refresh local Postman coverage and stale demo references during implementation. |

## Phase 0 — Research

The [research](./research.md) records the choices on price representation, product row locks, adjustment retries, and the cart and order compatibility rules.

## Phase 1 — Design

1. Apply the additive migration. Keep existing and new products active by default. Start new products at zero stock and expose availability changes through an explicit admin action.
2. Add the admin catalog permission and routes. Use the same PostgreSQL product records for public browsing and Admin Products. Separate selling details, adjustments, and availability into independent updates so each operation owns its fields.
3. Serialize stock changes through product locks. Store the administrator identity from the authenticated account. Commit the adjustment and the new stock in the same transaction, and resolve repeated request IDs before checking available stock.
4. Keep cart lines joined to live products. Mark discontinued lines as unavailable and let members remove them. Keep quantity reductions on out-of-stock active lines available. Validate current prices, availability, and quantities under product locks before creating an order. On a checkout conflict, refresh cart data and require a new user submission.
5. Keep the existing order snapshots and the one-time cancellation restoration. Test adjustment, checkout, and cancellation overlaps against PostgreSQL, including a cancelled order for a discontinued product.

The [data model](./data-model.md) defines storage and transaction invariants. The [contracts](./contracts/) define request and response behavior. The [quickstart](./quickstart.md) describes how to validate the finished feature.

## Requirement Coverage

| Requirements | Planned work and verification |
| --- | --- |
| FR-001, SC-005 | Shared catalog permission and role checks on every admin route. |
| FR-002, FR-003, SC-001 | Live admin writes, validation, and fresh active-only public reads. |
| FR-004, SC-002 | Atomic adjustments, retry handling, history, and contention tests. |
| FR-005, SC-003 | Reversible availability with stable product identity and cancellation coverage. |
| FR-006, SC-004 | Current cart data, cleanup controls, and locked checkout validation. |
| FR-007, SC-001, SC-003 | Immutable order line snapshots and one-time stock restoration. |
