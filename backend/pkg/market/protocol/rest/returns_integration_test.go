package rest_test

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	marketrest "amg-ecommerce/backend/pkg/market/protocol/rest"
)

type caseReceipt struct {
	CaseID     string
	OrderID    string
	Status     string
	Version    int
	OccurredAt time.Time
}

func returnRequestID(n int) string {
	return fmt.Sprintf("f3000200-1111-4444-8000-%012d", n)
}

func (f catalogFixture) returnOrder(t *testing.T, status string, collected *time.Time, amount int64) string {
	t.Helper()
	var id string
	err := f.db.QueryRowContext(context.Background(), `
INSERT INTO orders (account_id,cart_revision,address,total_cents,payment_method,status,tracking_reference,cash_collected_at)
VALUES ($1,(SELECT COALESCE(max(cart_revision),0)+1 FROM orders WHERE account_id=$1),'Test address',$2,'cod',$3,
       CASE WHEN $3='completed' THEN 'TEST-SHIPMENT' END,$4) RETURNING id`, f.memberID, amount, status, collected).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(context.Background(), "INSERT INTO order_items (order_id,product_id,name,price_cents,quantity) VALUES ($1,'rice','Saved line name',1234,1)", id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func returnAdminInput(id, version int, fields map[string]any) map[string]any {
	input := map[string]any{"requestId": returnRequestID(id), "expectedVersion": version}
	maps.Copy(input, fields)
	return input
}

func TestCODReturns(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	_, other := f.addApprovedMember(t)
	recent := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	expired := recent.Add(-24 * time.Hour)
	const amount = "9007199254740991"
	order := f.returnOrder(t, "completed", &recent, 9007199254740991)
	old := f.returnOrder(t, "completed", &expired, 1234)
	unpaid := f.returnOrder(t, "confirmed", nil, 1234)
	path := "/api/orders/" + order + "/return"
	const adminPath = "/api/admin/returns"
	request := map[string]any{"requestId": returnRequestID(1), "reason": " Damaged goods ", "details": "Box arrived open."}
	f.expect(t, 401, "POST", path, "", request)
	f.expect(t, 403, "POST", path, f.admin, request)
	f.expect(t, 404, "POST", path, other, request)
	f.expect(t, 409, "POST", "/api/orders/"+old+"/return", f.member, request)
	f.expect(t, 409, "POST", "/api/orders/"+unpaid+"/return", f.member, request)
	f.expect(t, 403, "GET", adminPath, f.member, nil)
	f.expect(t, 401, "GET", adminPath, "", nil)
	f.expect(t, 400, "GET", adminPath+"?status=paid", f.admin, nil)
	orders := readJSON[[]map[string]any](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	for _, item := range orders {
		if item["canRequestReturn"] != (item["id"] == order) {
			t.Fatalf("unexpected eligibility: %+v", item)
		}
	}
	alternate := maps.Clone(request)
	alternate["requestId"] = returnRequestID(2)
	proposals := []map[string]any{request, alternate}
	responseCodes := make(chan int, 2)
	for _, proposal := range proposals {
		go func() { responseCodes <- f.send("POST", path, f.member, proposal).Code }()
	}
	codes := []int{<-responseCodes, <-responseCodes}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{201, 409}) {
		t.Fatalf("submission race: %v", codes)
	}
	// Only the winning request can replay. Find it without presuming lock scheduling.
	if f.send("POST", path, f.member, request).Code != 200 {
		request = alternate
	}
	created := readJSON[caseReceipt](t, f.expect(t, 200, "POST", path, f.member, request))
	changed := maps.Clone(request)
	changed["reason"] = "Different reason"
	f.expect(t, 409, "POST", path, f.member, changed)

	casePath := adminPath + "/" + created.CaseID
	f.expect(t, 403, "GET", casePath, other, nil)
	f.expect(t, 400, "POST", casePath+"/decision", f.admin, returnAdminInput(3, 1, map[string]any{"decision": "approve"}))
	approve := returnAdminInput(4, 1, map[string]any{"decision": "approve", "receivedReturn": true})
	approveOther := returnAdminInput(5, 1, map[string]any{"decision": "approve", "receivedReturn": true})
	for _, decision := range []map[string]any{approve, approveOther} {
		go func() { responseCodes <- f.send("POST", casePath+"/decision", f.admin, decision).Code }()
	}
	codes = []int{<-responseCodes, <-responseCodes}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 409}) {
		t.Fatalf("decision race: %v", codes)
	}
	if f.send("POST", casePath+"/decision", f.admin, approve).Code != 200 {
		approve = approveOther
	}
	approved := readJSON[caseReceipt](t, f.expect(t, 200, "POST", casePath+"/decision", f.admin, approve))
	if approved.Version != 2 || approved.Status != "awaiting_payment" {
		t.Fatalf("approval: %+v", approved)
	}

	paidAt := recent.Format(time.RFC3339Nano)
	payment := returnAdminInput(6, 2, map[string]any{"amountCents": amount, "method": "cash", "reference": "case-reference", "paidAt": paidAt})
	wrongAmount := maps.Clone(payment)
	wrongAmount["amountCents"] = "9007199254740990"
	f.expect(t, 409, "POST", casePath+"/payment", f.admin, wrongAmount)
	paid := readJSON[caseReceipt](t, f.expect(t, 200, "POST", casePath+"/payment", f.admin, payment))

	second := f.returnOrder(t, "completed", &recent, 9007199254740991)
	secondCase := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+second+"/return", f.member, request))
	secondPath := adminPath + "/" + secondCase.CaseID
	f.expect(t, 200, "POST", secondPath+"/decision", f.admin, approve)
	f.expect(t, 409, "POST", secondPath+"/payment", f.admin, payment)

	correct := returnAdminInput(7, 3, map[string]any{"method": "cash", "reference": "corrected-reference", "paidAt": paidAt, "reason": "Correct receipt typo"})
	reconcile := returnAdminInput(8, 4, map[string]any{"amountCents": amount, "reference": "corrected-reference"})
	f.expect(t, 200, "POST", casePath+"/payment/correct", f.admin, correct)
	stale := maps.Clone(reconcile)
	stale["expectedVersion"] = 3
	f.expect(t, 409, "POST", casePath+"/reconciliation", f.admin, stale)
	mismatch := maps.Clone(reconcile)
	mismatch["reference"] = "case-reference"
	f.expect(t, 409, "POST", casePath+"/reconciliation", f.admin, mismatch)
	reconciled := readJSON[caseReceipt](t, f.expect(t, 200, "POST", casePath+"/reconciliation", f.admin, reconcile))
	if reconciled.Version != 5 || reconciled.Status != "reconciled" {
		t.Fatalf("reconciliation: %+v", reconciled)
	}
	for _, replay := range []struct {
		path  string
		input map[string]any
		want  caseReceipt
	}{
		{path, request, created}, {casePath + "/decision", approve, approved},
		{casePath + "/payment", payment, paid}, {casePath + "/reconciliation", reconcile, reconciled},
	} {
		actor := f.admin
		if replay.path == path {
			actor = f.member
		}
		got := readJSON[caseReceipt](t, f.expect(t, 200, "POST", replay.path, actor, replay.input))
		if !reflect.DeepEqual(got, replay.want) {
			t.Fatalf("replay: got %+v, want %+v", got, replay.want)
		}
	}
	f.expect(t, 200, "POST", casePath+"/payment/correct", f.admin, correct)

	detail := readJSON[struct {
		Version int
		Status  string
		Refund  map[string]any
		Events  []struct {
			Action, ActorID string
			Evidence        map[string]any
		}
	}](t, f.expect(t, 200, "GET", casePath, f.admin, nil))
	if detail.Status != "reconciled" || detail.Version != 5 || len(detail.Events) != 5 ||
		detail.Refund["paidAmountCents"] != amount || detail.Refund["reference"] != "corrected-reference" {
		t.Fatalf("detail: %+v", detail)
	}
	event := detail.Events[1]
	if event.Action != "correct_payment" || event.ActorID == "" || event.Evidence["before"].(map[string]any)["reference"] != "case-reference" {
		t.Fatalf("correction event: %+v", event)
	}
	outstanding := readJSON[struct{ Items []caseReceipt }](t,
		f.expect(t, 200, "GET", adminPath+"?status=awaiting_reconciliation", f.admin, nil))
	if len(outstanding.Items) != 0 {
		t.Fatalf("outstanding: %+v", outstanding)
	}

	memberOrders := f.expect(t, 200, "GET", "/api/orders", f.member, nil)
	for _, secret := range []string{"case-reference", "corrected-reference", "reconciledAt", "expectedVersion"} {
		if strings.Contains(memberOrders.Body.String(), secret) {
			t.Fatalf("member order exposes %q", secret)
		}
	}
	for _, item := range readJSON[[]map[string]any](t, memberOrders) {
		if item["id"] == order {
			memberCase := item["returnCase"].(map[string]any)
			if item["status"] != "completed" || memberCase["status"] != "paid" || memberCase["approvedAmountCents"] != amount ||
				item["items"].([]any)[0].(map[string]any)["name"] != "Saved line name" {
				t.Fatalf("order history: %+v", item)
			}
		}
	}

	disabled := f
	disabled.handler = marketrest.NewServer(f.db, f.identity)
	disabled.expect(t, 200, "POST", path, f.member, request)
	newOrder := f.returnOrder(t, "completed", &recent, 1234)
	disabled.expect(t, 409, "POST", "/api/orders/"+newOrder+"/return", f.member, request)
	rejectCase := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+newOrder+"/return", f.member, request))
	rejectPath := adminPath + "/" + rejectCase.CaseID
	f.expect(t, 200, "POST", rejectPath+"/decision", f.admin, returnAdminInput(9, 1, map[string]any{"decision": "reject", "rejectionReason": "Items were not returned."}))
	f.expect(t, 409, "POST", rejectPath+"/payment", f.admin, payment)
	if !strings.Contains(f.expect(t, 200, "GET", "/api/orders", f.member, nil).Body.String(), "Items were not returned.") {
		t.Fatal("member cannot read the rejection reason")
	}
}

