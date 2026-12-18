package notifications

import (
	"context"
	"database/sql"
	"errors"
)

// LocalInbox is a controlled delivery adapter for local development. Acceptance
// is committed independently of the worker transaction, just as it would be at
// an external provider. The unique key makes acceptance durable and idempotent.
type LocalInbox struct{ DB *sql.DB }

func (inbox LocalInbox) Send(ctx context.Context, message Message) error {
	if message.EncryptedBody {
		return errors.New("encrypted message must be opened before delivery")
	}
	var accepted bool
	err := inbox.DB.QueryRowContext(ctx, `
INSERT INTO local_email_inbox (event_key, recipient, subject, body) VALUES ($1,$2,$3,$4)
ON CONFLICT (event_key) DO UPDATE SET event_key=EXCLUDED.event_key
WHERE local_email_inbox.recipient=EXCLUDED.recipient AND local_email_inbox.subject=EXCLUDED.subject AND local_email_inbox.body=EXCLUDED.body
RETURNING true`, message.Key, message.Recipient, message.Subject, message.Body).Scan(&accepted)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("email event key conflicts with an accepted payload")
	}
	return err
}
