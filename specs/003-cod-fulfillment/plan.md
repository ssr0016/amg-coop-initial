# Implementation Plan for COD Fulfillment

## Summary

Extend persisted orders with manual shipment tracking, completion after collection, and pre-shipment cancellation in the existing admin and member screens.

## Technical Context

Reuse Go, PostgreSQL, member and administrator session guards, the same-origin API proxy, and Next.js order views. Add migration 004 to extend order state.

## Constitution Check

The repository constitution contains template placeholders. Apply the project instructions and reuse the existing transaction and verification conventions.

## Project Structure

- `backend/pkg/market/protocol/rest/orders.go` and `backend/pkg/market/protocol/rest/fulfillment.go` handle guarded order reads and transitions.
- Extend the existing admin and member order views in `frontend/components/`.
- Verify the flow in `frontend/tests/commerce.mjs`.

## Design

See [research](research.md), [data model](data-model.md), [HTTP contract](contracts/http.md), and [quickstart](quickstart.md).
