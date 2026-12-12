# Tasks for Membership and Public Catalog

## Setup and foundation

- [x] T001 Initialize the Go service and database lifecycle in backend/cmd/market/app/server.go.
- [x] T002 Add database constraints for Account.id, Account.email, Account.member_id, Account.password_hash, Account.role, Account.status, Session.token_hash, Session.account_id, and Session.expires_at from [the data model](data-model.md) in backend/pkg/market/storage/postgres/migrations/001_market.sql.

## US1 — Application

- [x] T003 [US1] Validate and persist pending applications in backend/pkg/identity/protocol/rest/server.go and backend/pkg/identity/auth/authimpl/auth.go.
- [x] T004 [US1] Connect the existing signup form in frontend/components/account.tsx.

## US2 — Review and session

- [x] T005 [US2] Add admin bootstrap, authentication, authorization, and review in backend/pkg/identity/storage/postgres/store.go and backend/pkg/identity/protocol/rest/server.go.
- [x] T006 [US2] Connect the account and review screens in frontend/components/account.tsx and frontend/components/admin.tsx.
- [x] T007 [US2] Remove legacy credentials and session fields from frontend/lib/storage.ts and use the cookie-backed profile in frontend/components/market.tsx.

## US3 — Public browse

- [x] T008 [US3] Add migrations and public queries for Product.id, Product.price_cents, and Product.stock from [the data model](data-model.md) in backend/pkg/market/storage/postgres/migrations/ and backend/pkg/market/protocol/rest/server.go.
- [x] T009 [US3] Connect listing and detail in frontend/components/market.tsx with loading and error states.

## Verification

- [x] T010 Document local setup and demo boundaries in README.md.
- [x] T011 Verify Go and frontend checks, then run frontend/tests/membership.mjs against a disposable PostgreSQL database.

US1 and US3 can be tested independently after database setup. US2 acceptance uses an applicant from US1.

## US4 — API authentication and role assignment

- [x] T012 [US4] Add [Account.username and Account.bootstrap_admin](data-model.md), [RefreshFamily.id, RefreshFamily.account_id, RefreshFamily.expires_at, and RefreshFamily.revoked](data-model.md), and [RefreshToken.hash, RefreshToken.family_id, and RefreshToken.consumed](data-model.md) in backend/pkg/market/storage/postgres/migrations/005_identity.sql.
- [x] T013 [US4] Implement JWT login, refresh rotation, family revocation, and role assignment in backend/pkg/identity/auth/authimpl/auth.go and backend/pkg/identity/storage/postgres/store.go (FR-006, FR-007).
- [x] T014 [US4] Enforce shared authorization and credential precedence in backend/pkg/identity/protocol/rest/server.go and preserve the browser cookie flow (FR-007, FR-008).

- [x] T015 [US4] Verify JWT login, rotation, logout, member denial, credential precedence, and revocation across multiple sessions in backend/pkg/market/protocol/rest/auth_integration_test.go (SC-005, SC-006, SC-007).
- [x] T016 Rerun the membership and commerce Playwright suites against separate disposable databases to check the cookie flow after the RBAC changes (SC-004).

## Verification evidence

- PostgreSQL 18.7 applied both migrations. Two seed runs produced one administrator and the catalog contained 12 rows.
- A temporary update to a product row appeared through the Next.js catalog API and on the storefront.
- Playwright passed pending and rejected sign-in denial, approval, duplicate identifiers, unauthorized member actions, public browsing, and logout revocation.
- Go race, vet, and build commands and Next.js type checking and production build completed successfully.
- After the auth and RBAC changes, the PostgreSQL-backed Go race test, vet, and build passed. The integration test verified role-change revocation across multiple browser sessions and JWT families and session retention when the role stays the same.
- Next.js production build and type checking passed again. The membership and commerce Playwright suites passed against separate disposable PostgreSQL databases with migration 005 applied.
