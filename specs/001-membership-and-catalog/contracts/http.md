# HTTP Contract

## Storefront and shared routes

| Request | Success | Behavior |
| --- | --- | --- |
| POST /api/auth/register | 201 | Takes name, email, password, memberId, contact. Returns `status: pending` and a message. Duplicate email or ID returns 409. |
| POST /api/auth/login | 200 | Takes email and password. Returns account profile and sets a 12-hour HttpOnly, SameSite=Lax `amg_session` cookie scoped to `/api`. Bad credentials return 401. Pending or rejected accounts return 403. |
| GET /api/auth/me | 200 | Returns the approved session's account profile or 401. |
| POST /api/auth/logout | 204 | Revokes the current session and clears the cookie. |
| GET /api/admin/members | 200 | Lists member applications for an administrator. |
| PATCH /api/admin/members/{id} | 200 | Takes status approved or rejected. Repeated review returns 409. |
| GET /api/products | 200 | Lists stored catalog products publicly. |
| GET /api/products/{id} | 200 | Returns a stored product, or 404. |

Account profiles omit passwords and hashes. Protected endpoints return 401 for missing or invalid credentials and 403 when the account lacks the required role. Cookie-authenticated mutations, storefront login and registration, and empty-body logout require the configured Origin. A different Origin on any mutation returns 403. Errors use an object with an `error` message.

## Bearer API

| Request | Success | Behavior |
| --- | --- | --- |
| POST /api/auth/login | 200 | Takes `login` (email or username) and `password`. Returns `access_token` and `refresh_token`. |
| POST /api/auth/refresh | 200 | Takes `refresh_token` and returns a replacement pair. Reuse revokes the family and returns 401. |
| POST /api/auth/logout | 204 | Takes `refresh_token` and revokes its family. |
| GET /api/auth/me | 200 | Returns `user_id` and `role` (`MEMBER` or `SUPER_ADMIN`). |
| POST /api/auth/register | 201 | A Bearer-authenticated `SUPER_ADMIN` sends `username`, `email`, and `password` to create an approved `MEMBER`. Returns an empty body. |
| PUT /api/users/{id}/role | 204 | A Bearer-authenticated `SUPER_ADMIN` assigns `role` for an approved account. A change revokes all browser sessions and JWT families for the target account. Assigning its current role preserves active sessions. Pending accounts and bootstrap administrator demotions return 409. |

On protected routes that accept either credential, a supplied `Authorization` header selects Bearer authentication. Blank, duplicate, and invalid values return 401 even with a valid cookie. The shared membership review routes accept a cookie or Bearer credentials with administrator privileges. See the [auth and RBAC guide](../../../backend/docs/auth-rbac.md) for setup and token lifetimes.
