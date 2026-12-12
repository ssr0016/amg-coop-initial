# Implementation Plan for Membership and Public Catalog

## Summary

Add one Go process in `backend/` and connect the existing Next.js screens through a same-origin API proxy.

## Technical Context

Go with pgx's database/sql driver and bcrypt. PostgreSQL stores accounts, browser session hashes, refresh token families, and product records. The identity service issues JWTs for API clients and checks their family status on protected requests. Migration 005 adds usernames and refresh storage while preserving existing account IDs and browser sessions. Next.js uses the HttpOnly cookie through a same-origin rewrite. This slice uses a local PostgreSQL database and has no cloud runtime dependency.

## Constitution Check

The repository has Spec Kit's initial constitution template. The boundaries given in the user request govern this slice.

## Project Structure

- `backend/cmd/market/app` configures the HTTP process and admin bootstrapping.
- `backend/pkg/identity` owns authentication, authorization, identity endpoints, and identity persistence.
- `backend/pkg/market/protocol/rest` mounts the shared identity guards and implements catalog and commerce endpoints.
- `backend/pkg/market/storage/postgres/migrations` contains the ordered SQL migrations.
- `frontend/lib/api.ts` is the frontend API client.
- `frontend/components/account.tsx`, `frontend/components/market.tsx`, and `frontend/components/admin.tsx` render interactions and async state.
- `frontend/tests/membership.mjs` checks the browser and API through the Next.js origin.
- `backend/pkg/market/protocol/rest/auth_integration_test.go` verifies JWT and RBAC through the combined Go routes against disposable PostgreSQL.

## Design Outputs

[Decisions](research.md), [data model](data-model.md), [API contract](contracts/http.md), and [quickstart](quickstart.md).
