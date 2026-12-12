# Data model

- **Cart** uses the account ID as its primary key and increments its revision with each write.
- **Cart item** associates a cart with a catalog product and holds a positive quantity.
- **Order** stores its account, original cart revision, delivery address, status, payment method, total centavos, and timestamp. The account and revision are unique together.
- **Order item** stores the product ID, original name, unit price in centavos, and quantity. Its historical product ID remains available if the catalog changes.
