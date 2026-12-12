# Implementation decisions

- A member's cart row serializes quantity changes and checkout for that member.
- Checkout locks product rows in product-ID order, checks the reviewed total and available stock, and stores order lines with prices in integer centavos.
- The member and cart revision identify a checkout. A repeat with the same address and reviewed total returns the order from the first successful transaction.
- The admin queue shows the same durable orders as the member history. Later fulfillment work will add lifecycle actions.
