# Feature Specification for PayMongo Checkout

**Status** — Superseded. The project selected Xendit and deferred online payment integration. See the [roadmap](../roadmap.md).

## User Scenarios & Testing

Use the [local Postman order-flow guide](../../backend/docs/local-order-flow.md) to verify the COD baseline and run a standalone PayMongo test Checkout Session. The integrated acceptance scenarios below require the PayMongo backend implementation.

### User Story 1 - Pay through hosted checkout (Priority P1)

An approved member selects PayMongo, reviews the same merchandise total and delivery details used for COD, then completes payment on the provider's hosted page.

**Independent Test**: From a configured PayMongo test account, complete a hosted payment and verify that the merchant order and amount agree with the provider record.

**Acceptance Scenarios**:

1. A member with a payable cart starts one hosted payment for the reviewed order.
2. A recorded successful PayMongo payment makes the order available for fulfillment.
3. Returning to the shop before confirmation shows the current payment status.
4. COD remains available through the existing flow.

### User Story 2 - Recover abandoned or uncertain payments (Priority P1)

A member can resume an existing payable session and staff can reconcile uncertain payment attempts. Abandoned checkout returns stock once the session is confirmed expired.

**Independent Test**: Start a test checkout, leave without paying, expire the session and verify that every line's quantity becomes available again.

**Acceptance Scenarios**:

1. Duplicate payment notifications leave one paid order and one provider payment reference.
2. A pending or processing payment keeps its stock reserved while the provider outcome is uncertain.
3. Confirmed expiry restores all reserved items exactly once.
4. A payment whose currency or amount differs from the reviewed order stays out of fulfillment until reconciled.

### Edge Cases

- A timeout during checkout creation leaves the attempt available for reconciliation.
- A notification can arrive before the browser returns from hosted checkout.
- A delayed or repeated notification cannot change a settled order a second time.

## Requirements

### Functional Requirements

- **FR-001**: Offer hosted checkout for enabled PayMongo payment methods.
- **FR-002**: Use server-calculated PHP amounts and preserve the order's reviewed line items and address.
- **FR-003**: Confirm payment using authenticated provider records and validate the order reference, amount, currency, and payment mode.
- **FR-004**: Prevent duplicate checkout sessions from charging the same order and restore reserved stock only after confirmed expiry.
- **FR-005**: Keep member order visibility and administrator fulfillment permissions.

### Key Entities

- **Payment attempt** ties an order to a PayMongo session, its state, and its payment reference when paid.
- **Payment notification** records an authenticated provider event and its processing outcome.

## Success Criteria

### Measurable Outcomes

- **SC-001**: One successful test payment corresponds to one confirmed order of the same amount and currency.
- **SC-002**: Repeated provider events cause one state transition.
- **SC-003**: Expired attempts release the reserved quantity exactly once on every line.
- **SC-004**: Pending, unmatched, or rejected payment records produce zero orders eligible for fulfillment.

## Assumptions

- Verify against PayMongo test mode before enabling live payments.
- Enabled methods are determined by the merchant dashboard. Select the initial test methods when the account is available.
- The local app receives test events through an approved HTTPS endpoint.
- The existing pilot delivery rates continue to apply until AMG defines fees.
