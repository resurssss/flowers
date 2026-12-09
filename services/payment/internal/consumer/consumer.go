// Package consumer handles the RabbitMQ events of payment (board, section 7a;
// who sends what: pkg/events).
package consumer

import (
	"context"
	"log/slog"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/rabbitmq"
)

// Refunder is what the consumer needs from the service.
type Refunder interface {
	OnOrderCancelled(ctx context.Context, env events.Envelope) error
}

// Handler is the handler of the service queue: order.cancelled makes a refund
// of a paid order. The service wraps the work in inbox.Handle, so a second
// delivery changes nothing.
func Handler(log *slog.Logger, svc Refunder) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		switch env.EventType {
		case events.OrderCancelled:
			return svc.OnOrderCancelled(ctx, env)
		default:
			log.WarnContext(ctx, "unexpected event, skipped", "event_type", env.EventType, "event_id", env.EventID)
			return nil
		}
	}
}
