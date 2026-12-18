package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"amg-ecommerce/backend/pkg/identity/accesscontrol"
	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/identity/user"
	"amg-ecommerce/backend/pkg/notifications"
)

const fields = "id::text,name,email,COALESCE(member_id,''),contact,role,status,credential_version"

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type scanner interface{ Scan(...any) error }

func scanUser(row scanner, extra ...any) (user.User, error) {
	var account user.User
	err := row.Scan(append([]any{&account.ID, &account.Name, &account.Email, &account.MemberID, &account.Contact, &account.Role, &account.Status, &account.CredentialVersion}, extra...)...)
	return account, err
}

func (s *Store) Create(ctx context.Context, account user.User, username, hash string, seed bool) error {
	query := `INSERT INTO accounts (name,email,member_id,contact,role,status,username,password_hash,bootstrap_admin)
 VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,NULLIF($7,''),$8,$9)`
	if seed {
		query += " ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email WHERE accounts.bootstrap_admin"
	}
	result, err := s.db.ExecContext(ctx, query, account.Name, account.Email, account.MemberID, account.Contact, account.Role, account.Status, username, hash, seed)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return auth.ErrConflict
	}
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return auth.ErrConflict
	}
	return err
}

func (s *Store) FindByLogin(ctx context.Context, login string) (user.User, string, error) {
	var hash string
	account, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+fields+",password_hash FROM accounts WHERE email=$1 OR username=$1", login), &hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = auth.ErrNotFound
	}
	return account, hash, err
}

func (s *Store) Members(ctx context.Context) ([]user.User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+fields+" FROM accounts WHERE role='member' ORDER BY (status='pending') DESC,name,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]user.User, 0)
	for rows.Next() {
		account, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

func (s *Store) Review(ctx context.Context, id, status string) (user.User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return user.User{}, err
	}
	defer tx.Rollback()
	account, err := scanUser(tx.QueryRowContext(ctx, `UPDATE accounts SET status=$2
 WHERE id::text=$1 AND role='member' AND status='pending' RETURNING `+fields, id, status))
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, auth.ErrReviewed
	}
	if err != nil {
		return user.User{}, err
	}
	body := "Your AMG Co-op Market membership application was declined. Contact the cooperative admin for assistance."
	if status == user.Approved {
		body = "Your AMG Co-op Market membership application was approved. You can now sign in and shop."
	}
	err = notifications.Queue(ctx, tx, notifications.Message{
		Key:       "member-reviewed/" + account.ID,
		Recipient: account.Email,
		Subject:   "AMG Co-op Market membership decision",
		Body:      body,
	})
	if err != nil {
		return user.User{}, err
	}
	return account, tx.Commit()
}

func (s *Store) AssignRole(ctx context.Context, actorID, id, role string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize role assignments before locking accounts involved in the change.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1095583538)"); err != nil {
		return err
	}
	var actorRole string
	err = tx.QueryRowContext(ctx, "SELECT role FROM accounts WHERE id=$1 AND status='approved' FOR UPDATE", actorID).Scan(&actorRole)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrForbidden
	}
	if err != nil {
		return err
	}
	if !accesscontrol.Allows(actorRole, accesscontrol.AssignRole) {
		return auth.ErrForbidden
	}
	var current, status string
	var protected bool
	err = tx.QueryRowContext(ctx, "SELECT role,status,bootstrap_admin FROM accounts WHERE id=$1 FOR UPDATE", id).Scan(&current, &status, &protected)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != user.Approved {
		return auth.ErrRoleConflict
	}
	if current == role {
		return tx.Commit()
	}
	if protected {
		return auth.ErrRoleConflict
	}
	if _, err := tx.ExecContext(ctx, "UPDATE accounts SET role=$2 WHERE id=$1", id, role); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=$1", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE refresh_families SET revoked=true WHERE account_id=$1 AND NOT revoked", id); err != nil {
		return err
	}
	return tx.Commit()
}

func lockApproved(ctx context.Context, tx *sql.Tx, account user.User) error {
	var role string
	var version int64
	err := tx.QueryRowContext(ctx, "SELECT role,credential_version FROM accounts WHERE id=$1 AND status='approved' FOR UPDATE", account.ID).Scan(&role, &version)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != account.Role || version != account.CredentialVersion)) {
		return auth.ErrUnauthorized
	}
	return err
}

