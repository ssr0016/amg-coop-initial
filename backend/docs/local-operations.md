# Local operations and restore drill

## Health

The Go API exposes `/healthz` for process liveness and `/readyz` for database readiness. The latter returns HTTP 503 when PostgreSQL cannot be reached. The Compose backend health check uses readiness. Inspect service status with `docker compose --env-file .env.compose ps` and logs with `docker compose --env-file .env.compose logs backend frontend`.

Use the following aggregate query to inspect delivery backlog and failures without reading recipient addresses or message bodies.

```sql
SELECT state, count(*) AS messages,
       min(next_attempt_at) FILTER (WHERE state = 'pending') AS oldest_due
FROM email_notifications
GROUP BY state;
```

Production monitoring should collect request error rates, checkout failures, PostgreSQL health and connection utilization, notification backlog age, and failed deliveries. Set alert destinations and thresholds during the approved staging rollout.

## PostgreSQL backup and restore drill

Run this against the local Compose database using synthetic test data. The custom-format archive contains account records, orders, and private return evidence. Keep it outside Git and restrict access. Use a different archive filename for each backup.

```sh
umask 077
backup_dir="$HOME/amg-market-backups"
mkdir -p "$backup_dir"
backup_path="$backup_dir/amg-market-$(date -u +%Y%m%dT%H%M%SZ).dump"
docker compose --env-file .env.compose exec -T db pg_dump -U market -Fc amg_market > "$backup_path"
test -s "$backup_path"
```

Restore into a new, empty database in the local container. `createdb` must succeed before continuing. Never use an existing database as the restore target for a drill.

```sh
docker compose --env-file .env.compose exec -T db createdb -U market -T template0 amg_restore_check
docker compose --env-file .env.compose exec -T db pg_restore -U market --single-transaction --dbname=amg_restore_check < "$backup_path"
docker compose --env-file .env.compose exec -T db psql -U market -d amg_restore_check -c 'SELECT count(*) AS orders FROM orders;'
```

Use a separate local backend instance connected to the restored database with `MARKET_EMAIL_MODE=off` and verify membership, catalog, orders, receipts, and returns. Keep the original signing key available securely if encrypted queued recovery messages must be recovered. Do not activate delivery workers against a restore drill database.

The staging rollout must verify the application against a restored backup, confirm backup frequency and retention, and configure automated encrypted backups and alerts. The local restore procedure requires the Docker engine and has not yet been executed in this workspace.

References: [PostgreSQL 16 backup](https://www.postgresql.org/docs/16/app-pgdump.html) and [restore](https://www.postgresql.org/docs/16/app-pgrestore.html).
