package rest_test

import (
	"amg-ecommerce/backend/pkg/notifications"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOrderConfirmationQueue(t *testing.T) {
	f := newCatalogFixture(t)
	ctx := context.Background()
	p := f.create(t)
	f.expect(t, 201, "POST", f.stockPath(p.ID), f.admin, adjustmentPayload(1, 4, "Notification test"))
	review := f.quantity(t, p.ID, 1)
	invalid := map[string]any{"revision": review["revision"], "totalCents": 1, "address": "Test address"}
	f.expect(t, 409, "POST", "/api/checkout", f.member, invalid)
	var recipient string
	if err := f.db.QueryRowContext(ctx, "SELECT email FROM accounts WHERE id=$1", f.memberID).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var got int
		if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM email_notifications WHERE recipient=$1 AND event_key LIKE 'order-confirmed/%'", recipient).Scan(&got); err != nil || got != want {
			t.Fatalf("notifications = %d, want %d: %v", got, want, err)
		}
	}
	count(0)
	// Inject a database failure on the outbox insert to prove checkout is atomic.
	if _, err := f.db.ExecContext(ctx, `CREATE FUNCTION reject_test_notification() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test notification failure'; END; $$; CREATE TRIGGER reject_test_notification BEFORE INSERT ON email_notifications FOR EACH ROW EXECUTE FUNCTION reject_test_notification();`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.db.ExecContext(ctx, "DROP TRIGGER IF EXISTS reject_test_notification ON email_notifications; DROP FUNCTION IF EXISTS reject_test_notification()")
	})
	f.expect(t, 500, "POST", "/api/checkout", f.member, review)
	count(0)
	if got := f.publicProduct(t, p.ID).Stock; got != 4 {
		t.Fatalf("stock after rollback = %d", got)
	}
	if _, err := f.db.ExecContext(ctx, "DROP TRIGGER reject_test_notification ON email_notifications; DROP FUNCTION reject_test_notification()"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- f.send("POST", "/api/checkout", f.member, review).Code }()
	}
	wg.Wait()
	close(results)
	statuses := map[int]int{}
	for status := range results {
		statuses[status]++
	}
	if statuses[200] != 1 || statuses[201] != 1 {
		t.Fatalf("checkout statuses: %v", statuses)
	}
	orderID := readJSON[map[string]string](t, f.expect(t, 200, "POST", "/api/checkout", f.member, review))["id"]
	count(1)
	var subject, body, state string
	if err := f.db.QueryRowContext(ctx, "SELECT subject, body, state FROM email_notifications WHERE event_key=$1", "order-confirmed/"+orderID).Scan(&subject, &body, &state); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{orderID, "PHP 165.50", "Cash on delivery", "Payment is due on delivery", "http://localhost:3000/orders"} {
		if !strings.Contains(body, text) {
			t.Errorf("email missing %q: %s", text, body)
		}
	}
	if strings.Contains(body, "Test address") || subject == "" || state != "pending" {
		t.Fatalf("unexpected email: %s / %s / %s", subject, body, state)
	}
	second := f.quantity(t, p.ID, 1)
	f.expect(t, 201, "POST", "/api/checkout", f.member, second)
	count(2)
}

var errTestTemporary = errors.New("test delivery interrupted")

type testSender func(context.Context, notifications.Message) error

func (send testSender) Send(ctx context.Context, message notifications.Message) error {
	return send(ctx, message)
}

