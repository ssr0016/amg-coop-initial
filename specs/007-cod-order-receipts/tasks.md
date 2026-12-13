# Tasks for Downloadable COD Order Receipts

- [X] T001 Add the owner-scoped payment and refund receipt read endpoint.
- [X] T002 Add the order receipt preview and PDF downloads to My Orders.
- [X] T003 Give the order and return states labeled status colors in member and staff views.
- [X] T004 Add regression coverage for private receipt access, saved line items, and receipt and refund PDF downloads.
- [X] T005 Run PostgreSQL integration and browser verification.

## Verification

PostgreSQL-backed Go race and integration tests, Go vet and build, frontend typecheck and production build, and the Chromium membership and commerce suites passed locally. The commerce suite verified receipt access, the original payment and refund PDFs, and visually distinct fulfillment badge colors.
