# Local validation

Use a disposable PostgreSQL database and run from `backend/`.

```sh
MARKET_TEST_DATABASE_URL='postgres://localhost:5432/amg_test?sslmode=disable' go test -race ./...
go vet ./...
go build ./...
```

For a manual run, follow the root README and set `MARKET_EMAIL_MODE=local` before starting the backend. Place a COD order, then inspect the local inbox using a PostgreSQL client.

```sql
SELECT event_key, recipient, subject, body FROM local_email_inbox;
SELECT event_key, state, attempts FROM email_notifications;
```

The new order should produce one accepted message with its ID, amount, COD wording and My Orders link. Repeat checkout with the same revision to confirm that no second message is accepted. Stop the backend with a pending request and restart it in local mode to confirm delivery resumes. The integration test suite covers concurrency, rollback, temporary failure, lost replies, and permanent rejection. Local mode delivers only to the controlled database inbox.
