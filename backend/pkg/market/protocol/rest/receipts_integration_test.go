package rest_test

import (
	"net/http"
	"testing"
	"time"
)

func TestCODReceiptUsesSavedOrderLines(t *testing.T) {
	f := newCatalogFixture(t)
	collected := time.Now().UTC().Truncate(time.Microsecond)
	orderID := f.returnOrder(t, "completed", &collected, 1234)
	path := "/api/orders/" + orderID + "/receipt"

	response := f.expect(t, http.StatusOK, http.MethodGet, path, f.member, nil)
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("receipt response can be cached: %v", response.Header())
	}
	receipt := readJSON[struct {
		OrderID       string
		Buyer         string
		Seller        string
		PaymentMethod string
		TotalCents    string
		PaidAt        time.Time
		Items         []struct {
			Name      string
			Quantity  int
			UnitCents string
			LineCents string
		}
	}](t, response)
	if receipt.OrderID != orderID || receipt.Seller != "AMG Co-op Market" ||
		receipt.Buyer != "Catalog Member" || receipt.PaymentMethod != "cod" ||
		receipt.TotalCents != "1234" || !receipt.PaidAt.Equal(collected) {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}
	if len(receipt.Items) != 1 {
		t.Fatalf("unexpected item count: %d", len(receipt.Items))
	}
	item := receipt.Items[0]
	if item.Name != "Saved line name" || item.Quantity != 1 || item.UnitCents != "1234" || item.LineCents != "1234" {
		t.Fatalf("receipt differs from stored order line: %+v", item)
	}
	f.expect(t, http.StatusNotFound, http.MethodGet, "/api/orders/invalid/receipt", f.member, nil)
	cancelled := f.returnOrder(t, "cancelled", nil, 1234)
	f.expect(t, http.StatusNotFound, http.MethodGet, "/api/orders/"+cancelled+"/receipt", f.member, nil)
}
