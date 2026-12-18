# AMG Co-op Market

Next.js storefront with a Go and PostgreSQL backend for member applications, administrator review, account sessions, the public catalog, member carts, and COD orders with manual fulfillment. Both applications share one Git repository.

- `frontend/` contains the Next.js app, assets, npm lockfile, and browser tests.
- `backend/` contains the Go module and PostgreSQL migrations. See [backend authentication and RBAC](backend/docs/auth-rbac.md) for the layout and API contract.
- `specs/` and `.specify/` contain the MarkDL and native Spec Kit feature artifacts and workflow.

## Run locally

Requirements include Node.js 22 or newer, Go 1.25 or newer, and PostgreSQL. Create an empty database you can use locally, then run the following from the repository root.

```sh
npm --prefix frontend ci

export DATABASE_URL='postgres://localhost:5432/amg_market?sslmode=disable'
export JWT_SIGNING_KEY="$(openssl rand -hex 32)"
export ADMIN_EMAIL='admin@example.test'
read -rsp 'Admin password: ' ADMIN_PASSWORD
printf '\n'
export ADMIN_PASSWORD
(cd backend && go run ./cmd/market seed-admin)
(cd backend && go run ./cmd/market)
```

Enter a password of 12 to 72 bytes when prompted. Set the database URL for your local credentials. The command initializes the schema, seeds the catalog, and creates the administrator. Repeating it for the same administrator preserves the existing password. Keep the server running and start Next.js in another terminal.

```sh
npm --prefix frontend run dev
```

Open http://localhost:3000. The default Go address is `127.0.0.1:8080`. If you change the browser URL, set `MARKET_ORIGIN` to that exact origin and restart Go. Set `MARKET_ADDR` and the Next.js server's `MARKET_API_URL` together when changing the backend address. Set `MARKET_API_URL` before `npm --prefix frontend run build` when building for another backend. An HTTPS origin enables Secure cookies for a TLS deployment.

## Try the integrated flow

1. Browse the storefront and open a product detail without signing in.
2. Register with a new email and member ID, then confirm sign-in reports that the application is pending.
3. In a separate browser context, sign in as the bootstrapped administrator. Open **Admin → Members** and approve the application.
4. Sign in as the approved member. Add a product, reopen **Cart**, and change the quantity.
5. Open **Checkout**, enter a delivery address, and place a cash-on-delivery order.
6. Confirm the order and its delivery address in **My orders**. In the admin session, open **Admin → Orders** to see the same order.
7. As an administrator, start processing the order, enter a tracking reference, and mark the order shipped. Complete delivery after confirming COD collection. Check My orders for the updated status and tracking reference.
8. To verify cancellation, place another order and cancel it before processing. The cart and public catalog then reflect the restored stock.
9. Sign out. To verify rejection, register a second applicant and reject it as the administrator.
10. Open **Admin → Products** and add an item. Use **Manage stock** to record a delivery or removal with a reason. Check the adjustment history and reload the storefront in the member session.
11. Discontinue the item, verify that it is unavailable in the storefront, and relist it. A saved cart line remains visible and removable while the product is off sale.
12. For COD return testing, start Go with `MARKET_COD_RETURN_WINDOW=24h`. Request a return on a completed COD order in **My orders**, then use **Admin → Orders → Returns** to decide the case, record an external refund, and reconcile it. See the [return validation guide](specs/006-cod-returns-refunds/quickstart.md).

Set `MARKET_COD_RETURN_WINDOW` to the elapsed duration approved by AMG before rollout. With the setting unset, existing cases remain available for review and new submissions are closed. The application records and reconciles external refund payments. Staff make the payment and handle any inventory adjustment separately.

The storefront uses a 12-hour HttpOnly cookie backed by a revocable PostgreSQL record. API clients can use a Bearer access token and a rotating refresh token. PostgreSQL stores member carts and orders. Local storage contains sample data for the remaining demo screens. The app removes legacy demo passwords and session fields when it loads.

To test the Go API directly, follow the [local Postman order-flow guide](backend/docs/local-order-flow.md) and import its collection.

## Checks

```sh
(cd backend && go test -race ./... && go vet ./... && go build ./...)
npm --prefix frontend run typecheck
npm --prefix frontend run build
(cd frontend && npx playwright install chromium)
npm --prefix frontend run test:e2e
npm --prefix frontend run test:commerce
```

For the browser test, keep Go and Next.js running with a disposable database and export the same `ADMIN_EMAIL` and `ADMIN_PASSWORD` used for the seed. Set `MARKET_TEST_URL` if needed. Set `MARKET_CHROMIUM` to use a local Chromium-compatible executable. Both suites create synthetic member applications. The commerce suite places test orders, consumes stock, and uses the configured COD return window. Use a fresh disposable database for each run.

## Local email delivery

Set `MARKET_EMAIL_MODE=local` before starting Go to deliver notifications into the disposable database inbox. This mode also enables password recovery for local testing. The default `off` mode persists order and membership notifications without running a delivery worker. Production email delivery requires a provider and approved sender identity.

```sql
SELECT event_key, state, attempts, last_error FROM email_notifications;
SELECT event_key, recipient, subject, body FROM local_email_inbox;
```

The inbox contains test email content, including password reset links. Use synthetic accounts and a disposable database. Keep the signing key stable while encrypted recovery emails are pending. See the [notification validation guide](specs/009-order-notifications/quickstart.md).

## Local Docker Compose

Copy `.env.compose.example` to `.env.compose`, replace both occurrences of the database password with the same generated hexadecimal password, and set a generated JWT signing key. Keep the file private. The database password and signing key can each be generated using `openssl rand -hex 32`.

```sh
docker compose --env-file .env.compose up --build -d db
export ADMIN_EMAIL='admin@example.test'
read -rsp 'Admin password: ' ADMIN_PASSWORD
printf '\n'
export ADMIN_PASSWORD
docker compose --env-file .env.compose run --build --rm -e ADMIN_EMAIL -e ADMIN_PASSWORD backend seed-admin
unset ADMIN_PASSWORD
docker compose --env-file .env.compose up --build -d
```

Open http://localhost:3000. PostgreSQL data persists in the named Compose volume. Stop services with `docker compose --env-file .env.compose down`. The database and Go backend use the internal Compose network. See the [local operations and restore guide](backend/docs/local-operations.md). GitHub Actions checks Go integration tests and standalone frontend browser suites on pull requests and branch pushes.

## Deployment paths

Use `frontend/` as the frontend build directory and `backend/` as the Go build directory. If the repository is linked to Vercel, set its project Root Directory to `frontend`. [Vercel monorepo settings](https://vercel.com/docs/monorepos)

## Demo and later slices

Local checkout uses the merchandise subtotal and cash on delivery. Saved browser demo carts and orders are excluded from the live flow. Admin Products uses the live PostgreSQL catalog. Admin Settings reads the active COD and return-window configuration from the Go API. The former manual payment screen directs members to their actual COD orders. Xendit is the selected online payment provider, and its integration is deferred. Live COD returns and refunds use the Go API. Order and membership notifications use the PostgreSQL outbox and controlled local inbox. Production email delivery is pending.

The local audit flagged Next.js 16.4.3. The updated lockfile pins Next.js 16.5.1, and the audit of that lockfile returned zero findings. See the [Next.js security release](https://nextjs.org/blog/november-2026-security-release).

See the [catalog and stock verification guide](specs/005-catalog-stock-management/quickstart.md), the [backend roadmap](specs/roadmap.md), the [membership and catalog spec](specs/001-membership-and-catalog/spec.md), and the [cart and checkout tasks](specs/002-cart-checkout-orders/tasks.md).
