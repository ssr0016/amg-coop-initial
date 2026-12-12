# Feature Specification: Membership and Public Catalog

**Feature directory** — `specs/001-membership-and-catalog`

**Created** — 2026-12-12

**Input** — AMG backend slice requested in this session and the existing account, admin, and shop screens.

## User Scenarios & Testing

### US1 — Apply for membership (P1)

A cooperative member can apply with a name, email address, password, member ID, and contact number.

**Acceptance** — A valid application starts pending. Sign-in with its correct credentials is denied while pending. Duplicate email or member ID is rejected, including casing differences.

### US2 — Review applications and sign in (P1)

An administrator can sign in, list members, and approve or reject a pending application. An approved member can sign in and out.

**Acceptance** — A member cannot list applications or submit a review. Two reviews of the same pending application allow only the first decision. A rejected application cannot sign in. An approved member can reload the site and stay signed in, then sign out and lose access.

### US3 — Browse the catalog (P1)

A visitor can browse the catalog and view individual items using the existing shop UI.

**Acceptance** — Listing and detail show the stored name, price, and availability without requiring sign-in. A missing item shows a not-found view. Loading and failed requests display feedback.

### US4 — Authenticate API clients and assign roles (P1)

An approved account can sign in to the API with its email or username. A super administrator can create an approved member account and assign roles to approved accounts.

**Acceptance** — Refresh returns a new refresh token and consumes the previous one. Reusing a consumed refresh token or signing out through the JWT API revokes the affected family, including access tokens. A `MEMBER` receives HTTP 403 on admin routes. Changing a role revokes every browser session and JWT family for the affected account. Assigning its current role preserves active sessions. Bootstrap administrators retain the `SUPER_ADMIN` role.

## Requirements

- **FR-001** — Validate applications, normalize identifiers, store password hashes, and enforce email and member ID uniqueness.
- **FR-002** — Enforce admin-only listing and review, and allow decisions only for pending members.
- **FR-003** — Allow sign-in for approved accounts and enforce status and role on protected requests. Sign-out revokes the browser session. Credentials and session tokens stay out of browser local storage.
- **FR-004** — Serve public product listing and detail from the persistent catalog and retain the existing UI.
- **FR-005** — Keep demo commerce behavior isolated from the backend slice, document local setup, and distinguish live and demo data.

- **FR-006** — Issue five-minute JWT access tokens and rotating refresh tokens in seven-day families for approved API clients. Reuse and JWT logout revoke the affected family.
- **FR-007** — Reserve API account creation and role assignment for Bearer-authenticated `SUPER_ADMIN` accounts. A role change revokes all browser sessions and JWT families for the target account. Pending applications require review.
- **FR-008** — Preserve the storefront's 12-hour HttpOnly cookie session. On protected endpoints that support both credentials, a supplied `Authorization` header selects Bearer authentication. Blank, duplicate, and invalid values return HTTP 401 even with a valid cookie.

### Key Entities

Account, browser session, refresh family, refresh token, catalog product. See [data model](data-model.md).

## Success Criteria

- **SC-001** — One application goes from pending and unable to sign in to approved and able to sign in.
- **SC-002** — An administrator can approve or reject applicants. Member attempts are denied.
- **SC-003** — An anonymous visitor can load the catalog and a product detail from persisted data.
- **SC-004** — Sign-out removes access to the previous session, and local storage contains no passwords or session state.

- **SC-005** — A rotated JWT works before refresh-token reuse. Tokens from the affected family fail after reuse or JWT logout.
- **SC-006** — A member's JWT cannot list or review applications, access admin order routes, or assign roles. After a role change, credentials from multiple browser sessions and JWT families fail, and a fresh login reflects the new role.
- **SC-007** — A protected request with a valid cookie and a blank or duplicate authorization header returns HTTP 401.

## Assumptions

An operator creates the first admin before accepting applications. The existing layout and demo commerce remain available. Stock deduction, ordering, COD, PayMongo, returns, and AWS deployment belong to later slices.

## Source provenance

The request defines the scope. [Account](../../frontend/components/account.tsx), [admin](../../frontend/components/admin.tsx), [shop](../../frontend/components/shop.tsx), [models](../../frontend/lib/models.ts), and [storage](../../frontend/lib/storage.ts) are the existing frontend sources. The provided diagram describes later commerce steps. The Go starter informed module structure, migrations, and password handling.
