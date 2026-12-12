# Data Model for Catalog and Stock Management

## Product

| Field | Storage and rules |
| --- | --- |
| `id` | Existing text primary key. Generate UUID text for new products. Keep seeded IDs and never update the ID. |
| `name`, `description`, `unit` | Trimmed nonempty text. Limits are 100, 500, and 35 characters respectively, matching the existing admin form. |
| `category` | One of the six existing storefront categories. |
| `price_cents` | Positive integer PHP centavos. Parse a decimal string with zero to two fractional digits into 1–2,147,483,647 centavos. |
| `image` | Required HTTPS or same-origin root-relative image reference, up to 2,048 characters. Validate syntax on save. |
| `stock` | Existing integer with a nonnegative constraint. Set to zero at creation. Changes come from manual adjustments and COD checkout/cancellation. |
| `is_active` | New nonnull boolean, default true. False represents discontinued. |
| `display_order` | Preserve existing values. New records sort after the seeded catalog using the existing ordering and product ID tie-break. |

An active product remains visible at zero stock. Discontinue and relist assign the target availability to the same product. Repeating the same state assignment succeeds, and manual adjustments are available in either state.

## Stock adjustment

| Field | Storage and rules |
| --- | --- |
| `id` | Generated bigint identity. Serialize as a decimal string in the API. |
| `product_id` | Required foreign key to `products.id`. |
| `actor_id` | Required foreign key to `accounts.id`. Take it from the authenticated principal. |
| `request_id` | Required UUID from the submitting client. Unique with `product_id` and `actor_id`. |
| `delta` | Signed nonzero integer number of units. |
| `resulting_stock` | Nonnegative integer count immediately after this adjustment. |
| `reason` | Required trimmed text of 1–500 characters. |
| `created_at` | Database-generated timestamp recorded at insertion. |

History is append-only. Index `(product_id, id DESC)` for cursor-based reads. The record describes a manual adjustment. Its resulting stock is historical even if another operation has already changed the current stock.

## Cart and order

- A cart item retains its existing product reference and saved quantity. Reads join the current product including discontinued products, and expose current price, stock, and a sale availability flag. Cart revisions continue to track cart mutations.
- An order item keeps the recorded product ID, name, unit price in centavos, and quantity from checkout. Historical display reads the snapshot. The product ID remains available to the existing restock operation.
- Add an index on `order_items (product_id, order_id)` for looking up cancellable units of a product during positive adjustments.

## Migration and consistency rules

1. Add the availability column and adjustment table through the next embedded migration. Backfill existing products as active via the default. Preserve existing IDs, stock, cart rows, and order snapshots. History begins with the first manual adjustment after deployment.
2. Adjustments lock the product before inspecting the submission ID or computing stock. A matching successful submission returns its original entry. Reuse with a different normalized reason or delta is a conflict. Otherwise compute the new count using wider arithmetic and reject a negative count. For a positive change, check that the proposed stock plus quantities in confirmed or processing COD orders fits the existing stock column. Read those quantities with a separate statement after acquiring the product lock. Ordinary reads of orders avoid reversing the cancellation lock order. Insert the history record and update stock in the same transaction.
3. Metadata changes and availability assignments update the same product row and change their own columns. Checkout locks the cart before locking its products in ascending product ID order. Check the current fields on every locked row, including inactive products. A matching replay of a committed checkout returns the existing order before product validation.
4. Cancellation keeps its order status lock, locks products in the same ascending ID order as checkout, and restores stock regardless of availability. Status and stock commit together. The same cancellation can succeed again without restoring a second time.
5. Preserve exact centavo arithmetic on cart reads and checkout. A cart total outside the safe JSON integer range is flagged as unrepresentable and the cart remains editable. Checkout guards that range during accumulation and returns a review conflict before any writes.
