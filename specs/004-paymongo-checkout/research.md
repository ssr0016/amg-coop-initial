# PayMongo provider findings

- Use provider-hosted checkout so the market receives matching references and payment status. PayMongo recommends its v2 Checkout Session API for new integrations. [Hosted Checkout](https://docs.paymongo.com/docs/payment-channels-hosted-checkout)
- A redirect is a navigation result. Confirm payment through provider data before a paid order enters fulfillment. [Webhook events](https://docs.paymongo.com/docs/developer-tools-webhooks-events)
- Expiry needs a provider API result and reconciliation. A session with payment in progress cannot be expired, and expiry emits no webhook. A failed expire request therefore needs retrieval and a state check before stock can be released. [Checkout session key concepts](https://docs.paymongo.com/docs/payment-channels-key-concepts)
- Before implementing creation retries, confirm the applicable idempotency behavior for the chosen API and merchant test setup. Preserve uncertain payment attempts for reconciliation.
