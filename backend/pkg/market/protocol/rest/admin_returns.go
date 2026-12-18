package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type returnActionInput struct {
	RequestID       string `json:"requestId"`
	ExpectedVersion int    `json:"expectedVersion"`
}

type returnPayment struct {
	Method    string    `json:"method"`
	Reference string    `json:"reference"`
	PaidAt    time.Time `json:"paidAt"`
}

func (p *returnPayment) normalize() bool {
	p.Reference = strings.TrimSpace(p.Reference)
	p.PaidAt = p.PaidAt.UTC().Truncate(time.Microsecond)
	return (p.Method == "cash" || p.Method == "transfer") && validReturnText(p.Reference, 1, 120) && !p.PaidAt.IsZero()
}

type returnAction struct {
	name, current, next, rejection string
	alternateCurrent               string
	resolution                     string
	memberOnly                     bool
	write                          func(context.Context, *sql.Tx, returnReceipt, lockedReturnOrder) (any, error)
}

type returnConflict string
type returnInvalidInput string

func (e returnConflict) Error() string     { return string(e) }
func (e returnInvalidInput) Error() string { return string(e) }

func (s *Server) applyReturnAction(w http.ResponseWriter, r *http.Request, actor user.User, input returnActionInput, body any, action returnAction) {
	caseID := r.PathValue("caseId")
	if !uuidPattern.MatchString(caseID) {
		problem(w, http.StatusNotFound, "Return not found.")
		return
	}
	if !uuidPattern.MatchString(input.RequestID) || input.ExpectedVersion < 1 {
		problem(w, http.StatusBadRequest, "Enter a valid request ID and case version.")
		return
	}
	payload, err := json.Marshal(body)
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
	receipt := returnReceipt{Action: action.name}
	err = tx.QueryRowContext(ctx, `
SELECT c.id,c.order_id FROM return_cases c JOIN orders o ON o.id=c.order_id
WHERE c.id=$1 AND (NOT $2::boolean OR o.account_id=$3)`, caseID, action.memberOnly, actor.ID).
		Scan(&receipt.CaseID, &receipt.OrderID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Return not found.")
		return
	case err != nil:
		internal(w, err)
		return
	}
	order, err := lockReturnOrder(ctx, tx, receipt.OrderID, "")
	if err != nil {
		internal(w, err)
		return
	}
	if handleReturnReplay(w, ctx, tx, &receipt, actor.ID, input.RequestID, payload) {
		return
	}
	var status, resolution string
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT status,version,COALESCE(preferred_resolution,'refund') FROM return_cases WHERE id=$1", receipt.CaseID).
		Scan(&status, &version, &resolution); err != nil {
		internal(w, err)
		return
	}
	if version != input.ExpectedVersion || (status != action.current && status != action.alternateCurrent) || (action.resolution != "" && action.resolution != resolution) {
		problem(w, http.StatusConflict, "This return changed or the action is unavailable. Review the latest case.")
		return
	}
	receipt.Status, receipt.Version = status, version+1
	if action.next != "" {
		receipt.Status = action.next
	}
	receipt.OccurredAt = time.Now().UTC().Truncate(time.Microsecond)
	evidence, err := action.write(ctx, tx, receipt, order)
	var conflict returnConflict
	var invalid returnInvalidInput
	switch {
	case errors.As(err, &invalid):
		problem(w, http.StatusBadRequest, invalid.Error())
		return
	case errors.As(err, &conflict):
		problem(w, http.StatusConflict, conflict.Error())
		return
	case err != nil:
		returnWriteError(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, "UPDATE return_cases SET status=$2,version=$3,rejection_reason=NULLIF($4,'') WHERE id=$1",
		receipt.CaseID, receipt.Status, receipt.Version, action.rejection)
	if err != nil {
		internal(w, err)
		return
	}
	var notification string
	switch action.name {
	case "reject":
		notification = "Your return request was declined. Review the decision in My Orders."
	case "approve":
		notification = "Your return refund was approved. Check My Orders for updates."
	case "approve_replacement":
		notification = "Your replacement request was approved. Check My Orders for updates."
	case "record_payment":
		notification = "Your refund payment was recorded. Your refund confirmation is available in My Orders."
	case "correct_payment":
		notification = "Your refund payment record was corrected. Review the updated confirmation in My Orders."
	case "issue_replacement":
		notification = "Your replacement was issued. Check My Orders for handoff details."
	case "offer_refund":
		notification = "A refund has been offered for your return. Review the offer in My Orders."
	case "confirm_replacement":
		notification = "Receipt of your replacement was confirmed. Your return is complete."
	}
	if notification != "" {
		event := "return-" + receipt.CaseID + "-" + strconv.Itoa(receipt.Version)
		if err := s.queueOrderNotification(ctx, tx, receipt.OrderID, event, notification); err != nil {
			internal(w, err)
			return
		}
	}
	finishReturn(w, ctx, tx, receipt, actor.ID, input.RequestID, payload, evidence, http.StatusOK)
}

func (s *Server) decideReturn(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		returnActionInput
		Decision        string               `json:"decision"`
		ReceivedReturn  bool                 `json:"receivedReturn"`
		RejectionReason string               `json:"rejectionReason"`
		ApprovedItems   []returnItemQuantity `json:"approvedItems,omitempty"`
		ApprovalReason  string               `json:"approvalReason,omitempty"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.RejectionReason = strings.TrimSpace(input.RejectionReason)
	input.ApprovalReason = strings.TrimSpace(input.ApprovalReason)
	if !validReturnText(input.ApprovalReason, 0, 1000) {
		problem(w, http.StatusBadRequest, "The approval reason may contain up to 1,000 characters.")
		return
	}
	if !normalizeReturnItems(input.ApprovedItems) {
		problem(w, http.StatusBadRequest, "Select at least one distinct approved item with a positive quantity.")
		return
	}
	action := returnAction{current: returnPending}
	switch {
	case (input.Decision == "approve" || input.Decision == "approve_replacement") && input.ReceivedReturn && input.RejectionReason == "":
		action.name, action.next, action.resolution = "approve", awaitingPayment, "refund"
		replacing := input.Decision == "approve_replacement"
		if replacing {
			action.name, action.next, action.resolution = "approve_replacement", awaitingReplacement, "replacement"
		}
		action.write = func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, order lockedReturnOrder) (any, error) {
			amount, err := approveReturnItems(ctx, tx, receipt, order, input.ApprovedItems, input.ApprovalReason)
			if err != nil {
				return nil, err
			}
			evidence := map[string]any{"receivedReturn": true}
			if !replacing {
				_, err = tx.ExecContext(ctx, "INSERT INTO return_refunds (case_id,approved_amount_cents) VALUES ($1,$2)", receipt.CaseID, amount)
				evidence["approvedAmountCents"] = strconv.FormatInt(amount, 10)
			}
			if input.ApprovalReason != "" {
				evidence["approvalReason"] = input.ApprovalReason
			}
			return evidence, err
		}
	case input.Decision == "reject" && !input.ReceivedReturn && input.ApprovedItems == nil && input.ApprovalReason == "" && validReturnText(input.RejectionReason, 1, 1000):
		action.name, action.next, action.rejection = "reject", returnRejected, input.RejectionReason
		action.write = func(context.Context, *sql.Tx, returnReceipt, lockedReturnOrder) (any, error) {
			return map[string]string{"rejectionReason": input.RejectionReason}, nil
		}
	default:
		problem(w, http.StatusBadRequest, "Confirm receipt to approve, or enter a reason to reject.")
		return
	}
	s.applyReturnAction(w, r, actor, input.returnActionInput, input, action)
}

func returnAmount(value string) (int64, bool) {
	amount, err := strconv.ParseInt(value, 10, 64)
	return amount, err == nil && amount > 0 && strconv.FormatInt(amount, 10) == value
}

func (s *Server) recordReturnPayment(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		returnActionInput
		returnPayment
		AmountCents string `json:"amountCents"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	amount, ok := returnAmount(input.AmountCents)
	if !ok || !input.returnPayment.normalize() {
		problem(w, http.StatusBadRequest, "Enter an amount, payment method, reference, and payment time.")
		return
	}
	s.applyReturnAction(w, r, actor, input.returnActionInput, input, returnAction{
		name: "record_payment", current: awaitingPayment, next: awaitingReconciliation,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			result, err := tx.ExecContext(ctx, `
UPDATE return_refunds SET paid_amount_cents=$2,method=$3,reference=$4,paid_at=$5
WHERE case_id=$1 AND approved_amount_cents=$2`, receipt.CaseID, amount, input.Method, input.Reference, input.PaidAt)
			if err != nil {
				return nil, err
			}
			rows, err := result.RowsAffected()
			if err == nil && rows == 0 {
				return nil, returnConflict("The payment amount must match the approved refund.")
			}
			return map[string]any{"amountCents": input.AmountCents, "payment": input.returnPayment}, err
		},
	})
}

