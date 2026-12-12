# Backend authentication and role-based access control

The market backend uses the Go Auth Starter layout in a single Go process.

| Package | Responsibility |
| --- | --- |
| `cmd/market/app` | Connect PostgreSQL, run migrations, wire services, and manage HTTP startup and shutdown. |
| `pkg/identity/user` and `pkg/identity/accesscontrol` | Define the user profile, roles, and permissions. |
| `pkg/identity/auth` and `pkg/identity/auth/authimpl` | Define the storage contract and implement sign-in, sessions, tokens, membership applications, and role assignment. |
| `pkg/identity/protocol/rest` | Serve auth and membership routes and enforce permissions for protected endpoints. |
| `pkg/identity/storage/postgres` | Persist accounts, browser sessions, and refresh token families. |
| `pkg/market/protocol/rest` | Serve the public and admin catalog, stock adjustments, cart, checkout, orders, and fulfillment APIs. |
| `pkg/market/storage/postgres/migrations` | Apply ordered migrations, including the identity migration, in the same database. |

## Setup

From the backend directory, export `DATABASE_URL`, `JWT_SIGNING_KEY`, `ADMIN_EMAIL`, and `ADMIN_PASSWORD`. Generate a dedicated key with `openssl rand -hex 32` and keep it stable across restarts and replicas. The application requires at least 32 bytes. The existing admin seed accepts passwords of 12 to 72 bytes.

```sh
export JWT_SIGNING_KEY="$(openssl rand -hex 32)"
go run ./cmd/market seed-admin
go run ./cmd/market
curl -fsS http://127.0.0.1:8080/healthz
```

`MARKET_ADDR` defaults to `127.0.0.1:8080`. `MARKET_ORIGIN` defaults to `http://localhost:3000`. Set it to the exact storefront origin. Run the storefront over HTTPS for deployments so the server issues Secure cookies.

Migration `005_identity.sql` adds usernames and token storage to existing accounts. Account UUIDs, password hashes, browser sessions, and commerce references carry forward. Existing administrators become protected bootstrap administrators. Repeating the seed for a bootstrap administrator preserves the existing password. The seed rejects an email belonging to a regular account.

## API clients

Send JSON with `Content-Type: application/json`. Include `Authorization: Bearer <access_token>` for protected requests. On protected endpoints that accept both credentials, a supplied `Authorization` header selects Bearer authentication. Blank, duplicate, or invalid values return HTTP 401 even if a valid cookie is present.

| Method | Path | Request and response |
| --- | --- | --- |
| POST | `/api/auth/login` | Send `login` and `password`. Login accepts an email or a username. Returns `access_token` and `refresh_token` with HTTP 200. |
| POST | `/api/auth/refresh` | Send `refresh_token`. Returns a replacement pair with HTTP 200. |
| POST | `/api/auth/logout` | Send `refresh_token` to revoke its family. Returns HTTP 204. |
| GET | `/api/auth/me` | Returns `user_id` as a UUID and `role` as `MEMBER` or `SUPER_ADMIN`. |
| POST | `/api/auth/register` | A `SUPER_ADMIN` with a Bearer access token sends `username`, `email`, and `password` to create an approved `MEMBER`. Returns HTTP 201 with an empty body. |
| PUT | `/api/users/{id}/role` | A `SUPER_ADMIN` with a Bearer access token sends `role` as `MEMBER` or `SUPER_ADMIN`. Returns HTTP 204. |

Usernames accept letters, digits, periods, underscores, and hyphens, up to 64 characters. Login normalizes email and username to lowercase. Existing storefront accounts can use email for JWT login. Login attempts share a limit of 10 per minute per connection peer. Deployments behind a reverse proxy may share that allowance across clients.

Access tokens last five minutes. Each refresh family lasts seven days from login. Store the replacement refresh token after each refresh and serialize refresh requests. Reusing a consumed token revokes the family, including its access tokens. Logout also revokes the entire family. JWT validation pins the signing algorithm and checks the issuer and audience. [JWT Best Current Practices](https://www.rfc-editor.org/rfc/rfc8725.html)

Role assignment applies to approved accounts. Bootstrap administrators cannot be demoted. A role change revokes every browser session and refresh family for the target account. Sign in again to use the new role. Assigning the current role returns HTTP 204 and keeps existing sessions active. Pending applications still require the membership review workflow.

## Storefront compatibility

| Method | Path | Browser behavior |
| --- | --- | --- |
| POST | `/api/auth/register` | Send `name`, `email`, `password`, `memberId`, and `contact` to submit a pending membership application. Returns HTTP 201 with `status` set to `pending` and a `message`. |
| POST | `/api/auth/login` | Send `email` and `password` to set a 12-hour HttpOnly, SameSite=Lax `amg_session` cookie scoped to `/api` and receive the account profile. |
| GET | `/api/auth/me` | Receive the current account profile, including the storefront role `member` or `admin`. |
| POST | `/api/auth/logout` | Send an empty body to revoke and clear the current cookie. Returns HTTP 204. |
| GET | `/api/admin/members` | List membership applications as an administrator. |
| PATCH | `/api/admin/members/{id}` | Send `status` as `approved` or `rejected` to review a pending application as an administrator. |

Cookie-based mutations require the configured `Origin`. Public catalog endpoints are available to guests. Member sessions can use carts, checkout, and their own orders. Admin sessions can review applications and manage the catalog, stock adjustments, and fulfillment. Protected commerce endpoints accept either credential type. [OWASP CSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)

## Verification

Run `go test -race ./...`, `go vet ./...`, and `go build ./...` from the backend directory. To exercise the HTTP auth flow against PostgreSQL, set `MARKET_TEST_DATABASE_URL` to an empty disposable database before running the tests. The integration test creates synthetic accounts. Run `npm --prefix frontend run test:e2e` and `npm --prefix frontend run test:commerce` from the repository root with the Go server and Next.js storefront running. Use a fresh disposable database for each browser suite and seed the administrator as described in the [repository README](../../README.md#checks).
