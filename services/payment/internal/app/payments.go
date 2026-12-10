// Package app is the business logic of Payment: the SBP imitation, void, refund
// and the demo flags. Handlers in internal/api and the consumer call it; it uses
// internal/store for the database.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/outbox"
	"bloomy.local/services/payment/internal/store"
)

var (
	// ErrAmountMismatch: the order already has a payment of another amount.
	ErrAmountMismatch = errors.New("the order already has a payment of another amount")
	// ErrNotVoidable: the money is taken (succeeded) or already returned (refunded).
	ErrNotVoidable = errors.New("payment is already succeeded")
	// ErrNoPayment: Payment has no payment of this order.
	ErrNoPayment = errors.New("no payment of this order")
	// ErrNotPending: the payment is already failed, voided or refunded, so the buyer cannot confirm or refuse it.
	ErrNotPending = errors.New("the payment is not waiting for confirmation")
)

// Service is the logic of Payment.
type Service struct {
	pool    *pgxpool.Pool
	store   *store.Store
	metrics *Metrics
	// SlowSettle is how long a payment hung by payment_slow stays pending before
	// it succeeds on its own. 0 means it never does: Order times out after five
	// minutes and voids it (the demo of the payment_timeout branch).
	slowSettle time.Duration
	// confirm: a new payment waits (pending) until the buyer confirms it on the
	// bank page (Confirm) or refuses it (Decline). Off: a payment succeeds at once.
	confirm bool
}

// New creates the service. metrics may be nil (tests).
func New(pool *pgxpool.Pool, m *Metrics, slowSettle time.Duration) *Service {
	if m == nil {
		m = NewMetrics(nil)
	}
	return &Service{pool: pool, store: store.New(pool), metrics: m, slowSettle: slowSettle}
}

// RequireConfirmation makes new payments wait for the buyer: Charge answers
// pending, the buyer confirms or refuses on the bank page (Confirm, Decline).
// The demo flag payment_fail still declines at once.
func (s *Service) RequireConfirmation(on bool) { s.confirm = on }

// outcome is what the SBP imitation answers to a new payment.
func (s *Service) outcome(f store.Flags) string {
	switch {
	case f.Fail:
		return domain.PaymentFailed
	case f.Slow || s.confirm:
		return domain.PaymentPending
	}
	return domain.PaymentSucceeded
}

// Charge takes the payment of an order. It is idempotent by orderID: a repeated
// call returns the stored status and takes no second payment. The flags apply
// only to a new payment.
func (s *Service) Charge(ctx context.Context, orderID string, amount int64) (string, error) {
	flags, err := s.store.Flags(ctx)
	if err != nil {
		return "", err
	}
	var (
		status   string
		inserted bool
	)
	err = s.store.Tx(ctx, func(tx pgx.Tx) error {
		inserted, err = store.Insert(ctx, tx, store.Payment{
			OrderID: orderID, Amount: amount, Status: s.outcome(flags), ProviderRef: newRef(),
		})
		if err != nil {
			return err
		}
		p, found, err := store.Lock(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("payment of order %s disappeared", orderID)
		}
		if !inserted && p.Status != domain.PaymentVoided && p.Amount != amount {
			return ErrAmountMismatch
		}
		status = p.Status
		return nil
	})
	if err != nil {
		return "", err
	}
	if inserted {
		s.metrics.paymentCreated(status, amount)
	}
	return status, nil
}

// Void cancels a payment that has not gone through. For an order Payment has
// never heard of it stores a voided payment, so a POST /payments that was
// delayed on the way cannot take money later. It returns the final status; the
// error is ErrNotVoidable (with the status) when the payment succeeded.
func (s *Service) Void(ctx context.Context, orderID string) (string, error) {
	var status string
	err := s.store.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := store.Insert(ctx, tx, store.Payment{
			OrderID: orderID, Status: domain.PaymentVoided, ProviderRef: newRef(),
		}); err != nil {
			return err
		}
		p, found, err := store.Lock(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("payment of order %s disappeared", orderID)
		}
		status = p.Status
		switch p.Status {
		case domain.PaymentPending:
			status = domain.PaymentVoided
			return store.SetStatus(ctx, tx, orderID, status)
		case domain.PaymentSucceeded, domain.PaymentRefunded:
			return ErrNotVoidable
		}
		return nil // voided or failed already: nothing to do
	})
	if errors.Is(err, ErrNotVoidable) {
		return status, err
	}
	if err != nil {
		return "", err
	}
	if status == domain.PaymentVoided {
		s.metrics.voidDone()
	}
	return status, nil
}