func (s *Server) correctReturnPayment(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		returnActionInput
		returnPayment
		Reason string `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Reason = strings.TrimSpace(input.Reason)
	if !input.returnPayment.normalize() || !validReturnText(input.Reason, 1, 1000) {
		problem(w, http.StatusBadRequest, "Enter the updated payment details and a correction reason.")
		return
	}
	s.applyReturnAction(w, r, actor, input.returnActionInput, input, returnAction{
		name: "correct_payment", current: awaitingReconciliation, next: awaitingReconciliation,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			var previous returnPayment
			err := tx.QueryRowContext(ctx, "SELECT method,reference,paid_at FROM return_refunds WHERE case_id=$1", receipt.CaseID).
				Scan(&previous.Method, &previous.Reference, &previous.PaidAt)
			if err != nil {
				return nil, err
			}
			previous.PaidAt = previous.PaidAt.UTC()
			if previous == input.returnPayment {
				return nil, returnConflict("Change at least one payment detail before saving a correction.")
			}
			_, err = tx.ExecContext(ctx, "UPDATE return_refunds SET method=$2,reference=$3,paid_at=$4 WHERE case_id=$1",
				receipt.CaseID, input.Method, input.Reference, input.PaidAt)
			if err != nil {
				return nil, err
			}
			_, err = tx.ExecContext(ctx, `UPDATE return_payment_evidence SET shared_type=NULL,shared_photo=NULL WHERE case_id=$1 AND shared_photo IS NOT NULL`, receipt.CaseID)
			return map[string]any{"reason": input.Reason, "before": previous, "after": input.returnPayment}, err
		},
	})
}

func (s *Server) reconcileReturn(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		returnActionInput
		AmountCents string `json:"amountCents"`
		Reference   string `json:"reference"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Reference = strings.TrimSpace(input.Reference)
	amount, ok := returnAmount(input.AmountCents)
	if !ok || !validReturnText(input.Reference, 1, 120) {
		problem(w, http.StatusBadRequest, "Enter the amount and reference from the external payment record.")
		return
	}
	s.applyReturnAction(w, r, actor, input.returnActionInput, input, returnAction{
		name: "reconcile", current: awaitingReconciliation, next: returnReconciled,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			result, err := tx.ExecContext(ctx, `
UPDATE return_refunds SET reconciled_at=$2 WHERE case_id=$1 AND paid_amount_cents=$3 AND reference=$4`,
				receipt.CaseID, receipt.OccurredAt, amount, input.Reference)
			if err != nil {
				return nil, err
			}
			rows, err := result.RowsAffected()
			if err == nil && rows == 0 {
				return nil, returnConflict("The submitted amount and reference must match the recorded payment.")
			}
			return map[string]string{"amountCents": input.AmountCents, "reference": input.Reference}, err
		},
	})
}
