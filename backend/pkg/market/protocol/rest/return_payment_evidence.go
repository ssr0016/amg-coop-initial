package rest

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"amg-ecommerce/backend/pkg/identity/user"
)

const (
	paymentEvidenceMaxBytes  = 5 * 1024 * 1024
	paymentEvidenceBodyLimit = (paymentEvidenceMaxBytes+2)/3*4 + (16 << 10)
	paymentEvidenceMaxPixels = 16_000_000
	paymentEvidenceError     = "Choose a readable JPEG or PNG image up to 5 MB and 16 megapixels."
)

func paymentEvidenceImage(photo []byte, shared bool) (string, []byte, bool) {
	if len(photo) == 0 || len(photo) > paymentEvidenceMaxBytes {
		return "", nil, false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(photo))
	if err != nil || (format != "jpeg" && format != "png") || int64(config.Width)*int64(config.Height) > paymentEvidenceMaxPixels {
		return "", nil, false
	}
	decoded, _, err := image.Decode(bytes.NewReader(photo))
	if err != nil || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return "", nil, false
	}
	contentType := "image/" + format
	if !shared {
		return contentType, photo, true
	}
	// Flatten transparency and encode only visible pixels. The result carries no source metadata.
	clean := image.NewRGBA(decoded.Bounds())
	draw.Draw(clean, clean.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(clean, clean.Bounds(), decoded, decoded.Bounds().Min, draw.Over)
	var encoded bytes.Buffer
	if format == "png" {
		err = png.Encode(&encoded, clean)
	} else {
		err = jpeg.Encode(&encoded, clean, &jpeg.Options{Quality: 92})
	}
	return contentType, encoded.Bytes(), err == nil && encoded.Len() <= paymentEvidenceMaxBytes
}

func (s *Server) saveReturnPaymentEvidence(w http.ResponseWriter, r *http.Request, actor user.User) {
	kind := r.PathValue("kind")
	if kind != "original" && kind != "shared" {
		problem(w, http.StatusNotFound, "Payment evidence not found.")
		return
	}
	var input struct {
		returnActionInput
		Photo              []byte `json:"photo"`
		RedactionConfirmed bool   `json:"redactionConfirmed,omitempty"`
	}
	if !decodeWithLimit(w, r, &input, paymentEvidenceBodyLimit) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	shared := kind == "shared"
	if shared && !input.RedactionConfirmed {
		problem(w, http.StatusBadRequest, "Confirm that you reviewed the redacted copy before sharing it with the member.")
		return
	}
	contentType, photo, valid := paymentEvidenceImage(input.Photo, shared)
	if !valid {
		problem(w, http.StatusBadRequest, paymentEvidenceError)
		return
	}
	action := "attach_payment_evidence"
	if shared {
		action = "share_payment_evidence"
	}
	s.applyReturnAction(w, r, actor, input.returnActionInput, struct {
		returnActionInput
		PhotoHash string `json:"photoHash"`
	}{input.returnActionInput, returnPhotoHash(input.Photo)}, returnAction{
		name: action, current: awaitingReconciliation, alternateCurrent: returnReconciled,
		write: func(ctx context.Context, tx *sql.Tx, receipt returnReceipt, _ lockedReturnOrder) (any, error) {
			var saved string
			var err error
			if shared {
				err = tx.QueryRowContext(ctx, `
UPDATE return_payment_evidence SET shared_type=$2,shared_photo=$3
WHERE case_id=$1 AND original_photo<>$3 AND original_photo<>$4 RETURNING case_id`,
					receipt.CaseID, contentType, photo, input.Photo).Scan(&saved)
				if errors.Is(err, sql.ErrNoRows) {
					return nil, returnConflict("Attach the private original first, then choose a separate redacted copy.")
				}
			} else {
				err = tx.QueryRowContext(ctx, `
INSERT INTO return_payment_evidence (case_id,original_type,original_photo) VALUES ($1,$2,$3)
ON CONFLICT (case_id) DO UPDATE SET original_type=EXCLUDED.original_type,original_photo=EXCLUDED.original_photo,
    shared_type=NULL,shared_photo=NULL
WHERE return_payment_evidence.original_photo<>EXCLUDED.original_photo RETURNING case_id`,
					receipt.CaseID, contentType, photo).Scan(&saved)
				if errors.Is(err, sql.ErrNoRows) {
					return nil, returnConflict("This file is already attached as the private original.")
				}
			}
			return map[string]string{}, err
		},
	})
}

func (s *Server) staffReturnPaymentEvidence(w http.ResponseWriter, r *http.Request, _ user.User) {
	id := r.PathValue("caseId")
	if !uuidPattern.MatchString(id) {
		problem(w, http.StatusNotFound, "Payment evidence not found.")
		return
	}
	var row *sql.Row
	switch r.PathValue("kind") {
	case "original":
		row = s.db.QueryRowContext(r.Context(), `SELECT original_type,original_photo FROM return_payment_evidence WHERE case_id=$1`, id)
	case "shared":
		row = s.db.QueryRowContext(r.Context(), `SELECT shared_type,shared_photo FROM return_payment_evidence WHERE case_id=$1 AND shared_type IS NOT NULL`, id)
	default:
		problem(w, http.StatusNotFound, "Payment evidence not found.")
		return
	}
	writePaymentEvidence(w, row)
}

func (s *Server) memberReturnPaymentEvidence(w http.ResponseWriter, r *http.Request, actor user.User) {
	id := r.PathValue("orderId")
	if !uuidPattern.MatchString(id) {
		problem(w, http.StatusNotFound, "Payment evidence not found.")
		return
	}
	writePaymentEvidence(w, s.db.QueryRowContext(r.Context(), `
SELECT evidence.shared_type,evidence.shared_photo
FROM orders o JOIN return_cases c ON c.order_id=o.id JOIN return_payment_evidence evidence ON evidence.case_id=c.id
WHERE o.id=$1 AND o.account_id=$2 AND evidence.shared_type IS NOT NULL`, id, actor.ID))
}

func writePaymentEvidence(w http.ResponseWriter, row *sql.Row) {
	w.Header().Set("Cache-Control", "private, no-store")
	var contentType string
	var photo []byte
	err := row.Scan(&contentType, &photo)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Payment evidence not found.")
	case err != nil:
		internal(w, err)
	default:
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(photo)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(photo)
	}
}
