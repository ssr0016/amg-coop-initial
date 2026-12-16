package rest

import (
	"amg-ecommerce/backend/pkg/identity/user"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const returnPageSize = 50

type returnQueueItem struct {
	ID          string    `json:"id"`
	OrderID     string    `json:"orderId"`
	MemberID    string    `json:"memberId"`
	Status      string    `json:"status"`
	Version     int       `json:"version"`
	SubmittedAt time.Time `json:"submittedAt"`
}

type returnRefundView struct {
	ApprovedAmount string     `json:"approvedAmountCents"`
	PaidAmount     *string    `json:"paidAmountCents,omitempty"`
	Method         *string    `json:"method,omitempty"`
	Reference      *string    `json:"reference,omitempty"`
	PaidAt         *time.Time `json:"paidAt,omitempty"`
	ReconciledAt   *time.Time `json:"reconciledAt,omitempty"`
}

type returnEventView struct {
	Version    int             `json:"version"`
	ActorID    string          `json:"actorId"`
	Action     string          `json:"action"`
	Status     string          `json:"status"`
	OccurredAt time.Time       `json:"occurredAt"`
	Evidence   json.RawMessage `json:"evidence"`
}

func returnQuery(raw string, names ...string) (url.Values, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for key, supplied := range values {
		known := false
		for _, name := range names {
			known = known || key == name
		}
		if !known || len(supplied) != 1 || supplied[0] == "" {
			return nil, false
		}
	}
	return values, true
}

func validReturnStatus(status string) bool {
	switch status {
	case "", returnPending, returnRejected, awaitingPayment, awaitingReconciliation, returnReconciled,
		awaitingReplacement, replacementIssued, replacementReceived, refundOffered:
		return true
	default:
		return false
	}
}

func (s *Server) adminReturns(w http.ResponseWriter, r *http.Request, _ user.User) {
	query, valid := returnQuery(r.URL.RawQuery, "status", "before")
	status := query.Get("status")
	if !valid || !validReturnStatus(status) {
		problem(w, http.StatusBadRequest, "Enter a valid return status and queue cursor.")
		return
	}
	var beforeTime *time.Time
	var beforeID *string
	if before := query.Get("before"); before != "" {
		body, decodeErr := base64.RawURLEncoding.DecodeString(before)
		parts := strings.Split(string(body), "|")
		if decodeErr != nil || len(parts) != 3 || parts[0] != status || !uuidPattern.MatchString(parts[2]) {
			problem(w, http.StatusBadRequest, "Enter a valid return queue cursor for this filter.")
			return
		}
		stamp, err := time.Parse(time.RFC3339Nano, parts[1])
		if err != nil {
			problem(w, http.StatusBadRequest, "Enter a valid return queue cursor.")
			return
		}
		beforeTime, beforeID = &stamp, &parts[2]
	}
	rows, err := s.db.QueryContext(r.Context(), `
SELECT c.id,c.order_id,o.account_id,c.status,c.version,c.submitted_at
FROM return_cases c JOIN orders o ON o.id=c.order_id
WHERE ($1='' OR c.status=$1) AND ($2::timestamptz IS NULL OR (c.submitted_at,c.id)<($2,$3::uuid))
ORDER BY c.submitted_at DESC,c.id DESC LIMIT $4`, status, beforeTime, beforeID, returnPageSize+1)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	items := make([]returnQueueItem, 0, returnPageSize+1)
	for rows.Next() {
		var item returnQueueItem
		if err := rows.Scan(&item.ID, &item.OrderID, &item.MemberID, &item.Status, &item.Version, &item.SubmittedAt); err != nil {
			internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	var next *string
	if len(items) > returnPageSize {
		items = items[:returnPageSize]
		last := items[len(items)-1]
		cursor := base64.RawURLEncoding.EncodeToString([]byte(status + "|" + last.SubmittedAt.UTC().Format(time.RFC3339Nano) + "|" + last.ID))
		next = &cursor
	}
	respond(w, http.StatusOK, struct {
		Items []returnQueueItem `json:"items"`
		Next  *string           `json:"nextBefore"`
	}{items, next})
}

func (s *Server) adminReturnDetail(w http.ResponseWriter, r *http.Request, _ user.User) {
	id := r.PathValue("caseId")
	if !uuidPattern.MatchString(id) {
		problem(w, http.StatusNotFound, "Return not found.")
		return
	}
	query, valid := returnQuery(r.URL.RawQuery, "beforeEvent")
	var before *int64
	if cursor := query.Get("beforeEvent"); cursor != "" {
		version, err := strconv.ParseInt(cursor, 10, 32)
		valid = valid && err == nil && version > 0 && strconv.FormatInt(version, 10) == cursor
		before = &version
	}
	if !valid {
		problem(w, http.StatusBadRequest, "Enter a valid return audit cursor.")
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var result struct {
		returnQueueItem
		Reason              string            `json:"reason"`
		Details             string            `json:"details,omitempty"`
		RejectionReason     *string           `json:"rejectionReason,omitempty"`
		ApprovalReason      *string           `json:"approvalReason,omitempty"`
		PreferredResolution *string           `json:"preferredResolution,omitempty"`
		OfferedAmount       *string           `json:"offeredAmountCents,omitempty"`
		OrderTotal          string            `json:"orderTotalCents"`
		Items               json.RawMessage   `json:"items,omitempty"`
		Replacement         json.RawMessage   `json:"replacement,omitempty"`
		Refund              *returnRefundView `json:"refund,omitempty"`
		HasPaymentEvidence  bool              `json:"hasPaymentEvidence,omitempty"`
		HasSharedEvidence   bool              `json:"hasSharedPaymentEvidence,omitempty"`
		Events              []returnEventView `json:"events"`
		Next                *string           `json:"nextBeforeEvent"`
	}
	var amount *string
	var items, replacement []byte
	var refund returnRefundView
	err = tx.QueryRowContext(ctx, `
SELECT c.id,c.order_id,o.account_id,c.status,c.version,c.submitted_at,c.reason,c.details,c.rejection_reason,
       o.total_cents::text,f.approved_amount_cents::text,f.paid_amount_cents::text,f.method,f.reference,f.paid_at,f.reconciled_at,
       `+returnItemsView+`,`+returnApprovalReasonView+`,c.preferred_resolution,`+returnReplacementView+`,`+returnRefundOfferView+`,
       evidence.case_id IS NOT NULL,evidence.shared_type IS NOT NULL
FROM return_cases c JOIN orders o ON o.id=c.order_id LEFT JOIN return_refunds f ON f.case_id=c.id
LEFT JOIN return_payment_evidence evidence ON evidence.case_id=c.id WHERE c.id=$1`, id).
		Scan(&result.ID, &result.OrderID, &result.MemberID, &result.Status, &result.Version, &result.SubmittedAt,
			&result.Reason, &result.Details, &result.RejectionReason, &result.OrderTotal, &amount,
			&refund.PaidAmount, &refund.Method, &refund.Reference, &refund.PaidAt, &refund.ReconciledAt,
			&items, &result.ApprovalReason, &result.PreferredResolution, &replacement, &result.OfferedAmount,
			&result.HasPaymentEvidence, &result.HasSharedEvidence)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		problem(w, http.StatusNotFound, "Return not found.")
		return
	case err != nil:
		internal(w, err)
		return
	}
	result.Items = items
	result.Replacement = replacement
	if amount != nil {
		refund.ApprovedAmount = *amount
		result.Refund = &refund
	}
	rows, err := tx.QueryContext(ctx, `
SELECT version,actor_id,action,status,occurred_at,evidence FROM return_events
WHERE case_id=$1 AND ($2::integer IS NULL OR version<$2)
ORDER BY version DESC LIMIT $3`, id, before, returnPageSize+1)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	result.Events = make([]returnEventView, 0)
	for rows.Next() {
		var event returnEventView
		if err := rows.Scan(&event.Version, &event.ActorID, &event.Action, &event.Status, &event.OccurredAt, &event.Evidence); err != nil {
			internal(w, err)
			return
		}
		result.Events = append(result.Events, event)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	if len(result.Events) > returnPageSize {
		result.Events = result.Events[:returnPageSize]
		cursor := strconv.Itoa(result.Events[len(result.Events)-1].Version)
		result.Next = &cursor
	}
	if err := tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	respond(w, http.StatusOK, result)
}
