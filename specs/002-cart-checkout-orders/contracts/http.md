# HTTP contract

Cart, checkout, and member history require an approved member. Admin order listing requires an administrator. Both credential types follow the [shared authentication contract](../../001-membership-and-catalog/contracts/http.md). The storefront uses its HttpOnly cookie and sends the configured Origin on mutations.

| Method and path | Input | Result |
| --- | --- | --- |
| GET `/api/cart` | None | Revision, product lines, and subtotal in centavos. |
| PATCH `/api/cart/{id}` | `{"add":true}` or `{"quantity":2}`. Quantity zero removes a line. | Updated cart. |
| POST `/api/checkout` | `revision`, `totalCents`, and `address`. | 201 with an order ID, or 200 with the same ID on replay. |
| GET `/api/orders` | None | Orders owned by the signed-in member. |
| GET `/api/admin/orders` | None | Orders across members. |

Invalid input returns 400. Unknown products return 404. Cart changes, unavailable stock, and price changes return 409. Errors use the existing JSON error response.
