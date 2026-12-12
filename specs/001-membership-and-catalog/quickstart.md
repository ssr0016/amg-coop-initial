# Validation Quickstart

Follow the [local run instructions](../../README.md#run-locally), then use a fresh browser context to view the shop and a product detail, register, and confirm sign-in is denied. Sign in as the bootstrapped admin in a separate context and approve the applicant. Sign in as the approved member, reload the shop, and sign out.

From the repository root, run `npm --prefix frontend run test:e2e` with both servers running and the bootstrap admin credentials exported. The test also verifies rejection, member authorization, duplicate identifiers, and cookie revocation.

For JWT and RBAC verification, run the following from `backend/` with `MARKET_TEST_DATABASE_URL` pointing to an empty disposable PostgreSQL database.

```sh
go test -race ./...
go vet ./...
go build ./...
```

Run `npm --prefix frontend run test:commerce` from the repository root against a fresh disposable storefront database to check cookie-backed cart, checkout, and fulfillment. See the [verification guide](../../backend/docs/auth-rbac.md#verification).
