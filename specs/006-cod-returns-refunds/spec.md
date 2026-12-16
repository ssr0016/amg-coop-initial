# Feature Specification: COD Returns and Refunds

**Feature Branch**: `006-cod-returns-refunds` (proposed)
**Created**: 2026-12-13
**Status**: Draft
**Input**: Scope live COD returns and refunds, including order eligibility, staff resolution, and reconciliation with an audit history.

## User Scenarios & Testing

### User Story 1 - Request a return (Priority: P1)

As an approved member, I can request a return for my eligible COD order and see the status from my order history.

**Why this priority**: Members need a reliable way to report a problem with a delivered order.

**Independent Test**: Complete and collect payment on a COD order, then submit a return as its owner and reopen the order on another signed-in device.

**Acceptance Scenarios**

1. Given a completed COD order with recorded cash collection and a delivery time within the configured return window, when its owner submits a reason, then the order shows one pending return with the reason and submission time.
2. Given an order that is unpaid, incomplete, cancelled, past the return window, or owned by someone else, when a member tries to submit a return, then no request is created.
3. Given a successful submission whose response was lost, when the member retries it, then the member sees the original request. A second request for the same order does not create another case.
4. Given a return case on another member's order, when a member tries to view it, then the system denies access without revealing the case details.

### User Story 2 - Review and decide a return (Priority: P1)

As an administrator, I can review pending requests and record an approval or rejection so the member knows the outcome and staff can follow up on approved refunds.

**Why this priority**: The co-op needs an accountable decision before recording any refund.

**Independent Test**: Seed two pending cases, approve one after confirming receipt, and reject the other with a reason. Check the member views and audit history.

**Acceptance Scenarios**

1. Given a pending request and confirmed physical receipt of the returned items, when an administrator approves it, then the case shows an approved refund awaiting payment with the amount taken from the original order.
2. Given a pending request, when an administrator rejects it and provides a reason, then the member sees the decision and reason, and the case remains ineligible for refund recording.
3. Given a case already decided, when the same administrator retries the same decision, then the original result is returned. A competing decision cannot overwrite it or add another decision event.

### User Story 3 - Record and reconcile a refund (Priority: P1)

As an administrator, I can record a refund paid outside the app and reconcile the payment against its receipt so staff can account for the money returned.

**Why this priority**: Approval and actual payment happen at different times. Staff need to verify what was paid and who confirmed it.

**Independent Test**: Start with an approved case, record an external payment, and reconcile it against its receipt. Check the outstanding queue, member status, and audit history.

**Acceptance Scenarios**

1. Given an approved return, when an administrator records a completed payment with the approved amount, method, receipt or transaction reference, and payment time, then the member sees the refund as paid and staff see it awaiting reconciliation.
2. Given a recorded refund, when an administrator verifies its amount and reference against the external record and confirms reconciliation, then it leaves the outstanding queue and the audit history records the confirmation. If the amount or reference does not match, the case stays outstanding.
3. Given a lost response or two administrators acting on the same case, when they retry or submit a conflicting payment or reconciliation, then the case retains one payment record and one reconciliation confirmation. The same payment reference within a payment method cannot be recorded against a second return.
4. Given a recorded payment awaiting reconciliation, when an administrator corrects a mistyped reference with a reason, then the audit history shows the original and corrected details. A reconciliation based on the old reference is rejected.

### Edge Cases

- At the exact end of the configured return window, new requests are closed. The window starts at the recorded COD collection time, which also marks fulfillment completion.
- A member request received before the deadline remains reviewable after the window closes.
- Existing completed orders with a collection time follow the same eligibility rule. An order with missing collection evidence remains ineligible.
- Later catalog price or availability changes do not affect the original order or the amount due on an approved refund.
- Approval, payment recording, and reconciliation leave on-hand inventory and the completed order status unchanged.

## Requirements

### Functional Requirements

- **FR-001** The system MUST allow approved members to request a return only for their own completed COD orders with recorded cash collection. Eligibility MUST use the recorded collection time and the configured return window, with submissions accepted before the deadline.
- **FR-002** The system MUST capture a required member reason, optional details, and submission time. It MUST retain one return case per order and recognize a repeat submission of the same request.
- **FR-003** Administrators MUST be able to list and inspect return cases by status. Members MUST be able to see their own return status, decision reason if rejected, and refund amount and payment status if approved. Internal reconciliation details and external payment references MUST be visible only to administrators.
- **FR-004** Administrators MUST be able to approve or reject a pending case once. Approval MUST require confirmation of physical receipt of the returned items. Rejection MUST include a member-visible reason.
- **FR-005** An approved refund MUST be for the full amount originally collected for the order, using the recorded COD order total. The system MUST preserve order items, prices, fulfillment status, and collection evidence.
- **FR-006** Administrators MUST be able to record one completed external refund per approved case. The record MUST include the approved amount, payment method, receipt or transaction reference, and payment time. The system MUST reject mismatched amounts and reuse of a reference within the same method across cases.
- **FR-007** Administrators MUST be able to locate recorded payments awaiting reconciliation and confirm reconciliation only after verifying the current amount and reference against the external record. A discrepancy MUST leave the case outstanding for follow-up. Before reconciliation, administrators MUST be able to correct payment method, reference, or time with a reason and the same reference validation. The correction MUST preserve the recorded amount and retain the prior details in the audit history.
- **FR-008** The system MUST retain a chronological audit history of submission, decision, refund recording, any correction, and reconciliation. Each successful action MUST record the actor, time, and outcome. The action and its audit entry MUST become visible together. A retry MUST return the original outcome and a competing or invalid action MUST leave the case and audit history intact.
- **FR-009** Return and refund actions MUST leave stock quantities unchanged. Staff can use the existing stock adjustment workflow after inspecting returned goods.

### Key Entities

- **Return case** records the order, requesting member, reason, details, submission time, decision, and decision reason when rejected.
- **Refund record** tracks the approved amount, external payment amount, method, receipt or transaction reference, payment time, and reconciliation status.
- **Audit event** records the action, case, actor, timestamp, and outcome.

## Success Criteria

### Measurable Outcomes

- **SC-001** In acceptance testing, all eligible members can reopen their submitted case from order history and see its current status. All ineligible submissions leave the case count unchanged.
- **SC-002** Each approved case in acceptance testing preserves its original order and has exactly one decision. Repeated and competing actions produce at most one recorded payment and one reconciliation confirmation.
- **SC-003** For every recorded payment in acceptance testing, an administrator can trace the refund amount and reference to its order and see who approved, recorded, and reconciled it. Every deliberately mismatched reconciliation stays in the outstanding queue.
- **SC-004** In acceptance testing, a member can submit a return from order history and see the confirmation in under two minutes, excluding sign-in.

## Assumptions

- The first release covers one full-order return and one full refund per completed live COD order. Partial refunds, replacements, case reopening, and photo uploads are outside this slice.
- The elapsed return window is configurable. AMG will supply its value before rollout. Acceptance testing uses a fixed window to exercise both sides of the cutoff.
- Existing member and administrator roles are sufficient for this slice. Administrators can record and reconcile payments, with both actions attributed in the audit history.
- Staff execute refunds outside the app. Recording and reconciliation can use a cash receipt or an external transfer reference. Xendit remains deferred.