// Confirm is the buyer's "I paid" on the bank page: a pending payment succeeds
// and payment.succeeded goes to Order. It is idempotent: an already succeeded
// payment answers succeeded. A failed, voided or refunded one is ErrNotPending
// with its status.
func (s *Service) Confirm(ctx context.Context, orderID string) (string, error) {
	return s.settle(ctx, orderID, domain.PaymentSucceeded, events.PaymentSucceeded)
}

// Decline is "the bank declined" on the bank page: a pending payment fails and
// payment.failed goes to Order, which cancels the order. Idempotent like Confirm.
func (s *Service) Decline(ctx context.Context, orderID string) (string, error) {
	return s.settle(ctx, orderID, domain.PaymentFailed, events.PaymentFailed)
}

func (s *Service) settle(ctx context.Context, orderID, to, event string) (string, error) {
	var (
		status string
		amount int64
		moved  bool
	)
	err := s.store.Tx(ctx, func(tx pgx.Tx) error {
		moved = false
		p, found, err := store.Lock(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if !found {
			return ErrNoPayment
		}
		status, amount = p.Status, p.Amount
		switch p.Status {
		case domain.PaymentPending:
			if err := store.SetStatus(ctx, tx, orderID, to); err != nil {
				return err
			}
			env, err := events.NewEnvelope(ctx, event, events.PaymentResultPayload{OrderID: orderID, Amount: p.Amount})
			if err != nil {
				return err
			}
			status, moved = to, true
			return outbox.Add(ctx, tx, env)
		case to:
			return nil
		}
		return ErrNotPending
	})
	if err != nil {
		return status, err
	}
	if moved {
		if to == domain.PaymentSucceeded {
			s.metrics.settled(amount)
		} else {
			s.metrics.declined()
		}
	}
	return status, nil
}

// OnOrderCancelled handles order.cancelled. Before payment (restock=false)
// there is nothing to return: Order has already voided the payment. After
// payment (restock=true) it refunds the money and publishes payment.refunded.
// The inbox makes a second delivery harmless.
func (s *Service) OnOrderCancelled(ctx context.Context, env events.Envelope) error {
	var p events.OrderCancelledPayload
	if err := env.Decode(&p); err != nil {
		return fmt.Errorf("bad order.cancelled payload: %w", err)
	}
	if !p.Restock {
		return nil
	}
	var refunded int64
	duplicate, err := inbox.Handle(ctx, s.pool, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		refunded, err = refund(ctx, tx, p.OrderID)
		return err
	})
	if err != nil {
		return err
	}
	if !duplicate && refunded > 0 {
		s.metrics.refunded(refunded)
	}
	return nil
}

// refund turns a succeeded payment into refunded and queues payment.refunded.
// It returns the amount, 0 when the payment was refunded before. A payment that
// is not succeeded is an error: the event is retried, the order was paid, so the
// payment must be settled soon (a pending one is settled by the settler).
func refund(ctx context.Context, tx pgx.Tx, orderID string) (int64, error) {
	p, found, err := store.Lock(ctx, tx, orderID)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, fmt.Errorf("refund: payment of order %s not found", orderID)
	}
	switch p.Status {
	case domain.PaymentRefunded:
		return 0, nil
	case domain.PaymentSucceeded:
	default:
		return 0, fmt.Errorf("refund: payment of order %s is %s, not succeeded", orderID, p.Status)
	}
	if err := store.SetStatus(ctx, tx, orderID, domain.PaymentRefunded); err != nil {
		return 0, err
	}
	env, err := events.NewEnvelope(ctx, events.PaymentRefunded, events.PaymentResultPayload{OrderID: orderID, Amount: p.Amount})
	if err != nil {
		return 0, err
	}
	return p.Amount, outbox.Add(ctx, tx, env)
}

// Flags returns the demo flags.
func (s *Service) Flags(ctx context.Context) (store.Flags, error) { return s.store.Flags(ctx) }

// SetFlags changes the flags that are not nil.
func (s *Service) SetFlags(ctx context.Context, fail, slow *bool) (store.Flags, error) {
	if fail != nil {
		if err := s.store.SetFlag(ctx, domain.FlagPaymentFail, *fail); err != nil {
			return store.Flags{}, err
		}
	}
	if slow != nil {
		if err := s.store.SetFlag(ctx, domain.FlagPaymentSlow, *slow); err != nil {
			return store.Flags{}, err
		}
	}
	return s.store.Flags(ctx)
}

// newRef imitates the id the bank gives to a payment.
func newRef() string {
	return "SBP-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
}
