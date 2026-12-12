# Tasks for Cart, COD Checkout, and Orders

## Foundation

- [x] T001 Add cart and order constraints in backend/pkg/market/storage/postgres/migrations/003_commerce.sql.

## User Story 1

- [x] T002 [US1] Add member-scoped cart reads and quantity mutations in backend/pkg/market/protocol/rest/cart.go.
- [x] T003 [US1] Connect product additions, cart quantities, and the cart badge in frontend/components/shop.tsx and frontend/components/market.tsx.

## User Story 2

- [x] T004 [US2] Implement transactional COD checkout and replay in backend/pkg/market/protocol/rest/orders.go.
- [x] T005 [US2] Connect delivery address, reviewed totals, and confirmation in frontend/components/shop.tsx.

## User Story 3

- [x] T006 [US3] Add member history and admin queue endpoints and connect order views in frontend/components/market.tsx and frontend/components/admin.tsx.

## Verification

- [x] T007 Verify the browser journey, order ownership, rollback, and concurrent checkout against disposable PostgreSQL.
- [x] T008 Update README.md with local checks and current demo boundaries.

## Verification evidence

- PostgreSQL 18.7 applied the three migrations and repeated admin seeding left one administrator.
- Membership and commerce browser suites passed against the production build and disposable PostgreSQL.
- The commerce suite covered cross-session carts, member and administrator visibility, stale totals and revisions, replay, and two simultaneous checkouts competing for the same stock.
- Go race, vet, build, TypeScript, and production build checks completed.
- The audit on Next.js 16.4.3 reported seven moderate advisories. The development server exited with its security update notice during browser verification, so the successful run used the production build.
- The commerce browser suite passed again on the Next.js production build after the auth and RBAC changes and migration 005. It covered cookie-backed carts, checkout, replay, and order visibility.
