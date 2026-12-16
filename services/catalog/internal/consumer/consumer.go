// Package consumer handles the RabbitMQ events of catalog (board, section 7a;
// who sends what: pkg/events).
package consumer

import (
	"context"
	"log/slog"

	"bloomy.local/pkg/events"
	"bloomy.local/pkg/rabbitmq"
)

// Service is what the handler needs from app.Service.
type Service interface {
	InvalidateItem(ctx context.Context, itemID string) error
	OrderPaid(ctx context.Context, env events.Envelope) error
	OrderCancelled(ctx context.Context, env events.Envelope) error
}

// ChangesToSSE pushes catalog.item_changed to the open shop-window streams of
// this replica. Every Catalog replica gets the event through its own temporary
// queue (the shared catalog.events queue reaches only one of them), so it is
// not through the inbox. The cache is dropped first: the browser re-reads the
// list the moment it gets the event, and must not be served the old copy.
func ChangesToSSE(log *slog.Logger, svc interface {
	InvalidateItem(ctx context.Context, itemID string) error
}, hub interface {
	Send(userID, event string, data []byte)
}, group string) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		var p events.CatalogItemChangedPayload
		if err := env.Decode(&p); err != nil {
			log.ErrorContext(ctx, "bad event payload", "event_type", env.EventType, "event_id", env.EventID, "error", err)
			return nil
		}
		if err := svc.InvalidateItem(ctx, p.ItemID); err != nil {
			log.WarnContext(ctx, "cannot drop the cache before the push", "item_id", p.ItemID, "error", err)
		}
		hub.Send(group, "item", env.Payload)
		return nil
	}
}

// Handler is the handler of the catalog.events queue.
//
// catalog.item_changed: drop the Redis cache (scenario 9, step 10). Deleting
// keys is idempotent by itself, so this event does not go through the inbox. If
// Redis is down the event is still acknowledged: the queue must not stall, and
// the stale value lives at most its TTL (5 minutes).
//
// order.paid (scenario 4, step 11) writes the reservation off; order.cancelled
// (scenario 7, step 6) releases it and returns the flowers with restock. Both go
// through the inbox: a second delivery changes nothing. An error is retried
// (3 attempts), then the message goes to the DLQ.
func Handler(log *slog.Logger, svc Service) rabbitmq.Handler {
	return func(ctx context.Context, env events.Envelope) error {
		switch env.EventType {
		case events.CatalogItemChanged:
			var p events.CatalogItemChangedPayload
			if err := env.Decode(&p); err != nil {
				log.ErrorContext(ctx, "bad event payload", "event_type", env.EventType, "event_id", env.EventID, "error", err)
				return nil
			}
			if err := svc.InvalidateItem(ctx, p.ItemID); err != nil {
				log.WarnContext(ctx, "cannot drop the cache", "item_id", p.ItemID, "error", err)
				return nil
			}
			log.InfoContext(ctx, "shop window cache dropped", "item_id", p.ItemID, "version", p.Version)
		case events.OrderPaid:
			return svc.OrderPaid(ctx, env)
		case events.OrderCancelled:
			return svc.OrderCancelled(ctx, env)
		default:
			log.InfoContext(ctx, "event ignored", "event_type", env.EventType, "event_id", env.EventID)
		}
		return nil
	}
}
