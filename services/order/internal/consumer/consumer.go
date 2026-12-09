// Package consumer handles the RabbitMQ events of order (board, section 7a;
// who sends what: pkg/events).
package consumer

import (
	"context"
	"log/slog"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/rabbitmq"
)

// Payments is what the consumer needs from the service.
type Payments interface {
	OnPaymentEvent(ctx context.Context, env events.Envelope) error
}

// Handler is the handler of the service queue: the results of Payment (the
// result of a pending payment, the refund). The service wraps the work in
// inbox.Handle, so a second delivery of the same event changes nothing.
func Handler(log *slog.Logger, svc Payments) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		switch env.EventType {
		case events.PaymentSucceeded, events.PaymentFailed, events.PaymentRefunded:
			return svc.OnPaymentEvent(ctx, env)
		default:
			log.WarnContext(ctx, "unexpected event, skipped", "event_type", env.EventType, "event_id", env.EventID)
			return nil
		}
	}
}

// StatusToSSE pushes order.status_changed to the buyer's open streams on this
// replica. Every Order replica gets the event through its own temporary queue.
// Not through inbox.Handle: order_db is shared, so the inbox would let only one
// replica see the event and buyers connected to the others would miss it.
func StatusToSSE(hub interface {
	Send(userID, event string, data []byte)
}) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		var p events.OrderStatusChangedPayload
		if err := env.Decode(&p); err != nil {
			return err
		}
		hub.Send(p.UserID, "status", env.Payload)
		return nil
	}
}
