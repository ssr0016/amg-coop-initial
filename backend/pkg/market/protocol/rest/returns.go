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

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	returnPending          = "pending"
	returnRejected         = "rejected"
	awaitingPayment        = "awaiting_payment"
	awaitingReconciliation = "awaiting_reconciliation"
	returnReconciled       = "reconciled"
)

type returnReceipt struct {
	CaseID     string    `json:"caseId"`
	OrderID    string    `json:"orderId"`
	Action     string    `json:"action"`
	Status     string    `json:"status"`
	Version    int       `json:"version"`
	OccurredAt time.Time `json:"occurredAt"`
}

type lockedReturnOrder struct {
	ID              string
	Status          string
	PaymentMethod   string
	CashCollectedAt *time.Time
	Amount          int64
}

func returnDeadline(orderStatus, method string, collected *time.Time, window time.Duration) *time.Time {
	if window <= 0 || collected == nil || method != "cod" || orderStatus != "completed" {
		return nil
	}
	deadline := collected.Add(window)
	return &deadline
}

func beforeReturnDeadline(now time.Time, collected, deadline *time.Time) bool {
	return deadline != nil && collected != nil && !now.Before(*collected) && now.Before(*deadline)
}

func validReturnText(value string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minLength && length <= maxLength && !strings.ContainsRune(value, 0)
}

func lockReturnOrder(ctx context.Context, tx *sql.Tx, orderID, ownerID string) (lockedReturnOrder, error) {
	query := "SELECT id,status,payment_method,cash_collected_at,total_cents FROM orders WHERE id=$1"
	args := []any{orderID}
	if ownerID != "" {
		query += " AND account_id=$2"
		args = append(args, ownerID)
	}
	var order lockedReturnOrder
	err := tx.QueryRowContext(ctx, query+" FOR UPDATE", args...).
		Scan(&order.ID, &order.Status, &order.PaymentMethod, &order.CashCollectedAt, &order.Amount)
	return order, err
}

func replayReturn(ctx context.Context, tx *sql.Tx, receipt *returnReceipt, actorID, requestID string, input []byte) (found, matches bool, err error) {
	err = tx.QueryRowContext(ctx, `
SELECT status,version,occurred_at,input=$5::jsonb
FROM return_events WHERE case_id=$1 AND actor_id=$2 AND action=$3 AND request_id=$4`,
		receipt.CaseID, actorID, receipt.Action, requestID, input).
		Scan(&receipt.Status, &receipt.Version, &receipt.OccurredAt, &matches)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	receipt.OccurredAt = receipt.OccurredAt.UTC()
	return err == nil, matches, err
}

func handleReturnReplay(w http.ResponseWriter, ctx context.Context, tx *sql.Tx, receipt *returnReceipt, actorID, requestID string, input []byte) bool {
	found, matches, err := replayReturn(ctx, tx, receipt, actorID, requestID, input)
	switch {
	case err != nil:
		internal(w, err)
	case found && !matches:
		problem(w, http.StatusConflict, "This request ID was already used for a different action payload.")
	case found:
		respond(w, http.StatusOK, receipt)
	default:
		return false
	}
	return true
}

func finishReturn(w http.ResponseWriter, ctx context.Context, tx *sql.Tx, receipt returnReceipt, actorID, requestID string, input []byte, evidence any, httpStatus int) {
	body, err := json.Marshal(evidence)
	if err == nil {
		_, err = tx.ExecContext(ctx, `
INSERT INTO return_events (case_id,version,actor_id,action,occurred_at,request_id,input,status,evidence)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, receipt.CaseID, receipt.Version, actorID, receipt.Action,
			receipt.OccurredAt, requestID, input, receipt.Status, body)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		returnWriteError(w, err)
		return
	}
	respond(w, httpStatus, receipt)
}

func returnWriteError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "return_refunds_payment_reference_key" {
		problem(w, http.StatusConflict, "This payment reference is already recorded for another return.")
		return
	}
	internal(w, err)
}

func (s *Server) submitReturn(w http.ResponseWriter, r *http.Request, actor user.User) {
	receivedAt := time.Now().UTC().Truncate(time.Microsecond)
	orderID := r.PathValue("orderId")
	if !uuidPattern.MatchString(orderID) {
		problem(w, http.StatusNotFound, "Order not found.")
		return
	}
	var input struct {
		RequestID string `json:"requestId"`
		Reason    string `json:"reason"`
		Details   string `json:"details"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Reason, input.Details = strings.TrimSpace(input.Reason), strings.TrimSpace(input.Details)
	if !uuidPattern.MatchString(input.RequestID) || !validReturnText(input.Reason, 1, 200) || !validReturnText(input.Details, 0, 1000) {
		problem(w, http.StatusBadRequest, "Enter a valid request ID and a reason of up to 200 characters. Details may contain up to 1,000 characters.")
		return
	}
	payload, err := json.Marshal(input)
	if err != nil {
		internal(w, err)
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	order, err := lockReturnOrder(ctx, tx, orderID, actor.ID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Order not found.")
		return
	case err != nil:
		internal(w, err)
		return
	}
	receipt := returnReceipt{OrderID: order.ID, Action: "submit"}
	err = tx.QueryRowContext(ctx, "SELECT id FROM return_cases WHERE order_id=$1", order.ID).Scan(&receipt.CaseID)
	switch {
	case err == nil:
		if !handleReturnReplay(w, ctx, tx, &receipt, actor.ID, input.RequestID, payload) {
			problem(w, http.StatusConflict, "This order already has a return request.")
		}
		return
	case !errors.Is(err, sql.ErrNoRows):
		internal(w, err)
		return
	}
	deadline := returnDeadline(order.Status, order.PaymentMethod, order.CashCollectedAt, s.returnWindow)
	if !beforeReturnDeadline(receivedAt, order.CashCollectedAt, deadline) {
		problem(w, http.StatusConflict, "This order is outside the return window or ineligible for a return.")
		return
	}
	receipt.Status, receipt.Version, receipt.OccurredAt = returnPending, 1, receivedAt
	err = tx.QueryRowContext(ctx, `
INSERT INTO return_cases (order_id,reason,details,submitted_at,status,version)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, order.ID, input.Reason, input.Details, receivedAt, receipt.Status, receipt.Version).Scan(&receipt.CaseID)
	if err != nil {
		internal(w, err)
		return
	}
	finishReturn(w, ctx, tx, receipt, actor.ID, input.RequestID, payload, map[string]string{"reason": input.Reason}, http.StatusCreated)
}
