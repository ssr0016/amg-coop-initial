# Decisions

- Lock the order before validating its transition. If cancelling, acquire product locks by product ID before adding stock back.
- Store a tracking reference on shipment and record the collection time with completion. Both fields are customer-visible through the existing order listing.
- Check ownership before a member can cancel and use an expected status to detect stale administrator requests.
