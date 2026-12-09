// Package store has the SQL of payment_db. Nothing else talks to the database.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Payment is a row of payments.
type Payment struct {
	OrderID     string
	Amount      int64
	Status      string
	ProviderRef string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Flags are the demo switches of payment_flags.
type Flags struct {
	Fail bool
	Slow bool
}

// Store runs the queries on a pool.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Tx runs fn in a transaction: commit when fn returns nil, rollback otherwise.
func (s *Store) Tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const columns = `order_id::text, amount, status, provider_ref, created_at, updated_at`

func scan(row pgx.Row) (Payment, error) {
	var p Payment
	err := row.Scan(&p.OrderID, &p.Amount, &p.Status, &p.ProviderRef, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// Insert stores a new payment. inserted is false when the order already has one.
func Insert(ctx context.Context, tx pgx.Tx, p Payment) (inserted bool, err error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO payments (order_id, amount, status, provider_ref)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (order_id) DO NOTHING`,
		p.OrderID, p.Amount, p.Status, p.ProviderRef)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Lock reads the payment of the order and locks the row until the end of the
// transaction. found is false when there is none.
func Lock(ctx context.Context, tx pgx.Tx, orderID string) (p Payment, found bool, err error) {
	p, err = scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM payments WHERE order_id = $1::uuid FOR UPDATE`, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, false, nil
	}
	return p, err == nil, err
}

// SetStatus changes the status of a payment.
func SetStatus(ctx context.Context, tx pgx.Tx, orderID, status string) error {
	_, err := tx.Exec(ctx, `UPDATE payments SET status = $2, updated_at = now() WHERE order_id = $1::uuid`, orderID, status)
	return err
}

// LockPendingOlderThan returns pending payments created before the cutoff and
// locks them; rows locked by another replica are skipped.
func LockPendingOlderThan(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int) ([]Payment, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+columns+` FROM payments
		WHERE status = 'pending' AND created_at < $1
		ORDER BY created_at
		LIMIT $2
		FOR UPDATE SKIP LOCKED`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Payment
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetFlags reads both demo flags.
func GetFlags(ctx context.Context, q Reader) (Flags, error) {
	rows, err := q.Query(ctx, `SELECT name, enabled FROM payment_flags`)
	if err != nil {
		return Flags{}, err
	}
	defer rows.Close()
	var f Flags
	for rows.Next() {
		var name string
		var on bool
		if err := rows.Scan(&name, &on); err != nil {
			return Flags{}, err
		}
		switch name {
		case "payment_fail":
			f.Fail = on
		case "payment_slow":
			f.Slow = on
		}
	}
	return f, rows.Err()
}

// Reader is the part of Querier that reads; the pool and a transaction both fit.
type Reader interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// SetFlag switches one flag.
func (s *Store) SetFlag(ctx context.Context, name string, enabled bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE payment_flags SET enabled = $2 WHERE name = $1`, name, enabled)
	return err
}

// Flags reads both flags from the pool.
func (s *Store) Flags(ctx context.Context) (Flags, error) { return GetFlags(ctx, s.pool) }
