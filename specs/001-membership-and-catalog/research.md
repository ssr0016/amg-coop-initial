# Design Decisions

- Use an opaque token in an HttpOnly cookie and a hashed token in PostgreSQL. This gives the browser a same-origin session with immediate revocation on logout.
- Use one explicit browser origin for unsafe requests and require HTTPS in deployment so the configured origin enables Secure cookies.
- Keep prices in integer centavos in PostgreSQL and use the existing product IDs so demo cart actions still recognize the initial catalog.
- Seed the initial catalog through a migration and create the first administrator with an explicit operator command.
