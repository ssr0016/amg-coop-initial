package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/notifications"
)

func (s *Store) RequestPasswordReset(ctx context.Context, email string, hash []byte, message notifications.Message) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var accountID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE email=$1 AND status='approved' FOR UPDATE`, email).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var expires time.Time
	err = tx.QueryRowContext(ctx, `
INSERT INTO password_reset_requests (account_id, token_hash, expires_at)
VALUES ($1,$2,now()+interval '30 minutes')
ON CONFLICT (account_id) DO UPDATE SET token_hash=EXCLUDED.token_hash, requested_at=now(), expires_at=EXCLUDED.expires_at
WHERE password_reset_requests.requested_at < now()-interval '1 minute'
RETURNING expires_at`, accountID, hash).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	message.ExpiresAt = &expires
	if err = notifications.Queue(ctx, tx, message); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ResetPassword(ctx context.Context, hash []byte, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var accountID string
	err = tx.QueryRowContext(ctx, `SELECT account_id FROM password_reset_requests WHERE token_hash=$1`, hash).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrInvalidInput
	}
	if err != nil {
		return err
	}
	// Match the account-first lock order of session creation and reset requests.
	err = tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND status='approved' FOR UPDATE`, accountID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrInvalidInput
	}
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `DELETE FROM password_reset_requests WHERE account_id=$1 AND token_hash=$2 AND expires_at > clock_timestamp() RETURNING account_id`, accountID, hash).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrInvalidInput
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET password_hash=$2, credential_version=credential_version+1 WHERE id=$1`, accountID, passwordHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id=$1`, accountID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE refresh_families SET revoked=true WHERE account_id=$1 AND NOT revoked`, accountID); err != nil {
		return err
	}
	return tx.Commit()
}