func TestCODReturnContentionAndPagination(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	recent := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	const adminPath = "/api/admin/returns"
	approve := returnAdminInput(2, 1, map[string]any{"decision": "approve", "receivedReturn": true})
	var paths []string
	for range 2 {
		id := f.returnOrder(t, "completed", &recent, 1234)
		entry := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+id+"/return", f.member,
			map[string]any{"requestId": returnRequestID(1), "reason": "Damaged item"}))
		path := adminPath + "/" + entry.CaseID
		f.expect(t, 200, "POST", path+"/decision", f.admin, approve)
		paths = append(paths, path)
	}
	reference := "RACE-" + f.memberID
	payment := returnAdminInput(3, 2, map[string]any{
		"amountCents": "1234", "method": "cash", "reference": reference, "paidAt": recent.Format(time.RFC3339Nano),
	})
	type outcome struct {
		path string
		code int
	}
	outcomes := make(chan outcome, 2)
	for _, path := range paths {
		go func() { outcomes <- outcome{path, f.send("POST", path+"/payment", f.admin, payment).Code} }()
	}
	first, second := <-outcomes, <-outcomes
	if second.code == 200 {
		first, second = second, first
	}
	if first.code != 200 || second.code != 409 {
		t.Fatalf("cross-case reference race: %+v %+v", first, second)
	}

	// Create more than one audit page through the real correction route, including time-only changes.
	var newPaidAt time.Time
	for version := 3; version < 53; version++ {
		newPaidAt = recent.Add(time.Duration(version) * time.Second)
		f.expect(t, 200, "POST", first.path+"/payment/correct", f.admin, returnAdminInput(100+version, version, map[string]any{
			"method": "cash", "reference": reference, "paidAt": newPaidAt.Format(time.RFC3339Nano), "reason": "Correct recorded time",
		}))
	}
	f.expect(t, 409, "POST", first.path+"/reconciliation", f.admin, returnAdminInput(4, 52, map[string]any{
		"amountCents": "1234", "reference": reference,
	}))
	type detailPage struct {
		Events          []struct{ Version int }
		NextBeforeEvent string
	}
	head := readJSON[detailPage](t, f.expect(t, 200, "GET", first.path, f.admin, nil))
	tail := readJSON[detailPage](t, f.expect(t, 200, "GET", first.path+"?beforeEvent="+head.NextBeforeEvent, f.admin, nil))
	if len(head.Events) != 50 || len(tail.Events) != 3 || head.Events[49].Version != 4 || tail.Events[0].Version != 3 {
		t.Fatalf("audit paging %d %d cursor %q", len(head.Events), len(tail.Events), head.NextBeforeEvent)
	}
	correction := returnAdminInput(5, 53, map[string]any{
		"method": "cash", "reference": reference, "paidAt": newPaidAt.Add(time.Second).Format(time.RFC3339Nano), "reason": "One final correction",
	})
	reconciliation := returnAdminInput(6, 53, map[string]any{"amountCents": "1234", "reference": reference})
	go func() {
		outcomes <- outcome{"correct", f.send("POST", first.path+"/payment/correct", f.admin, correction).Code}
	}()
	go func() {
		outcomes <- outcome{"reconcile", f.send("POST", first.path+"/reconciliation", f.admin, reconciliation).Code}
	}()
	change, review := <-outcomes, <-outcomes
	if !((change.code == 200 && review.code == 409) || (change.code == 409 && review.code == 200)) {
		t.Fatalf("correction and reconciliation race: %+v %+v", change, review)
	}

	// A batch of pending cases sharing a timestamp exercises the ID tie breaker.
	_, err := f.db.ExecContext(context.Background(), `
WITH eligible AS (
  INSERT INTO orders (account_id,cart_revision,address,total_cents,payment_method,status,tracking_reference,cash_collected_at)
  SELECT $1,1000+n,'Test address',1234,'cod','completed','TEST-SHIPMENT',$2 FROM generate_series(1,51) n
  RETURNING id
)
INSERT INTO return_cases (order_id,reason,submitted_at,status,version)
SELECT id,'Pagination fixture',$2,'pending',1 FROM eligible`, f.memberID, recent)
	if err != nil {
		t.Fatal(err)
	}
	type queuePage struct {
		Items      []struct{ ID string }
		NextBefore string
	}
	filtered := adminPath + "?status=pending"
	firstPage := readJSON[queuePage](t, f.expect(t, 200, "GET", filtered, f.admin, nil))
	secondPage := readJSON[queuePage](t, f.expect(t, 200, "GET", filtered+"&before="+firstPage.NextBefore, f.admin, nil))
	if len(firstPage.Items) != 50 || len(secondPage.Items) != 1 || secondPage.NextBefore != "" ||
		firstPage.Items[49].ID <= secondPage.Items[0].ID {
		t.Fatalf("queue paging %d %d", len(firstPage.Items), len(secondPage.Items))
	}
	f.expect(t, 400, "GET", adminPath+"?status=reconciled&before="+firstPage.NextBefore, f.admin, nil)
}
