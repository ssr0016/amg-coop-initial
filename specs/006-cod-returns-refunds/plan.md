# Implementation Plan for COD Returns and Refunds

**Feature** — `006-cod-returns-refunds`
**Working branch** — `006-cod-returns-refunds`, with the active feature selected in `.specify/feature.json`
**Date** — 2026-12-13
**Spec** — [spec.md](./spec.md)

## Summary

Add live returns to member order history and an administrator Returns view within Orders. Eligible members submit one full-order return. Administrators decide the case, record an external full refund, and reconcile it. Go and PostgreSQL own eligibility, state transitions, exact amounts, and audit history.

## Technical Context

| Area | Design |
| --- | --- |
| Runtime | Go module target 1.25, existing `database/sql` and pgx driver, Next.js, React, and TypeScript. |
| Storage | Additive embedded PostgreSQL migration with return cases, refund records, and audit events. |
| Project | Existing Go HTTP service and Next.js frontend with same-origin API calls. |
| Configuration | `MARKET_COD_RETURN_WINDOW` accepts a positive elapsed duration. An unset value keeps new submissions closed. AMG supplies the production value. |
| Testing | Go unit and disposable PostgreSQL integration tests, plus existing browser suites expanded with the live COD return flow. |
| Performance | Bounded admin queue and audit pages, stable indexed cursors, and short case transactions. The member submission acceptance target is under two minutes excluding sign-in. |
| Scope | One case and full external refund per completed COD order. Record and reconcile payments through the existing administrator role. Staff restock through the existing inventory workflow. |

## Constitution Check

The [constitution](../../.specify/memory/constitution.md) is still the Spec Kit template. The pre-design and post-design checks use repository conventions and the engineering instructions for this workspace.

| Gate | Post-design result |
| --- | --- |
| Preserve current flows | The migration adds tables, member order fields are additive, and fulfillment and stock writers keep their current behavior. |
| Reuse the architecture | The design uses the existing migration runner, authorization guards, Go route layer, browser API client, and order screens. |
| Keep money and audit consistent | The database serializes case actions and enforces uniqueness. State and audit commit together. Amounts come from the recorded order total. |
| Protect case details | Member reads use ownership checks and an explicit projection. Staff reference and audit details use administrator routes. |
| Test normal and concurrent flows | The [quickstart](./quickstart.md) covers all stories, the migration, invalid transitions, ambiguous responses, and concurrent operations. |

## Project Structure

| Area | Planned files and responsibilities |
| --- | --- |
| Schema | Add `007_cod_returns_refunds.sql` under [market migrations](../../backend/pkg/market/storage/postgres/migrations/). |
| Backend | Add return handlers and persistence operations under [market REST](../../backend/pkg/market/protocol/rest/). Extend server wiring, the member order query, and [application config](../../backend/cmd/market/app/server.go). |
| Frontend | Add typed API methods and projections under [frontend/lib](../../frontend/lib/). Add live controls to [order history](../../frontend/components/shop.tsx) and the [admin Orders page](../../frontend/components/admin.tsx). Reuse the order reload flow in [market.tsx](../../frontend/components/market.tsx). |
| Verification | Extend Go REST integration and migration coverage, the [commerce browser suite](../../frontend/tests/commerce.mjs), and the [local Postman collection](../../backend/docs/amg-market-local.postman_collection.json). Document setup in the repository README. |

## Phase 0 — Research

[Research](./research.md) records choices on order eligibility, configuration, authorization, serialization, immutable receipts, and the external payment record.

## Phase 1 — Design

1. Add the new tables and configure the return window. Use the original collection timestamp, status, and integer order total. Extend the member order response with eligibility and any existing case.
2. Add member submission and a live return form within order history. Keep delivery status in the existing fulfillment field and show return and payment status alongside it.
3. Add the administrator queue, case detail, and guarded approval and rejection. Validate expected version and persist each successful action with its audit event.
4. Add external payment recording, correction, and reconciliation. Validate the current amount and reference, enforce payment key uniqueness, and return the original receipt on a retry.
5. Verify old orders after migration, concurrent mutations, privacy, and the full browser journey.

The [data model](./data-model.md) defines the state and consistency rules. The [HTTP contract](./contracts/http.md) defines client behavior. The [quickstart](./quickstart.md) maps the design to runnable checks once implemented.

## Requirement Coverage

| Requirements | Planned work and verification |
| --- | --- |
| FR-001, FR-002, SC-001, SC-004 | Member ownership, server eligibility, deduplication, persisted order history, and timed browser flow. |
| FR-003 | Member-safe order projection and admin queue/detail, with explicit role and privacy checks. |
| FR-004, FR-005, SC-002 | Audited decision, physical receipt confirmation, immutable original order and one approved refund amount. |
| FR-006, FR-007, SC-002, SC-003 | External payment uniqueness, correction history, stale-write checks, and reconciliation against current evidence. |
| FR-008, FR-009, SC-002, SC-003 | Atomic state and audit, original action receipt on replay, inventory preservation, and regression cases. |
