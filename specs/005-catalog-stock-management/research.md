# Research for Catalog and Stock Management

## Admin catalog

- **Decision** — Use the existing Go REST service, PostgreSQL catalog, and Next.js Admin Products screen. Add a catalog management permission for the existing administrator role. Accept price as a decimal PHP string on writes and persist integer centavos. Keep the public product response and existing category list.
- **Rationale** — Admin Products currently writes browser demo data. The public catalog already reads PostgreSQL, and the server already applies role checks and disables caching. One catalog source gives both sessions the same saved details.
- **Alternatives considered** — Importing demo products could replace live catalog values with browser-specific data. Accepting floating-point write prices would make precision validation less direct. A decimal string makes the limit of two fractional digits explicit.

## Stock transactions and retries

- **Decision** — Reuse the existing product row locks. Commit a stock delta and its history record together. Scope a client-generated adjustment request ID to the administrator and product, with a database uniqueness constraint. Look up the ID after locking the product and before checking the stock limit. Return the original record for a matching replay.
- **Rationale** — Checkout and cancellation already lock the products they change in product ID order. Using the same rows lets one operation finish before another validates or modifies the quantity. Reading a prior adjustment before validating stock lets a retry succeed even after checkout or another adjustment changes inventory. Keep the stock column's integer range and check cancellation headroom when increasing stock. Read outstanding cancellable units after acquiring the product lock, without taking order locks. [PostgreSQL row locks](https://www.postgresql.org/docs/current/explicit-locking.html), [Read Committed behavior](https://www.postgresql.org/docs/current/transaction-iso.html)
- **Alternatives considered** — An in-memory retry cache would lose request IDs on restart. A separate inventory ledger for every order movement adds a second inventory representation beyond the required manual history.

## Availability, cart review, and order history

- **Decision** — Add an active/discontinued flag with existing rows active. Filter discontinued products from both public reads. Return saved cart lines with current product details and availability. Reuse the reviewed-cart revision and total check, and add an availability check to the locked checkout read. Keep order item snapshots and the existing cancellation transition.
- **Rationale** — Catalog edits affect shoppers on their next load. A pending cart stays editable, and checkout can show a conflict before changing any stock. Restoring stock on cancellation has no effect on the product's availability.
- **Alternatives considered** — Product deletion would interfere with saved cart cleanup and cancellation. Automatically removing unavailable cart lines would conceal the reason the basket changed. A second checkout quote record adds state for a requirement covered by the existing reviewed total.
