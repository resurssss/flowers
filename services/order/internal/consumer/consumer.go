// Package consumer handles the RabbitMQ events of order (board, section 7a;
// who sends what: pkg/events). Wrap every real handler in inbox.Handle, so a
// second delivery of the same event changes nothing.
package consumer

import (
	"context"
	"log/slog"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/rabbitmq"
)

// Handler is the handler of the service queue. Until the real handlers are
// written it only logs the event and acknowledges it.
func Handler(log *slog.Logger) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		log.InfoContext(ctx, "event received, no handler yet", "event_type", env.EventType, "event_id", env.EventID)
		return nil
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
