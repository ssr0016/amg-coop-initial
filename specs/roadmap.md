# AMG Co-op Market backend roadmap

Use the repository's native Spec Kit specify, plan, tasks, and implement workflow in the MarkDL Stack for each feature. Use the order-flow diagram as the journey reference. Keep the Next.js screens and the Go/PostgreSQL service.

| Feature | Depends on | Acceptance criteria | Status |
| --- | --- | --- | --- |
| [Membership and public catalog](001-membership-and-catalog/spec.md) | PostgreSQL | Approve or reject a member, sign in and out with a revocable browser session, browse the public catalog, and support API login, rotating refresh tokens, and role assignment. | Verified locally with Go integration and browser suites. |
| [Cart, COD checkout, and orders](002-cart-checkout-orders/spec.md) | Membership and catalog | Persist per-member carts, place a COD order atomically, prevent duplicate orders and overselling, show member history and admin queue. | Verified locally. |
| [COD fulfillment](003-cod-fulfillment/spec.md) | Cart and orders | Authorize admin transitions, record tracking, complete deliveries after COD collection, and restore stock once on eligible cancellation. | Verified locally. |
| [Catalog and stock management](005-catalog-stock-management/spec.md) | Catalog and orders | Administrators can publish, edit, discontinue, and relist products and record stock adjustments while preserving existing carts and order history. | Verified locally with PostgreSQL, browser suites, and Postman. |
| [Xendit checkout](014-xendit-checkout/spec.md) | Transactional checkout and fulfillment | Add online checkout, reconcile payment status and amounts, and release reserved stock safely when a payment attempt ends unsuccessfully. | Draft prepared. Xendit is the selected provider. Test account and payment policy are pending. The [superseded PayMongo draft](004-paymongo-checkout/spec.md) is kept for reference. |
| [COD returns and refunds](006-cod-returns-refunds/spec.md) | Completed COD orders with recorded cash collection | An eligible member can open a return, staff can decide it once, and an externally paid refund can be recorded and reconciled with an audit history. | Verified locally with PostgreSQL and browser suites. AMG sets the return window before rollout. Xendit refunds depend on Xendit checkout. |
| [Downloadable order receipts](007-cod-order-receipts/spec.md) | Order history and confirmed payment | Members can view their full itemized payment receipt and download a PDF from My Orders. | COD verified locally with PostgreSQL and Chromium. |
| [Item-level returns and replacements](#item-level-returns-and-replacements) | COD returns, order items, and stock management | Members can report affected items, attach photos, choose a preferred resolution, and exchange messages with staff. Staff can fulfill a replacement or record a refund and make its confirmation available to the member. | Verified locally with PostgreSQL, Chromium, and manual COD checks. |
| [Order confirmation emails](009-order-notifications/spec.md) | Transactional checkout | Queue one immutable email per order and retry delivery without duplicate acceptance. | Verified locally with PostgreSQL and controlled delivery. Production provider and sender are pending. |
| [Membership and status notifications](010-status-notifications/spec.md) | Order confirmation outbox | Notify members of membership decisions, shipment, payment, delivery, cancellation, and return updates. | Verified locally with PostgreSQL and controlled delivery. |
| [Password recovery](012-password-recovery/spec.md) | Email delivery and account sessions | Deliver expiring single-use reset links and revoke existing sessions after password reset. | Verified locally with PostgreSQL race tests, frontend typecheck, standalone build and Chromium password reset. Production email provider pending. |
| [Local container deployment and CI](011-local-deployment/spec.md) | Verified local workflows | Build and run the three services with Docker Compose, and verify Go and browser workflows in GitHub Actions. | Compose configuration and standalone build verified. Local standalone browser suites passed. [Hosted CI passed](https://github.com/ssr0016/amg-coop-initial/actions/runs/50326212434). Container runtime and restore drill pending. |
| Delivery policies and admin settings | Checkout, receipts, approved AMG policies | Confirm service coverage, delivery fee calculation, and production settings before enabling them. | Live read-only COD and return-window settings verified with PostgreSQL and Chromium. Editable delivery settings require the approved business policy. |
| Hands-on AWS deployment | Verified workflows and deployment readiness | Walk through cost review, network and secrets setup, app and PostgreSQL deployment, HTTPS, migrations, smoke tests, restore, and teardown in a user-approved staging environment. | Planned. |

Before public checkout, confirm delivery coverage, fees, cancellation and return policies, and provider accounts. Next.js 16.5.1 cleared the local npm audit. Run the dependency audit again before deploying and verify any framework upgrade with the full browser suite. Keep AWS provisioning and live payment testing pending until the relevant account and cost decisions are approved.

## Checkout through delivery

- **COD** — Create the order ID and show order confirmation at checkout. Staff process and ship the order, add tracking, and confirm delivery and cash collection before completing it. The payment receipt becomes available when collection is recorded.
- **Online payment (deferred)** — Create the order ID at checkout and show that payment is pending. Once Xendit confirms payment, make the receipt available and release the order for processing, shipment, and delivery.
- **Notifications (implemented locally)** — Start with email for order confirmation, confirmed payment, shipment, delivery, and return resolution. Keep the member’s order and tracking status available from My Orders.

## Order payment receipts

- In **My Orders**, give the order owner **View Receipt** and **Download PDF** for completed COD orders with confirmed cash collection. Orders remain eligible even when the member has no return case.
- Include seller and buyer names, order number, order and payment dates, payment method, item names, quantities, unit prices, applicable charges and discounts, and the total amount paid. Use the stored order lines and amounts so later catalog changes do not alter the receipt.
- Keep the original receipt available after a refund. Show the refund amount and date on a separate downloadable refund confirmation linked to the same order.

## Item-level returns and replacements

See the [feature specification](008-item-level-returns/spec.md) and [implementation tasks](008-item-level-returns/tasks.md).

- The member selects the affected order items and quantities, enters a reason, can attach photos of the damage, and chooses **Refund** or **Replacement** as the preferred resolution.
- The member and authorized staff can post messages with optional photo attachments in the return case. Each message shows its sender and timestamp. Staff can send return instructions and offer a refund for the member to accept if replacement stock is unavailable.
- For an approved replacement, staff record the replacement item and quantity, update stock when issuing the replacement, and can add tracking or pickup details and a photo of the outgoing item. The member can download a replacement slip and confirm receipt with an optional note and photo.
- For a refund, calculate the amount from the approved items, quantities, and original order amounts. After staff record payment, the member can download a refund confirmation. Staff can attach a supporting payment receipt and share a copy with sensitive details redacted.
- Apply the initial AMG policy. Multiply original unit prices by approved quantities, exclude delivery fees from partial refunds, record pickup or drop-off instructions per case, and keep damaged items out of sellable stock.
