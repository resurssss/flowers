// Package store has the SQL of catalog_db. Nothing else talks to the database.
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/outbox"

	"bloomy.local/services/catalog/internal/app"
)

// Store implements app.Store with PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a connection pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ app.Store = (*Store)(nil)

// reserved is how many units active, unexpired reservations hold.
const reserved = `COALESCE((SELECT sum(ri.qty) FROM reservation_items ri JOIN reservations r USING (order_id)
	 WHERE ri.item_id = items.id AND r.status = 'active' AND r.expires_at > now()), 0)::int`

const cols = `id, type, name, description, price, stock, ` + reserved + `, attributes, photo_key, is_active, version, updated_at`

func scan(row pgx.Row) (app.Item, error) {
	var it app.Item
	err := row.Scan(&it.ID, &it.Type, &it.Name, &it.Description, &it.Price, &it.Stock, &it.Reserved,
		&it.Attributes, &it.PhotoKey, &it.IsActive, &it.Version, &it.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, app.ErrNotFound
	}
	return it, err
}

func (s *Store) List(ctx context.Context, typ string, onlyActive bool) ([]app.Item, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+cols+` FROM items
		 WHERE ($1 = '' OR type = $1) AND (is_active OR NOT $2)
		 ORDER BY array_position(ARRAY['flower','wrapping','ribbon','addon'], type), name`,
		typ, onlyActive)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Item, error) { return scan(r) })
}

func (s *Store) Get(ctx context.Context, id string) (app.Item, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM items WHERE id = $1`, id))
}

// changed adds catalog.item_changed to the outbox in the transaction tx.
func changed(ctx context.Context, tx pgx.Tx, it app.Item) error {
	env, err := events.NewEnvelope(ctx, events.CatalogItemChanged,
		events.CatalogItemChangedPayload{ItemID: it.ID, Version: it.Version})
	if err != nil {
		return err
	}
	return outbox.Add(ctx, tx, env)
}

func (s *Store) Create(ctx context.Context, it app.Item) (app.Item, error) {
	var out app.Item
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		out, err = scan(tx.QueryRow(ctx,
			`INSERT INTO items (id, type, name, description, price, stock, attributes, photo_key, is_active, version, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 1, $10)
			 RETURNING `+cols,
			it.ID, it.Type, it.Name, it.Description, it.Price, it.Stock, it.Attributes, it.PhotoKey, it.IsActive, it.UpdatedAt))
		if err != nil {
			return err
		}
		return changed(ctx, tx, out)
	})
	return out, err
}

func (s *Store) Update(ctx context.Context, id string, change func(*app.Item) error) (app.Item, error) {
	var out app.Item
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		it, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM items WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		if err := change(&it); err != nil {
			return err
		}
		out, err = scan(tx.QueryRow(ctx,
			`UPDATE items SET type = $2, name = $3, description = $4, price = $5, stock = $6,
			        attributes = $7, photo_key = $8, is_active = $9, updated_at = $10, version = version + 1
			 WHERE id = $1
			 RETURNING `+cols,
			id, it.Type, it.Name, it.Description, it.Price, it.Stock, it.Attributes, it.PhotoKey, it.IsActive, it.UpdatedAt))
		if err != nil {
			return err
		}
		return changed(ctx, tx, out)
	})
	return out, err
}
