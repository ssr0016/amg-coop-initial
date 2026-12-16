package rest

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"amg-ecommerce/backend/pkg/identity/user"
)

func (s *Server) offerReturnRefund(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input returnActionInput
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	s.applyReturnAction(w, r, actor, input, input, returnAction{
		name: "offer_refund", current: awaitingReplacement, next: refundOffered,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, order lockedReturnOrder) (any, error) {
			// Lock products in the same order as issuance so the offer uses current stock.
			var amount string
			var short bool
			err := tx.QueryRowContext(ctx, `
WITH replacement_stock AS (
    SELECT p.stock,ri.approved_quantity,i.price_cents
    FROM return_case_items ri JOIN products p ON p.id=ri.product_id
    JOIN order_items i ON i.order_id=ri.order_id AND i.product_id=ri.product_id
    WHERE ri.case_id=$1 AND ri.approved_quantity>0 ORDER BY p.id FOR UPDATE OF p
)
SELECT COALESCE(sum(price_cents::bigint*approved_quantity),0)::text,
       COALESCE(bool_or(stock<approved_quantity),false)
FROM replacement_stock`, receipt.CaseID).Scan(&amount, &short)
			if err != nil {
				return nil, err
			}
			if !short {
				return nil, returnConflict("Replacement stock is available. Issue the approved replacement.")
			}
			if cents, valid := returnAmount(amount); !valid || cents > order.Amount {
				return nil, returnConflict("The approved items do not have a valid refund amount.")
			}
			return map[string]string{"amountCents": amount}, nil
		},
	})
}

func (s *Server) acceptReturnRefund(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input returnActionInput
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	s.applyReturnAction(w, r, actor, input, input, returnAction{
		name: "accept_refund_offer", current: refundOffered, next: awaitingPayment, memberOnly: true,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			var amount string
			err := tx.QueryRowContext(ctx, `
INSERT INTO return_refunds (case_id,approved_amount_cents)
SELECT case_id,(evidence->>'amountCents')::bigint FROM return_events WHERE case_id=$1 AND version=$2 AND action='offer_refund'
RETURNING approved_amount_cents::text`, receipt.CaseID, input.ExpectedVersion).Scan(&amount)
			return map[string]string{"amountCents": amount}, err
		},
	})
}

const returnRefundOfferView = `(SELECT e.evidence->>'amountCents' FROM return_events e
WHERE c.status='refund_offered' AND e.case_id=c.id AND e.version=c.version AND e.action='offer_refund')`
