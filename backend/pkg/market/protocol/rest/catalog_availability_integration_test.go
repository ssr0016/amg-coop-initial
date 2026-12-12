package rest_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCatalogAvailability(t *testing.T) {
	f := newCatalogFixture(t)
	p := f.create(t)
	path := "/api/admin/products/" + p.ID + "/availability"
	cartPath := "/api/cart/" + p.ID
	off := map[string]bool{"active": false}
	on := map[string]bool{"active": true}

	f.expect(t, 401, "PUT", path, "", off)
	f.expect(t, 403, "PUT", path, f.member, off)
	f.expect(t, 400, "PUT", path, f.admin, map[string]bool{})
	f.expect(t, 404, "PUT", "/api/admin/products/missing/availability", f.admin, off)
	f.expect(t, 201, "POST", f.stockPath(p.ID), f.admin, adjustmentPayload(1, 4, "Delivery"))
	purchase := f.quantity(t, p.ID, 1)
	order := readJSON[map[string]string](t, f.expect(t, 201, "POST", "/api/checkout", f.member, purchase))
	f.quantity(t, "coffee", 1)
	review := f.quantity(t, p.ID, 1)

	for range 2 {
		stopped := readJSON[catalogProduct](t, f.expect(t, 200, "PUT", path, f.admin, off))
		if stopped.ID != p.ID || stopped.Active || stopped.Stock != 3 {
			t.Fatalf("discontinued product: %+v", stopped)
		}
	}
	f.expect(t, 404, "GET", "/api/products/"+p.ID, "", nil)
	list := readJSON[[]catalogProduct](t, f.expect(t, 200, "GET", "/api/products", "", nil))
	if slices.ContainsFunc(list, func(item catalogProduct) bool { return item.ID == p.ID }) {
		t.Fatal("discontinued product listed")
	}
	adminList := readJSON[[]catalogProduct](t, f.expect(t, 200, "GET", "/api/admin/products", f.admin, nil))
	if !slices.ContainsFunc(adminList, func(item catalogProduct) bool { return item.ID == p.ID && !item.Active }) {
		t.Fatal("discontinued product missing from admin list")
	}
	f.expect(t, 409, "PATCH", cartPath, f.member, map[string]bool{"add": true})
	f.expect(t, 409, "PATCH", cartPath, f.member, map[string]int{"quantity": 2})
	f.expect(t, 409, "POST", "/api/checkout", f.member, review)
	beforeCleanup := f.existingCart(t)
	if len(beforeCleanup.Items) != 2 || beforeCleanup.Revision != review["revision"] ||
		!slices.ContainsFunc(beforeCleanup.Items, func(line cartLine) bool { return line.Product.ID == p.ID && !line.Available }) {
		t.Fatalf("saved cart: %+v", beforeCleanup)
	}
	f.quantity(t, p.ID, 0)
	afterCleanup := f.existingCart(t)
	if len(afterCleanup.Items) != 1 || afterCleanup.Items[0].Product.ID != "coffee" {
		t.Fatalf("cart cleanup: %+v", afterCleanup)
	}

	replay := readJSON[map[string]string](t, f.expect(t, 200, "POST", "/api/checkout", f.member, purchase))
	if replay["id"] != order["id"] {
		t.Fatalf("checkout replay = %v, original = %v", replay, order)
	}
	for range 2 {
		f.expect(t, 204, "PATCH", "/api/orders/"+order["id"]+"/cancel", f.member, nil)
	}
	f.expect(t, 404, "GET", "/api/products/"+p.ID, "", nil)
	relisted := readJSON[catalogProduct](t, f.expect(t, 200, "PUT", path, f.admin, on))
	if relisted.ID != p.ID || !relisted.Active || relisted.Stock != 4 {
		t.Fatalf("relisted product: %+v", relisted)
	}
	if item := f.publicProduct(t, p.ID); item.Stock != 4 {
		t.Fatalf("restored stock = %d", item.Stock)
	}
	if items := f.orderSnapshot(t, order["id"]); len(items) != 1 || items[0].Name != p.Name || items[0].Price != p.Price {
		t.Fatalf("order snapshots: %+v", items)
	}
	history := readJSON[adjustmentPage](t, f.expect(t, 200, "GET", f.stockPath(p.ID), f.admin, nil))
	if len(history.Items) != 1 || history.Items[0].Reason != "Delivery" {
		t.Fatalf("history: %+v", history)
	}
}

func (f catalogFixture) waitForProductLock(t *testing.T, query string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := f.db.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
  AND pid<>pg_backend_pid() AND wait_event_type='Lock' AND query LIKE $1
)`, "%"+query+"%").Scan(&waiting)
		if err != nil {
			t.Fatalf("wait for query %q: %v", query, err)
		}
		if waiting {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("query %q did not wait for a product lock", query)
		case <-ticker.C:
		}
	}
}

func TestCatalogEditRacesCheckout(t *testing.T) {
	f := newCatalogFixture(t)
	for _, update := range []string{"price", "availability"} {
		for _, editFirst := range []bool{false, true} {
			name := "checkout first"
			if editFirst {
				name = "edit first"
			}
			t.Run(update+"/"+name, func(t *testing.T) {
				p := f.create(t)
				f.expect(t, 201, "POST", f.stockPath(p.ID), f.admin, adjustmentPayload(1, 4, "Delivery"))
				review := f.quantity(t, p.ID, 1)
				tx, err := f.db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				if _, err := tx.Exec("SELECT id FROM products WHERE id=$1 FOR UPDATE", p.ID); err != nil {
					t.Fatal(err)
				}

				checkoutDone := make(chan *httptest.ResponseRecorder, 1)
				editDone := make(chan *httptest.ResponseRecorder, 1)
				startCheckout := func() {
					go func() { checkoutDone <- f.send("POST", "/api/checkout", f.member, review) }()
					f.waitForProductLock(t, "ORDER BY p.id FOR UPDATE OF p")
				}
				startEdit := func() {
					path := "/api/admin/products/" + p.ID
					switch update {
					case "price":
						go func() { editDone <- f.send("PATCH", path, f.admin, productDetails("Renamed rice", "175.25")) }()
						f.waitForProductLock(t, "UPDATE products SET name=")
					case "availability":
						go func() { editDone <- f.send("PUT", path+"/availability", f.admin, map[string]bool{"active": false}) }()
						f.waitForProductLock(t, "UPDATE products SET is_active=")
					}
				}
				if editFirst {
					startEdit()
					startCheckout()
				} else {
					startCheckout()
					startEdit()
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				if response := <-editDone; response.Code != 200 {
					t.Fatalf("edit: %d %s", response.Code, response.Body)
				}
				response := <-checkoutDone
				if editFirst {
					message := "Prices changed"
					if update == "availability" {
						message = "no longer available"
					}
					if response.Code != 409 || !strings.Contains(response.Body.String(), message) {
						t.Fatalf("checkout: %d %s", response.Code, response.Body)
					}
					if cart := f.existingCart(t); len(cart.Items) != 1 || cart.Items[0].Product.ID != p.ID {
						t.Fatalf("rejected checkout changed cart: %+v", cart)
					}
					f.quantity(t, p.ID, 0)
					return
				}
				if response.Code != 201 {
					t.Fatalf("checkout: %d %s", response.Code, response.Body)
				}
				id := readJSON[map[string]string](t, response)["id"]
				items := f.orderSnapshot(t, id)
				if len(items) != 1 || items[0].Name != p.Name || items[0].Price != p.Price || items[0].Quantity != 1 {
					t.Fatalf("checkout snapshot: %+v", items)
				}
			})
		}
	}
}
