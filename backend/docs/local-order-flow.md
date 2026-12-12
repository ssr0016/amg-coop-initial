# Test the order flow locally with Postman

The current Go backend supports membership approval, live catalog and stock management, carts, COD checkout, tracking, delivery, and cancellation. Xendit is the selected online payment provider, and integration is deferred. See the [roadmap](../../specs/roadmap.md).

## Start the local API

Use a disposable PostgreSQL database. The collection creates member and order records and uses catalog stock.

1. Create an empty database named `amg_market_postman` on your local PostgreSQL instance. If your instance uses the default port and your local account has permission, run `createdb amg_market_postman`.
2. In Bash, from the repository root, run the commands below. Set the connection string for your local PostgreSQL role and authentication settings. Enter a local test admin password of 12 to 72 bytes. Keep this terminal open while using Postman.

   ```bash
   cd backend
   export DATABASE_URL='postgres://localhost:5432/amg_market_postman?sslmode=disable'
   export JWT_SIGNING_KEY="$(openssl rand -hex 32)"
   export ADMIN_EMAIL='admin@example.test'
   read -rsp 'Local admin password: ' ADMIN_PASSWORD
   printf '\n'
   export ADMIN_PASSWORD
   go run ./cmd/market seed-admin && go run ./cmd/market
   ```

   Seeding runs the migrations, loads catalog products, and creates the admin. If you reuse a database, enter the password originally used for that admin. The backend defaults to `http://127.0.0.1:8080`. Postman calls Go directly, so you can leave Next.js stopped.

