# Feature Specification for Cart, COD Checkout, and Orders

**Status**: Implemented and verified locally

## User Scenarios & Testing

### User Story 1 - Keep a cart (Priority P1)

An approved member adds, updates, or removes products and sees the same cart after signing in again.

**Independent Test**: Add rice, change its quantity, sign in through another browser context, and check the cart.

**Acceptance Scenarios**:

1. Given an approved member, adding a catalog product increments its quantity and updates the cart count.
2. Given a cart with items, editing or removing an item persists across reload and sign-in.
3. Given another member, that account starts with its own cart. Guests and administrators cannot use member cart routes.

### User Story 2 - Place a COD order (Priority P1)

A member reviews the cart, enters a delivery address, and places a cash-on-delivery order.

**Independent Test**: Place an order for two items, then verify the cart is empty and the catalog stock decreased.

**Acceptance Scenarios**:

1. Given a reviewed cart with stock, successful checkout records one order with the address, quantities, and selling prices and clears the cart.
2. Given a duplicate checkout submission, the member receives the same order and stock is deducted once.
3. Given two members competing for the final unit, exactly one order succeeds. The unsuccessful cart remains intact.
4. Given a cart change or price change since review, checkout asks the member to review the latest cart.

### User Story 3 - Review placed orders (Priority P2)

Members can review their own COD order history, and administrators can see orders awaiting fulfillment.

**Independent Test**: Open My orders after reloading and verify that an administrator can find the same order in the queue.

**Acceptance Scenarios**:

1. An order shows its line items, original prices, delivery address, and COD status.
2. An approved member sees only their own orders. Administrators see the fulfillment queue.

### Edge Cases

- Empty carts, invalid quantities, and missing delivery addresses cannot be checked out.
- If stock drops after an item is added, the cart shows the current limit and allows a reduction or removal.
- A failed checkout preserves every cart line and stock level.

## Requirements

### Functional Requirements

- **FR-001**: Persist separate carts for approved members.
- **FR-002**: Validate stock and the reviewed total at checkout, and calculate totals from catalog prices.
- **FR-003**: Record the order, decrement inventory, and clear the cart as one operation.
- **FR-004**: Return the existing order when the member retries the same checkout.
- **FR-005**: Show members their order history and administrators the placed-order queue.

### Key Entities

- **Cart** holds a member's current products, quantities, and revision.
- **Order** contains the delivery address, COD state, line-item snapshots, and payable total.

## Success Criteria

### Measurable Outcomes

- **SC-001**: The same line quantities are visible across two authenticated browser contexts.
- **SC-002**: One unit yields exactly one order under two simultaneous purchase attempts.
- **SC-003**: Replaying the same checkout returns the same order ID.
- **SC-004**: Each participant sees only the orders permitted by their role.

## Assumptions

- A single delivery-address field is sufficient for the local pilot.
- The local pilot charges the merchandise subtotal in PHP. Delivery rates and service areas need business approval before public checkout.
- Browser demo carts and orders are sample data and are excluded from import.
- PayMongo, fulfillment transitions, and returns follow in later features.
