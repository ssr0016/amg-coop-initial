package rest_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"
)

func TestCODReplacementWorkflow(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	_, other := f.addApprovedMember(t)
	ctx := context.Background()
	collected := time.Now().UTC().Add(-time.Hour)
	order := f.returnOrder(t, "completed", &collected, 2468)
	first, second := "a-replacement-"+order, "b-replacement-"+order
	if _, err := f.db.ExecContext(ctx, `
INSERT INTO products (id,name,description,price_cents,stock,category,image,unit,display_order,is_active)
SELECT x.id,p.name,p.description,p.price_cents,x.stock,p.category,p.image,p.unit,p.display_order,false
FROM products p CROSS JOIN (VALUES ($1::text,4),($2::text,0)) x(id,stock) WHERE p.id='rice'`, first, second); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE order_items SET product_id=$2 WHERE order_id=$1", order, first); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `
INSERT INTO order_items (order_id,product_id,name,price_cents,quantity) VALUES ($1,$2,'Second saved item',1234,1)`, order, second); err != nil {
		t.Fatal(err)
	}
	stock := func(id string) int {
		t.Helper()
		var value int
		if err := f.db.QueryRowContext(ctx, "SELECT stock FROM products WHERE id=$1", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	items := []map[string]any{{"productId": first, "quantity": 1}, {"productId": second, "quantity": 1}}
	path := "/api/orders/" + order + "/return"
	request := map[string]any{"requestId": returnRequestID(1001), "reason": "Damaged", "items": items, "preferredResolution": "replacement"}
	created := readJSON[caseReceipt](t, f.expect(t, 201, "POST", path, f.member, request))
	f.expect(t, 200, "POST", path, f.member, request)
	casePath := "/api/admin/returns/" + created.CaseID
	decision := returnAdminInput(1002, 1, map[string]any{"decision": "approve", "receivedReturn": true, "approvedItems": items})
	f.expect(t, 409, "POST", casePath+"/decision", f.admin, decision)
	decision["decision"] = "approve_replacement"
	approved := readJSON[caseReceipt](t, f.expect(t, 200, "POST", casePath+"/decision", f.admin, decision))
	if approved.Status != "awaiting_replacement" || stock(first) != 4 {
		t.Fatalf("approval issued stock or returned the wrong status: %+v", approved)
	}
	confirmPath := "/api/returns/" + created.CaseID + "/replacement/confirmation"
	confirmation := returnAdminInput(1003, 3, map[string]any{"received": true, "note": "Both replacements arrived."})
	f.expect(t, 409, "POST", confirmPath, f.member, confirmation)
	const photo = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+c7ioAAAAASUVORK5CYII="
	issue := returnAdminInput(1004, 2, map[string]any{"method": "delivery", "details": "Tracking QA-REPLACEMENT", "photo": photo})
	issuePath := casePath + "/replacement"
	f.expect(t, 409, "POST", issuePath, f.admin, issue)
	if stock(first) != 4 || stock(second) != 0 {
		t.Fatal("out-of-stock replacement partially deducted stock")
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE products SET stock=2 WHERE id=$1", second); err != nil {
		t.Fatal(err)
	}
	competing := maps.Clone(issue)
	competing["requestId"] = returnRequestID(1005)
	result := make(chan int, 2)
	for _, attempt := range []map[string]any{issue, competing} {
		go func() { result <- f.send("POST", issuePath, f.admin, attempt).Code }()
	}
	codes := []int{<-result, <-result}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) || stock(first) != 3 || stock(second) != 1 {
		t.Fatalf("concurrent issuance did not deduct each line once: %v", codes)
	}
	if f.send("POST", issuePath, f.admin, issue).Code != 200 {
		f.expect(t, 200, "POST", issuePath, f.admin, competing)
	}
	var adjustments int
	if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM stock_adjustments WHERE product_id IN ($1,$2)", first, second).Scan(&adjustments); err != nil || adjustments != 2 {
		t.Fatalf("replacement stock history count = %d, err = %v", adjustments, err)
	}
	confirmation["photo"] = photo
	f.expect(t, 404, "POST", confirmPath, other, confirmation)
	f.expect(t, 403, "POST", confirmPath, f.admin, confirmation)
	confirmed := readJSON[caseReceipt](t, f.expect(t, 200, "POST", confirmPath, f.member, confirmation))
	f.expect(t, 200, "POST", confirmPath, f.member, confirmation)
	if confirmed.Status != "replacement_received" || confirmed.Version != 4 || stock(first) != 3 || stock(second) != 1 {
		t.Fatalf("unexpected confirmation: %+v", confirmed)
	}
	orders := readJSON[[]struct {
		Status     string
		ReturnCase struct {
			PreferredResolution string
			Replacement         struct {
				Method, Details, Note string
				ReceivedAt            time.Time
			}
		}
	}](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	if len(orders) != 1 || orders[0].Status != "completed" {
		t.Fatalf("replacement changed the original order: %+v", orders)
	}
	memberCase := orders[0].ReturnCase
	if memberCase.PreferredResolution != "replacement" || memberCase.Replacement.Method != "delivery" ||
		memberCase.Replacement.Details != "Tracking QA-REPLACEMENT" || memberCase.Replacement.Note != "Both replacements arrived." ||
		memberCase.Replacement.ReceivedAt.IsZero() {
		t.Fatalf("replacement details missing from the member order: %+v", memberCase)
	}
	var photos, refunds int
	if err := f.db.QueryRowContext(ctx, `
SELECT (SELECT count(*) FROM return_case_messages WHERE case_id=$1 AND photo IS NOT NULL),
       (SELECT count(*) FROM return_refunds WHERE case_id=$1)`, created.CaseID).Scan(&photos, &refunds); err != nil || photos != 2 || refunds != 0 {
		t.Fatalf("unexpected replacement evidence: %d photos, %d refund records, err = %v", photos, refunds, err)
	}
}
