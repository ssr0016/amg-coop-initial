# AMG Co-op Market backend roadmap

Use the repository's native Spec Kit specify, plan, tasks, and implement workflow in the MarkDL Stack for each feature. Use the order-flow diagram as the journey reference. Keep the Next.js screens and the Go/PostgreSQL service.

| Feature | Depends on | Acceptance criteria | Status |
| --- | --- | --- | --- |
| [Membership and public catalog](001-membership-and-catalog/spec.md) | PostgreSQL | Approve or reject a member, sign in and out with a revocable browser session, browse the public catalog, and support API login, rotating refresh tokens, and role assignment. | Verified locally with Go integration and browser suites. |
| [Cart, COD checkout, and orders](002-cart-checkout-orders/spec.md) | Membership and catalog | Persist per-member carts, place a COD order atomically, prevent duplicate orders and overselling, show member history and admin queue. | Verified locally. |
| [COD fulfillment](003-cod-fulfillment/spec.md) | Cart and orders | Authorize admin transitions, record tracking, complete deliveries after COD collection, and restore stock once on eligible cancellation. | Verified locally. |
| [Catalog and stock management](005-catalog-stock-management/spec.md) | Catalog and orders | Administrators can publish, edit, discontinue, and relist products and record stock adjustments while preserving existing carts and order history. | Verified locally with PostgreSQL, browser suites, and Postman. |
| Xendit checkout | Transactional checkout and fulfillment | Add online checkout, reconcile payment status and amounts, and release reserved stock safely when a payment attempt ends unsuccessfully. | Deferred. Xendit is the selected provider. The [superseded PayMongo draft](004-paymongo-checkout/spec.md) is kept for reference. |
| [COD returns and refunds](006-cod-returns-refunds/spec.md) | Completed COD orders with recorded cash collection | An eligible member can open a return, staff can decide it once, and an externally paid refund can be recorded and reconciled with an audit history. | Verified locally with PostgreSQL and browser suites. AMG sets the return window before rollout. Xendit refunds depend on Xendit checkout. |
| Order notifications | Persisted order, payment, delivery, and return events | Queue notifications transactionally and retry delivery without duplicate events. Start with email for order placement, payment, shipment, delivery, and return resolution. Confirm channels and provider with AMG. | Planned. |
| Hands-on AWS deployment | Verified workflows and deployment readiness | Walk through cost review, network and secrets setup, app and PostgreSQL deployment, HTTPS, migrations, smoke tests, restore, and teardown in a user-approved staging environment. | Planned. |

Before public checkout, confirm delivery coverage, fees, cancellation and return policies, and provider accounts. Next.js 16.5.1 cleared the local npm audit. Run the dependency audit again before deploying and verify any framework upgrade with the full browser suite. Keep AWS provisioning and live payment testing pending until the relevant account and cost decisions are approved.
