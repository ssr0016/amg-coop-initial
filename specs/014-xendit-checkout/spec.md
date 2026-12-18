# Xendit online checkout and refunds

Status: draft, pending provider test account and AMG payment-channel policy.

## User stories

- An approved member can choose online payment during checkout, review the final amount, receive the saved order ID, and use Xendit's hosted checkout. The order stays pending until a verified payment confirmation is recorded.
- The member can resume a pending payment and see its status from My Orders. An expired or canceled unpaid order releases the reserved items once the provider confirms the attempt cannot still succeed.
- Staff can fulfill a paid order, provide its receipt, and submit an approved item-level refund against the original payment. Refund confirmation appears after the provider confirms success.

## Acceptance criteria

- Persist the order, immutable line prices, amount and stock reservation before requesting a hosted session. Repeated or concurrent checkout requests must converge on a single order and payment attempt.
- Verify the provider identity, business account, payment/session references, amount and PHP currency before marking a payment successful. Browser return URLs alone are insufficient evidence. Handle duplicate, delayed and out-of-order events idempotently.
- Recover from failures and ambiguous session creation responses using the original merchant reference and verified provider state. Do not create a second payable session while the outcome of the first is uncertain.
- Confirm definitive unpaid expiry/cancellation before restoring stock. Late or mismatched payments require reconciliation before fulfillment or inventory changes.
- Record provider refund requests and outcomes transactionally with return case events. Repeated updates may not issue another refund. Handle uncertain requests and failures with reconciliation. Respect original paid amounts and approved return quantities.
- Keep existing COD payment, fulfillment, returns, inventory and receipts compatible. Verify all payment paths with controlled responses and Xendit test mode before enabling live payments.

## Provider approach

Xendit Payment Sessions with hosted checkout are the initial candidate. The server creates the session and tracks its reference; the browser navigates to the hosted payment URL. Payment outcomes and refund outcomes are received asynchronously and matched against persisted records.

References: [Payment Sessions](https://docs.xendit.co/docs/payment-sessions-overview), [Create a session](https://docs.xendit.co/apidocs/create-session), [Payments webhooks](https://docs.xendit.co/docs/payments-api-webhooks), [Refund payment](https://docs.xendit.co/docs/refund-payment-request).

## Pending decisions and verification

- Confirm enabled Xendit payment channels and the test business account.
- Confirm the approved online payment cancellation, delivery fee, and return policies.
- Verify the provider's session creation idempotency and merchant-reference recovery behavior, webhook authentication and event identifiers, and channel-specific refund support using test mode before implementing ambiguous-outcome recovery.
- Approve live-mode credentials and rollout separately from local development and test-mode verification.
