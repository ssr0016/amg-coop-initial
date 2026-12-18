// Package notifications persists email requests alongside market transactions
// and delivers them independently of the HTTP request that created them.
package notifications

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"
)

// Message is immutable for a given Key. A Sender must durably deduplicate
// repeated calls with that key, including after an uncertain response.
type Message struct {
	Key           string
	Recipient     string
	Subject       string
	Body          string
	EncryptedBody bool
	ExpiresAt     *time.Time
}

type Sender interface {
	Send(context.Context, Message) error
}

// ErrRecipientRejected indicates definitive, permanent recipient rejection.
var ErrRecipientRejected = errors.New("recipient rejected")

// Queue persists an immutable email request inside the caller's transaction.
func Queue(ctx context.Context, tx *sql.Tx, message Message) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO email_notifications (event_key, recipient, subject, body, encrypted_body, expires_at) VALUES ($1,$2,$3,$4,$5,$6)`, message.Key, message.Recipient, message.Subject, message.Body, message.EncryptedBody, message.ExpiresAt)
	return err
}

// ProcessNext processes one due message. A row lock prevents concurrent workers
// from delivering the same request. The sender's idempotency contract covers
// crashes and lost responses between acceptance and the database commit.
func ProcessNext(ctx context.Context, db *sql.DB, sender Sender) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var message Message
	var attempts int64
	err = tx.QueryRowContext(ctx, `
SELECT event_key, recipient, subject, body, encrypted_body, expires_at, attempts FROM email_notifications
WHERE state='pending' AND next_attempt_at <= now()
ORDER BY next_attempt_at, event_key LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&message.Key, &message.Recipient, &message.Subject, &message.Body, &message.EncryptedBody, &message.ExpiresAt, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if message.ExpiresAt != nil && !message.ExpiresAt.After(time.Now()) {
		if _, err := tx.ExecContext(ctx, `UPDATE email_notifications SET state='failed',finished_at=now(),last_error='expired' WHERE event_key=$1`, message.Key); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	delivery, stop := context.WithTimeout(ctx, 8*time.Second)
	sendErr := sender.Send(delivery, message)
	stop()
	switch {
	case sendErr == nil:
		_, err = tx.ExecContext(ctx, `UPDATE email_notifications SET state='accepted', attempts=attempts+1, finished_at=now(), last_error=NULL WHERE event_key=$1`, message.Key)
	case errors.Is(sendErr, ErrRecipientRejected):
		_, err = tx.ExecContext(ctx, `UPDATE email_notifications SET state='failed', attempts=attempts+1, finished_at=now(), last_error='recipient_rejected' WHERE event_key=$1`, message.Key)
	default:
		delaySeconds := int64(1) << min(attempts+1, 8)
		_, err = tx.ExecContext(ctx, `UPDATE email_notifications SET attempts=attempts+1, next_attempt_at=now()+($2::bigint * interval '1 second'), last_error='delivery_retry' WHERE event_key=$1`, message.Key, delaySeconds)
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func Run(ctx context.Context, db *sql.DB, sender Sender) {
	for ctx.Err() == nil {
		processed, err := ProcessNext(ctx, db, sender)
		if err != nil && ctx.Err() == nil {
			// Do not log recipient, message content, or raw provider errors.
			slog.Error("email notification processing failed")
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
