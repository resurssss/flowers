package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/events"
)

const (
	reservationTTL = 15 * time.Minute
	maxLines       = 50
	maxQty         = 10_000
)

// ReserveInput is the body of POST /catalog/reservations (internal port, from Order).
type ReserveInput struct {
	OrderID string `json:"order_id"`
	Items   []Line `json:"items"`
}

// ShortageError is returned when not everything can be reserved (scenario 5):
// the handler answers 409 with the list.
type ShortageError struct {
	Items []Shortage
}

func (e *ShortageError) Error() string { return "out of stock" }

// Reserve holds the items of an order for 15 minutes (scenario 4, step 6).
// Prices and names are the current ones; Order stores them in its snapshot.
// A repeated call with the same order_id returns the same reservation, so
// Order may retry after a timeout.
func (s *Service) Reserve(ctx context.Context, in ReserveInput) (Reservation, error) {
	if uuid.Validate(in.OrderID) != nil {
		return Reservation{}, invalid("bad_order_id", "order_id must be a UUID")
	}
	if len(in.Items) == 0 || len(in.Items) > maxLines {
		return Reservation{}, invalid("bad_items", "items: from 1 to 50 positions")
	}
	// The same item twice becomes one line: the primary key is (order_id, item_id).
	var lines []Line
	index := map[string]int{}
	for _, l := range in.Items {
		if uuid.Validate(l.ItemID) != nil || l.Qty <= 0 || l.Qty > maxQty {
			return Reservation{}, invalid("bad_items", "every item needs a UUID item_id and qty from 1 to 10000")
		}
		if i, ok := index[l.ItemID]; ok {
			lines[i].Qty += l.Qty
			continue
		}
		index[l.ItemID] = len(lines)
		lines = append(lines, l)
	}
	r, short, err := s.store.Reserve(ctx, in.OrderID, lines, s.now().Add(reservationTTL))
	if err != nil {
		return Reservation{}, err
	}
	if len(short) > 0 {
		return Reservation{}, &ShortageError{Items: short}
	}
	return r, nil
}

// OrderPaid writes off the reservation of a paid order (scenario 4, step 11).
// After payment there is no way back (pivot), so even an expired reservation
// is written off.
func (s *Service) OrderPaid(ctx context.Context, env events.Envelope) error {
	var p events.OrderPaidPayload
	if err := env.Decode(&p); err != nil {
		return err
	}
	dup, err := s.store.Paid(ctx, env, p.OrderID)
	s.logEvent(ctx, env, p.OrderID, dup, err)
	return err
}

// OrderCancelled releases the reservation; with restock (cancel after payment,
// scenario 7) the flowers return to stock.
func (s *Service) OrderCancelled(ctx context.Context, env events.Envelope) error {
	var p events.OrderCancelledPayload
	if err := env.Decode(&p); err != nil {
		return err
	}
	dup, err := s.store.Cancelled(ctx, env, p.OrderID, p.Restock)
	s.logEvent(ctx, env, p.OrderID, dup, err)
	return err
}

func (s *Service) logEvent(ctx context.Context, env events.Envelope, orderID string, dup bool, err error) {
	switch {
	case err != nil:
		return // the consumer logs the failure
	case dup:
		s.log.InfoContext(ctx, "duplicate event skipped", "event_type", env.EventType, "event_id", env.EventID, "order_id", orderID)
	default:
		s.log.InfoContext(ctx, "event applied", "event_type", env.EventType, "event_id", env.EventID, "order_id", orderID)
	}
}

// RunExpiry marks reservations past their 15 minutes as expired, every interval,
// until ctx ends. Availability already ignores them; the explicit status makes
// the timeout visible and drops the cached stock (lecture 4: timeouts are states).
func (s *Service) RunExpiry(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := s.store.Expire(ctx, s.now())
			if err != nil {
				s.log.WarnContext(ctx, "cannot expire reservations", "error", err)
			} else if n > 0 {
				s.log.InfoContext(ctx, "reservations expired", "count", n)
			}
		}
	}
}
