// Package store has the SQL of order_db. Nothing else talks to the database.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Item is a position of an order: a snapshot of the catalog item at the moment
// of the reservation.
type Item struct {
	ItemID string
	Type   string
	Name   string
	Price  int64 // kopecks per piece
	Qty    int
}

// Order is a row of orders with its items.
type Order struct {
	ID             string
	UserID         string
	Status         string
	RefundStatus   string
	Fulfillment    string
	ItemsTotal     int64
	Discount       int64
	DeliveryPrice  int64
	Total          int64
	PromoCode      string
	AddressText    string
	RecipientName  string
	RecipientPhone string
	DeliveryDate   time.Time // a date, UTC midnight
	Slot           string
	CardText       string
	CancelReason   string
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time

	Items []Item
}

// HistoryEntry is a row of order_status_history.
type HistoryEntry struct {
	From  string // empty for the first entry
	To    string
	Actor string
	At    time.Time
}

// Saga steps (saga_state.step).
const (
	StepReserving      = "reserving"
	StepPayment        = "payment"
	StepPaymentPending = "payment_pending"
	StepPaymentTimeout = "payment_timeout"
	StepDone           = "done"
)

// Saga is a row of saga_state.
type Saga struct {
	OrderID   string
	Step      string
	Attempts  int
	Deadline  time.Time
	LastError string
}

// Promo is a row of promo_codes.
type Promo struct {
	Code       string
	Percent    int
	Active     bool
	ValidUntil *time.Time
}

// ListFilter selects orders for GET /orders.
type ListFilter struct {
	UserID string // empty: all users (the florist)
	Status string // empty: any
	// PaidOnly hides orders that were never paid: waiting for payment, payment
	// timeout, cancelled before payment. A paid order cancelled later stays (refund_status is not none).
	PaidOnly bool
	Limit    int
	Offset   int
}

// Reader is the part of a pool or a transaction that reads.
type Reader interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store runs the queries on a pool.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Pool is the underlying pool (reads outside a transaction, the inbox).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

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

const orderColumns = `id::text, user_id::text, status, refund_status, fulfillment, items_total, discount,
	delivery_price, total, promo_code, address_text, recipient_name, recipient_phone, delivery_date, slot,
	card_text, cancel_reason, version, created_at, updated_at`

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.UserID, &o.Status, &o.RefundStatus, &o.Fulfillment, &o.ItemsTotal, &o.Discount,
		&o.DeliveryPrice, &o.Total, &o.PromoCode, &o.AddressText, &o.RecipientName, &o.RecipientPhone,
		&o.DeliveryDate, &o.Slot, &o.CardText, &o.CancelReason, &o.Version, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

// InsertOrder stores a new order (without items).
func InsertOrder(ctx context.Context, tx pgx.Tx, o Order) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO orders (id, user_id, status, refund_status, fulfillment, items_total, discount, delivery_price,
			total, promo_code, address_text, recipient_name, recipient_phone, delivery_date, slot, card_text,
			cancel_reason, version)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::date, $15, $16, $17, $18)`,
		o.ID, o.UserID, o.Status, o.RefundStatus, o.Fulfillment, o.ItemsTotal, o.Discount, o.DeliveryPrice,
		o.Total, o.PromoCode, o.AddressText, o.RecipientName, o.RecipientPhone, o.DeliveryDate.Format(time.DateOnly),
		o.Slot, o.CardText, o.CancelReason, o.Version)
	return err
}

// SaveOrder writes the fields that change during the life of an order and
// sets o.UpdatedAt to the stored time, so the answer shows it.
func SaveOrder(ctx context.Context, tx pgx.Tx, o *Order) error {
	return tx.QueryRow(ctx, `
		UPDATE orders SET status = $2, refund_status = $3, items_total = $4, discount = $5, delivery_price = $6,
			total = $7, promo_code = $8, cancel_reason = $9, version = $10, updated_at = now()
		WHERE id = $1::uuid
		RETURNING updated_at`,
		o.ID, o.Status, o.RefundStatus, o.ItemsTotal, o.Discount, o.DeliveryPrice, o.Total, o.PromoCode,
		o.CancelReason, o.Version).Scan(&o.UpdatedAt)
}

// ReplaceItems writes the snapshot of the composition.
func ReplaceItems(ctx context.Context, tx pgx.Tx, orderID string, items []Item) error {
	if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE order_id = $1::uuid`, orderID); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items (order_id, item_id, type, name, price, qty)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)`,
			orderID, it.ItemID, it.Type, it.Name, it.Price, it.Qty); err != nil {
			return err
		}
	}
	return nil
}

// GetOrder reads an order with its items. found is false when there is none.
func GetOrder(ctx context.Context, q Reader, id string) (Order, bool, error) {
	return getOrder(ctx, q, id, "")
}

// LockOrder is GetOrder with a row lock; q must be a transaction.
func LockOrder(ctx context.Context, tx pgx.Tx, id string) (Order, bool, error) {
	return getOrder(ctx, tx, id, " FOR UPDATE")
}

func getOrder(ctx context.Context, q Reader, id, suffix string) (Order, bool, error) {
	o, err := scanOrder(q.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1::uuid`+suffix, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, false, nil
	}
	if err != nil {
		return Order{}, false, err
	}
	items, err := itemsOf(ctx, q, []string{id})
	if err != nil {
		return Order{}, false, err
	}
	o.Items = items[id]
	return o, true, nil
}

