# Implementation Plan for Cart, COD Checkout, and Orders

## Summary

Extend the existing Go service and Next.js screens with member carts, COD checkout, and read-only order views. See the [specification](spec.md).

## Technical Context

Go 1.25+, database/sql with pgx, PostgreSQL, Next.js, TypeScript, and Playwright. Serve browser requests through the existing same-origin proxy and enforce the existing session and origin checks. Add an embedded migration without changing existing migrations.

## Constitution Check

The repository constitution contains its template placeholders. Apply the project instructions and reuse the existing modular backend, tests, and UI conventions.

## Project Structure

- `backend/pkg/market/protocol/rest` owns commerce validation and PostgreSQL transactions and uses the shared guards in `backend/pkg/identity/protocol/rest`.
- `frontend/lib/api.ts` owns browser requests.
- `frontend/components/` connects the current storefront, checkout, order history, and administrator queue.
- `frontend/tests/` verifies the browser flow against disposable PostgreSQL.

## Design

See [decisions](research.md), [data model](data-model.md), [HTTP contract](contracts/http.md), and [quickstart](quickstart.md).
