package rest_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/identity/auth/authimpl"
	identityrest "amg-ecommerce/backend/pkg/identity/protocol/rest"
	"amg-ecommerce/backend/pkg/identity/storage/postgres"
	marketrest "amg-ecommerce/backend/pkg/market/protocol/rest"
	"amg-ecommerce/backend/pkg/market/storage/postgres/migrations"
)

type catalogFixture struct {
	db       *sql.DB
	handler  http.Handler
	admin    string
	member   string
	memberID string
	identity *identityrest.Server
}

type catalogProduct struct {
	ID     string
	Name   string
	Price  float64
	Stock  int
	Active bool
}

func newCatalogFixture(t *testing.T) catalogFixture {
	t.Helper()
	return newMarketFixture(t, 0)
}

func newMarketFixture(t *testing.T, returnWindow time.Duration) catalogFixture {
	t.Helper()
	dsn := os.Getenv("MARKET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MARKET_TEST_DATABASE_URL to an empty disposable PostgreSQL database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := migrations.Run(ctx, db); err != nil {
		t.Fatal(err)
	}
	service, err := authimpl.NewService(postgres.NewStore(db), strings.Repeat("x", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SeedAdmin(ctx, "catalog-admin@example.test", "test-password"); err != nil {
		t.Fatal(err)
	}

	identity := identityrest.NewServer(service, "http://localhost:3000")
	f := catalogFixture{db: db, identity: identity, handler: marketrest.NewServerWithReturnWindow(db, identity, returnWindow)}
	f.admin = f.login(t, "catalog-admin@example.test")
	f.memberID, f.member = f.addApprovedMember(t)
	return f
}

func (f catalogFixture) addApprovedMember(t *testing.T) (string, string) {
	t.Helper()
	ctx := context.Background()
	var memberID string
	if err := f.db.QueryRowContext(ctx, "SELECT gen_random_uuid()::text").Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	email := memberID + "@example.test"
	f.expect(t, 201, "POST", "/api/auth/register", "", map[string]string{
		"email": email, "password": "test-password", "name": "Catalog Member", "memberId": "CAT-" + memberID[:8], "contact": "09123456789",
	})
	var accountID string
	if err := f.db.QueryRowContext(ctx, "SELECT id FROM accounts WHERE email=$1", email).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	f.expect(t, 200, "PATCH", "/api/admin/members/"+accountID, f.admin, map[string]string{"status": "approved"})
	return accountID, f.login(t, email)
}

func (f catalogFixture) login(t *testing.T, email string) string {
	t.Helper()
	return readJSON[auth.Tokens](t, f.expect(t, 200, "POST", "/api/auth/login", "", map[string]string{
		"login": email, "password": "test-password",
	})).AccessToken
}

func (f catalogFixture) send(method, path, token string, payload any) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			panic(err)
		}
		req = httptest.NewRequest(method, path, strings.NewReader(string(body)))
	}
	req.Header.Set("Origin", "http://localhost:3000")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, req)
	return response
}

func (f catalogFixture) expect(t *testing.T, status int, method, path, token string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	response := f.send(method, path, token, payload)
	if response.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Code, status, response.Body)
	}
	return response
}

func productDetails(name, price string) map[string]string {
	return map[string]string{
		"name": name, "price": price, "description": "Cooperative pantry staple.",
		"unit": "1 kg", "image": "/images/rice.webp", "category": "Food Products",
	}
}

func (f catalogFixture) create(t *testing.T) catalogProduct {
	t.Helper()
	return readJSON[catalogProduct](t, f.expect(t, 201, "POST", "/api/admin/products", f.admin, productDetails("QA Rice", "165.50")))
}

func TestCatalogPublishing(t *testing.T) {
	f := newCatalogFixture(t)
	const path = "/api/admin/products"
	p := f.create(t)
	if p.ID == "" || p.Stock != 0 || p.Price != 165.5 || !p.Active {
		t.Fatalf("created product: %+v", p)
	}
	f.expect(t, 401, "GET", path, "", nil)
	f.expect(t, 403, "GET", path, f.member, nil)
	f.expect(t, 200, "GET", path, f.admin, nil)
	f.expect(t, 401, "POST", path, "", productDetails("Denied", "1"))
	f.expect(t, 403, "POST", path, f.member, productDetails("Denied", "1"))
	f.expect(t, 401, "PATCH", path+"/"+p.ID, "", productDetails("Denied", "1"))
	f.expect(t, 403, "PATCH", path+"/"+p.ID, f.member, productDetails("Denied", "1"))

	for _, price := range []string{"0", "-1", "1.001", "1e2", "21474836.48"} {
		f.expect(t, 400, "PATCH", path+"/"+p.ID, f.admin, productDetails("Invalid", price))
	}
	for key, value := range map[string]string{"name": " ", "category": "Other", "image": "//example.test/image"} {
		invalid := productDetails("Invalid", "1")
		invalid[key] = value
		f.expect(t, 400, "PATCH", path+"/"+p.ID, f.admin, invalid)
	}
	public := "/api/products/" + p.ID
	original := readJSON[map[string]any](t, f.expect(t, 200, "GET", public, "", nil))
	if original["name"] != p.Name || original["stock"] != float64(0) || original["active"] != nil {
		t.Fatalf("public product: %+v", original)
	}
	f.expect(t, 200, "PATCH", path+"/"+p.ID, f.admin, productDetails("QA Rice 1 kg", "175.25"))
	detail := readJSON[catalogProduct](t, f.expect(t, 200, "GET", public, "", nil))
	if detail.Name != "QA Rice 1 kg" || detail.Price != 175.25 {
		t.Fatalf("updated product: %+v", detail)
	}
	list := readJSON[[]catalogProduct](t, f.expect(t, 200, "GET", "/api/products", "", nil))
	if list[0].ID != "rice" || !slices.Contains(list, detail) {
		t.Fatalf("public listing did not preserve seeds and contain updated product: %+v", detail)
	}
}
