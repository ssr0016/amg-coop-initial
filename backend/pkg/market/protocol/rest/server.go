package rest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"amg-ecommerce/backend/pkg/identity/accesscontrol"
	identityrest "amg-ecommerce/backend/pkg/identity/protocol/rest"
)

const productFields = "id,name,description,price_cents,stock,category,image,unit"

type Server struct {
	db           *sql.DB
	returnWindow time.Duration
	origin       string
}

type product struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	Category    string  `json:"category"`
	Image       string  `json:"image"`
	Unit        string  `json:"unit"`
}

type scanner interface{ Scan(...any) error }

func NewServer(db *sql.DB, identity *identityrest.Server) http.Handler {
	return NewServerWithReturnWindow(db, identity, 0)
}

func NewServerWithReturnWindow(db *sql.DB, identity *identityrest.Server, returnWindow time.Duration) http.Handler {
	server := &Server{db: db, returnWindow: returnWindow, origin: identity.Origin()}
	mux := http.NewServeMux()
	health := func(w http.ResponseWriter, _ *http.Request) {
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		respond(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	identity.Mount(mux)
	mux.HandleFunc("GET /api/products", server.products)
	mux.HandleFunc("GET /api/products/{id}", server.product)
	mux.HandleFunc("GET /api/admin/settings", identity.Require(accesscontrol.ManageOrders, server.operationalSettings))
	mux.HandleFunc("GET /api/admin/products", identity.Require(accesscontrol.ManageCatalog, server.adminProducts))
	mux.HandleFunc("POST /api/admin/products", identity.Require(accesscontrol.ManageCatalog, server.createProduct))
	mux.HandleFunc("PATCH /api/admin/products/{id}", identity.Require(accesscontrol.ManageCatalog, server.editProduct))
	mux.HandleFunc("PUT /api/admin/products/{id}/availability", identity.Require(accesscontrol.ManageCatalog, server.setProductAvailability))
	mux.HandleFunc("POST /api/admin/products/{id}/stock-adjustments", identity.Require(accesscontrol.ManageCatalog, server.adjustStock))
	mux.HandleFunc("GET /api/admin/products/{id}/stock-adjustments", identity.Require(accesscontrol.ManageCatalog, server.stockHistory))
	mux.HandleFunc("GET /api/cart", identity.Require(accesscontrol.Shop, server.getCart))
	mux.HandleFunc("PATCH /api/cart/{id}", identity.Require(accesscontrol.Shop, server.updateCart))
	mux.HandleFunc("POST /api/checkout", identity.Require(accesscontrol.Shop, server.checkout))
	mux.HandleFunc("GET /api/orders", identity.Require(accesscontrol.Shop, server.memberOrders))
	mux.HandleFunc("GET /api/orders/{orderId}/receipt", identity.Require(accesscontrol.Shop, server.memberOrderReceipt))
	mux.HandleFunc("GET /api/admin/orders", identity.Require(accesscontrol.ManageOrders, server.adminOrders))
	mux.HandleFunc("PATCH /api/admin/orders/{id}", identity.Require(accesscontrol.ManageOrders, server.adminFulfillment))
	mux.HandleFunc("PATCH /api/orders/{id}/cancel", identity.Require(accesscontrol.Shop, server.cancelMemberOrder))
	mux.HandleFunc("POST /api/orders/{orderId}/return", identity.Require(accesscontrol.Shop, server.submitReturn))
	mux.HandleFunc("GET /api/admin/returns", identity.Require(accesscontrol.ManageOrders, server.adminReturns))
	mux.HandleFunc("GET /api/admin/returns/{caseId}", identity.Require(accesscontrol.ManageOrders, server.adminReturnDetail))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/decision", identity.Require(accesscontrol.ManageOrders, server.decideReturn))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/payment", identity.Require(accesscontrol.ManageOrders, server.recordReturnPayment))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/payment/correct", identity.Require(accesscontrol.ManageOrders, server.correctReturnPayment))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/payment-evidence/{kind}", identity.Require(accesscontrol.ManageOrders, server.saveReturnPaymentEvidence))
	mux.HandleFunc("GET /api/admin/returns/{caseId}/payment-evidence/{kind}", identity.Require(accesscontrol.ManageOrders, server.staffReturnPaymentEvidence))
	mux.HandleFunc("GET /api/orders/{orderId}/return/payment-evidence", identity.Require(accesscontrol.Shop, server.memberReturnPaymentEvidence))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/reconciliation", identity.Require(accesscontrol.ManageOrders, server.reconcileReturn))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/replacement", identity.Require(accesscontrol.ManageOrders, server.issueReturnReplacement))
	mux.HandleFunc("POST /api/returns/{caseId}/replacement/confirmation", identity.Require(accesscontrol.Shop, server.confirmReturnReplacement))
	mux.HandleFunc("POST /api/admin/returns/{caseId}/refund-offer", identity.Require(accesscontrol.ManageOrders, server.offerReturnRefund))
	mux.HandleFunc("POST /api/returns/{caseId}/refund-offer/acceptance", identity.Require(accesscontrol.Shop, server.acceptReturnRefund))
	for _, route := range []struct {
		path       string
		permission string
	}{
		{"/api/orders/{orderId}/return/messages", accesscontrol.Shop},
		{"/api/admin/returns/{caseId}/messages", accesscontrol.ManageOrders},
	} {
		mux.HandleFunc("GET "+route.path, identity.Require(route.permission, server.returnMessages))
		mux.HandleFunc("POST "+route.path, identity.Require(route.permission, server.postReturnMessage))
		mux.HandleFunc("GET "+route.path+"/{messageId}/photo", identity.Require(route.permission, server.returnMessagePhoto))
	}
	return identity.ProtectOrigin(mux)
}

func readProduct(row scanner) (product, error) {
	var item product
	err := scanProduct(row, &item)
	return item, err
}

func scanProduct(row scanner, item *product, extra ...any) error {
	var cents int
	fields := []any{&item.ID, &item.Name, &item.Description, &cents, &item.Stock, &item.Category, &item.Image, &item.Unit}
	err := row.Scan(append(fields, extra...)...)
	item.Price = float64(cents) / 100
	return err
}

func (s *Server) products(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+productFields+" FROM products WHERE is_active ORDER BY display_order,id")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	products := make([]product, 0)
	for rows.Next() {
		item, err := readProduct(rows)
		if err != nil {
			internal(w, err)
			return
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, products)
}

func (s *Server) product(w http.ResponseWriter, r *http.Request) {
	item, err := readProduct(s.db.QueryRowContext(r.Context(), "SELECT "+productFields+" FROM products WHERE id=$1 AND is_active", r.PathValue("id")))
	if errors.Is(err, sql.ErrNoRows) {
		problem(w, 404, "Product not found.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, item)
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	return decodeWithLimit(w, r, value, 16<<10)
}

func decodeWithLimit(w http.ResponseWriter, r *http.Request, value any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, 400, "Enter valid request details.")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func internal(w http.ResponseWriter, err error) {
	log.Printf("market request failed: %T", err)
	problem(w, 500, "The market is temporarily unavailable.")
}
