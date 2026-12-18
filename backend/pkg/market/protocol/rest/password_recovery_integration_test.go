package rest_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/notifications"
)

func TestPasswordRecovery(t *testing.T) {
	f := newCatalogFixture(t)
	ctx := context.Background()
	const requestPath = "/api/auth/password-reset/request"
	const confirmPath = "/api/auth/password-reset/confirm"
	var email string
	if err := f.db.QueryRowContext(ctx, "SELECT email FROM accounts WHERE id=$1", f.memberID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	request := map[string]string{"email": email}
	f.expect(t, 503, "POST", requestPath, "", request)
	f.identity.EnableRecovery()
	f.expect(t, 202, "POST", requestPath, "", map[string]string{"email": "unknown@example.test"})
	oldTokens := readJSON[auth.Tokens](t, f.expect(t, 200, "POST", "/api/auth/login", "", map[string]string{"login": email, "password": "test-password"}))
	browser := f.expect(t, 200, "POST", "/api/auth/login", "", map[string]string{"email": email, "password": "test-password"})
	cookies := browser.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing session cookie")
	}
	for range 2 {
		f.expect(t, 202, "POST", requestPath, "", request)
	}
	var key, encrypted string
	var encryptedBody bool
	if err := f.db.QueryRowContext(ctx, `SELECT event_key,body,encrypted_body FROM email_notifications WHERE recipient=$1 AND event_key LIKE 'password-reset/%'`, email).Scan(&key, &encrypted, &encryptedBody); err != nil {
		t.Fatal(err)
	}
	if !encryptedBody || strings.Contains(encrypted, "reset-password") {
		t.Fatal("reset body was not encrypted")
	}
	var count int
	if err := f.db.QueryRowContext(ctx, `SELECT count(*) FROM email_notifications WHERE recipient=$1 AND event_key LIKE 'password-reset/%'`, email).Scan(&count); err != nil || count != 1 {
		t.Fatalf("reset email count=%d, err=%v", count, err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE email_notifications SET next_attempt_at=now()+interval '1 day' WHERE state='pending' AND event_key<>$1`, key); err != nil {
		t.Fatal(err)
	}
	processed, err := notifications.ProcessNext(ctx, f.db, notifications.ProtectedSender{Sender: notifications.LocalInbox{DB: f.db}, Secret: []byte(strings.Repeat("x", 32))})
	if err != nil || !processed {
		t.Fatalf("reset delivery: %v %v", processed, err)
	}
	var body string
	if err := f.db.QueryRowContext(ctx, `SELECT body FROM local_email_inbox WHERE event_key=$1`, key).Scan(&body); err != nil {
		t.Fatal(err)
	}
	_, fragment, found := strings.Cut(body, "#token=")
	if !found {
		t.Fatal("missing reset link")
	}
	token, _, _ := strings.Cut(fragment, "\n")
	if token == "" {
		t.Fatal("missing reset token")
	}
	confirmation := map[string]string{"token": token, "password": "new-test-password"}
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- f.send("POST", confirmPath, "", confirmation).Code }()
	}
	first, second := <-codes, <-codes
	if !((first == 204 && second == 400) || (first == 400 && second == 204)) {
		t.Fatalf("concurrent reset statuses %d, %d", first, second)
	}
	f.expect(t, 400, "POST", confirmPath, "", confirmation)
	f.expect(t, 401, "GET", "/api/auth/me", oldTokens.AccessToken, nil)
	f.expect(t, 401, "POST", "/api/auth/refresh", "", map[string]string{"refresh_token": oldTokens.RefreshToken})
	req := httptest.NewRequest("GET", "/api/auth/me", nil)
	req.AddCookie(cookies[0])
	result := httptest.NewRecorder()
	f.handler.ServeHTTP(result, req)
	if result.Code != 401 {
		t.Fatalf("old browser session status=%d", result.Code)
	}
	f.expect(t, 401, "POST", "/api/auth/login", "", map[string]string{"login": email, "password": "test-password"})
	f.expect(t, 200, "POST", "/api/auth/login", "", map[string]string{"login": email, "password": "new-test-password"})
	f.expect(t, 202, "POST", requestPath, "", request)
	var newKey string
	if err := f.db.QueryRowContext(ctx, `SELECT event_key FROM email_notifications WHERE recipient=$1 AND event_key LIKE 'password-reset/%' AND state='pending'`, email).Scan(&newKey); err != nil {
		t.Fatal(err)
	}
	processed, err = notifications.ProcessNext(ctx, f.db, notifications.ProtectedSender{Sender: notifications.LocalInbox{DB: f.db}, Secret: []byte(strings.Repeat("x", 32))})
	if err != nil || !processed {
		t.Fatalf("second reset delivery: %v %v", processed, err)
	}
	if err := f.db.QueryRowContext(ctx, `SELECT body FROM local_email_inbox WHERE event_key=$1`, newKey).Scan(&body); err != nil {
		t.Fatal(err)
	}
	_, fragment, found = strings.Cut(body, "#token=")
	if !found {
		t.Fatal("missing second reset link")
	}
	token, _, _ = strings.Cut(fragment, "\n")
	if _, err := f.db.ExecContext(ctx, `UPDATE password_reset_requests SET expires_at=now()-interval '1 minute' WHERE account_id=$1`, f.memberID); err != nil {
		t.Fatal(err)
	}
	f.expect(t, 400, "POST", confirmPath, "", map[string]string{"token": token, "password": "another-password"})
}
