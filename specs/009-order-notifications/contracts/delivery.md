# Delivery Contract

A delivery adapter receives an event key, recipient, subject and plain-text body. A successful response means that the message has been durably accepted. Repeating the same key and payload must return success without another acceptance, even after a lost response. A definitive recipient rejection stops retries. Any other error is retryable. Calls must honor context cancellation.

The application exposes no new public API. Checkout continues returning its original order ID and status. A local inbox is queryable by the developer through PostgreSQL. Production delivery requires an approved provider implementing this contract and an approved sender identity.
