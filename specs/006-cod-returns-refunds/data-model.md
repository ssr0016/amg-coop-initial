# Data Model for COD Returns and Refunds

## Order

Reuse `orders.id`, `account_id`, `payment_method`, `status`, `cash_collected_at`, and `total_cents`. Keep the order and its line snapshots as the sale record. A return requires an owned `cod` order in `completed` with a collection timestamp. With an enabled window, the server receipt time must satisfy `cash_collected_at <= received_at < cash_collected_at + return_window`. Use a shared time comparison for the order-history eligibility hint and write validation. A submitted case stays reviewable after the window ends.

## Return case

| Field | Rule |
| --- | --- |
| `id`, `order_id` | UUID primary key and unique foreign key to the original order. |
| `reason`, `details` | Trimmed reason of 1–200 characters and optional details of up to 1,000. Reject embedded NUL. |
| `submitted_at` | Server receipt time in UTC. The submitting account is the order owner and is also recorded in the first audit event. |
| `status` | `pending`, `rejected`, `awaiting_payment`, `awaiting_reconciliation`, or `reconciled`. |
| `rejection_reason` | Trimmed 1–1,000 characters when rejected. Absent in other states. |
| `version` | Starts at 1 and advances once per successful action, including a payment correction. |

Index `(submitted_at DESC, id DESC)` for the unfiltered queue and `(status, submitted_at DESC, id DESC)` for filtered views. The queue sorts by submission time consistently across filters.

## Refund record

One row per approved case, keyed by its case ID. Set `approved_amount_cents` from the locked order's original positive `total_cents`. Store the actual amount in `paid_amount_cents` and enforce equality with the approved amount. All amounts are PostgreSQL `BIGINT`.

Payment fields become present together when recording succeeds. They include `paid_amount_cents`, `method` (`cash` or `transfer`), `reference` (trimmed, case-preserving, 1–120 characters), and `paid_at` (provided time with offset, stored as UTC). A named uniqueness constraint covers the current `(method, reference)`. Before reconciliation a correction can update the method, reference, or time with a 1–1,000 character reason. The existing payment amount stays fixed and audit preserves the previous metadata. Reconciliation sets `reconciled_at` from server time and keeps the recorded payment stable.

## Audit event

Append one event per successful action. Store case ID, resulting case version, authenticated actor account ID, action, server action time, client request ID, normalized accepted input, and outcome details. The pair `(case_id, version)` identifies the event and sets its chronological order within the case. The unique tuple `(case_id, actor_id, action, request_id)` identifies a replay. Record immutable receipt fields sufficient to reproduce the original response. A correction event also records previous and replacement metadata. Internal details and raw audit inputs stay in admin responses or server storage as defined in the contract.

## State transitions

| Action | Required state | Result |
| --- | --- | --- |
| Submit | Eligible order with no case | `pending` |
| Approve | `pending`, physical receipt confirmed | `awaiting_payment`, create the refund record |
| Reject | `pending`, reason supplied | `rejected` |
| Record payment | `awaiting_payment`, amount matches | `awaiting_reconciliation` |
| Correct payment | `awaiting_reconciliation`, change and reason supplied | Same state, increment version and retain the prior payment metadata |
| Reconcile | `awaiting_reconciliation`, amount and reference match the reviewed version | `reconciled` |

## Transaction and upgrade rules

1. Run `007_cod_returns_refunds.sql` through the existing migration runner. Add the three tables and their constraints without rewriting existing rows. Old eligible completed orders can enter the flow directly.
2. For each mutation, take a row lock on the matching order in a `READ COMMITTED` transaction. For admin actions resolve the immutable case-to-order ID first, then lock only the order. A member request includes ownership in the order lookup. Read the case, refund, and replay information in a fresh statement after obtaining the lock.
3. Check an existing receipt for the same actor, action, and UUID before applying eligibility, expected version, or state validation. An identical normalized request returns the stored receipt. A changed input under that UUID returns a conflict.
4. Validate current state, version, and input. A current payment key conflict across cases rolls back the write and returns a conflict. Distinguish that named constraint from other database errors.
5. Commit the case mutation, refund mutation when applicable, and audit event together. Return success after commit. The transaction never updates fulfillment, order lines, cart, or inventory. [PostgreSQL row locks](https://www.postgresql.org/docs/18/explicit-locking.html#LOCKING-ROWS) · [Read Committed isolation](https://www.postgresql.org/docs/18/transaction-iso.html#XACT-READ-COMMITTED)
