# Feature Specification for Downloadable COD Order Receipts

**Source** — [Order payment receipts](../roadmap.md#order-payment-receipts)

## User Scenarios and Testing

1. A member opens **View Receipt** in **My Orders** after staff complete a COD order and record cash collection. The member sees the itemized receipt and can download a PDF, regardless of whether the order has a return case.
2. When staff record a refund, the member sees the refunded amount and date and can download a separate refund confirmation. The original payment receipt remains available with the original total.
3. Members and staff can distinguish order and return states using labeled, color-coded status badges.

## Requirements

- FR-001. Restrict receipt access to the approved member who placed an eligible order.
- FR-002. Show seller and buyer names, order number, order and payment dates, payment method, quantities, unit prices, line totals, applicable charges and discounts, and total paid. The current COD checkout has no separate charges or discounts. Catalog changes must leave the receipt amounts and item names intact.
- FR-003. Provide a PDF download for the original payment and a separate PDF confirmation once a refund payment is recorded. Show the refund amount and date. Keep staff references and reconciliation details private.
- FR-004. Use distinct status colors with readable text labels in member order history and the admin order and return views.

## Success Criteria

- Completed and collected COD orders show the original itemized amounts in the receipt and PDF.
- An unpaid order and another member's order produce the same receipt-unavailable response for an approved member.
- The original receipt remains available after refund payment and reconciliation, with a separate confirmation available for download.
