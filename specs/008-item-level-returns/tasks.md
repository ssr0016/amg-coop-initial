# Tasks for Item-Level Returns and Replacements

- [x] T001 Add persisted case items and validate member selections against order snapshots.
- [x] T002 Add staff approval quantities, require a member-visible reason for partial approval, and derive the refund from original line amounts.
- [x] T003 Connect member item selection and staff review to the live COD refund flow.
- [x] T004 Verify PostgreSQL refund, receipt, stock preservation, and legacy case behavior.
- [x] T005 Add case messaging, pickup or drop-off instructions, and scoped photo attachments.
- [x] T006 Add replacement approval, stock issuance, member receipt confirmation, and the replacement slip.
- [x] T007 Add the out-of-stock refund offer and member acceptance flow.
- [x] T008 Add private and explicitly shared redacted payment evidence.
- [x] T009 Verify the full member and staff workflows and update the roadmap status.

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

## Payment Evidence Verification

The PostgreSQL race and Chromium suites passed for a staff-only original, explicit redacted sharing, case-owner access, and independent receipt downloads. Staff can attach JPEG or PNG files up to 5 MB and 16 megapixels after payment is recorded. Staff prepare the redaction before upload. The server encodes only the visible pixels in the shared copy, omitting source metadata. Replacing the original or correcting the payment removes the shared copy until staff share another one.

The local manual check confirmed that the member saw the redacted copy after staff explicitly shared it. The audit history and database confirmed that replacing the private original cleared the existing shared copy. Staff then shared the edited copy again and confirmed that the member could view it.

## Final Feature Verification

Go race and migration tests passed against a fresh PostgreSQL database. Go vet and build, frontend type checking and production build, and the Chromium membership and commerce suites also passed.

- A member can reopen a return after submission and see the selected items, staff instructions, messages, and authorized photos. Access checks cover other members and direct attachment links.
- Replacement issuance deducts approved stock once under concurrent requests and retries. Insufficient stock leaves all quantities intact. The member can download the replacement slip and confirm receipt.
- The commerce suite followed the out-of-stock fallback from staff offer through member acceptance, payment recording, and reconciliation. It verified the refund amount and payment date, downloaded both PDFs, and confirmed that the original receipt and sellable stock stayed intact.
- The migration suite preserved whole-order refund amounts, status, and audit history. The full suite also exercised the existing whole-order refund and member receipt flow.

The [roadmap](../roadmap.md#item-level-returns-and-replacements) marks the feature verified locally. The production return window remains an AMG rollout decision.
