package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"
	"bloomy.local/services/order/internal/store"
)

// OnPaymentEvent handles payment.succeeded, payment.failed and payment.refunded
// from Payment. The inbox makes a second delivery harmless. An error means the
// event is retried (and goes to the DLQ after three attempts).
func (s *Service) OnPaymentEvent(ctx context.Context, env events.Envelope) error {
	var p events.PaymentResultPayload
	if err := env.Decode(&p); err != nil {
		return fmt.Errorf("bad %s payload: %w", env.EventType, err)
	}
	var fx effects
	duplicate, err := inbox.Handle(ctx, s.pool, env, func(ctx context.Context, tx pgx.Tx) error {
		fx = effects{}
		cur, err := lock(ctx, tx, p.OrderID)
		if err != nil {
			return fmt.Errorf("%s: %w", env.EventType, err)
		}
		switch env.EventType {
		case events.PaymentSucceeded:
			return s.onPaymentSucceeded(ctx, tx, &fx, &cur)
		case events.PaymentFailed:
			return s.onPaymentFailed(ctx, tx, &fx, &cur)
		case events.PaymentRefunded:
			return s.onPaymentRefunded(ctx, tx, &fx, &cur)
		}
		s.log.WarnContext(ctx, "unexpected event, skipped", "event_type", env.EventType)
		return nil
	})
	if err == nil && !duplicate {
		fx.run()
	}
	return err
}

// The result of a pending payment arrived: the order that waits for it moves on.
func (s *Service) onPaymentSucceeded(ctx context.Context, tx pgx.Tx, fx *effects, o *store.Order) error {
	switch {
	case BeforePayment(o.Status):
		return s.apply(ctx, tx, fx, o, domain.OrderPaid, domain.ActorSystem, applyOpts{})
	case o.Status == domain.OrderCancelled:
		// Payment promises not to succeed after a void, so this should not happen.
		s.log.ErrorContext(ctx, "payment succeeded for a cancelled order: money must be returned by hand", "order_id", o.ID)
	}
	return nil
}

func (s *Service) onPaymentFailed(ctx context.Context, tx pgx.Tx, fx *effects, o *store.Order) error {
	if BeforePayment(o.Status) {
		return s.apply(ctx, tx, fx, o, domain.OrderCancelled, domain.ActorSystem, applyOpts{cancelReason: ReasonPaymentFailed})
	}
	return nil
}

func (s *Service) onPaymentRefunded(ctx context.Context, tx pgx.Tx, fx *effects, o *store.Order) error {
	switch o.RefundStatus {
	case domain.RefundPending:
		return s.setRefund(ctx, tx, fx, o, domain.RefundRefunded)
	case domain.RefundNone:
		s.log.WarnContext(ctx, "refund for an order that did not ask for it", "order_id", o.ID)
	}
	return nil
}
