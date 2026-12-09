// Package consumer handles the RabbitMQ events of catalog (board, section 7a;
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
