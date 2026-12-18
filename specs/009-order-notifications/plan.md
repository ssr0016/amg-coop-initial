# Implementation Plan for COD Order Confirmation Email

## Technical context

Extend the Go REST modular monolith and PostgreSQL schema. Keep the Next.js checkout and My Orders interfaces. No new runtime dependencies are required. A background worker handles delivery outside the checkout transaction.

## Design

- Insert an immutable email request in the same transaction as the new COD order. Use a unique event key derived from the order ID and notification type. Capture the account email, original total, and configured browser origin at placement.
- Process due requests with PostgreSQL row locks and `SKIP LOCKED`. Bound each delivery attempt, record acceptance or permanent rejection, and retry temporary or uncertain outcomes with capped exponential backoff.
- Require a delivery adapter that accepts the same immutable request at most once per event key, including after a lost response or worker restart. Start with a durable local test inbox. The production provider and sender remain rollout decisions.
- Keep checkout available when delivery is disabled or interrupted. Do not backfill existing orders.

## Verification

Exercise checkout, rollback, repeat checkout, concurrent workers, local inbox acceptance, lost replies, retries and permanent rejection against disposable PostgreSQL. Run Go race tests, vet and build.

## Constitution check

The repository constitution is an unfilled template. This design follows the existing Go/PostgreSQL module, additive migrations, explicit error handling and transactional checkout conventions.
