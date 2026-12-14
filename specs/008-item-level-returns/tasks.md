# Tasks for Item-Level Returns and Replacements

- [x] T001 Add persisted case items and validate member selections against order snapshots.
- [x] T002 Add staff approval quantities, require a member-visible reason for partial approval, and derive the refund from original line amounts.
- [x] T003 Connect member item selection and staff review to the live COD refund flow.
- [x] T004 Verify PostgreSQL refund, receipt, stock preservation, and legacy case behavior.
- [x] T005 Add case messaging, pickup or drop-off instructions, and scoped photo attachments.
- [x] T006 Add replacement approval, stock issuance, member receipt confirmation, and the replacement slip.
- [x] T007 Add the out-of-stock refund offer and member acceptance flow.
- [ ] T008 Add private and explicitly shared redacted payment evidence.
- [ ] T009 Verify the full member and staff workflows and update the roadmap status.

## Item-Level Refund Verification

Go race tests against disposable PostgreSQL, Go vet and build, frontend type checking and production build, and the Chromium membership and commerce suites passed. The commerce suite requested two units, approved one, recorded and reconciled the partial refund, and downloaded the refund confirmation. It verified the original receipt and sellable stock remained intact. The migration test preserved a payment and audit event from an existing whole-order case.

PostgreSQL and Chromium verification also confirmed that a partial approval without a reason is rejected. A saved reason appears in the member's return status and in the staff audit history.

## Case Communication Verification

The PostgreSQL race tests and Chromium suites passed with damage photos at submission, staff drop-off instructions, member replies with photos, and restricted direct photo access. PostgreSQL coverage includes idempotent retries and confirms that posting a message does not change the pending return decision or its version.

## Replacement Verification

PostgreSQL race tests and Chromium suites passed for replacement requests, staff approval, one-time stock deductions and stock history, an outgoing photo, replacement slip PDF, and member receipt confirmation with an optional note and photo. PostgreSQL coverage verifies concurrent issuance and retries, all-or-nothing deductions when stock is insufficient, and member-only confirmation.

## Refund Offer Verification

The commerce browser suite verified that staff can offer a refund when replacement stock is unavailable, the member can accept it from My Orders, and staff can access payment recording after acceptance. The Go race suite against disposable PostgreSQL passed. The integration test covers current stock checks, amounts based on original prices and approved quantities, member ownership, payment gating, retries, audit history, reconciliation, and unchanged sellable stock.

The local manual check on 2026-12-14 followed a one-unit COD order through replacement approval, a PHP 100.00 refund offer, member acceptance, payment recording, and reconciliation. The member checked the refund confirmation PDF and the original payment receipt. A database check confirmed the reconciled amount, audit history, and zero sellable stock after the refund.
