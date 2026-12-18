package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type checkoutInput struct {
	Revision   *int64 `json:"revision"`
	TotalCents int64  `json:"totalCents"`
	Address    string `json:"address"`
}

type order struct {
	ID                string          `json:"id"`
	UserID            string          `json:"userId"`
	Address           string          `json:"address"`
	Total             float64         `json:"total"`
	PaymentMethod     string          `json:"paymentMethod"`
	Status            string          `json:"status"`
	TrackingReference *string         `json:"trackingReference,omitempty"`
	CashCollectedAt   *time.Time      `json:"cashCollectedAt,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	CanRequestReturn  *bool           `json:"canRequestReturn,omitempty"`
	ReturnDeadline    *time.Time      `json:"returnDeadline,omitempty"`
	ReturnCase        json.RawMessage `json:"returnCase,omitempty"`
	Items             json.RawMessage `json:"items"`
}

func (s *Server) checkout(w http.ResponseWriter, r *http.Request, account user.User) {
	var input checkoutInput
	if !decode(w, r, &input) {
		return
	}
	input.Address = strings.TrimSpace(input.Address)
	if input.Revision == nil || *input.Revision < 0 || input.TotalCents <= 0 ||
		input.Address == "" || utf8.RuneCountInString(input.Address) > 500 || strings.ContainsRune(input.Address, 0) {
		problem(w, 400, "Enter a delivery address and review your cart before checkout.")
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	revision, err := lockCart(ctx, tx, account.ID)
	if err != nil {
		internal(w, err)
		return
	}

	var id, address string
	var previousTotal int64
	err = tx.QueryRowContext(ctx, `
SELECT id, address, total_cents FROM orders WHERE account_id=$1 AND cart_revision=$2`, account.ID, *input.Revision).
		Scan(&id, &address, &previousTotal)
	switch {
	case err == nil:
		if address != input.Address || previousTotal != input.TotalCents {
			problem(w, 409, "This cart has already been checked out. Review your orders.")
			return
		}
		respond(w, 200, map[string]string{"id": id})
		return
	case !errors.Is(err, sql.ErrNoRows):
		internal(w, err)
		return
	case revision != *input.Revision:
		problem(w, 409, "Your cart changed. Review it before placing an order.")
		return
	}

	products, err := lockCheckoutProducts(ctx, tx, account.ID)
	if err != nil {
		internal(w, err)
		return
	}
	switch {
	case products.total == 0:
		problem(w, 409, "Your cart is empty.")
		return
	case !products.available:
		problem(w, 409, "A product is no longer available. Remove it from your cart.")
		return
	case !products.enoughStock:
		problem(w, 409, "Stock changed. Update unavailable items in your cart.")
		return
	case products.total > maxCartTotalCents:
		problem(w, 409, "Your cart total is too large. Reduce quantities before checkout.")
		return
	case products.total != input.TotalCents:
		problem(w, 409, "Prices changed. Review the new total before placing an order.")
		return
	}

	id, err = placeOrder(ctx, tx, account.ID, revision, input.Address, products.total)
	if err == nil {
		err = s.queueOrderNotification(ctx, tx, id, "order-confirmed", "Thank you for your order! AMG received your order.")
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 201, map[string]string{"id": id})
}

type checkoutProducts struct {
	total       int64
	enoughStock bool
	available   bool
}

func lockCheckoutProducts(ctx context.Context, tx *sql.Tx, accountID string) (checkoutProducts, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT i.quantity, p.price_cents, p.stock, p.is_active
FROM cart_items i JOIN products p ON p.id=i.product_id
WHERE i.account_id=$1 ORDER BY p.id FOR UPDATE OF p`, accountID)
	if err != nil {
		return checkoutProducts{}, err
	}
	defer rows.Close()
	result := checkoutProducts{enoughStock: true, available: true}
	for rows.Next() {
		var quantity, price, stock int64
		var active bool
		if err := rows.Scan(&quantity, &price, &stock, &active); err != nil {
			return checkoutProducts{}, err
		}
		result.enoughStock = result.enoughStock && quantity <= stock
		result.available = result.available && active
		// Two positive INTEGER values fit in an int64 product. Cap the running sum.
		result.total = min(maxCartTotalCents+1, result.total+quantity*price)
	}
	return result, rows.Err()
}

