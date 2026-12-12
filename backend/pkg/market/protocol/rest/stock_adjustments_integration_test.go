package rest_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

type adjustmentResult struct {
	ID             string
	ActorID        string
	ProductID      string
	Delta          int64
	ResultingStock int64
	Reason         string
	CreatedAt      string
}

type adjustmentPage struct {
	Items      []adjustmentResult
	NextBefore *string
}

type cartLine struct {
	Product   catalogProduct
	Quantity  int
	Available bool
}

type cartReview struct {
	Revision   int64  `json:"revision"`
	TotalCents *int64 `json:"totalCents"`
	Items      []cartLine
}

func adjustmentPayload(key, delta int, reason string) map[string]any {
	return map[string]any{
		"requestId": fmt.Sprintf("00000000-0000-4000-8000-%012x", key), "delta": delta, "reason": reason,
	}
}

func (f catalogFixture) stockPath(id string) string {
	return "/api/admin/products/" + id + "/stock-adjustments"
}

func (f catalogFixture) publicProduct(t *testing.T, id string) catalogProduct {
	t.Helper()
	return readJSON[catalogProduct](t, f.expect(t, 200, "GET", "/api/products/"+id, "", nil))
}

func (f catalogFixture) quantity(t *testing.T, productID string, units int) map[string]any {
	t.Helper()
	cart := readJSON[cartReview](t, f.expect(t, 200, "PATCH", "/api/cart/"+productID, f.member, map[string]int{"quantity": units}))
	return map[string]any{"revision": cart.Revision, "totalCents": cart.TotalCents, "address": "Test address"}
}

func TestStockAdjustments(t *testing.T) {
	f := newCatalogFixture(t)
	p := f.create(t)
	path := f.stockPath(p.ID)
	for token, status := range map[string]int{"": 401, f.member: 403} {
		f.expect(t, status, "GET", path, token, nil)
		f.expect(t, status, "POST", path, token, adjustmentPayload(1, 5, "Denied"))
	}
	f.expect(t, 400, "GET", path+"?before=0", f.admin, nil)
	f.expect(t, 400, "GET", path+"?before=3&before=4", f.admin, nil)
	f.expect(t, 404, "GET", f.stockPath("missing"), f.admin, nil)
	f.expect(t, 404, "POST", f.stockPath("missing"), f.admin, adjustmentPayload(1, 5, "Missing"))
	f.expect(t, 400, "POST", path, f.admin, adjustmentPayload(1, 0, "Zero"))
	f.expect(t, 400, "POST", path, f.admin, adjustmentPayload(1, 4, " "))
	f.expect(t, 400, "POST", path, f.admin, map[string]any{"requestId": "00000000-0000-4000-8000-000000000001", "delta": 1.5, "reason": "Fraction"})
	initial := readJSON[adjustmentPage](t, f.expect(t, 200, "GET", path, f.admin, nil))
	if initial.Items == nil || len(initial.Items) != 0 {
		t.Fatalf("initial history: %+v", initial)
	}

	first := adjustmentPayload(1, 10, " Delivery received ")
	got := readJSON[adjustmentResult](t, f.expect(t, 201, "POST", path, f.admin, first))
	if got.ResultingStock != 10 || got.Delta != 10 || got.Reason != "Delivery received" ||
		got.ActorID == "" || got.ProductID != p.ID || got.ID == "" || got.CreatedAt == "" {
		t.Fatalf("adjustment: %+v", got)
	}

	f.expect(t, 201, "POST", path, f.admin, adjustmentPayload(2, 5, "Second delivery"))
	f.expect(t, 201, "POST", path, f.admin, adjustmentPayload(3, -3, "Damage"))
	replay := readJSON[adjustmentResult](t, f.expect(t, 200, "POST", path, f.admin, adjustmentPayload(1, 10, "Delivery received")))
	if replay != got {
		t.Fatalf("replay = %+v, want %+v", replay, got)
	}
	f.expect(t, 409, "POST", path, f.admin, adjustmentPayload(1, 10, "Different reason"))
	f.expect(t, 409, "POST", path, f.admin, adjustmentPayload(4, -13, "Exceeds stock"))
	if stock := f.publicProduct(t, p.ID).Stock; stock != 12 {
		t.Fatalf("stock = %d, want 12", stock)
	}
	history := readJSON[adjustmentPage](t, f.expect(t, 200, "GET", path, f.admin, nil))
	if len(history.Items) != 3 || history.Items[0].ResultingStock != 12 || history.Items[1].ResultingStock != 15 {
		t.Fatalf("history = %+v", history)
	}

	t.Run("same request and concurrent removals", func(t *testing.T) {
		retry := adjustmentPayload(5, 1, "Retried")
		statuses := make(chan int, 2)
		for range 2 {
			go func() { statuses <- f.send("POST", path, f.admin, retry).Code }()
		}
		a, b := <-statuses, <-statuses
		if min(a, b) != 200 || max(a, b) != 201 {
			t.Fatalf("retries: %d and %d, want 200 and 201", a, b)
		}
		for _, key := range []int{6, 7} {
			go func() { statuses <- f.send("POST", path, f.admin, adjustmentPayload(key, -10, "Removal")).Code }()
		}
		a, b = <-statuses, <-statuses
		if min(a, b) != 201 || max(a, b) != 409 {
			t.Fatalf("removals: %d and %d, want 201 and 409", a, b)
		}
		if stock := f.publicProduct(t, p.ID).Stock; stock != 3 {
			t.Fatalf("stock = %d, want 3", stock)
		}
	})

	t.Run("history cursor", func(t *testing.T) {
		for key := 100; key < 147; key++ {
			f.expect(t, 201, "POST", path, f.admin, adjustmentPayload(key, 1, "Delivery"))
		}
		head := readJSON[adjustmentPage](t, f.expect(t, 200, "GET", path, f.admin, nil))
		if len(head.Items) != 50 || head.NextBefore == nil || *head.NextBefore != head.Items[49].ID {
			t.Fatalf("first page has %d entries and cursor %v", len(head.Items), head.NextBefore)
		}
		tail := readJSON[adjustmentPage](t, f.expect(t, 200, "GET", path+"?before="+*head.NextBefore, f.admin, nil))
		if len(tail.Items) != 2 || tail.NextBefore != nil || tail.Items[1] != got {
			t.Fatalf("second page: %+v", tail)
		}
	})
}

