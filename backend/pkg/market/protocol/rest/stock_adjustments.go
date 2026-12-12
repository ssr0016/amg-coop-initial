package rest

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"amg-ecommerce/backend/pkg/identity/user"
)

const adjustmentFields = "id::text,product_id,actor_id,delta,resulting_stock,reason,created_at"
const adjustmentPageSize = 50

type stockAdjustment struct {
	ID             string    `json:"id"`
	ProductID      string    `json:"productId"`
	ActorID        string    `json:"actorId"`
	Delta          int64     `json:"delta"`
	ResultingStock int64     `json:"resultingStock"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"createdAt"`
}

func readAdjustment(row scanner) (stockAdjustment, error) {
	var item stockAdjustment
	err := row.Scan(&item.ID, &item.ProductID, &item.ActorID, &item.Delta, &item.ResultingStock, &item.Reason, &item.CreatedAt)
	return item, err
}

func (s *Server) adjustStock(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		RequestID string `json:"requestId"`
		Delta     int64  `json:"delta"`
		Reason    string `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !uuidPattern.MatchString(input.RequestID) || input.Delta == 0 || input.Delta < math.MinInt32 ||
		input.Delta > math.MaxInt32 || !validCatalogText(input.Reason, 500) {
		problem(w, 400, "Enter a valid adjustment request ID, a nonzero whole number of units, and a reason.")
		return
	}

	ctx := r.Context()
	productID := r.PathValue("id")
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()

	var stock int64
	err = tx.QueryRowContext(ctx, "SELECT stock FROM products WHERE id=$1 FOR UPDATE", productID).Scan(&stock)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, 404, "Product not found.")
		return
	case err != nil:
		internal(w, err)
		return
	}

	entry, err := readAdjustment(tx.QueryRowContext(ctx, "SELECT "+adjustmentFields+
		" FROM stock_adjustments WHERE product_id=$1 AND actor_id=$2 AND request_id=$3", productID, actor.ID, input.RequestID))
	switch {
	case err == nil:
		if entry.Delta != input.Delta || entry.Reason != input.Reason {
			problem(w, 409, "This request ID was already used for a different adjustment.")
			return
		}
		respond(w, 200, entry)
		return
	case !errors.Is(err, sql.ErrNoRows):
		internal(w, err)
		return
	}

	resultingStock := stock + input.Delta
	if resultingStock < 0 {
		problem(w, 409, "There are not enough units in stock for this adjustment.")
		return
	}
	if input.Delta > 0 {
		// Read cancellable quantities after taking the product lock, without taking order locks.
		var fits bool
		err = tx.QueryRowContext(ctx, `
SELECT COALESCE(sum(i.quantity), 0) <= $2
FROM order_items i JOIN orders o ON o.id=i.order_id
WHERE i.product_id=$1 AND o.status IN ('confirmed','processing')`, productID, int64(math.MaxInt32)-resultingStock).Scan(&fits)
		if err != nil {
			internal(w, err)
			return
		}
		if !fits {
			problem(w, 409, "This adjustment would exceed stock capacity after eligible order cancellations.")
			return
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE products SET stock=$2 WHERE id=$1", productID, resultingStock); err != nil {
		internal(w, err)
		return
	}
	entry, err = readAdjustment(tx.QueryRowContext(ctx, `
INSERT INTO stock_adjustments (product_id,actor_id,request_id,delta,resulting_stock,reason)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+adjustmentFields, productID, actor.ID, input.RequestID, input.Delta, resultingStock, input.Reason))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 201, entry)
}

func (s *Server) stockHistory(w http.ResponseWriter, r *http.Request, _ user.User) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	var before *int64
	if values, ok := query["before"]; ok && err == nil {
		cursor, parseErr := strconv.ParseInt(values[0], 10, 64)
		if len(values) == 1 && parseErr == nil && cursor > 0 {
			before = &cursor
		}
	}
	if err != nil || (query.Has("before") && before == nil) {
		problem(w, 400, "Enter a valid adjustment history cursor.")
		return
	}

	ctx := r.Context()
	productID := r.PathValue("id")
	var exists bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM products WHERE id=$1)", productID).Scan(&exists); err != nil {
		internal(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Product not found.")
		return
	}

	querySQL := "SELECT " + adjustmentFields + " FROM stock_adjustments WHERE product_id=$1"
	args := []any{productID, adjustmentPageSize + 1}
	if before != nil {
		querySQL += " AND id < $3"
		args = append(args, *before)
	}
	rows, err := s.db.QueryContext(ctx, querySQL+" ORDER BY stock_adjustments.id DESC LIMIT $2", args...)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	items := make([]stockAdjustment, 0, adjustmentPageSize+1)
	for rows.Next() {
		item, err := readAdjustment(rows)
		if err != nil {
			internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	var nextBefore *string
	if len(items) > adjustmentPageSize {
		items = items[:adjustmentPageSize]
		nextBefore = &items[len(items)-1].ID
	}
	respond(w, 200, struct {
		Items      []stockAdjustment `json:"items"`
		NextBefore *string           `json:"nextBefore"`
	}{items, nextBefore})
}
