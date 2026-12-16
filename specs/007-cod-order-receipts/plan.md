# Implementation Plan for Downloadable COD Order Receipts

Use the current market HTTP router, order snapshots, PostgreSQL payment state, and Next.js member order history. The order owner can read `GET /api/orders/{orderId}/receipt` through the existing shop permission. The query additionally checks order ownership, completion, payment method, and recorded cash collection. The endpoint uses a single read and returns centavos as decimal strings. Existing orders and refunds work without a migration.

The receipt preview and PDF consume the same response. Generate downloads locally in the browser when requested. Display order and payment dates in Asia/Manila. Show the existing AMG storefront name as seller and the member account name as buyer. Expose only the paid amount and date of a refund to the member.

Extend the shared status styles and use a reusable return status badge in member and staff views. Keep state labels visible.

Verify access and snapshots with PostgreSQL-backed Go tests. Check both browser downloads, persisted refund status, and checkout regressions in the commerce suite.