func placeOrder(ctx context.Context, tx *sql.Tx, accountID string, revision int64, address string, total int64) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `
INSERT INTO orders (account_id, cart_revision, address, total_cents, payment_method, status)
VALUES ($1,$2,$3,$4,'cod','confirmed') RETURNING id`, accountID, revision, address, total).Scan(&id)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO order_items (order_id, product_id, name, price_cents, quantity)
SELECT $1, p.id, p.name, p.price_cents, i.quantity
FROM cart_items i JOIN products p ON p.id=i.product_id WHERE i.account_id=$2`, id, accountID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE products p SET stock=p.stock-i.quantity FROM cart_items i
WHERE i.account_id=$1 AND p.id=i.product_id`, accountID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM cart_items WHERE account_id=$1", accountID); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, "UPDATE carts SET revision=revision+1 WHERE account_id=$1", accountID)
	return id, err
}

const orderListQuery = `
SELECT o.id, o.account_id, o.address, o.total_cents, o.payment_method, o.status, o.tracking_reference, o.cash_collected_at, o.created_at,
       (SELECT jsonb_agg(jsonb_build_object(
           'productId', i.product_id, 'name', i.name, 'price', i.price_cents::numeric / 100,
           'quantity', i.quantity
       ) ORDER BY i.product_id) FROM order_items i WHERE i.order_id=o.id)
`

func (s *Server) memberOrders(w http.ResponseWriter, r *http.Request, account user.User) {
	s.listOrders(w, r, orderListQuery+`,
CASE WHEN c.id IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
    'id',c.id,'reason',c.reason,'details',NULLIF(c.details,''),'submittedAt',c.submitted_at,'version',c.version,
    'status',CASE WHEN c.status IN ('awaiting_reconciliation','reconciled') THEN 'paid' ELSE c.status END,
    'rejectionReason',c.rejection_reason,'approvedAmountCents',f.approved_amount_cents::text,
    'items',`+returnItemsView+`, 'approvalReason',`+returnApprovalReasonView+`,
    'preferredResolution',c.preferred_resolution,'replacement',`+returnReplacementView+`,
    'offeredAmountCents',`+returnRefundOfferView+`,
    'hasSharedPaymentEvidence',CASE WHEN evidence.shared_type IS NOT NULL THEN true END
)) END
FROM orders o LEFT JOIN return_cases c ON c.order_id=o.id LEFT JOIN return_refunds f ON f.case_id=c.id
LEFT JOIN return_payment_evidence evidence ON evidence.case_id=c.id
WHERE o.account_id=$1 ORDER BY o.created_at DESC,o.id DESC`, true, account.ID)
}

func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request, _ user.User) {
	s.listOrders(w, r, orderListQuery+" FROM orders o ORDER BY o.created_at DESC, o.id DESC", false)
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request, query string, memberView bool, args ...any) {
	rows, err := s.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	orders := make([]order, 0)
	now := time.Now()
	for rows.Next() {
		var item order
		var cents int64
		var returnCase []byte
		fields := []any{&item.ID, &item.UserID, &item.Address, &cents, &item.PaymentMethod, &item.Status, &item.TrackingReference, &item.CashCollectedAt, &item.CreatedAt, &item.Items}
		if memberView {
			fields = append(fields, &returnCase)
		}
		err := rows.Scan(fields...)
		if err != nil {
			internal(w, err)
			return
		}
		if memberView {
			item.ReturnCase = returnCase
			item.ReturnDeadline = returnDeadline(item.Status, item.PaymentMethod, item.CashCollectedAt, s.returnWindow)
			eligible := len(item.ReturnCase) == 0 && beforeReturnDeadline(now, item.CashCollectedAt, item.ReturnDeadline)
			item.CanRequestReturn = &eligible
		}
		item.Total = float64(cents) / 100
		orders = append(orders, item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, orders)
}
