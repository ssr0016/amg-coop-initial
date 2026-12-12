package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

const maxCartTotalCents = 1<<53 - 1

type cart struct {
	Revision   int64           `json:"revision"`
	TotalCents *int64          `json:"totalCents"`
	Items      json.RawMessage `json:"items"`
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readCart(ctx context.Context, db rowQueryer, accountID string) (cart, error) {
	var result cart
	err := db.QueryRowContext(ctx, `
SELECT COALESCE((SELECT revision FROM carts WHERE account_id=$1), 0),
       CASE WHEN COALESCE(sum(p.price_cents::bigint * i.quantity), 0) <= $2
            THEN COALESCE(sum(p.price_cents::bigint * i.quantity), 0)::bigint END,
       COALESCE(jsonb_agg(jsonb_build_object(
           'quantity', i.quantity, 'available', p.is_active,
           'product', jsonb_build_object(
               'id', p.id, 'name', p.name, 'price', p.price_cents::numeric / 100,
               'description', p.description, 'stock', p.stock, 'category', p.category,
               'image', p.image, 'unit', p.unit
           )
       ) ORDER BY p.display_order, p.id), '[]'::jsonb)
FROM cart_items i JOIN products p ON p.id=i.product_id WHERE i.account_id=$1`, accountID, int64(maxCartTotalCents)).
		Scan(&result.Revision, &result.TotalCents, &result.Items)
	return result, err
}

func (s *Server) getCart(w http.ResponseWriter, r *http.Request, account user.User) {
	result, err := readCart(r.Context(), s.db, account.ID)
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, result)
}

func lockCart(ctx context.Context, tx *sql.Tx, accountID string) (int64, error) {
	if _, err := tx.ExecContext(ctx, "INSERT INTO carts (account_id) VALUES ($1) ON CONFLICT DO NOTHING", accountID); err != nil {
		return 0, err
	}
	var revision int64
	err := tx.QueryRowContext(ctx, "SELECT revision FROM carts WHERE account_id=$1 FOR UPDATE", accountID).Scan(&revision)
	return revision, err
}

func (s *Server) updateCart(w http.ResponseWriter, r *http.Request, account user.User) {
	var input struct {
		Quantity *int `json:"quantity"`
		Add      bool `json:"add"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Add == (input.Quantity != nil) || (input.Quantity != nil && *input.Quantity < 0) {
		problem(w, 400, "Specify a valid quantity or add one item.")
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := lockCart(ctx, tx, account.ID); err != nil {
		internal(w, err)
		return
	}
	id := r.PathValue("id")
	var stock, current int
	var active bool
	err = tx.QueryRowContext(ctx, `
SELECT stock, is_active, COALESCE((SELECT quantity FROM cart_items WHERE account_id=$1 AND product_id=$2), 0)
FROM products WHERE id=$2 FOR SHARE`, account.ID, id).Scan(&stock, &active, &current)
	if errors.Is(err, sql.ErrNoRows) {
		problem(w, 404, "Product not found.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	quantity := current + 1
	if input.Quantity != nil {
		quantity = *input.Quantity
	}
	if quantity > 0 && !active {
		problem(w, 409, "This product is unavailable. Remove it from your cart.")
		return
	}
	if quantity > stock && quantity >= current {
		problem(w, 409, "The requested quantity is no longer in stock.")
		return
	}
	if quantity != current {
		if quantity == 0 {
			_, err = tx.ExecContext(ctx, "DELETE FROM cart_items WHERE account_id=$1 AND product_id=$2", account.ID, id)
		} else {
			_, err = tx.ExecContext(ctx, `
INSERT INTO cart_items (account_id, product_id, quantity) VALUES ($1,$2,$3)
ON CONFLICT (account_id, product_id) DO UPDATE SET quantity=EXCLUDED.quantity`, account.ID, id, quantity)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE carts SET revision=revision+1 WHERE account_id=$1", account.ID)
		}
		if err != nil {
			internal(w, err)
			return
		}
	}
	result, err := readCart(ctx, tx, account.ID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, result)
}
