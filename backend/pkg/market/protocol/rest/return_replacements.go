package rest

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"amg-ecommerce/backend/pkg/identity/user"
)

type replacementLine struct {
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	Quantity  int    `json:"quantity"`
}

func issueReplacementStock(ctx context.Context, tx *sql.Tx, caseID, actorID string) ([]replacementLine, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT ri.product_id,i.name,ri.approved_quantity
FROM return_case_items ri JOIN order_items i ON i.order_id=ri.order_id AND i.product_id=ri.product_id
WHERE ri.case_id=$1 AND ri.approved_quantity>0 ORDER BY ri.product_id`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []replacementLine
	for rows.Next() {
		var line replacementLine
		if err := rows.Scan(&line.ProductID, &line.Name, &line.Quantity); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, returnConflict("Approve the replacement items before issuing them.")
	}
	// Update products in the same order as checkout and cancellation. The guarded update
	// checks current on-hand stock and the case transaction rolls back every line on failure.
	for _, line := range lines {
		var remaining int
		err := tx.QueryRowContext(ctx, `
UPDATE products SET stock=stock-$2 WHERE id=$1 AND stock>=$2 RETURNING stock`, line.ProductID, line.Quantity).Scan(&remaining)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, returnConflict("Not enough stock to replace " + line.Name + ".")
		}
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
INSERT INTO stock_adjustments (product_id,actor_id,request_id,delta,resulting_stock,reason)
VALUES ($1,$2,gen_random_uuid(),$3,$4,$5)`, line.ProductID, actorID, -line.Quantity, remaining, "Replacement issued for return "+caseID)
		if err != nil {
			return nil, err
		}
	}
	return lines, nil
}

func saveReplacementPhoto(ctx context.Context, tx *sql.Tx, receipt returnReceipt, actorID, role, caption, photoType string, photo []byte) error {
	if photo == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO return_case_messages (case_id,actor_id,request_id,sender_role,kind,body,photo_type,photo,sent_at)
VALUES ($1,$2,gen_random_uuid(),$3,'message',$4,$5,$6,$7)`, receipt.CaseID, actorID, role, caption, photoType, photo, receipt.OccurredAt)
	return err
}

func (s *Server) issueReturnReplacement(w http.ResponseWriter, r *http.Request, actor user.User) {
	type issuance struct {
		returnActionInput
		Method  string `json:"method"`
		Details string `json:"details"`
		Photo   []byte `json:"photo,omitempty"`
	}
	var input issuance
	if !decodeWithLimit(w, r, &input, returnPhotoBodyLimit) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Details = strings.TrimSpace(input.Details)
	if (input.Method != "delivery" && input.Method != "pickup") || !validReturnText(input.Details, 0, 1000) {
		problem(w, http.StatusBadRequest, "Choose delivery or pickup and enter details of up to 1,000 characters.")
		return
	}
	photoType, valid := returnPhotoType(input.Photo)
	if !valid {
		problem(w, http.StatusBadRequest, returnPhotoError)
		return
	}
	photo := input.Photo
	input.Photo = nil
	body := struct {
		issuance
		PhotoHash string `json:"photoHash,omitempty"`
	}{input, returnPhotoHash(photo)}
	s.applyReturnAction(w, r, actor, input.returnActionInput, body, returnAction{
		name: "issue_replacement", current: awaitingReplacement, next: replacementIssued,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			lines, err := issueReplacementStock(ctx, tx, receipt.CaseID, actor.ID)
			if err != nil {
				return nil, err
			}
			_, err = tx.ExecContext(ctx, `
INSERT INTO return_replacements (case_id,issued_at,handoff_method,handoff_details) VALUES ($1,$2,$3,$4)`,
				receipt.CaseID, receipt.OccurredAt, input.Method, input.Details)
			if err != nil {
				return nil, err
			}
			err = saveReplacementPhoto(ctx, tx, receipt, actor.ID, "staff", "Outgoing replacement photo", photoType, photo)
			return map[string]any{"method": input.Method, "details": input.Details, "items": lines}, err
		},
	})
}

func (s *Server) confirmReturnReplacement(w http.ResponseWriter, r *http.Request, actor user.User) {
	type confirmation struct {
		returnActionInput
		Received bool   `json:"received"`
		Note     string `json:"note"`
		Photo    []byte `json:"photo,omitempty"`
	}
	var input confirmation
	if !decodeWithLimit(w, r, &input, returnPhotoBodyLimit) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Note = strings.TrimSpace(input.Note)
	if !input.Received || !validReturnText(input.Note, 0, 1000) {
		problem(w, http.StatusBadRequest, "Confirm receipt of the replacement and keep the note within 1,000 characters.")
		return
	}
	photoType, valid := returnPhotoType(input.Photo)
	if !valid {
		problem(w, http.StatusBadRequest, returnPhotoError)
		return
	}
	photo := input.Photo
	input.Photo = nil
	body := struct {
		confirmation
		PhotoHash string `json:"photoHash,omitempty"`
	}{input, returnPhotoHash(photo)}
	s.applyReturnAction(w, r, actor, input.returnActionInput, body, returnAction{
		name: "confirm_replacement", current: replacementIssued, next: replacementReceived, memberOnly: true,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			var confirmedCase string
			err := tx.QueryRowContext(ctx, "UPDATE return_replacements SET received_at=$2,receipt_note=$3 WHERE case_id=$1 RETURNING case_id",
				receipt.CaseID, receipt.OccurredAt, input.Note).Scan(&confirmedCase)
			if err != nil {
				return nil, err
			}
			err = saveReplacementPhoto(ctx, tx, receipt, actor.ID, "member", "Replacement received photo", photoType, photo)
			return map[string]string{"note": input.Note}, err
		},
	})
}

const returnReplacementView = `(SELECT jsonb_strip_nulls(jsonb_build_object(
    'issuedAt',r.issued_at,'method',r.handoff_method,'details',NULLIF(r.handoff_details,''),
    'receivedAt',r.received_at,'note',NULLIF(r.receipt_note,'')
)) FROM return_replacements r WHERE r.case_id=c.id)`
