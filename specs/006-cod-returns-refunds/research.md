# Research for COD Returns and Refunds

## Extend the live COD flow

**Decision.** Reuse the Go market service, PostgreSQL migration runner, identity guards, and Next.js order screens. Give a return its own lifecycle. Reuse the member `Shop` and administrator `ManageOrders` permissions with the existing origin guard. Filter member access by the authenticated order owner and map member and admin reads to dedicated projections.

**Rationale.** [Fulfillment](../../backend/pkg/market/protocol/rest/fulfillment.go) already writes the cash collection timestamp when the order becomes completed. [Order history](../../backend/pkg/market/protocol/rest/orders.go) uses recorded order snapshots. Keeping fulfillment and returns separate preserves cancellation, delivery history, and inventory semantics. [The storefront demo](../../frontend/lib/storage.ts) uses browser-local state and a different return workflow. Live records belong to the existing API.

**Alternatives considered.** Adding return statuses to the orders table would conflate delivery and refund status and affect existing fulfillment consumers. Porting the demo workflow would introduce replacement, attachments, and other behaviors outside this slice.

## Configure an elapsed window

**Decision.** Read a positive duration from `MARKET_COD_RETURN_WINDOW` at application startup. Unset disables new submissions and keeps stored cases and admin actions available. A nonempty invalid or nonpositive value fails startup. Capture server receipt time after authentication and before waiting for a database lock. Accept submissions in the half-open interval from collection time through the instant before the deadline.

**Rationale.** The published requirement is a configurable window and a deterministic cutoff. Receipt time keeps lock contention from moving an otherwise timely submission past the deadline. A test fixture can use a short or fixed duration while AMG decides the rollout value.

**Alternatives considered.** Hard-coding a duration would establish an unapproved policy. An admin policy editor would add permissions, persistence, and UI beyond the slice. A date-based cutoff would depend on a business timezone and calendar rules that the specification does not define.

## Serialize writes and persist action receipts

**Decision.** Use the order row as the serialization point for every case mutation. Read return state in a fresh statement after the lock. Scope the client request ID to the case, authenticated actor, and action. Store the normalized request and a minimal immutable receipt with the audit event. Look up a matching receipt before checking the current version, state, or deadline. Require the observed case version on admin mutations.

**Rationale.** A creation request has an order to lock before it has a case row. One lock order keeps create and admin writes predictable and follows the [stock retry pattern](../../backend/pkg/market/protocol/rest/stock_adjustments.go). A saved response survives later case changes. Version checking detects a stale reconciliation even when a correction changes only payment time or restores a previously seen reference.

**Alternatives considered.** Locking case rows only would need separate creation handling. In-memory request tracking loses the result across processes or restarts. Checking status alone misses stale payment corrections.

## Use a single current refund record

**Decision.** Create one refund record at approval and copy the stored order total in integer centavos. Record an external payment once. Require the reported amount and reference when reconciling. Guard the current payment key with a database unique constraint over method and the trimmed, case-preserving reference. Corrections replace current metadata before reconciliation and keep the original details in audit.

**Rationale.** Independent cases can race for the same active reference, so the database owns uniqueness. Preserving reference case avoids changing the identifier as issued. A corrected typo can release its former current key for legitimate use while its prior value remains traceable. The payment and audit write share a transaction. External refunds remain an operational action performed by staff.

**Alternatives considered.** Comparing against the current catalog would lose the original sale price. Permanently reserving a mistyped reference could block an unrelated legitimate payment. Relying on an application precheck would leave a gap across concurrent cases. [PostgreSQL uniqueness constraints](https://www.postgresql.org/docs/18/ddl-constraints.html#DDL-CONSTRAINTS-UNIQUE)
