# HTTP contract

- `PATCH /api/admin/orders/{id}` takes `status`, `expectedStatus`, optional `trackingReference` on shipment, and `cashCollected: true` on completion. Returns 204.
- `PATCH /api/orders/{id}/cancel` takes no body and returns 204 for the owning member's eligible order.
- Order list responses include `trackingReference` and `cashCollectedAt` when recorded.
- Invalid input returns 400, unknown or foreign orders return 404, and invalid or stale transitions return 409. Admin updates require an administrator. Member cancellation requires the owning member. Both routes follow the [shared authentication contract](../../001-membership-and-catalog/contracts/http.md), including the Origin check for cookie mutations.
