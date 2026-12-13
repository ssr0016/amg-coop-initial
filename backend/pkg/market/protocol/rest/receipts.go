package rest

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"amg-ecommerce/backend/pkg/identity/user"
)

func (s *Server) memberOrderReceipt(w http.ResponseWriter, r *http.Request, account user.User) {
	id := r.PathValue("orderId")
	if !uuidPattern.MatchString(id) {
		problem(w, http.StatusNotFound, "Receipt not found.")
		return
	}
	var receipt struct {
		OrderID    string          `json:"orderId"`
		Seller     string          `json:"seller"`
		Buyer      string          `json:"buyer"`
		OrderedAt  time.Time       `json:"orderedAt"`
		PaidAt     time.Time       `json:"paidAt"`
		Method     string          `json:"paymentMethod"`
		TotalCents string          `json:"totalCents"`
		Items      json.RawMessage `json:"items"`
		Refund     json.RawMessage `json:"refund,omitempty"`
	}
	receipt.Seller = "AMG Co-op Market"
	var refund []byte
	err := s.db.QueryRowContext(r.Context(), `
SELECT o.id,a.name,o.created_at,o.cash_collected_at,o.payment_method,o.total_cents::text,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
           'name',i.name,'quantity',i.quantity,'unitCents',i.price_cents::text,
           'lineCents',(i.price_cents::bigint*i.quantity)::text
       ) ORDER BY i.product_id) FROM order_items i WHERE i.order_id=o.id),'[]'::jsonb),
       CASE WHEN f.paid_at IS NOT NULL THEN jsonb_build_object(
           'paidAt',f.paid_at,'amountCents',f.paid_amount_cents::text
       ) END
FROM orders o JOIN accounts a ON a.id=o.account_id
LEFT JOIN return_cases c ON c.order_id=o.id
LEFT JOIN return_refunds f ON f.case_id=c.id
WHERE o.id=$1 AND o.account_id=$2 AND o.payment_method='cod'
      AND o.status='completed' AND o.cash_collected_at IS NOT NULL`, id, account.ID).
		Scan(&receipt.OrderID, &receipt.Buyer, &receipt.OrderedAt, &receipt.PaidAt, &receipt.Method,
			&receipt.TotalCents, &receipt.Items, &refund)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Receipt not found.")
	case err != nil:
		internal(w, err)
	default:
		receipt.Refund = refund
		respond(w, http.StatusOK, receipt)
	}
}
