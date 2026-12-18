# Membership and order status notifications

Build on the transactional notification delivery from Feature 009. Approved or rejected membership applications, shipment, recorded COD payment, delivery, cancellation, and member-visible return decisions, refund payments, offers, and replacements should queue an email in the same transaction as the status change.

Each event uses a unique key derived from the committed membership decision, order transition, or return case version. Replaying a completed action must not enqueue another message. Emails use the account email captured at the transition and contain a concise update with a signed-in My Orders link for order events. They omit payment evidence, addresses, and other sensitive case details. Delivery uses the same retry and idempotency contract as Feature 009.

## Acceptance criteria

- Approve a member, place and ship a COD order, confirm collection and delivery, and resolve a return. Each applicable event produces one queued message for that member.
- Replay each transition. No additional notification is created.
- Rejected or rolled-back state changes do not generate email. Delivery interruptions do not block the original transaction.