func TestStockWithCOD(t *testing.T) {
	f := newCatalogFixture(t)
	p := f.create(t)
	path := f.stockPath(p.ID)
	f.expect(t, 201, "POST", path, f.admin, adjustmentPayload(1, 10, "Delivery"))
	review := f.quantity(t, p.ID, 6)

	ordered := make(chan int, 1)
	adjusted := make(chan int, 1)
	go func() { ordered <- f.send("POST", "/api/checkout", f.member, review).Code }()
	go func() { adjusted <- f.send("POST", path, f.admin, adjustmentPayload(2, -6, "Damage")).Code }()
	orderStatus, adjustmentStatus := <-ordered, <-adjusted
	if !((orderStatus == 201 && adjustmentStatus == 409) || (orderStatus == 409 && adjustmentStatus == 201)) {
		t.Fatalf("checkout = %d, adjustment = %d", orderStatus, adjustmentStatus)
	}
	if stock := f.publicProduct(t, p.ID).Stock; stock != 4 {
		t.Fatalf("stock = %d, want 4", stock)
	}

	next := f.create(t)
	path = f.stockPath(next.ID)
	f.quantity(t, p.ID, 0)
	f.expect(t, 201, "POST", path, f.admin, adjustmentPayload(1, math.MaxInt32-1, "Capacity fixture"))
	review = f.quantity(t, next.ID, 2)
	order := readJSON[map[string]string](t, f.expect(t, 201, "POST", "/api/checkout", f.member, review))
	cancellation := "/api/orders/" + order["id"] + "/cancel"
	f.expect(t, 409, "POST", path, f.admin, adjustmentPayload(2, 2, "Too much after restoration"))

	go func() { ordered <- f.send("PATCH", cancellation, f.member, nil).Code }()
	go func() {
		adjusted <- f.send("POST", path, f.admin, adjustmentPayload(3, 1, "Room for returned units")).Code
	}()
	if got := <-ordered; got != 204 {
		t.Fatalf("cancellation = %d", got)
	}
	if got := <-adjusted; got != 201 {
		t.Fatalf("adjustment = %d", got)
	}
	f.expect(t, 204, "PATCH", cancellation, f.member, nil)
	if stock := f.publicProduct(t, next.ID).Stock; stock != math.MaxInt32 {
		t.Fatalf("stock = %d", stock)
	}

	t.Run("wide cart total can be corrected", func(t *testing.T) {
		f.expect(t, 200, "PATCH", "/api/admin/products/"+next.ID, f.admin, productDetails("High total", "21474836.47"))
		review := f.quantity(t, next.ID, math.MaxInt32)
		if review["totalCents"].(*int64) != nil {
			t.Fatalf("expected an unrepresentable total: %v", review)
		}
		review["totalCents"] = int64(1)
		response := f.expect(t, 409, "POST", "/api/checkout", f.member, review)
		if !strings.Contains(response.Body.String(), "total is too large") {
			t.Fatal(response.Body.String())
		}
		updated := f.quantity(t, next.ID, 1)
		if cents := updated["totalCents"].(*int64); cents == nil || *cents != math.MaxInt32 {
			t.Fatalf("corrected total: %v", cents)
		}
	})
}

func (f catalogFixture) orderSnapshot(t *testing.T, id string) []struct {
	Name     string
	Price    float64
	Quantity int
} {
	t.Helper()
	orders := readJSON[[]struct {
		ID    string
		Items []struct {
			Name     string
			Price    float64
			Quantity int
		}
	}](t, f.expect(t, 200, "GET", "/api/orders", f.member, nil))
	for _, order := range orders {
		if order.ID == id {
			return order.Items
		}
	}
	t.Fatalf("order %s not found", id)
	return nil
}

func (f catalogFixture) existingCart(t *testing.T) cartReview {
	t.Helper()
	return readJSON[cartReview](t, f.expect(t, 200, "GET", "/api/cart", f.member, nil))
}
