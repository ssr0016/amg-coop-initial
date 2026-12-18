# Implementation plan

Reuse the shared PostgreSQL outbox and local delivery adapter. Queue membership decisions within the identity store transaction, fulfillment transitions within their existing order transaction, and return updates within the case transaction before its audit event is committed. Keep existing APIs and authorization rules. Verify the new messages and replay behavior using the PostgreSQL integration fixture.