func TestOrderConfirmationDeliveryRecovery(t *testing.T) {
	f := newCatalogFixture(t)
	ctx := context.Background()
	// Other integration tests share this disposable database. Defer their
	// queued requests so this test can drive its own messages deterministically.
	if _, err := f.db.ExecContext(ctx, "UPDATE email_notifications SET next_attempt_at=now()+interval '1 day' WHERE state='pending'"); err != nil {
		t.Fatal(err)
	}
	p := f.create(t)
	f.expect(t, 201, "POST", f.stockPath(p.ID), f.admin, adjustmentPayload(1, 4, "Notification test"))
	newOrder := func() string {
		t.Helper()
		review := f.quantity(t, p.ID, 1)
		return readJSON[map[string]string](t, f.expect(t, 201, "POST", "/api/checkout", f.member, review))["id"]
	}
	key := "order-confirmed/" + newOrder()
	check := func(key, wantState string, wantAttempts, wantAccepted int) {
		t.Helper()
		var state string
		var attempts, accepted int
		err := f.db.QueryRowContext(ctx, `SELECT state,attempts,(SELECT count(*) FROM local_email_inbox WHERE event_key=$1) FROM email_notifications WHERE event_key=$1`, key).Scan(&state, &attempts, &accepted)
		if err != nil || state != wantState || attempts != wantAttempts || accepted != wantAccepted {
			t.Fatalf("%s state=%s, attempts=%d, accepted=%d, err=%v", key, state, attempts, accepted, err)
		}
	}
	process := func(sender notifications.Sender, want bool) {
		t.Helper()
		got, err := notifications.ProcessNext(ctx, f.db, sender)
		if err != nil || got != want {
			t.Fatalf("process = %v, %v; want %v", got, err, want)
		}
	}
	due := func(key string) {
		t.Helper()
		if _, err := f.db.ExecContext(ctx, "UPDATE email_notifications SET next_attempt_at=now() WHERE event_key=$1", key); err != nil {
			t.Fatal(err)
		}
	}
	inbox := notifications.LocalInbox{DB: f.db}
	process(testSender(func(context.Context, notifications.Message) error { return errTestTemporary }), true)
	check(key, "pending", 1, 0)
	process(inbox, false)
	f.expect(t, 200, "GET", "/api/orders", f.member, nil)
	due(key)
	// Accept via the independent durable inbox, then lose the provider response.
	process(testSender(func(ctx context.Context, m notifications.Message) error {
		if err := inbox.Send(ctx, m); err != nil {
			return err
		}
		return errTestTemporary
	}), true)
	check(key, "pending", 2, 1)
	due(key)
	// A fresh delivery adapter and two workers converge on the existing acceptance.
	var wg sync.WaitGroup
	type result struct {
		processed bool
		err       error
	}
	results := make(chan result, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := notifications.ProcessNext(ctx, f.db, notifications.LocalInbox{DB: f.db})
			results <- result{got, err}
		}()
	}
	wg.Wait()
	close(results)
	processed := 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.processed {
			processed++
		}
	}
	if processed != 1 {
		t.Fatalf("processed %d notifications, want one", processed)
	}
	check(key, "accepted", 3, 1)
	rejected := "order-confirmed/" + newOrder()
	process(testSender(func(context.Context, notifications.Message) error { return notifications.ErrRecipientRejected }), true)
	check(rejected, "failed", 1, 0)
	due(rejected)
	process(inbox, false)
	check(rejected, "failed", 1, 0)
}

func TestOrderLifecycleNotifications(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	ctx := context.Background()
	check := func(key, detail string) {
		t.Helper()
		var body, recipient, email string
		err := f.db.QueryRowContext(ctx, `SELECT n.body,n.recipient,a.email FROM email_notifications n CROSS JOIN accounts a WHERE n.event_key=$1 AND a.id=$2`, key, f.memberID).Scan(&body, &recipient, &email)
		if err != nil || recipient != email || !strings.Contains(body, detail) || strings.Contains(body, "Test address") {
			t.Fatalf("notification %s: body=%q, err=%v", key, body, err)
		}
	}
	check("member-reviewed/"+f.memberID, "application was approved")
	f.expect(t, 409, "PATCH", "/api/admin/members/"+f.memberID, f.admin, map[string]string{"status": "approved"})
	p := f.create(t)
	f.expect(t, 201, "POST", f.stockPath(p.ID), f.admin, adjustmentPayload(1, 4, "Notification test"))
	review := f.quantity(t, p.ID, 1)
	id := readJSON[map[string]string](t, f.expect(t, 201, "POST", "/api/checkout", f.member, review))["id"]
	path := "/api/admin/orders/" + id
	f.expect(t, 204, "PATCH", path, f.admin, map[string]any{"status": "processing", "expectedStatus": "confirmed"})
	shipped := map[string]any{"status": "shipped", "expectedStatus": "processing", "trackingReference": "TEST-TRACKING"}
	for range 2 {
		f.expect(t, 204, "PATCH", path, f.admin, shipped)
	}
	check("order-shipped/"+id, "has been shipped")
	completed := map[string]any{"status": "completed", "expectedStatus": "shipped", "cashCollected": true}
	for range 2 {
		f.expect(t, 204, "PATCH", path, f.admin, completed)
	}
	check("order-payment-confirmed/"+id, "payment has been recorded")
	check("order-delivered/"+id, "has been delivered")
	submitted := readJSON[caseReceipt](t, f.expect(t, 201, "POST", "/api/orders/"+id+"/return", f.member, map[string]any{"requestId": returnRequestID(1), "reason": "Damaged goods"}))
	decision := returnAdminInput(2, 1, map[string]any{"decision": "reject", "rejectionReason": "Item damage not verified"})
	for range 2 {
		f.expect(t, 200, "POST", "/api/admin/returns/"+submitted.CaseID+"/decision", f.admin, decision)
	}
	check("return-"+submitted.CaseID+"-2/"+id, "return request was declined")
	var count int
	if err := f.db.QueryRowContext(ctx, "SELECT count(*) FROM email_notifications WHERE event_key LIKE $1", "%/"+id).Scan(&count); err != nil || count != 5 {
		t.Fatalf("order notifications=%d, want 5: %v", count, err)
	}
}
