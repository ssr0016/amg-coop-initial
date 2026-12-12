# Catalog, Stock, and Cart Contract

## Authentication and errors

All `/api/admin/products` routes require the existing administrator role through the catalog management permission. Existing cookie and Bearer authentication and origin checks apply. Responses use the shared no-store policy and existing error body `{"error":"message"}`. Expect `401` for missing or invalid authentication, `403` for forbidden access, `400` for invalid input, `404` for an unknown product, and `409` for the conflicts below.

## Admin endpoints

| Method and path | Request and successful response |
| --- | --- |
| `GET /api/admin/products` | `200` with a JSON array of active and discontinued admin products. |
| `POST /api/admin/products` | Product details. `201` with the generated admin product, active and at zero stock. |
| `PATCH /api/admin/products/{id}` | All editable product details as a single form submission. `200` with the updated admin product. Stock and availability are owned by their respective operations. |
| `PUT /api/admin/products/{id}/availability` | `{"active":false}` to discontinue or `{"active":true}` to relist. The field is required. `200` with the current admin product, including on repeated state assignment. |
| `POST /api/admin/products/{id}/stock-adjustments` | Adjustment submission. `201` with the saved history entry, or `200` with that same entry on a matching replay. `409` for insufficient stock, insufficient capacity to allow eligible cancellations, or a reused key with a different payload. |
| `GET /api/admin/products/{id}/stock-adjustments` | `200` with `{"items":[...],"nextBefore":null}`, newest entries first, up to 50 per page. When additional rows exist, `nextBefore` is the last returned ID as a string. Pass it as `?before=<id>` to fetch older rows. An existing product with no adjustments returns an empty array. A malformed cursor returns `400`. |

The admin product response adds an `active` boolean to the existing product shape `{id,name,description,category,price,stock,image,unit}`. The public and admin response `price` stays a PHP number. The product write body accepts `name`, `description`, `category`, `price`, `image`, and `unit`. A valid write price is a PHP decimal string such as `"165.50"`. Reject unknown fields, missing values, excess precision, and unsupported image references. Field limits are in the [data model](../data-model.md).

An adjustment body is `{"requestId":"1d598912-cba7-4dec-94c9-5658cba4b46c","delta":5,"reason":"Delivery received"}`. Its response fields are `{id,productId,actorId,delta,resultingStock,reason,createdAt}` with a string ID and an RFC 3339 timestamp. The request ID is scoped to the authenticated administrator and product. Compare the submitted delta and trimmed reason to the saved entry on replay. Rejected changes leave stock and history intact.

Admin Products shows current stock and availability, displays adjustment history, and exposes server validation feedback. The form generates one request ID per deliberate adjustment and retains that ID and payload across retries and a reload of the same tab while the result is ambiguous. After either a fresh success or a replay, refresh current stock and history from the API.

## Public catalog and member cart

- `GET /api/products` returns active products in existing display order. An active product with zero stock remains visible.
- `GET /api/products/{id}` returns `404` for unknown or discontinued products. Fetch live product details when opening the route and keep the UI bound to the requested product ID.
- `GET /api/cart` and `PATCH /api/cart/{id}` retain the existing cart envelope and add `available` to each line alongside `product` and `quantity`. The flag reflects sale availability independently of quantity. `totalCents` is the current sum of saved line quantities at current prices, including unavailable lines. Return `null` if the sum exceeds the exact JSON integer range supported by the browser. Show a checkout-blocking message and allow cart edits in that case.
- Cart `PATCH` retains `{"add":true}` and `{"quantity":N}`. A discontinued line can be removed using `{"quantity":0}`. A positive quantity or add for a discontinued product returns `409`. For an active line above stock, a strict reduction is allowed, and the cart remains ineligible for checkout until the line satisfies the stock limit or is removed. The storefront labels discontinued lines as unavailable and gives members a Remove action.
- `POST /api/checkout` keeps `{revision,totalCents,address}`. The server checks current sale availability, stock, and the reviewed total in the transaction before creating an order. A conflict returns `409` with the appropriate message and preserves the cart. The browser reloads the cart, retains the address, and requires a fresh submit after review. A matching replay of a committed checkout returns its existing order ID with `200`, even after subsequent catalog changes. A new order returns `201`.
- Existing order reads and the member and admin cancellation routes retain their response formats and fulfillment rules.
