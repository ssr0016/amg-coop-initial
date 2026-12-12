# Tasks for COD Fulfillment

- [x] T001 Extend order constraints in backend/pkg/market/storage/postgres/migrations/004_fulfillment.sql.
- [x] T002 [US1] Implement shipment and collection in backend/pkg/market/protocol/rest/fulfillment.go and frontend/components/admin.tsx.
- [x] T003 [US2] Implement transactional cancellation and inventory restoration in backend/pkg/market/protocol/rest/fulfillment.go and the existing order views.
- [x] T004 Verify status, tracking, collection, authorization, and cancellation in frontend/tests/commerce.mjs.
- [x] T005 Update README.md and the roadmap with the verified status.

## Verification evidence

- Go race, vet, and build checks completed.
- The Next.js 16.5.1 production build and TypeScript checks passed. The npm audit returned zero findings.
- The membership and commerce browser suites passed against disposable PostgreSQL 18.7 with all four migrations. Commerce coverage included staff-only transitions, shipment tracking, cash collection, and concurrent cancellation with stock restored once.
- Both browser suites also passed through the Next.js 16.5.1 development server.
- The commerce browser suite passed again after the auth and RBAC changes and migration 005. It covered cookie-backed fulfillment, shipment tracking, COD collection, and concurrent cancellation with stock restored once.
