package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/outbox"
	"bloomy.local/services/order/internal/store"
)

// Timings of the saga.
const (
	// ReserveStale: an order that stays in reserving this long lost its request
	// (a crash); the worker cancels it and releases the reservation.
	ReserveStale = time.Minute
	// PaymentStale: after this long in awaiting_payment without an answer the
	// worker asks Payment again (the call is idempotent).
	PaymentStale = time.Minute
	// PendingTimeout is how long a pending payment may take (board, 5b).
	PendingTimeout = 5 * time.Minute
	// VoidRetry is the pause between attempts to void when Payment is down.
	VoidRetry = 30 * time.Second
)

var (
	// ErrNotFound: no such order, or it belongs to someone else (404).
	ErrNotFound = errors.New("order not found")
	// ErrCancelNotAllowed: the order is already handed over, done or cancelled (409).
	ErrCancelNotAllowed = errors.New("the order cannot be cancelled in this status")
	// ErrPayNotAllowed: the order does not wait for a payment any more, so the bank page has nothing to answer (409).
	ErrPayNotAllowed = errors.New("the order is not waiting for payment")
	// ErrAdvanceNotAllowed: the florist cannot move the order from this status (409).
	ErrAdvanceNotAllowed = errors.New("the order cannot be moved from this status")
	// ErrPaymentUnavailable: Payment does not answer, so the payment cannot be voided (503).
	ErrPaymentUnavailable = errors.New("payment service is unavailable")
	// errBadTransition is a bug: the code asked for a move the state machine forbids.
	errBadTransition = errors.New("transition is not allowed by the state machine")
)

// Options of the service.
type Options struct {
	Location *time.Location
	Now      func() time.Time // default time.Now; tests set their own
}

// Service is the logic of Order.
type Service struct {
	pool     *pgxpool.Pool
	store    *store.Store
	catalog  Catalog
	payments Payments
	metrics  *Metrics
	log      *slog.Logger
	loc      *time.Location
	now      func() time.Time
}

// New creates the service. metrics may be nil (tests).
func New(pool *pgxpool.Pool, catalog Catalog, payments Payments, m *Metrics, log *slog.Logger, opt Options) *Service {
	if m == nil {
		m = NewMetrics(nil)
	}
	if opt.Location == nil {
		opt.Location = time.UTC
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	return &Service{
		pool: pool, store: store.New(pool), catalog: catalog, payments: payments,
		metrics: m, log: log, loc: opt.Location, now: opt.Now,
	}
}

// effects are the things to do after a transaction has committed (metrics): a
// rolled back transaction must not be counted.
type effects struct{ fns []func() }

func (e *effects) add(f func()) { e.fns = append(e.fns, f) }

func (e *effects) run() {
	for _, f := range e.fns {
		f()
	}
}

// tx runs fn in a transaction and the effects after the commit.
func (s *Service) tx(ctx context.Context, fn func(tx pgx.Tx, fx *effects) error) error {
	var fx effects
	err := s.store.Tx(ctx, func(tx pgx.Tx) error {
		fx = effects{}
		return fn(tx, &fx)
	})
	if err == nil {
		fx.run()
	}
	return err
}

// applyOpts refine a status change.
type applyOpts struct {
	cancelReason  string // for cancelled
	refund        string // new refund_status, empty: unchanged
	skipCancelled bool   // do not publish order.cancelled: nothing to release or return
}

// emit puts an event into the outbox of the transaction.
func emit(ctx context.Context, tx pgx.Tx, eventType string, payload any) error {
	env, err := events.NewEnvelope(ctx, eventType, payload)
	if err != nil {
		return err
	}
	return outbox.Add(ctx, tx, env)
}

func statusChanged(o *store.Order) events.OrderStatusChangedPayload {
	return events.OrderStatusChangedPayload{
		OrderID: o.ID, UserID: o.UserID, Status: o.Status, RefundStatus: o.RefundStatus,
		Fulfillment: o.Fulfillment, Version: o.Version,
	}
}

// apply moves the order to a new status in the caller's transaction (board,
// 5b): status, version + 1, a history row and order.status_changed for the
// SSE. Paying also publishes order.paid, cancelling publishes order.cancelled
// (restock when the order was paid). The order must be locked by the caller.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, fx *effects, o *store.Order, to, actor string, opt applyOpts) error {
	from := o.Status
	if !CanTransition(from, to, o.Fulfillment) {
		return errors.Join(errBadTransition, errors.New(from+" -> "+to))
	}
	o.Status = to
	o.Version++
	if opt.refund != "" {
		o.RefundStatus = opt.refund
	}
	if to == domain.OrderCancelled {
		o.CancelReason = opt.cancelReason
	}
	if err := store.SaveOrder(ctx, tx, *o); err != nil {
		return err
	}
	if err := store.AddHistory(ctx, tx, o.ID, from, to, actor); err != nil {
		return err
	}
	if err := emit(ctx, tx, events.OrderStatusChanged, statusChanged(o)); err != nil {
		return err
	}
	fx.add(func() { s.metrics.transitions.WithLabelValues(to).Inc() })

	switch to {
	case domain.OrderPaid:
		items := make([]events.Item, 0, len(o.Items))
		for _, it := range o.Items {
			items = append(items, events.Item{ItemID: it.ItemID, Qty: it.Qty})
		}
		if err := emit(ctx, tx, events.OrderPaid, events.OrderPaidPayload{OrderID: o.ID, Items: items}); err != nil {
			return err
		}
		total := o.Total
		fx.add(func() { s.metrics.paid.Inc(); s.metrics.revenue.Add(float64(total)) })
	case domain.OrderCancelled:
		if !opt.skipCancelled {
			if err := emit(ctx, tx, events.OrderCancelled, events.OrderCancelledPayload{
				OrderID: o.ID, UserID: o.UserID, CancelledFrom: from, Restock: RefundOnCancel(from),
			}); err != nil {
				return err
			}
		}
		reason := o.CancelReason
		fx.add(func() { s.metrics.cancelled.WithLabelValues(reason).Inc() })
	}
	if to == domain.OrderPaid || to == domain.OrderCancelled {
		return store.FinishSaga(ctx, tx, o.ID)
	}
	return nil
}

// setRefund records the refund status without a status change and tells the SSE.
func (s *Service) setRefund(ctx context.Context, tx pgx.Tx, fx *effects, o *store.Order, refund string) error {
	o.RefundStatus = refund
	o.Version++
	if err := store.SaveOrder(ctx, tx, *o); err != nil {
		return err
	}
	if refund == domain.RefundRefunded {
		fx.add(s.metrics.refunds.Inc)
	}
	return emit(ctx, tx, events.OrderStatusChanged, statusChanged(o))
}

// lock reads the order for update and checks that it exists.
func lock(ctx context.Context, tx pgx.Tx, id string) (store.Order, error) {
	o, found, err := store.LockOrder(ctx, tx, id)
	if err != nil {
		return store.Order{}, err
	}
	if !found {
		return store.Order{}, ErrNotFound
	}
	return o, nil
}
