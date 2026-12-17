// Package store has the SQL of account_db. Nothing else talks to the database.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/domain"

	"bloomy.local/services/account/internal/app"
)

// Store implements app.Store with PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a connection pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ app.Store = (*Store)(nil)

// mapErr turns "no rows" into app.ErrNotFound and a unique violation into app.ErrConflict
// (app.ErrPhoneTaken for the phone).
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.ConstraintName == "users_phone_key" {
			return app.ErrPhoneTaken
		}
		return app.ErrConflict
	}
	return err
}

// mustAffect reports app.ErrNotFound when an UPDATE or DELETE touched no row.
func mustAffect(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return app.ErrNotFound
	}
	return nil
}

const userCols = `id, name, COALESCE(phone, ''), email, password_hash, role, status, created_at`

func scanUser(row pgx.Row) (app.User, error) {
	var u app.User
	err := row.Scan(&u.ID, &u.Name, &u.Phone, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.CreatedAt)
	return u, mapErr(err)
}

func (s *Store) CreatePending(ctx context.Context, u app.User, c app.Code) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM users WHERE status = $1 AND (email = $2 OR phone = $3)`,
			domain.UserPending, u.Email, u.Phone); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, name, phone, email, password_hash, role, status)
			 VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7)`,
			u.ID, u.Name, u.Phone, u.Email, u.PasswordHash, u.Role, u.Status); err != nil {
			return mapErr(err)
		}
		return insertCode(ctx, tx, c)
	})
}

func (s *Store) UserByEmail(ctx context.Context, email string) (app.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, email))
}

func (s *Store) UserByID(ctx context.Context, id string) (app.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (s *Store) UpsertStaff(ctx context.Context, u app.User) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO users (id, name, email, password_hash, role, status)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (email) DO UPDATE
		 SET password_hash = EXCLUDED.password_hash, role = EXCLUDED.role, status = EXCLUDED.status`,
		u.ID, u.Name, u.Email, u.PasswordHash, u.Role, u.Status)
	return mapErr(err)
}

func (s *Store) ActivateUser(ctx context.Context, id string) error {
	return mustAffect(s.pool.Exec(ctx, `UPDATE users SET status = $2 WHERE id = $1`, id, domain.UserActive))
}

func (s *Store) UpdatePassword(ctx context.Context, id, hash string) error {
	return mustAffect(s.pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, hash))
}

func (s *Store) UpdateEmail(ctx context.Context, id, email string) error {
	return mustAffect(s.pool.Exec(ctx, `UPDATE users SET email = $2 WHERE id = $1`, id, email))
}

func (s *Store) UpdateProfile(ctx context.Context, id, name, phone string) error {
	return mustAffect(s.pool.Exec(ctx,
		`UPDATE users SET name = $2, phone = NULLIF($3, '') WHERE id = $1`, id, name, phone))
}

// ---- codes ----

func insertCode(ctx context.Context, tx pgx.Tx, c app.Code) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM email_codes WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
		c.UserID, c.Purpose); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO email_codes (id, user_id, purpose, code_hash, new_email, created_at, expires_at)
		 VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7)`,
		c.ID, c.UserID, c.Purpose, c.Hash, c.NewEmail, c.CreatedAt, c.ExpiresAt)
	return err
}

func (s *Store) SaveCode(ctx context.Context, c app.Code) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return insertCode(ctx, tx, c) })
}

func (s *Store) ActiveCode(ctx context.Context, userID, purpose string, now time.Time) (app.Code, error) {
	var c app.Code
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, purpose, code_hash, COALESCE(new_email, ''), created_at, expires_at
		 FROM email_codes
		 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3
		 ORDER BY expires_at DESC LIMIT 1`,
		userID, purpose, now).Scan(&c.ID, &c.UserID, &c.Purpose, &c.Hash, &c.NewEmail, &c.CreatedAt, &c.ExpiresAt)
	return c, mapErr(err)
}

// SpendAttempt increments attempts in one statement, so parallel guesses
// cannot go past the limit.
func (s *Store) SpendAttempt(ctx context.Context, codeID string, limit int) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE email_codes SET attempts = attempts + 1 WHERE id = $1 AND attempts < $2`, codeID, limit)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// UseCode marks the code used; a code that is already used is not found, so
// the same code cannot be accepted twice.
func (s *Store) UseCode(ctx context.Context, codeID string, now time.Time) error {
	return mustAffect(s.pool.Exec(ctx,
		`UPDATE email_codes SET used_at = $2 WHERE id = $1 AND used_at IS NULL`, codeID, now))
}

// ---- addresses ----

func (s *Store) Addresses(ctx context.Context, userID string) ([]app.Address, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, label, address_text, recipient_name, recipient_phone, comment
		 FROM addresses WHERE user_id = $1 ORDER BY label, id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Address, error) {
		var a app.Address
		err := r.Scan(&a.ID, &a.Label, &a.AddressText, &a.RecipientName, &a.RecipientPhone, &a.Comment)
		return a, err
	})
}

func (s *Store) CreateAddress(ctx context.Context, userID string, a app.Address) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO addresses (id, user_id, label, address_text, recipient_name, recipient_phone, comment)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		a.ID, userID, a.Label, a.AddressText, a.RecipientName, a.RecipientPhone, a.Comment)
	return mapErr(err)
}

func (s *Store) UpdateAddress(ctx context.Context, userID string, a app.Address) error {
	return mustAffect(s.pool.Exec(ctx,
		`UPDATE addresses SET label = $3, address_text = $4, recipient_name = $5, recipient_phone = $6, comment = $7
		 WHERE id = $1 AND user_id = $2`,
		a.ID, userID, a.Label, a.AddressText, a.RecipientName, a.RecipientPhone, a.Comment))
}

func (s *Store) DeleteAddress(ctx context.Context, userID, id string) error {
	return mustAffect(s.pool.Exec(ctx, `DELETE FROM addresses WHERE id = $1 AND user_id = $2`, id, userID))
}
