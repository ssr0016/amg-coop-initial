# Validate COD Returns and Refunds Locally

These scenarios apply once the feature is implemented.

## Set up disposable databases

1. Follow [Run locally](../../README.md#run-locally) to seed an administrator, start the Go API, and start Next.js. Point the running app at an empty disposable PostgreSQL database and start Go with `MARKET_COD_RETURN_WINDOW=24h`. The duration is a test fixture.
2. In separate browser sessions, approve two member accounts as admin. Sign in as the first member on two devices or browser contexts and sign in as the second member in another context.
3. Place at least two COD orders as the first member. In **Admin → Orders**, process, ship, and complete both with cash collection. Save the item snapshots, order totals, fulfillment values, and current stock counts for comparison.

## Submit and decide

1. Open a completed order in **My orders**, submit a return with a reason and optional details, and record the time needed from opening order history through confirmation. Expect confirmation in under two minutes excluding sign-in. Reopen the order in the second session and verify its pending case, submitted reason, and time.
2. Try submitting again as the owner and accessing or submitting against the same order as the second member via the [HTTP contract](./contracts/http.md). Expect the original case to remain the only case and no details to be exposed to the other member.
3. Open the **Returns** view in **Admin → Orders** and filter by **Pending**. Attempt approval without confirming receipt. Confirm receipt and approve. Check the pending payment amount against the original order total.
4. Submit a case for the other completed order and reject it with a reason. Confirm the owner's view shows that reason and the case cannot accept payment.

## Record, correct, and reconcile

1. Attempt to record a refund with an amount that differs by one cent, then record an external cash refund using the approved amount and a synthetic receipt reference. The member sees the paid status with the exact refund amount. The case is visible in the admin queue for reconciliation.
2. Open the case in a second admin session. Correct the receipt reference from the first session and provide a reason. Check the old and new values in audit. Attempt to reconcile from the second session with its stale version and confirm it must reload before proceeding.
3. Reload and attempt reconciliation with a deliberately incorrect amount or reference. Confirm the case stays outstanding. Reconcile with the current amount and reference, confirm it leaves the outstanding queue, and inspect the audit actor, time, and outcome for each action.
4. Verify member order history keeps the completed status. Check that snapshots, collections, and stock counts match the pre-return values. Inspect the member order API response and confirm staff references and reconciliation history are absent.

## Run regression checks

Point `MARKET_TEST_DATABASE_URL` to a separate empty disposable database. The Go integration cases should cover the following.

- Apply migration 007 to a populated schema at migration 006. Verify existing order, line, collection and stock records and both eligible and ineligible old orders.
- Exercise owner, other member, admin, anonymous and pending accounts through the return paths and test member response privacy. Check exact deadline acceptance immediately before cutoff, rejection at cutoff, and the disabled-window behavior for new and existing cases.
- Retry each committed action after an ambiguous response and later state changes. Expect the original receipt and one event. Change the payload under the same request ID and expect a conflict. Race distinct requests for the same submission, decision, payment, or reconciliation.
- Race one payment reference across two cases and assert only one succeeds. Race correction against reconciliation and test stale versions after a time-only correction or a reference changed back to its earlier value. Check that failed writes leave audit and case state intact.
- Verify money precision with centavo strings at the checkout boundary, rejection of a one-cent mismatch, and bounded pagination of the admin queue and case audit.

From the repository root, run these checks once the matching implementation and tests are in place.

```sh
(cd backend && go test -race -count=1 ./... && go vet ./... && go build ./...)
npm --prefix frontend run typecheck
npm --prefix frontend run build
npm --prefix frontend run test:e2e
npm --prefix frontend run test:commerce
```

Keep the browser app running against its own disposable database. Follow the [browser-test prerequisites](../../README.md#checks) for the seeded administrator and Chromium settings.
