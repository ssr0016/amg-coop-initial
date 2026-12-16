package rest_test

import (
	"context"
	"testing"
	"time"
)

func TestCODReplacementRefundOffer(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	_, other := f.addApprovedMember(t)
	collected := time.Now().UTC().Add(-time.Hour)
	order := f.returnOrder(t, "completed", &collected, 2468)
	ctx := context.Background()
	product := "refund-offer-" + order
	if _, err := f.db.ExecContext(ctx, `
INSERT INTO products (id,name,description,price_cents,stock,category,image,unit,display_order,is_active)
SELECT $1,name,description,9999,1,category,image,unit,display_order,true FROM products WHERE id='rice'`, product); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE order_items SET product_id=$2,quantity=2 WHERE order_id=$1", order, product); err != nil {
		t.Fatal(err)
	}
	created := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+order+"/return", f.member, map[string]any{
		"requestId": returnRequestID(1201), "reason": "Damaged", "preferredResolution": "replacement",
		"items": []map[string]any{{"productId": product, "quantity": 2}},
	}))
	casePath := "/api/admin/returns/" + created.CaseID
	f.expect(t, 200, "POST", casePath+"/decision", f.admin, returnAdminInput(1202, 1, map[string]any{
		"decision": "approve_replacement", "receivedReturn": true, "approvalReason": "One unit was damaged.",
		"approvedItems": []map[string]any{{"productId": product, "quantity": 1}},
	}))
	offerPath := casePath + "/refund-offer"
	offer := returnAdminInput(1203, 2, nil)
	f.expect(t, 403, "POST", offerPath, f.member, offer)
	f.expect(t, 409, "POST", offerPath, f.admin, offer)
	if _, err := f.db.ExecContext(ctx, "UPDATE products SET stock=0 WHERE id=$1", product); err != nil {
		t.Fatal(err)
	}
	issue := returnAdminInput(1204, 2, map[string]any{"method": "pickup"})
	f.expect(t, 409, "POST", casePath+"/replacement", f.admin, issue)
	offered := readJSON[caseReceipt](t, f.expect(t, 200, "POST", offerPath, f.admin, offer))
	if offered.Status != "refund_offered" || offered.Version != 3 {
		t.Fatalf("unexpected offer: %+v", offered)
	}
	f.expect(t, 200, "POST", offerPath, f.admin, offer)
	issue["expectedVersion"] = 3
	f.expect(t, 409, "POST", casePath+"/replacement", f.admin, issue)
	orders := readJSON[[]struct {
		ReturnCase struct{ Status, OfferedAmountCents, ApprovedAmountCents string }
	}](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	if len(orders) != 1 || orders[0].ReturnCase.Status != "refund_offered" ||
		orders[0].ReturnCase.OfferedAmountCents != "1234" || orders[0].ReturnCase.ApprovedAmountCents != "" {
		t.Fatalf("unexpected member offer: %+v", orders)
	}
	payment := returnAdminInput(1205, 3, map[string]any{
		"amountCents": "1234", "method": "cash", "reference": "replacement-refund-" + order, "paidAt": collected.Format(time.RFC3339Nano),
	})
	f.expect(t, 409, "POST", casePath+"/payment", f.admin, payment)
	acceptPath := "/api/returns/" + created.CaseID + "/refund-offer/acceptance"
	accept := returnAdminInput(1206, 3, nil)
	f.expect(t, 404, "POST", acceptPath, other, accept)
	f.expect(t, 403, "POST", acceptPath, f.admin, accept)
	f.expect(t, 409, "POST", acceptPath, f.member, returnAdminInput(1206, 2, nil))
	accepted := readJSON[caseReceipt](t, f.expect(t, 200, "POST", acceptPath, f.member, accept))
	if accepted.Status != "awaiting_payment" || accepted.Version != 4 {
		t.Fatalf("unexpected acceptance: %+v", accepted)
	}
	f.expect(t, 200, "POST", acceptPath, f.member, accept)
	f.expect(t, 409, "POST", acceptPath, f.member, returnAdminInput(1207, 4, nil))
	payment["expectedVersion"] = 4
	f.expect(t, 200, "POST", casePath+"/payment", f.admin, payment)
	staff := readJSON[struct {
		Events []struct{ Action, ActorID string }
		Refund struct{ PaidAmountCents string }
	}](t, f.expect(t, 200, "GET", casePath, f.admin, nil))
	if staff.Refund.PaidAmountCents != "1234" || len(staff.Events) != 5 || staff.Events[2].Action != "offer_refund" ||
		staff.Events[1].Action != "accept_refund_offer" || staff.Events[1].ActorID != f.memberID {
		t.Fatalf("unexpected staff refund or audit history: %+v", staff)
	}
	f.expect(t, 200, "POST", casePath+"/reconciliation", f.admin, returnAdminInput(1208, 5, map[string]any{
		"amountCents": "1234", "reference": payment["reference"],
	}))
	var stock, adjustments int
	if err := f.db.QueryRowContext(ctx, `SELECT stock,(SELECT count(*) FROM stock_adjustments WHERE product_id=$1)
FROM products WHERE id=$1`, product).Scan(&stock, &adjustments); err != nil || stock != 0 || adjustments != 0 {
		t.Fatalf("refund offer changed stock: stock=%d adjustments=%d err=%v", stock, adjustments, err)
	}
}
