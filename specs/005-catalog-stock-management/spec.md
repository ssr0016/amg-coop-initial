# Feature Specification for Catalog and Stock Management

**Feature directory** — `specs/005-catalog-stock-management`\
**Created** — 2026-12-12\
**Status** — Implemented and verified locally\
**Source** — [Backend roadmap](../roadmap.md), Catalog and stock management\
**Input** — Continue the catalog and stock work while online payment integration is deferred.

## User Scenarios & Testing

### US1 — Publish and edit products (P1)

An administrator creates and edits products in Admin Products. Shoppers see the saved product details on the storefront.

**Independent test** — Create a product, edit its name and price, and open the storefront in a separate browser session to confirm both changes. Verify that an existing order still displays its original name and price.

1. Given a valid product, saving it makes it available in the catalog. New products start with zero stock until an administrator records an adjustment.
2. Given an existing cart line, changing the product's price presents the current price before checkout. An attempt using a previously reviewed total that has changed prompts the member to review it again.
3. Given invalid product details or an unauthorized user, the edit is rejected and the public listing retains its saved values.

### US2 — Adjust stock with a record of the change (P1)

An administrator adds received stock or removes unavailable units. Each adjustment records the reason and who made it.

**Independent test** — Start with 10 units, add 5 for a delivery, and remove 3 for damage. Verify that 12 units are available and both adjustments are visible to an administrator.

1. Given insufficient units for a proposed removal, the operation fails with the recorded quantity and adjustment history intact.
2. Given a stock change that overlaps with a COD checkout or cancellation, the final quantity reflects every successful operation once and stays nonnegative.
3. Given a cart whose quantity exceeds the updated stock, the member can reduce or remove the line. Checkout reports the stock issue and preserves the cart.

### US3 — Discontinue and relist products (P2)

An administrator can remove a product from sale and relist it later. Members can still view their previous orders.

**Independent test** — Place a COD order, add the same product to a second cart, and discontinue the product. Verify it disappears from public listings, remains in the original order, and can be removed from the second cart. Relist it and verify the same product returns to the catalog.

1. A discontinued product is unavailable from public product details and cannot be added to a cart or checked out. A saved cart line stays visible as unavailable and can be removed.
2. Cancelling an eligible order restores its stock exactly once, including for discontinued products. The product stays off sale until relisted.
3. Relisting preserves the product identity, current stock, order history, and adjustment history.

### Edge Cases

- An active product with zero stock remains visible as out of stock.
- A price, stock, or availability change during checkout must be reflected in the outcome. A rejected checkout leaves the cart and stock unchanged.
- Repeating the same adjustment submission after a lost response records one adjustment and applies the quantity change once.

## Requirements

### Functional Requirements

- **FR-001** — Restrict product creation, edits, stock adjustments, adjustment history, and availability changes to administrators.
- **FR-002** — Let administrators create and edit the name, description, category, price, image reference, and selling unit. Validate required details and require a positive PHP price with at most two decimal places.
- **FR-003** — Show saved active products and current details consistently in public listing and detail views. Show active products with zero stock as out of stock.
- **FR-004** — Let administrators record a nonzero whole-unit increase or decrease with a reason. Store the signed change, resulting stock, reason, actor, and timestamp together with the stock change. Reject changes that would result in negative stock and apply each submitted adjustment at most once.
- **FR-005** — Let administrators discontinue and relist products while retaining their identity and history. Keep discontinued products out of public browsing and block new purchases.
- **FR-006** — Show current prices and availability for saved cart lines. Reject checkout for unavailable products, insufficient stock, or a changed reviewed total. Allow members to remove unavailable lines or reduce quantities when stock drops.
- **FR-007** — Preserve the recorded name, selling price, and quantity of placed order lines. Continue to restore stock exactly once when an eligible order is cancelled.

### Key Entities

- **Product** — A catalog entry with a stable identity, selling details, available stock, and sale availability.
- **Stock adjustment** — A record of a manual quantity change with its reason, resulting stock, administrator, and time.
- **Cart line and order line** — A cart line shows current selling conditions. An order line keeps the selling details captured when the order was placed.

## Success Criteria

### Measurable Outcomes

- **SC-001** — After an administrator creates or edits a valid product, a separate shopper session sees the saved details on its next catalog load. Existing order lines keep their original details.
- **SC-002** — Each successful adjustment submission changes stock once and records one history entry. Retried submissions and rejected removals add zero entries.
- **SC-003** — A discontinued item is unavailable in public browsing and cannot be bought through an existing cart. Cancelling an eligible order restores stock once and leaves the product discontinued.
- **SC-004** — A member whose reviewed price has changed or whose requested quantity exceeds stock gets a clear checkout result and can correct the cart without losing its other lines.
- **SC-005** — Anonymous visitors and members cannot perform any admin catalog or stock operation or view adjustment history.

## Assumptions

- Existing administrator permissions apply. The public catalog, persisted carts, COD checkout, and COD fulfillment are the baseline.
- Products use the existing catalog categories and one stock count per product. This slice supports image references. Media uploads, bulk inventory operations, and separate stock locations are later decisions.
- Discontinuation is reversible. Product identities remain available for cart cleanup, cancellations, and order history.
- Online payments, returns, refunds, and notifications are outside this feature.
