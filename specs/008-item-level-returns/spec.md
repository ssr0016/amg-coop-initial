# Feature Specification for Item-Level Returns and Replacements

- **Created** — 2026-12-13
- **Status** — Initial AMG policy approved for implementation
- **Source** — [Item-level returns and replacements](../roadmap.md#item-level-returns-and-replacements)

## User Scenarios & Testing

### User Story 1 — Report affected items and talk to staff (Priority P1)

As an approved member, I can report the affected items in my COD order, choose a preferred resolution, and track the conversation in My Orders.

**Independent test** — Complete and collect payment for an order with two items. Request a return for one unit, attach a photo, post a follow-up, and reopen the case as the member and as authorized staff.

1. Given an eligible COD order, when the owner selects one or more order lines and valid quantities, provides a reason, and chooses refund or replacement, then the case displays those selections and the preferred resolution. A photo is optional.
2. Given an existing case, when the member or authorized staff posts a message with an optional photo, then both can see the message, its sender, and its timestamp in the case history.
3. Given a case the requester lacks permission to view, all case details, messages, and attachments are inaccessible to that requester.

### User Story 2 — Issue and receive a replacement (Priority P1)

As a staff member, I can issue a replacement and give the member the details needed to receive it.

**Independent test** — Approve a replacement, issue it against available stock, download the slip as the member, and confirm receipt with a photo.

1. Given an approved replacement with sufficient stock, when staff issue it, then the case shows the issued items and quantities and the corresponding stock is deducted once. Staff can add tracking or pickup details and an outgoing photo.
2. Given an issued replacement, when the member opens the case, then the member can download its slip and confirm receipt with an optional note and photo.
3. Given insufficient stock, when staff try to issue a replacement, then the issuance and stock deduction fail together. Staff can offer a refund for the member to accept.

### User Story 3 — Record an item-level refund (Priority P1)

As a staff member, I can record a refund for the approved items and give the member a downloadable confirmation.

**Independent test** — Approve one unit out of a multi-unit order, record external payment, and compare the original payment receipt with the refund confirmation in My Orders.

1. Given approved item quantities, when staff review the refund, then the amount uses the original order amounts and the approved quantities.
2. Given an approved refund, when staff record its payment, then the member can download a confirmation showing the refunded amount and payment date and still access the original order receipt.
3. Given a supporting payment receipt, when staff attach it, then the original is available to authorized staff. The member sees a copy only when staff explicitly share a redacted version.

### Edge Cases

- Incomplete, unpaid, cancelled, and out-of-window orders remain ineligible for a new return. An open case remains reviewable after the submission window closes.
- Quantities must be whole numbers within the purchased quantity. A request containing a foreign order line, duplicate line, or invalid quantity fails without creating a case.
- Later catalog edits leave order snapshots and refund inputs intact. Existing whole-order cases retain their records and continue through their existing refund flow.
- A retry must preserve the original outcome. Competing actions must leave case status, payment records, and stock consistent.

## Requirements

### Functional Requirements

- **FR-001** Apply the current COD return eligibility rules. For new cases, record the affected order items, quantities, reason, and one preferred resolution. Allow optional photo evidence.
- **FR-002** Let the order owner and authorized staff read and contribute to the case conversation. Record who sent each message and when. Enforce the same case access rules when a photo is requested directly.
- **FR-003** Let staff review the requested items and record their decision once the review is complete. Require a member-visible reason for partial approval or rejection. Staff provide member-visible pickup or drop-off instructions for each case.
- **FR-004** When staff issue approved replacement items, record their quantities and deduct available stock as one operation. Support delivery or pickup details, an outgoing photo, and a downloadable slip. Allow member receipt confirmation with an optional note and photo.
- **FR-005** Let staff offer a refund when replacement stock is unavailable. Require the member to accept before staff can record payment for that offer.
- **FR-006** Compute the item-level refund as the sum of the original unit price times the approved quantity for each line. Exclude delivery fees from partial refunds. Preserve staff payment recording, reconciliation, and member access to the original order receipt. Current COD orders have no separate delivery fees.
- **FR-007** Provide a separate refund confirmation after payment is recorded. Keep supporting payment evidence private to staff unless they share a redacted copy.
- **FR-008** Preserve the case history for review and audit. Record the actor, time, and outcome for decisions, issuance, confirmation, and changes to refund payment records.
- **FR-009** Keep damaged goods out of sellable stock by default. Staff can record a separate stock adjustment after inspection when a returned item is suitable for resale.

### Key Entities

- **Return case and lines** — A case for an eligible order, the requested resolution, and the requested and approved quantities of affected order lines.
- **Case message and attachment** — Sender, timestamp, message, and optional evidence available to case participants.
- **Replacement issuance** — Issued items, stock movement, optional handoff details, and member confirmation.
- **Refund record** — Approved amount, external payment and reconciliation history, and member-facing confirmation.

## Success Criteria

### Measurable Outcomes

- **SC-001** Every eligible acceptance request can be reopened from My Orders with the same item quantities, messages, and authorized photos. Ineligible and unauthorized requests cannot change or reveal case data.
- **SC-002** Every successful replacement test produces one issuance and one stock deduction, including after retries. Insufficient-stock tests produce zero deductions. Members can download the slip and confirm receipt.
- **SC-003** Every paid refund in acceptance testing has a downloadable confirmation matching the recorded amount and date. The original order receipt still shows the original payment.
- **SC-004** Existing full-order return cases retain their recorded amounts, statuses, audit history, and member receipts through the upgrade.

## Assumptions

- The first release preserves the existing single-case-per-order rule and uses one resolution per case. An accepted refund offer can change the resolution for that case.
- Replacements use the same product as the original order line and the approved quantity. Staff can record delivery or pickup details when issuing it.
- New cases use the existing member and staff roles and the configured COD return eligibility window.
- Refund payments continue to be made outside the app and recorded by staff.
