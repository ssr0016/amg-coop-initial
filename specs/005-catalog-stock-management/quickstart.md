# Validate Catalog and Stock Management Locally

Run this guide after implementing the feature. Use a disposable PostgreSQL database, Go 1.25 or later, Node.js 22 or later, and two browser profiles or browser contexts. Follow the [local setup](../../README.md#run-locally) to seed the administrator and start Go and Next.js. Register and approve a member using the [integrated flow](../../README.md#try-the-integrated-flow). Use a fresh database for automated browser runs as described in the README.

Use the administrator profile for Admin Products and the member profile for the storefront and orders. For direct API checks, use the session or Bearer setup in the [local order-flow guide](../../backend/docs/local-order-flow.md) and the [catalog API contract](./contracts/catalog-and-stock.md).

## Publish and edit a product

1. Open **Admin → Products**. Create a product named **QA Rice** in **Food Products**, with price **PHP 165.50**, unit **2 kg**, a short description, and image reference `/images/rice.webp`.
2. Open the storefront in the member profile. The product appears at PHP 165.50 with an out-of-stock indicator. Open its detail page and confirm the same saved values.
3. Add 10 units through a manual adjustment, then place a COD order for one unit. Add another unit to a new cart and open checkout at PHP 165.50.
4. In Admin Products, rename the product to **QA Rice 2 kg** and set its price to **PHP 175.25**. Reload the member storefront to verify the new name and price. The first order still shows **QA Rice**, PHP 165.50, and one unit.
5. Submit the checkout review opened before the edit. Expect a price conflict and the refreshed total of PHP 175.25 with the delivery address preserved. Verify that there is no new order or stock decrease before explicitly reviewing and submitting again.
6. Attempt to save a zero price, a price with three decimal places, a blank required field, and an unsupported image reference. Expect validation feedback and verify that the public listing retains its last saved values. Repeat an edit through the API as a member and verify it is forbidden.

## Record and retry stock changes

1. Use a fresh product with exactly 10 units and no orders. Record `+5` with the reason **Delivery received**, then record `-3` with the reason **Damaged units**. Verify current stock is 12. The two new entries show signed deltas, resulting stocks of 15 and 12, the submitted reasons, the administrator ID, and timestamps.
2. Repeat the first request with the original request ID and payload. Expect the original entry with resulting stock 15. Reload and verify current stock is still 12 and the history count is unchanged. Change the reason while reusing the same request ID and expect a conflict.
3. Simulate a lost response by letting the first request complete on the server while suppressing its success response in the browser test. Reload the same admin tab and retry the pending adjustment. Verify that the original request ID is used, the current stock changes once overall, and exactly one history entry exists for that submission.
4. Attempt a `-13` adjustment, a zero adjustment, a fractional delta, and a blank reason. Verify stock and history remain unchanged.
5. In the member session, save a line with a quantity above the stock that will remain after the next adjustment, along with a second product. Reduce stock with an admin adjustment. Verify checkout is blocked, a strict reduction can be saved, and the second cart line remains intact.

## Discontinue, cancel, and relist

1. Place an eligible COD order containing the product and add that same product plus another product to a new cart. Record the stock after placing the order and the adjustment history count.
2. Discontinue the product in Admin Products. Verify it disappears from a fresh public listing and its detail API returns `404`. The existing order still shows its snapshot.
3. Open the saved cart. The discontinued line remains visible and cannot be increased or checked out. Remove it and verify the other cart line is still present.
4. Cancel the eligible order and retry the cancellation. Verify stock increases by the ordered quantity once. The product remains discontinued and the manual adjustment history count is unchanged.
5. Relist the product. Verify the same product ID and URL return to the storefront with restored stock and that the order and adjustment history remain accessible to the appropriate accounts.

## Integration and regression checks

Have the PostgreSQL-backed suite exercise the following cases through the HTTP entry points.

- Test every admin route as anonymous, approved member, and administrator, including adjustment history. Check that denied writes leave stored data intact.
- Upgrade a database populated through migration 005 with products, a saved cart, and an eligible COD order. Verify the original IDs, prices, stock, cart, and order snapshots survive. Existing products start active and have empty manual adjustment history.
- Run concurrent copies of the same adjustment. Expect one insert and one replay. Race two distinct removals that together exceed stock and verify only the valid removal commits.
- Overlap an adjustment with checkout and with cancellation. Verify the final count equals starting stock plus committed manual deltas, minus committed order quantities, plus quantities restored by committed cancellations. For a conflict, verify there are no partial stock, cart, order, or history writes.
- Test a positive adjustment near the integer stock ceiling while an eligible order holds units. Verify the adjustment leaves room for a later cancellation and that rejection leaves history intact.
- Exercise price and availability edits racing with checkout. Control which transaction acquires the product lock first and verify the corresponding outcome. If checkout wins, its snapshot reflects its locked values. If the edit wins, the old request is rejected when the reviewed total changes or the product becomes unavailable. A previously committed checkout replay still returns its original order ID.
- Exercise adjustment history across a page boundary and verify each saved entry appears once. Verify that a cart whose total exceeds the exact JSON integer range remains editable.

From the repository root, point `MARKET_TEST_DATABASE_URL` at an empty disposable PostgreSQL database, using a separate database for the running browser app. Run the existing checks with the feature's regression cases included.

```sh
(cd backend && go test -race -count=1 ./... && go vet ./... && go build ./...)
npm --prefix frontend run typecheck
npm --prefix frontend run build
npm --prefix frontend run test:e2e
npm --prefix frontend run test:commerce
```
