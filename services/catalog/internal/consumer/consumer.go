// Package consumer handles the RabbitMQ events of catalog (board, section 7a;
// who sends what: pkg/events).
package consumer

import (
	"context"
	"log/slog"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/rabbitmq"
)

// Invalidator drops the cached shop window of an item (app.Service).
type Invalidator interface {
	InvalidateItem(ctx context.Context, itemID string) error
}

// Handler is the handler of the catalog.events queue.
//
// catalog.item_changed: drop the Redis cache (scenario 9, step 10). Deleting
// keys is idempotent by itself, so this event does not go through the inbox. If
// Redis is down the event is still acknowledged: the queue must not stall, and
// the stale value lives at most its TTL (5 minutes).
//
// order.paid and order.cancelled come with the reservations (next step); until
// then they are only logged.
func Handler(log *slog.Logger, cache Invalidator) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		switch env.EventType {
		case events.CatalogItemChanged:
			var p events.CatalogItemChangedPayload
			if err := env.Decode(&p); err != nil {
				log.ErrorContext(ctx, "bad event payload", "event_type", env.EventType, "event_id", env.EventID, "error", err)
				return nil
			}
			if err := cache.InvalidateItem(ctx, p.ItemID); err != nil {
				log.WarnContext(ctx, "cannot drop the cache", "item_id", p.ItemID, "error", err)
				return nil
			}
			log.InfoContext(ctx, "shop window cache dropped", "item_id", p.ItemID, "version", p.Version)
		default:
			log.InfoContext(ctx, "event received, no handler yet", "event_type", env.EventType, "event_id", env.EventID)
		}
		return nil
	}
}