func (s *Store) SaveSession(ctx context.Context, account user.User, hash, prior []byte, expires time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockApproved(ctx, tx, account); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=$1", prior); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions (token_hash,account_id,expires_at) VALUES ($1,$2,$3)", hash, account.ID, expires); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FindSession(ctx context.Context, hash []byte) (user.User, error) {
	return authenticatedUser(s.db.QueryRowContext(ctx, "SELECT "+fields+` FROM accounts
 WHERE status='approved' AND id=(SELECT account_id FROM sessions WHERE token_hash=$1 AND expires_at > now())`, hash))
}

func (s *Store) RevokeSession(ctx context.Context, hash []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=$1", hash)
	return err
}

func (s *Store) SaveRefresh(ctx context.Context, account user.User, hash []byte, expires time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := lockApproved(ctx, tx, account); err != nil {
		return 0, err
	}
	var family int64
	err = tx.QueryRowContext(ctx, `WITH family AS (
 INSERT INTO refresh_families (account_id,expires_at) VALUES ($1,$2) RETURNING id
) INSERT INTO refresh_tokens (hash,family_id) SELECT $3,id FROM family RETURNING family_id`, account.ID, expires, hash).Scan(&family)
	if err != nil {
		return 0, err
	}
	return family, tx.Commit()
}

func (s *Store) RotateRefresh(ctx context.Context, current, next []byte) (user.User, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return user.User{}, 0, err
	}
	defer tx.Rollback()
	var family int64
	err = tx.QueryRowContext(ctx, `SELECT f.id FROM refresh_families f JOIN refresh_tokens t ON t.family_id=f.id
 WHERE t.hash=$1 AND NOT f.revoked AND f.expires_at > clock_timestamp() FOR UPDATE OF f`, current).Scan(&family)
	if errors.Is(err, sql.ErrNoRows) {
		return user.User{}, 0, auth.ErrUnauthorized
	}
	if err != nil {
		return user.User{}, 0, err
	}
	// Read again after acquiring the family lock so a concurrent rotation is visible.
	var consumed bool
	if err := tx.QueryRowContext(ctx, "SELECT consumed FROM refresh_tokens WHERE hash=$1", current).Scan(&consumed); err != nil {
		return user.User{}, 0, err
	}
	account, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+fields+` FROM accounts
 WHERE id=(SELECT account_id FROM refresh_families WHERE id=$1)`, family))
	if err != nil {
		return user.User{}, 0, err
	}
	if consumed || account.Status != user.Approved {
		if _, err := tx.ExecContext(ctx, "UPDATE refresh_families SET revoked=true WHERE id=$1", family); err != nil {
			return user.User{}, 0, err
		}
		if err := tx.Commit(); err != nil {
			return user.User{}, 0, err
		}
		return user.User{}, 0, auth.ErrUnauthorized
	}
	if _, err := tx.ExecContext(ctx, "UPDATE refresh_tokens SET consumed=true WHERE hash=$1", current); err != nil {
		return user.User{}, 0, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO refresh_tokens (hash,family_id) VALUES ($1,$2)", next, family); err != nil {
		return user.User{}, 0, err
	}
	return account, family, tx.Commit()
}

func (s *Store) FindRefreshFamily(ctx context.Context, id string, family int64) (user.User, error) {
	return authenticatedUser(s.db.QueryRowContext(ctx, "SELECT "+fields+` FROM accounts
 WHERE id=$1 AND status='approved' AND id=(SELECT account_id FROM refresh_families WHERE id=$2 AND NOT revoked AND expires_at > now())`, id, family))
}

func authenticatedUser(row scanner) (user.User, error) {
	account, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		err = auth.ErrUnauthorized
	}
	return account, err
}

func (s *Store) RevokeRefresh(ctx context.Context, hash []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE refresh_families SET revoked=true
 WHERE id=(SELECT family_id FROM refresh_tokens WHERE hash=$1)`, hash)
	return err
}
