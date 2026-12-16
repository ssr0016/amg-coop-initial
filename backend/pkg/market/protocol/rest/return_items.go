package rest

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

type returnItemQuantity struct {
	ProductID string `json:"productId"`
	Quantity  int32  `json:"quantity"`
}

// Keep item order stable across retries and reject duplicates before joining order lines.
func normalizeReturnItems(items []returnItemQuantity) bool {
	if items != nil && len(items) == 0 {
		return false
	}
	slices.SortFunc(items, func(a, b returnItemQuantity) int { return cmp.Compare(a.ProductID, b.ProductID) })
	for index, item := range items {
		if item.Quantity <= 0 || item.ProductID == "" || strings.ContainsRune(item.ProductID, 0) ||
			(index > 0 && items[index-1].ProductID == item.ProductID) {
			return false
		}
	}
	return true
}

func saveRequestedReturnItems(ctx context.Context, tx *sql.Tx, receipt returnReceipt, items []returnItemQuantity) error {
	if items == nil {
		return nil
	}
	payload, err := json.Marshal(items)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
INSERT INTO return_case_items (case_id,order_id,product_id,requested_quantity)
SELECT $1,i.order_id,i.product_id,x.quantity
FROM jsonb_to_recordset($3::jsonb) AS x("productId" text,quantity integer)
JOIN order_items i ON i.order_id=$2 AND i.product_id=x."productId"
WHERE x.quantity<=i.quantity`, receipt.CaseID, receipt.OrderID, payload)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != int64(len(items)) {
		return returnConflict("Select items from this order and quantities within the purchased amounts.")
	}
	return err
}

func approveReturnItems(ctx context.Context, tx *sql.Tx, receipt returnReceipt, order lockedReturnOrder, items []returnItemQuantity, reason string) (int64, error) {
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM return_case_items WHERE case_id=$1", receipt.CaseID).Scan(&count); err != nil {
		return 0, err
	}
	if count == 0 && items == nil {
		return order.Amount, nil
	}
	if items == nil || len(items) > count {
		return 0, returnConflict("Select the approved items and quantities from this return request.")
	}
	payload, err := json.Marshal(items)
	if err != nil {
		return 0, err
	}
	var approvedCount int
	var amount string
	var reducedQuantity bool
	err = tx.QueryRowContext(ctx, `
WITH approved AS (
    UPDATE return_case_items c SET approved_quantity=x.quantity
    FROM jsonb_to_recordset($2::jsonb) AS x("productId" text,quantity integer), order_items i
    WHERE c.case_id=$1 AND c.product_id=x."productId" AND x.quantity<=c.requested_quantity
      AND i.order_id=c.order_id AND i.product_id=c.product_id
    RETURNING i.price_cents::bigint*c.approved_quantity AS line_amount, c.approved_quantity<c.requested_quantity AS reduced
)
SELECT count(*),COALESCE(sum(line_amount),0)::text,COALESCE(bool_or(reduced),false) FROM approved`, receipt.CaseID, payload).
		Scan(&approvedCount, &amount, &reducedQuantity)
	if err != nil {
		return 0, err
	}
	cents, valid := returnAmount(amount)
	if approvedCount != len(items) || !valid || cents > order.Amount {
		return 0, returnConflict("Approve only requested quantities within the original amount paid.")
	}
	if (reducedQuantity || approvedCount < count) && reason == "" {
		return 0, returnInvalidInput("Explain to the member why some requested items were not approved.")
	}
	_, err = tx.ExecContext(ctx, "UPDATE return_case_items SET approved_quantity=0 WHERE case_id=$1 AND approved_quantity IS NULL", receipt.CaseID)
	return cents, err
}

// Both member order history and staff case details use the original order line snapshot.
const returnItemsView = `(SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
    'productId',i.product_id,'name',i.name,'unitCents',i.price_cents::text,
    'requestedQuantity',ri.requested_quantity,'approvedQuantity',ri.approved_quantity
)) ORDER BY i.product_id)
FROM return_case_items ri JOIN order_items i ON i.order_id=ri.order_id AND i.product_id=ri.product_id
WHERE ri.case_id=c.id)`

const returnApprovalReasonView = `(SELECT e.evidence->>'approvalReason' FROM return_events e
WHERE e.case_id=c.id AND e.action IN ('approve','approve_replacement') ORDER BY e.version DESC LIMIT 1)`