func itemsOf(ctx context.Context, q Reader, ids []string) (map[string][]Item, error) {
	rows, err := q.Query(ctx, `
		SELECT order_id::text, item_id::text, type, name, price, qty
		FROM order_items WHERE order_id = ANY($1::uuid[]) ORDER BY type, name, item_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Item{}
	for rows.Next() {
		var oid string
		var it Item
		if err := rows.Scan(&oid, &it.ItemID, &it.Type, &it.Name, &it.Price, &it.Qty); err != nil {
			return nil, err
		}
		out[oid] = append(out[oid], it)
	}
	return out, rows.Err()
}

// ListOrders returns orders newest first, with their items.
func ListOrders(ctx context.Context, q Reader, f ListFilter) ([]Order, error) {
	rows, err := q.Query(ctx, `
		SELECT `+orderColumns+` FROM orders
		WHERE ($1 = '' OR user_id = NULLIF($1, '')::uuid)
		  AND ($2 = '' OR status = $2)
		  AND status <> 'reserving'
		  AND (NOT $5 OR status IN ('paid', 'assembling', 'assembled', 'handed_over', 'delivered', 'picked_up')
		       OR (status = 'cancelled' AND refund_status <> 'none'))
		ORDER BY created_at DESC, id
		LIMIT $3 OFFSET $4`, f.UserID, f.Status, f.Limit, f.Offset, f.PaidOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orders []Order
	var ids []string
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
		ids = append(ids, o.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(orders) == 0 {
		return orders, nil
	}
	items, err := itemsOf(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		orders[i].Items = items[orders[i].ID]
	}
	return orders, nil
}

// AddHistory records a status change; from is empty for the first one.
func AddHistory(ctx context.Context, tx pgx.Tx, orderID, from, to, actor string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO order_status_history (order_id, from_status, to_status, actor)
		VALUES ($1::uuid, NULLIF($2, ''), $3, $4)`, orderID, from, to, actor)
	return err
}

// History returns the status changes of an order, oldest first.
func History(ctx context.Context, q Reader, orderID string) ([]HistoryEntry, error) {
	rows, err := q.Query(ctx, `
		SELECT COALESCE(from_status, ''), to_status, actor, at
		FROM order_status_history WHERE order_id = $1::uuid ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(&h.From, &h.To, &h.Actor, &h.At); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ClaimKey binds the idempotency key of the user to the order. claimed is false
// when the key is taken; existing is then the order it belongs to.
func ClaimKey(ctx context.Context, tx pgx.Tx, userID, key, orderID string) (claimed bool, existing string, err error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO idempotency_keys (user_id, key, order_id) VALUES ($1::uuid, $2, $3::uuid)
		ON CONFLICT (user_id, key) DO NOTHING`, userID, key, orderID)
	if err != nil {
		return false, "", err
	}
	if tag.RowsAffected() == 1 {
		return true, "", nil
	}
	err = tx.QueryRow(ctx, `SELECT order_id::text FROM idempotency_keys WHERE user_id = $1::uuid AND key = $2`, userID, key).Scan(&existing)
	return false, existing, err
}

// SetSaga creates or moves the saga of an order.
func SetSaga(ctx context.Context, q Executor, s Saga) error {
	_, err := q.Exec(ctx, `
		INSERT INTO saga_state (order_id, step, attempts, deadline, last_error)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (order_id) DO UPDATE SET step = EXCLUDED.step, attempts = EXCLUDED.attempts,
			deadline = EXCLUDED.deadline, last_error = EXCLUDED.last_error`,
		s.OrderID, s.Step, s.Attempts, s.Deadline, s.LastError)
	return err
}

// Executor is satisfied by pgx.Tx and *pgxpool.Pool.
type Executor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ClaimDueSagas takes up to limit sagas whose deadline has passed at the moment
// now and pushes their deadline by lease, so no other replica takes them while
// this one works. Rows locked by a replica that claims at the same moment are
// skipped.
func (s *Store) ClaimDueSagas(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]Saga, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE saga_state SET deadline = $1::timestamptz + make_interval(secs => $2), attempts = attempts + 1
		WHERE order_id IN (
			SELECT order_id FROM saga_state
			WHERE step <> 'done' AND deadline <= $1::timestamptz
			ORDER BY deadline LIMIT $3
			FOR UPDATE SKIP LOCKED)
		RETURNING order_id::text, step, attempts, deadline, last_error`, now, lease.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Saga
	for rows.Next() {
		var g Saga
		if err := rows.Scan(&g.OrderID, &g.Step, &g.Attempts, &g.Deadline, &g.LastError); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetPromo reads a promo code; found is false when there is none.
func GetPromo(ctx context.Context, q Reader, code string) (Promo, bool, error) {
	var p Promo
	err := q.QueryRow(ctx, `SELECT code, percent, active, valid_until FROM promo_codes WHERE code = $1`, code).
		Scan(&p.Code, &p.Percent, &p.Active, &p.ValidUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return Promo{}, false, nil
	}
	return p, err == nil, err
}

// FinishSaga marks the saga of the order as done: the worker leaves it alone.
func FinishSaga(ctx context.Context, tx pgx.Tx, orderID string) error {
	_, err := tx.Exec(ctx, `UPDATE saga_state SET step = 'done' WHERE order_id = $1::uuid`, orderID)
	return err
}
