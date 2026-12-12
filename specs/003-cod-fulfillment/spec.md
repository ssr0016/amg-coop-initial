# Feature Specification for COD Fulfillment

**Status**: Implemented and verified locally

## User Scenarios & Testing

### User Story 1 - Fulfill a COD order (Priority P1)

An administrator processes a confirmed order, records tracking when it ships, and completes it after delivery and collection. A member can follow those updates in My orders.

**Independent Test**: Place a COD order and advance it through processing, shipment, and delivery in separate admin and member sessions.

**Acceptance Scenarios**:

1. A confirmed order can move to processing and then ship with a tracking reference.
2. An administrator can complete a shipped order after confirming cash collection. The member sees its tracking and payment status.
3. A member or guest cannot access administrator fulfillment actions. An administrator cannot skip shipment or complete a shipment without cash collection.

### User Story 2 - Cancel an unshipped order (Priority P1)

A member can cancel their own confirmed order. Staff can cancel a confirmed or processing order, and the reserved stock becomes available again.

**Independent Test**: Place and cancel a two-line order, then verify both products' stock was restored.

**Acceptance Scenarios**:

1. Two concurrent cancellation attempts restore stock once.
2. After shipment, neither party can cancel through this workflow.
3. A member cannot cancel another member's order.

### Edge Cases

- If shipping and cancellation race, only the first valid change takes effect.
- A repeated action with the same inputs returns the current state when the requested transition already succeeded.
- A changed tracking reference submitted as a retry produces a conflict.

## Requirements

### Functional Requirements

- **FR-001**: Limit fulfillment and cash collection records to administrators.
- **FR-002**: Show members their current order status, tracking reference, and COD state.
- **FR-003**: Restore every order line's stock as part of cancellation.
- **FR-004**: Reject unsupported status changes without modifying orders or stock.

### Key Entities

- **Order** has a fulfillment status, optional tracking reference, and COD collection timestamp.

## Success Criteria

### Measurable Outcomes

- **SC-001**: A COD order reaches completion only after shipment and confirmation of cash collection.
- **SC-002**: Concurrent cancellation restores exactly the original quantity on each line.
- **SC-003**: An unauthorized member changes zero orders.

## Assumptions

- Staff supply the carrier's tracking reference manually.
- Default pilot cancellation is available to members until staff begin processing and to administrators until shipment. Confirm AMG's cancellation policy before public launch.
- Staff record COD collection when completing delivery. A carrier API and partial remittances are future work.
