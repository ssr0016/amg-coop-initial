# Feature Specification: COD Order Confirmation Email

**Feature Branch** `009-order-notifications`

**Created** 2026-12-16

**Status** Implemented and verified with controlled local delivery

**Input** Start order notifications with a confirmation email for successful COD checkout.

## User Scenarios & Testing

### User Story 1 — Receive an order confirmation email (P1)

As a member who places a COD order, I want an email confirming that AMG received it so I can find my order number later.

**Why this priority** A confirmation gives members a reference as soon as their order is placed.

**Independent test** Place a COD order with a test inbox, then compare its email to the order shown in My Orders.

1. **Given** an approved member places a COD order, **when** the order is successfully saved, **then** the member receives one confirmation at the account email used at checkout. It includes the saved order number, total, COD payment method, and a link to My Orders. It states that payment is due on delivery.
2. **Given** checkout is rejected or its changes are rolled back, **when** notification processing runs, **then** no confirmation is sent for that checkout.
3. **Given** checkout succeeded but the member missed the response, **when** the same checkout is retried, **then** it returns the original order and the member receives one confirmation for it.

### User Story 2 — Recover from a delivery interruption (P1)

As a member, I want my order to remain available when email delivery is interrupted so I can check its status and still receive the confirmation after service recovers.

**Why this priority** A temporary email problem should leave the saved order and its confirmation request intact.

**Independent test** Temporarily fail delivery, restart notification processing, restore delivery, and check the order and inbox.

1. **Given** the email service is unavailable during a successful checkout, **when** the member opens My Orders, **then** the order is available and its confirmation remains pending.
2. **Given** an attempt failed temporarily before acceptance, **when** notification processing restarts and email delivery recovers, **then** the pending confirmation is sent automatically.
3. **Given** the email service accepted a confirmation but the response was lost, **when** notification processing resumes, **then** resolving the uncertain outcome results in one accepted confirmation for the order.
4. **Given** the recipient is permanently rejected, **when** delivery processing classifies the failure, **then** the confirmation is recorded as failed, automatic retries stop, and the order remains available.

### Edge Cases

- Repeated or concurrent checkout requests for the same order produce one confirmation. Two distinct orders placed by the same member each get their own confirmation.
- Orders placed before this feature is enabled do not receive a retroactive confirmation.
- The email omits delivery addresses, payment evidence, and account credentials. The link to My Orders requires sign-in and respects existing order access rules.

## Requirements

### Functional Requirements

- **FR-001** Saving a new COD order MUST also save its confirmation request as part of the same operation. Delivery MUST start only after that operation succeeds.
- **FR-002** A saved order MUST have one confirmation request even if checkout or notification processing is repeated or concurrent.
- **FR-003** The confirmation MUST go to the placing member’s account email captured at checkout and use the saved order details specified in User Story 1.
- **FR-004** Order placement and access through My Orders MUST remain available when the email service is unavailable.
- **FR-005** A pending confirmation MUST survive an application restart. Temporary failures MUST retry automatically. Uncertain acceptance MUST be resolved without a second accepted send. A permanently rejected recipient MUST end automatic retries and leave a recorded failure.
- **FR-006** Confirmation emails MUST meet the access and privacy rules in Edge Cases.

### Key Entities

- **COD order** The saved member order with its order number, total, and payment method.
- **Order confirmation** The requested email for one COD order, with its recipient and delivery outcome.

## Success Criteria

### Measurable Outcomes

- **SC-001** Each successful COD order in acceptance testing yields one accepted email with the correct recipient, order number, total, and payment wording. Every rejected or rolled-back checkout yields zero.
- **SC-002** In controlled delivery tests, checkout retries, concurrent processing, and a lost acceptance response each yield one accepted confirmation per saved order.
- **SC-003** During simulated downtime, all successfully placed orders appear in My Orders. Each pending confirmation reaches one accepted send after the service recovers, including after an application restart.
- **SC-004** A permanently rejected test recipient has a recorded delivery failure and receives zero automatic retry attempts after that rejection.

## Assumptions

- Email is the first channel. Payment, shipment, delivery, and return resolution emails are follow-up work.
- The member’s account email at placement is the recipient. My Orders remains the source for current order status.
- AMG will confirm the production sender and delivery provider before rollout. Acceptance testing uses controlled email delivery and measures acceptance without promising inbox placement.
