package rest

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"amg-ecommerce/backend/pkg/identity/user"
)

const (
	returnPhotoMaxBytes   = 512 * 1024
	returnPhotoBodyLimit  = (returnPhotoMaxBytes+2)/3*4 + (16 << 10)
	returnMessagePageSize = 30
	returnPhotoError      = "Choose a JPEG, PNG, WebP, or GIF photo up to 512 KB."
)

type returnMessage struct {
	ID         string    `json:"id"`
	Sender     string    `json:"sender"`
	SenderRole string    `json:"senderRole"`
	Kind       string    `json:"kind"`
	Body       string    `json:"body"`
	HasPhoto   bool      `json:"hasPhoto"`
	SentAt     time.Time `json:"sentAt"`
}

func returnPhotoType(photo []byte) (string, bool) {
	if photo == nil {
		return "", true
	}
	if len(photo) == 0 || len(photo) > returnPhotoMaxBytes {
		return "", false
	}
	contentType := http.DetectContentType(photo)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return contentType, true
	default:
		return "", false
	}
}

func (s *Server) returnMessageCase(w http.ResponseWriter, r *http.Request, actor user.User) (caseID, senderRole string) {
	ctx := r.Context()
	var err error
	if orderID := r.PathValue("orderId"); orderID != "" {
		senderRole = "member"
		if uuidPattern.MatchString(orderID) {
			err = s.db.QueryRowContext(ctx, `
SELECT c.id FROM return_cases c JOIN orders o ON o.id=c.order_id
WHERE o.id=$1 AND o.account_id=$2`, orderID, actor.ID).Scan(&caseID)
		}
	} else if id := r.PathValue("caseId"); uuidPattern.MatchString(id) {
		senderRole = "staff"
		err = s.db.QueryRowContext(ctx, "SELECT id FROM return_cases WHERE id=$1", id).Scan(&caseID)
	}
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		internal(w, err)
		return "", ""
	case caseID == "":
		problem(w, http.StatusNotFound, "Return not found.")
	}
	return caseID, senderRole
}

func (s *Server) returnMessages(w http.ResponseWriter, r *http.Request, actor user.User) {
	caseID, _ := s.returnMessageCase(w, r, actor)
	if caseID == "" {
		return
	}
	query, valid := returnQuery(r.URL.RawQuery, "before")
	var before *string
	if id := query.Get("before"); id != "" {
		valid = valid && uuidPattern.MatchString(id)
		before = &id
	}
	if !valid {
		problem(w, http.StatusBadRequest, "Enter a valid message cursor.")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `
SELECT m.id,a.name,m.sender_role,m.kind,m.body,m.photo_type IS NOT NULL,m.sent_at
FROM return_case_messages m JOIN accounts a ON a.id=m.actor_id
WHERE m.case_id=$1 AND ($2::uuid IS NULL OR (m.sent_at,m.id) < (
    SELECT sent_at,id FROM return_case_messages WHERE case_id=$1 AND id=$2
))
ORDER BY m.sent_at DESC,m.id DESC LIMIT $3`, caseID, before, returnMessagePageSize+1)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	messages := make([]returnMessage, 0, returnMessagePageSize+1)
	for rows.Next() {
		var message returnMessage
		if err := rows.Scan(&message.ID, &message.Sender, &message.SenderRole, &message.Kind, &message.Body, &message.HasPhoto, &message.SentAt); err != nil {
			internal(w, err)
			return
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	var next *string
	if len(messages) > returnMessagePageSize {
		messages = messages[:returnMessagePageSize]
		next = &messages[len(messages)-1].ID
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, struct {
		Messages []returnMessage `json:"messages"`
		Next     *string         `json:"nextBefore"`
	}{messages, next})
}

func (s *Server) postReturnMessage(w http.ResponseWriter, r *http.Request, actor user.User) {
	caseID, senderRole := s.returnMessageCase(w, r, actor)
	if caseID == "" {
		return
	}
	var input struct {
		RequestID string `json:"requestId"`
		Kind      string `json:"kind"`
		Body      string `json:"body"`
		Photo     []byte `json:"photo"`
	}
	if !decodeWithLimit(w, r, &input, returnPhotoBodyLimit) {
		return
	}
	input.RequestID = strings.ToLower(input.RequestID)
	input.Body = strings.TrimSpace(input.Body)
	if input.Kind != "message" && !(senderRole == "staff" && (input.Kind == "pickup" || input.Kind == "drop_off")) {
		problem(w, http.StatusBadRequest, "Choose a valid message type.")
		return
	}
	photoType, valid := returnPhotoType(input.Photo)
	if !valid {
		problem(w, http.StatusBadRequest, returnPhotoError)
		return
	}
	minimum := 1
	if input.Kind == "message" && input.Photo != nil {
		minimum = 0
	}
	if !uuidPattern.MatchString(input.RequestID) || !validReturnText(input.Body, minimum, 1000) {
		problem(w, http.StatusBadRequest, "Enter a valid request ID and add a message or photo. Instructions require text.")
		return
	}
	ctx := r.Context()
	var id string
	err := s.db.QueryRowContext(ctx, `
INSERT INTO return_case_messages (case_id,actor_id,request_id,sender_role,kind,body,photo_type,photo)
VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8)
ON CONFLICT (case_id,actor_id,request_id) DO NOTHING RETURNING id`,
		caseID, actor.ID, input.RequestID, senderRole, input.Kind, input.Body, photoType, input.Photo).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		var matches bool
		err = s.db.QueryRowContext(ctx, `
SELECT id,kind=$4 AND body=$5 AND photo IS NOT DISTINCT FROM $6::bytea
FROM return_case_messages WHERE case_id=$1 AND actor_id=$2 AND request_id=$3`,
			caseID, actor.ID, input.RequestID, input.Kind, input.Body, input.Photo).Scan(&id, &matches)
		if err == nil && !matches {
			problem(w, http.StatusConflict, "This request ID was already used for a different message.")
			return
		}
		if err == nil {
			respond(w, http.StatusOK, map[string]string{"id": id})
			return
		}
	}
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *Server) returnMessagePhoto(w http.ResponseWriter, r *http.Request, actor user.User) {
	caseID, _ := s.returnMessageCase(w, r, actor)
	if caseID == "" {
		return
	}
	id := r.PathValue("messageId")
	if !uuidPattern.MatchString(id) {
		problem(w, http.StatusNotFound, "Photo not found.")
		return
	}
	var photo []byte
	var photoType string
	err := s.db.QueryRowContext(r.Context(), `
SELECT photo,photo_type FROM return_case_messages WHERE case_id=$1 AND id=$2 AND photo IS NOT NULL`, caseID, id).
		Scan(&photo, &photoType)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Photo not found.")
	case err != nil:
		internal(w, err)
	default:
		w.Header().Set("Content-Type", photoType)
		w.Header().Set("Content-Length", strconv.Itoa(len(photo)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(photo)
	}
}
