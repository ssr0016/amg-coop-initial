package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

var uuidPattern = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type fulfillmentInput struct {
	Status            string `json:"status"`
	ExpectedStatus    string `json:"expectedStatus"`
	TrackingReference string `json:"trackingReference"`
	CashCollected     bool   `json:"cashCollected"`
}

func validFulfillment(input fulfillmentInput) bool {
	switch input.Status {
	case "processing", "cancelled":
		return input.TrackingReference == "" && !input.CashCollected
	case "shipped":
		return input.TrackingReference != "" && utf8.RuneCountInString(input.TrackingReference) <= 120 &&
			!strings.ContainsRune(input.TrackingReference, 0) && !input.CashCollected
	case "completed":
		return input.TrackingReference == "" && input.CashCollected
	default:
		return false
	}
}

func (s *Server) adminFulfillment(w http.ResponseWriter, r *http.Request, _ user.User) {
	var input fulfillmentInput
	if !decode(w, r, &input) {
		return
	}
	input.TrackingReference = strings.TrimSpace(input.TrackingReference)
	if input.ExpectedStatus == "" || !validFulfillment(input) {
		problem(w, 400, "Enter valid fulfillment details.")
		return
	}
	s.fulfill(w, r, input, "")
}

func (s *Server) cancelMemberOrder(w http.ResponseWriter, r *http.Request, account user.User) {
	s.fulfill(w, r, fulfillmentInput{Status: "cancelled", ExpectedStatus: "confirmed"}, account.ID)
}

func allowedTransition(current, next string) bool {
	switch current {
	case "confirmed":
		return next == "processing" || next == "cancelled"
	case "processing":
		return next == "shipped" || next == "cancelled"
	case "shipped":
		return next == "completed"
	default:
		return false
	}
}

func (s *Server) fulfill(w http.ResponseWriter, r *http.Request, input fulfillmentInput, memberID string) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		problem(w, 404, "Order not found.")
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()

	var owner, current, tracking string
	err = tx.QueryRowContext(ctx, `
SELECT account_id, status, COALESCE(tracking_reference, '') FROM orders WHERE id=$1 FOR UPDATE`, id).
		Scan(&owner, &current, &tracking)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && memberID != "" && owner != memberID:
		problem(w, 404, "Order not found.")
		return
	case err != nil:
		internal(w, err)
		return
	case current == input.Status && (current != "shipped" || tracking == input.TrackingReference):
		w.WriteHeader(http.StatusNoContent)
		return
	case current != input.ExpectedStatus || !allowedTransition(current, input.Status):
		problem(w, 409, "This order changed or the requested action is unavailable. Review the latest order.")
		return
	}

	if input.Status == "cancelled" {
		if err := restoreInventory(ctx, tx, id); err != nil {
			internal(w, err)
			return
		}
	}
	_, err = tx.ExecContext(ctx, `
UPDATE orders SET status=$2,
    tracking_reference=COALESCE(NULLIF($3,''), tracking_reference),
    cash_collected_at=CASE WHEN $2='completed' THEN now() ELSE cash_collected_at END
WHERE id=$1`, id, input.Status, input.TrackingReference)
	if err == nil {
		switch input.Status {
		case "shipped":
			err = s.queueOrderNotification(ctx, tx, id, "order-shipped", "Your order has been shipped. Check My Orders for tracking details.")
		case "completed":
			err = s.queueOrderNotification(ctx, tx, id, "order-payment-confirmed", "Your cash-on-delivery payment has been recorded. Your receipt is available in My Orders.")
			if err == nil {
				err = s.queueOrderNotification(ctx, tx, id, "order-delivered", "Your order has been delivered.")
			}
		case "cancelled":
			err = s.queueOrderNotification(ctx, tx, id, "order-cancelled", "Your order has been cancelled.")
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func restoreInventory(ctx context.Context, tx *sql.Tx, id string) error {
	// Acquire product locks in the same order as checkout.
	if _, err := tx.ExecContext(ctx, `
SELECT p.id FROM products p JOIN order_items i ON p.id=i.product_id
WHERE i.order_id=$1 ORDER BY p.id FOR UPDATE OF p`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
UPDATE products p SET stock=p.stock+i.quantity FROM order_items i
WHERE i.order_id=$1 AND p.id=i.product_id`, id)
	return err
}
