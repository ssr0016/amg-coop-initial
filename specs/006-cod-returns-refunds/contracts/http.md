# HTTP Contract for COD Returns and Refunds

Use the market API's current JSON, session and bearer authentication, origin guard, and error body `{"error":"…"}`. Member routes use `Shop` and case details come only from that member's order history. Admin routes use `ManageOrders`.

## Member order history

`GET /api/orders` keeps the existing order fields. Each row adds `canRequestReturn` and, for a completed and collected COD order with the window enabled, `returnDeadline` as an RFC 3339 timestamp. A row with a case also adds `returnCase` with `id`, `reason`, optional `details`, `submittedAt`, and `status`.

| Case condition | Member status | Additional fields |
| --- | --- | --- |
| Pending | `pending` | None |
| Rejected | `rejected` | `rejectionReason` |
| Approved and awaiting payment | `awaiting_payment` | `approvedAmountCents` |
| External payment recorded, including after reconciliation | `paid` | `approvedAmountCents` |

Derive `canRequestReturn` from the server clock, order eligibility and case absence. A stale hint cannot authorize a submission. Payment method, reference, audit history, and reconciliation state stay out of this projection.

## Routes and requests

| Method and path | Permission | Request and result |
| --- | --- | --- |
| `POST /api/orders/{orderId}/return` | Member order owner | `requestId`, `reason`, optional `details`. Creates a case and returns the action receipt. |
| `GET /api/admin/returns` | Administrator | Optional `status` and `before`. Returns `items` and nullable `nextBefore`, up to 50 cases ordered by newest submission and ID. |
| `GET /api/admin/returns/{caseId}` | Administrator | Optional `beforeEvent`. Returns case and refund details, `events` and nullable `nextBeforeEvent`, up to 50 events ordered by descending event version. |
| `POST /api/admin/returns/{caseId}/decision` | Administrator | `requestId`, `expectedVersion`, `decision` of `approve` or `reject`. Approve requires `receivedReturn: true`. Reject requires `rejectionReason`. |
| `POST /api/admin/returns/{caseId}/payment` | Administrator | `requestId`, `expectedVersion`, `amountCents`, `method`, `reference`, `paidAt`. Records a completed external payment. |
| `POST /api/admin/returns/{caseId}/payment/correct` | Administrator | `requestId`, `expectedVersion`, `method`, `reference`, `paidAt`, `reason`. Submit the new complete metadata. At least one payment field must change. |
| `POST /api/admin/returns/{caseId}/reconciliation` | Administrator | `requestId`, `expectedVersion`, `amountCents`, `reference`. Report the amount and reference seen in the external record for the reviewed version. |

Send request IDs as UUID strings and `expectedVersion` as a positive integer. Send and receive centavos as positive base-10 digit strings with no leading zeros. Parse and format them with integer or string arithmetic. Send `paidAt` in RFC 3339 with time offset. Normalize accepted instants to UTC at microsecond precision for storage and retry comparison. Apply text rules from the [data model](../data-model.md). Reject unknown JSON fields, invalid enums, and invalid filter or cursor values. Treat queue and event cursors as opaque to the client. Reuse the queue cursor with the same filter.

Admin queue items include case ID, order ID, status, version, member ID and submission time. Detail adds the reason, optional details and rejection reason, related order identifiers and totals, current refund details if approved, and the paged event history. Event entries expose action, actor ID, server time, resulting version and status, and the action-specific evidence, including correction reason and before/after metadata. Exclude internal replay storage keys and raw payloads from the detail response. Read detail and its events from a consistent database snapshot.

Every write returns an action receipt containing `caseId`, `orderId`, `action`, `status`, `version`, and `occurredAt`. The member submission receipt always describes the original pending action. Client success and replay handlers reload the current order or case through the normal read path.

## Response handling

| Status | Meaning |
| --- | --- |
| `200` | Read succeeded, an admin action committed, or the original receipt was replayed. |
| `201` | Initial member return was created. |
| `400` | Body, query, or semantic field validation failed, including missing receipt confirmation or decision reason. |
| `401` / `403` | Existing identity or origin guard rejected the request. |
| `404` | Target is absent or its path ID is invalid. Member requests also receive this response for another member's order. |
| `409` | Eligibility or case state conflict, stale version, differing payload under an existing request ID, payment reference conflict, or reconciliation evidence mismatch. |

Keep the same request ID and input when retrying an ambiguous result. On a definitive conflict, reload current data and require another explicit submission. The client keeps any ambiguous request in the active form and avoids persisting payment references or reasons in demo storage.
