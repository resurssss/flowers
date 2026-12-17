package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"

	"bloomy.local/services/catalog/internal/app"
)

// Reserve: the items are locked in id order (no deadlocks between two orders),
// then availability = stock - active reservations is checked for every line.
// The existing reservation is looked up after the lock, so two parallel calls
// with one order_id cannot both create it.
func (s *Store) Reserve(ctx context.Context, orderID string, lines []app.Line, expiresAt time.Time) (app.Reservation, []app.Shortage, error) {
	var (
		res   app.Reservation
		short []app.Shortage
	)
	ids := make([]string, len(lines))
	for i, l := range lines {
		ids[i] = l.ItemID
	}
	slices.Sort(ids)

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock first, read after. A row lock waited for is re-read by PostgreSQL,
		// but a subquery in the same statement (the reserved sum) keeps the
		// snapshot taken before the wait and misses the reservation the previous
		// holder of the lock just made: oversell under concurrent orders. The
		// second statement gets a fresh snapshot (READ COMMITTED).
		if _, err := tx.Exec(ctx, `SELECT 1 FROM items WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE`, ids); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+cols+` FROM items WHERE id = ANY($1::uuid[]) ORDER BY id`, ids)
		if err != nil {
			return err
		}
		locked, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Item, error) { return scan(r) })
		if err != nil {
			return err
		}

		res, err = reservation(ctx, tx, orderID)
		if err == nil {
			return nil // repeated call: the same reservation
		}
		if !errors.Is(err, app.ErrNotFound) {
			return err
		}

		byID := map[string]app.Item{}
		for _, it := range locked {
			byID[it.ID] = it
		}
		for _, l := range lines {
			it, ok := byID[l.ItemID]
			available := it.Stock - it.Reserved
			if !ok || !it.IsActive {
				available = 0
			}
			if available < l.Qty {
				short = append(short, app.Shortage{ItemID: l.ItemID, Name: it.Name, Requested: l.Qty, Available: max(available, 0)})
			}
		}
		if len(short) > 0 {
			return nil // nothing is saved
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO reservations (order_id, status, expires_at) VALUES ($1, 'active', $2)`, orderID, expiresAt); err != nil {
			return err
		}
		res = app.Reservation{OrderID: orderID, Status: "active", ExpiresAt: expiresAt}
		for _, l := range lines {
			it := byID[l.ItemID]
			if _, err := tx.Exec(ctx,
				`INSERT INTO reservation_items (order_id, item_id, qty, price, name) VALUES ($1, $2, $3, $4, $5)`,
				orderID, it.ID, l.Qty, it.Price, it.Name); err != nil {
				return err
			}
			res.Items = append(res.Items, app.ReservedLine{ItemID: it.ID, Name: it.Name, Price: it.Price, Qty: l.Qty})
		}
		// Availability changed: the cached shop window must be dropped.
		return touch(ctx, tx, ids)
	})
	if err != nil {
		return app.Reservation{}, nil, err
	}
	return res, short, nil
}

// reservation reads a reservation with its lines, locking it.
func reservation(ctx context.Context, tx pgx.Tx, orderID string) (app.Reservation, error) {
	r := app.Reservation{OrderID: orderID}
	err := tx.QueryRow(ctx, `SELECT status, expires_at FROM reservations WHERE order_id = $1 FOR UPDATE`, orderID).
		Scan(&r.Status, &r.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, app.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	rows, err := tx.Query(ctx,
		`SELECT item_id, name, price, qty FROM reservation_items WHERE order_id = $1 ORDER BY item_id`, orderID)
	if err != nil {
		return r, err
	}
	r.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.ReservedLine, error) {
		var l app.ReservedLine
		return l, row.Scan(&l.ItemID, &l.Name, &l.Price, &l.Qty)
	})
	return r, err
}

func itemIDs(r app.Reservation) []string {
	ids := make([]string, len(r.Items))
	for i, l := range r.Items {
		ids[i] = l.ItemID
	}
	return ids
}

// touch bumps the version of the items and adds catalog.item_changed for each,
// in the same transaction (outbox).
func touch(ctx context.Context, tx pgx.Tx, ids []string) error {
	// Lock in id order first, the same order Reserve uses.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM items WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE`, ids); err != nil {
		return err
	}
	rows, err := tx.Query(ctx,
		`UPDATE items SET version = version + 1, updated_at = now() WHERE id = ANY($1::uuid[]) RETURNING `+cols, ids)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app.Item, error) { return scan(r) })
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := changed(ctx, tx, it); err != nil {
			return err
		}
	}
	return nil
}

// Paid writes the stock off. The reservation may already be expired: after
// payment (pivot) the order goes only forward, so the flowers are taken anyway;
// GREATEST keeps the stock from going below zero if the florist lowered it.
func (s *Store) Paid(ctx context.Context, env events.Envelope, orderID string) (bool, error) {
	return inbox.Handle(ctx, s.pool, env, func(ctx context.Context, tx pgx.Tx) error {
		r, err := reservation(ctx, tx, orderID)
		if errors.Is(err, app.ErrNotFound) {
			return nil // no reservation: nothing to write off
		}
		if err != nil {
			return err
		}
		if r.Status != "active" && r.Status != "expired" {
			return nil // already confirmed or released
		}
		for _, l := range r.Items {
			if _, err := tx.Exec(ctx, `UPDATE items SET stock = GREATEST(stock - $2, 0) WHERE id = $1`, l.ItemID, l.Qty); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE reservations SET status = 'confirmed' WHERE order_id = $1`, orderID); err != nil {
			return err
		}
		return touch(ctx, tx, itemIDs(r))
	})
}

// Cancelled releases the reservation. A confirmed one (the order was paid)
// returns its flowers to stock when restock is set (scenario 7).
func (s *Store) Cancelled(ctx context.Context, env events.Envelope, orderID string, restock bool) (bool, error) {
	return inbox.Handle(ctx, s.pool, env, func(ctx context.Context, tx pgx.Tx) error {
		r, err := reservation(ctx, tx, orderID)
		if errors.Is(err, app.ErrNotFound) {
			return nil // cancelled before anything was reserved (scenario 5)
		}
		if err != nil {
			return err
		}
		switch r.Status {
		case "released":
			return nil
		case "confirmed":
			if restock {
				for _, l := range r.Items {
					if _, err := tx.Exec(ctx, `UPDATE items SET stock = stock + $2 WHERE id = $1`, l.ItemID, l.Qty); err != nil {
						return err
					}
				}
			}
		case "active", "expired":
		default:
			return fmt.Errorf("reservation %s: unknown status %q", orderID, r.Status)
		}
		if _, err := tx.Exec(ctx, `UPDATE reservations SET status = 'released' WHERE order_id = $1`, orderID); err != nil {
			return err
		}
		return touch(ctx, tx, itemIDs(r))
	})
}

// Expire turns the timeout into an explicit state.
func (s *Store) Expire(ctx context.Context, now time.Time) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`WITH e AS (
			   UPDATE reservations SET status = 'expired'
			   WHERE status = 'active' AND expires_at <= $1
			   RETURNING order_id)
			 SELECT count(DISTINCT e.order_id), COALESCE(array_agg(DISTINCT ri.item_id::text), '{}')
			 FROM e JOIN reservation_items ri USING (order_id)`, now)
		if err != nil {
			return err
		}
		var ids []string
		if rows.Next() {
			if err := rows.Scan(&n, &ids); err != nil {
				rows.Close()
				return err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		slices.Sort(ids)
		return touch(ctx, tx, ids)
	})
	return n, err
}
