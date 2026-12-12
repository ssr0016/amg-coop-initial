package rest_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/identity/auth/authimpl"
	identityrest "amg-ecommerce/backend/pkg/identity/protocol/rest"
	"amg-ecommerce/backend/pkg/identity/storage/postgres"
	"amg-ecommerce/backend/pkg/identity/user"
	marketrest "amg-ecommerce/backend/pkg/market/protocol/rest"
	"amg-ecommerce/backend/pkg/market/storage/postgres/migrations"
)

func TestAuthenticationAndRoles(t *testing.T) {
	dsn := os.Getenv("MARKET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MARKET_TEST_DATABASE_URL to an empty disposable PostgreSQL database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := migrations.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	service, err := authimpl.NewService(postgres.NewStore(db), strings.Repeat("x", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SeedAdmin(ctx, "admin@example.test", "test-password"); err != nil {
		t.Fatal(err)
	}

	const origin = "http://localhost:3000"
	handler := marketrest.NewServer(db, identityrest.NewServer(service, origin))
	send := func(method, path, body, bearer, requestOrigin string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, result.Code, want, result.Body)
		}
		return result
	}

	login := func(identifier string) auth.Tokens {
		t.Helper()
		result := send("POST", "/api/auth/login", `{"login":"`+identifier+`","password":"test-password"}`, "", "", nil, 200)
		return readJSON[auth.Tokens](t, result)
	}
	refresh := func(token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return send("POST", "/api/auth/refresh", `{"refresh_token":"`+token+`"}`, "", "", nil, status)
	}
	admin := login("admin@example.test")
	adminMe := readJSON[auth.Principal](t, send("GET", "/api/auth/me", "", admin.AccessToken, "", nil, 200))
	if adminMe.Role != "SUPER_ADMIN" {
		t.Fatalf("unexpected admin principal %+v", adminMe)
	}

	application := `{"name":"Test Applicant","email":"applicant@example.test","password":"test-password","memberId":"TEST-01","contact":"09123456789"}`
	send("POST", "/api/auth/register", application, "", "", nil, 403)
	send("POST", "/api/auth/register", application, "", origin, nil, 201)
	send("POST", "/api/auth/login", `{"login":"applicant@example.test","password":"test-password"}`, "", "", nil, 403)
	users := readJSON[[]user.User](t, send("GET", "/api/admin/members", "", admin.AccessToken, "", nil, 200))
	if len(users) != 1 || users[0].Status != user.Pending {
		t.Fatalf("expected one pending applicant, got %+v", users)
	}
	send("PUT", "/api/users/"+users[0].ID+"/role", `{"role":"SUPER_ADMIN"}`, admin.AccessToken, "", nil, 409)
	send("PATCH", "/api/admin/members/"+users[0].ID, `{"status":"approved"}`, admin.AccessToken, "", nil, 200)
	browser := send("POST", "/api/auth/login", `{"email":"applicant@example.test","password":"test-password"}`, "", origin, nil, 200)
	cookies := browser.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("expected HttpOnly browser cookie")
	}
	applicant := readJSON[user.User](t, send("GET", "/api/auth/me", "", "", "", cookies[0], 200))
	if applicant.ID != users[0].ID || applicant.Role != "member" {
		t.Fatalf("unexpected cookie profile %+v", applicant)
	}
	send("GET", "/api/cart", "", "invalid", "", cookies[0], 401)
	for _, headers := range [][]string{{""}, {"Bearer " + admin.AccessToken, "Bearer invalid"}} {
		req := httptest.NewRequest("GET", "/api/cart", nil)
		req.AddCookie(cookies[0])
		for _, value := range headers {
			req.Header.Add("Authorization", value)
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		if result.Code != http.StatusUnauthorized {
			t.Errorf("blank or duplicate Authorization headers returned %d, want 401", result.Code)
		}
	}
	send("PATCH", "/api/cart/rice", `{"quantity":1}`, "", "", cookies[0], 403)
	send("PATCH", "/api/cart/rice", `{"quantity":1}`, "", origin, cookies[0], 200)
	send("GET", "/api/admin/orders", "", "", "", cookies[0], 403)

	registration := `{"username":"new-member","email":"member@example.test","password":"test-password"}`
	send("POST", "/api/auth/register", registration, "", origin, cookies[0], 401)
	send("POST", "/api/auth/register", registration, admin.AccessToken, "", nil, 201)
	member := login("NEW-MEMBER")
	memberMe := readJSON[auth.Principal](t, send("GET", "/api/auth/me", "", member.AccessToken, "", nil, 200))
	if memberMe.Role != "MEMBER" {
		t.Fatalf("unexpected member principal %+v", memberMe)
	}
	send("GET", "/api/cart", "", member.AccessToken, "", nil, 200)
	send("GET", "/api/admin/members", "", member.AccessToken, "", nil, 403)
	send("PATCH", "/api/admin/members/"+applicant.ID, `{"status":"rejected"}`, member.AccessToken, "", nil, 403)
	send("GET", "/api/admin/orders", "", member.AccessToken, "", nil, 403)
	send("PATCH", "/api/admin/orders/"+applicant.ID, `{"status":"processing","expectedStatus":"confirmed"}`, member.AccessToken, "", nil, 403)
	send("PUT", "/api/users/"+memberMe.UserID+"/role", `{"role":"SUPER_ADMIN"}`, member.AccessToken, "", nil, 403)

	rotated := readJSON[auth.Tokens](t, refresh(member.RefreshToken, 200))
	if rotated.RefreshToken == member.RefreshToken {
		t.Fatal("refresh returned the original refresh token")
	}
	send("GET", "/api/auth/me", "", rotated.AccessToken, "", nil, 200)
	refresh(member.RefreshToken, 401)
	refresh(rotated.RefreshToken, 401)
	send("GET", "/api/auth/me", "", rotated.AccessToken, "", nil, 401)

	applicantTokens := login("applicant@example.test")
	otherFamily := login("applicant@example.test")
	otherBrowser := send("POST", "/api/auth/login", `{"email":"applicant@example.test","password":"test-password"}`, "", origin, nil, 200)
	otherCookies := otherBrowser.Result().Cookies()
	if len(otherCookies) != 1 {
		t.Fatal("expected a second browser session cookie")
	}
	send("PUT", "/api/users/"+applicant.ID+"/role", `{"role":"MEMBER"}`, admin.AccessToken, "", nil, 204)
	send("GET", "/api/auth/me", "", "", "", cookies[0], 200)
	send("GET", "/api/auth/me", "", applicantTokens.AccessToken, "", nil, 200)
	send("PUT", "/api/users/"+applicant.ID+"/role", `{"role":"SUPER_ADMIN"}`, admin.AccessToken, "", nil, 204)
	send("GET", "/api/auth/me", "", "", "", cookies[0], 401)
	send("GET", "/api/auth/me", "", "", "", otherCookies[0], 401)
	send("GET", "/api/auth/me", "", applicantTokens.AccessToken, "", nil, 401)
	send("GET", "/api/auth/me", "", otherFamily.AccessToken, "", nil, 401)
	refresh(applicantTokens.RefreshToken, 401)
	refresh(otherFamily.RefreshToken, 401)
	promoted := login("applicant@example.test")
	send("GET", "/api/admin/orders", "", promoted.AccessToken, "", nil, 200)
	send("GET", "/api/cart", "", promoted.AccessToken, "", nil, 403)
	send("PUT", "/api/users/"+adminMe.UserID+"/role", `{"role":"MEMBER"}`, promoted.AccessToken, "", nil, 409)
	send("PUT", "/api/users/"+applicant.ID+"/role", `{"role":"MEMBER"}`, admin.AccessToken, "", nil, 204)
	send("GET", "/api/admin/orders", "", promoted.AccessToken, "", nil, 401)

	send("POST", "/api/auth/logout", `{"refresh_token":"`+admin.RefreshToken+`"}`, "", "", nil, 204)
	send("GET", "/api/admin/orders", "", admin.AccessToken, "", nil, 401)
	refresh(admin.RefreshToken, 401)
}

func readJSON[T any](t *testing.T, result *httptest.ResponseRecorder) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(result.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}
