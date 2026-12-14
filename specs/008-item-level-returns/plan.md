# Implementation Plan for Item-Level Returns and Replacements

Extend the current Go REST API, PostgreSQL schema, and Next.js return surfaces. Keep the existing payment and reconciliation records, permission checks, order snapshots, case versioning, and idempotency keys. Use an additive migration so existing whole-order cases retain their data and can finish through the existing flow.

## Item-level refunds

Borrow the existing order lock and case transaction. Match requested product IDs against their original order lines, then store the requested and approved quantities per line. Derive the approved amount on the server from the original centavo amounts. Use the existing member receipt and PDF controls after payment. Verify both new and legacy paths against PostgreSQL.

## Case communication and evidence

Allow the case owner and authorized staff to share messages and photos through authenticated case endpoints. Bound attachment sizes and verify supported image formats. Staff payment evidence needs explicit visibility for each shared redacted copy.

## Replacements

Record approvals, stock deductions, issuance, and receipt confirmation. Use existing product locks and inventory safeguards. Record the affected quantities and provide a replacement slip. Require explicit member acceptance of any refund offer before payment.
