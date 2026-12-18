# Research

- **Transactional outbox.** Store the request with the order to prevent a committed order from losing its email request. Sending directly during checkout couples it to provider availability.
- **Delivery idempotency.** Database locks coordinate workers, but cannot resolve lost replies by themselves. The provider must durably deduplicate the immutable event key. SMTP alone cannot guarantee this behavior. The local test inbox uses a unique key and an independent database transaction. A production adapter must satisfy the same contract before use.
- **Retry.** Persist scheduled retries and use bounded attempts with capped backoff. A recipient rejection terminates retries only when the provider definitively reports it.
