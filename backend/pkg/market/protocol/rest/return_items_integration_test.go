package rest_test

import (
	"context"
	"maps"
	"testing"
	"time"
)

func TestCODItemLevelRefund(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	collected := time.Now().UTC().Add(-time.Hour)
	order := f.returnOrder(t, "completed", &collected, 3702)
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, "UPDATE order_items SET quantity=3 WHERE order_id=$1", order); err != nil {
		t.Fatal(err)
	}
	var stockBefore int
	if err := f.db.QueryRowContext(ctx, "SELECT stock FROM products WHERE id='rice'").Scan(&stockBefore); err != nil {
		t.Fatal(err)
	}
	path := "/api/orders/" + order + "/return"
	item := func(productID string, quantity int) map[string]any {
		return map[string]any{"productId": productID, "quantity": quantity}
	}
	request := map[string]any{"requestId": returnRequestID(801), "reason": "Damaged goods"}
	for _, invalid := range [][]map[string]any{
		{}, {item("rice", 0)}, {item("rice", 4)},
		{item("rice", 1), item("rice", 1)}, {item("rice", 1), item("unrelated", 1)},
	} {
		request["items"] = invalid
		f.expect(t, 400, "POST", path, f.member, request)
	}
	request["items"] = []map[string]any{item("rice", 2)}
	created := readJSON[caseReceipt](t, f.expect(t, 201, "POST", path, f.member, request))
	f.expect(t, 200, "POST", path, f.member, request)
	casePath := "/api/admin/returns/" + created.CaseID
	decision := returnAdminInput(802, 1, map[string]any{"decision": "approve", "receivedReturn": true})
	f.expect(t, 409, "POST", casePath+"/decision", f.admin, decision)
	decision["approvedItems"] = []map[string]any{item("rice", 3)}
	f.expect(t, 409, "POST", casePath+"/decision", f.admin, decision)
	decision["approvedItems"] = []map[string]any{item("rice", 1)}
	const approvalReason = "Only one unit failed inspection."
	decision["approvalReason"] = "   "
	f.expect(t, 400, "POST", casePath+"/decision", f.admin, decision)
	decision["approvalReason"] = approvalReason
	f.expect(t, 200, "POST", casePath+"/decision", f.admin, decision)
	f.expect(t, 200, "POST", casePath+"/decision", f.admin, decision)
	staff := readJSON[struct {
		ApprovalReason string
		Events         []struct{ Evidence map[string]any }
		Items          []struct {
			Name              string
			UnitCents         string
			RequestedQuantity int
			ApprovedQuantity  int
		}
	}](t, f.expect(t, 200, "GET", casePath, f.admin, nil))
	if len(staff.Items) != 1 || staff.Items[0].Name != "Saved line name" || staff.Items[0].UnitCents != "1234" ||
		staff.Items[0].RequestedQuantity != 2 || staff.Items[0].ApprovedQuantity != 1 {
		t.Fatalf("unexpected approved items: %+v", staff.Items)
	}
	if staff.ApprovalReason != approvalReason || len(staff.Events) != 2 || staff.Events[0].Evidence["approvalReason"] != approvalReason {
		t.Fatalf("unexpected approval reason in staff detail or audit: %+v", staff)
	}
	orders := readJSON[[]struct {
		ReturnCase struct{ ApprovalReason string }
	}](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	if len(orders) != 1 || orders[0].ReturnCase.ApprovalReason != approvalReason {
		t.Fatalf("unexpected member return reason: %+v", orders)
	}
	paidAt := collected.Format(time.RFC3339Nano)
	payment := returnAdminInput(803, 2, map[string]any{"amountCents": "1234", "method": "cash", "reference": "item-level-payment", "paidAt": paidAt})
	wrong := maps.Clone(payment)
	wrong["amountCents"] = "3702"
	f.expect(t, 409, "POST", casePath+"/payment", f.admin, wrong)
	f.expect(t, 200, "POST", casePath+"/payment", f.admin, payment)
	reconciliation := returnAdminInput(804, 3, map[string]any{"amountCents": "1234", "reference": "item-level-payment"})
	f.expect(t, 200, "POST", casePath+"/reconciliation", f.admin, reconciliation)
	receipt := readJSON[struct {
		TotalCents string
		Refund     struct{ AmountCents string }
	}](t, f.expect(t, 200, "GET", "/api/orders/"+order+"/receipt", f.member, nil))
	if receipt.TotalCents != "3702" || receipt.Refund.AmountCents != "1234" {
		t.Fatalf("unexpected payment and refund: %+v", receipt)
	}
	var stockAfter int
	if err := f.db.QueryRowContext(ctx, "SELECT stock FROM products WHERE id='rice'").Scan(&stockAfter); err != nil {
		t.Fatal(err)
	}
	if stockAfter != stockBefore {
		t.Fatalf("refund changed sellable stock from %d to %d", stockBefore, stockAfter)
	}
}