3. In Postman Desktop, import [amg-market-local.postman_collection.json](amg-market-local.postman_collection.json). If you use the web app, select the Desktop Agent to reach the local server. [Postman import guide](https://learning.postman.com/docs/getting-started/importing-and-exporting/importing-data), [Postman agents](https://learning.postman.com/docs/getting-started/basics/about-postman-agent)
4. Open the collection’s **Variables** tab. Set the local `adminPassword` value to the seed password. Update `adminEmail` if you used a different one. The defaults are `baseUrl=http://127.0.0.1:8080`, `marketOrigin=http://localhost:3000`, and `productId=rice`. If you change `MARKET_ORIGIN` in Go, update `marketOrigin` to match.
5. Send requests in folder order and check the **Test Results** tab. Each application creates a fresh synthetic member. Login captures separate member and admin tokens. Access tokens last five minutes. If one expires while you work through the collection, resend the corresponding login before continuing.

## COD requests

| Step | Request | Body or expected result |
| --- | --- | --- |
| Health | `GET /healthz` | `200`, with `status: ok`. |
| Browse | `GET /api/products`, `GET /api/products/{{productId}}` | `200`. Note the product ID and available stock. |
| Apply | `POST /api/auth/register` | Send the member's `name`, `email`, `password`, `memberId`, and `contact`, with the configured `Origin` header. Expect `201 pending`. |
| Sign in | `POST /api/auth/login` | Send `login` and `password`. Admin and approved member logins return `200` with tokens. A pending member gets `403`. |
| Find and approve | `GET /api/admin/members`, `PATCH /api/admin/members/{{memberAccountId}}` | Use the admin token. The patch body is `{"status":"approved"}`. Both return `200`. |
| Check identity | `GET /api/auth/me` | Send the member Bearer token. Expect `200` with role `MEMBER`. |
| Add and update | `PATCH /api/cart/{{productId}}` | Use the member token. Send `{"add":true}` to add one or `{"quantity":2}` to set a quantity. A quantity of zero removes the line. Expect `200` with the updated cart. |
| Review | `GET /api/cart` | `200`. Each line includes current product details and an `available` flag. The collection saves `revision` and `totalCents` for checkout. For example, ₱330 is `33000` centavos. A `null` total requires reducing quantities before checkout. |
| Place COD order | `POST /api/checkout` | Send the reviewed numeric `revision` and `totalCents`, plus an `address`. This endpoint places a COD order and returns `201` with its ID. Resending the same request returns `200` with the same ID. |
| View orders | `GET /api/orders`, `GET /api/admin/orders` | `200` with the member's own orders or the admin's order queue. The new order has `paymentMethod: cod` and `status: confirmed`. |
| Process | `PATCH /api/admin/orders/{{orderId}}` | Admin sends `{"expectedStatus":"confirmed","status":"processing"}`. Expect `204`. |
| Ship | `PATCH /api/admin/orders/{{orderId}}` | Admin sends `{"expectedStatus":"processing","status":"shipped","trackingReference":"LOCAL-COD-001"}`. Expect `204`. |
| Complete delivery | `PATCH /api/admin/orders/{{orderId}}` | Admin sends `{"expectedStatus":"shipped","status":"completed","cashCollected":true}`. Expect `204`. The member's order history shows `completed`, the tracking reference, and `cashCollectedAt`. |
| Cancel | `PATCH /api/orders/{{orderId}}/cancel` | Create a separate `confirmed` order and cancel before processing. Send the member token and an empty body. Repeating the request returns `204` and restores stock once. |
| Refresh and sign out | `POST /api/auth/refresh`, `POST /api/auth/logout` | Send `{"refresh_token":"<current refresh token>"}`. Refresh returns `200` with a replacement pair. Logout returns `204`. |

COD starts fulfillment as soon as checkout succeeds. Checkout reduces stock in the same transaction that creates the order. The collection also checks missing auth (`401`), a member attempting admin fulfillment (`403`), shipping before processing (`409`), and completing delivery without cash confirmation (`400`).

## Admin catalog and stock requests

The catalog folder creates its own test product. It uses the administrator Bearer token for writes and history, and checks access with the member token. See the [catalog API contract](../../specs/005-catalog-stock-management/contracts/catalog-and-stock.md) for request details and pagination.

1. Create a product with a decimal PHP price such as `"165.50"`. It starts active with zero available units. Edit its name and price.
2. Record a delivery of 10 and a removal of 3, each with its own request ID. Retry the original delivery with the same request ID and body. History contains two entries, and current stock stays at seven.
3. Discontinue the product and request its public details. Expect `404`. Relist it and confirm that its ID, edited details, and stock are preserved.

## Historical reference for PayMongo test mode

These steps belong to the [superseded PayMongo draft](../../specs/004-paymongo-checkout/spec.md). The request creates a standalone test Checkout Session in PayMongo.

1. In a separate Postman request, use `POST https://api.paymongo.com/v2/checkout_sessions`. In **Authorization → Basic Auth**, enter the PayMongo test secret key as the username and leave the password blank. Keep the test key in a local secret and out of the collection. The hosted checkout quick start lists a KYC-completed account and a test secret key as prerequisites. [PayMongo quick start](https://docs.paymongo.com/docs/payment-channels-hosted-checkout-quick-start)
2. In **Body → raw → JSON**, use the payload below. Replace `qrph` if you intend to test another method enabled for the account.

   ```json
   {
     "data": {
       "attributes": {
         "line_items": [
           {
             "name": "AMG test order",
             "amount": 10000,
             "currency": "PHP",
             "quantity": 1
           }
         ],
         "payment_method_types": ["qrph"],
         "success_url": "https://example.com/success",
         "cancel_url": "https://example.com/cart",
         "reference_number": "AMG-SANDBOX-001"
       }
     }
   }
   ```

3. Open `data.attributes.checkout_url` from the response in a browser. Test the selected payment method using PayMongo's test-mode flow and check the result in the test dashboard. The example uses ₱100, represented as `10000` centavos. [Hosted Checkout](https://docs.paymongo.com/docs/payment-channels-hosted-checkout), [PayMongo testing](https://docs.paymongo.com/docs/developer-tools-testing)

### Proposed AMG integration from the superseded draft

1. Save an order and a pending payment attempt, and reserve stock before starting hosted checkout. Use server-calculated PHP amounts and link the Checkout Session to the saved order. A retry should resume the existing attempt.
2. Implement the Go webhook and register its public HTTPS URL in PayMongo **Test Mode** for `checkout_session.payment.paid`. During local testing, an HTTPS tunnel can forward requests to the Go webhook. Verify the signature, mode, order and session reference, currency, and amount before marking the order paid and making it available for fulfillment. The browser return page can display the current payment status. [Webhook setup](https://docs.paymongo.com/docs/developer-tools-webhook-setup-management), [Delivery rules](https://docs.paymongo.com/docs/developer-tools-webhooks-delivery-rules)
3. After integration, use Postman to create a pending order and inspect it before and after paying in the browser. Repeat the webhook delivery to check that the order settles once. Test an invalid signature, an amount mismatch, and confirmed expiry. The latter must restore stock exactly once. The dashboard can send a signed test event to exercise the webhook separately from the hosted payment. [Sending a test event](https://docs.paymongo.com/docs/sending-a-test-event)
