// Package events is the contract of RabbitMQ events (section 7a of the board):
// the envelope and the payload of each event. Routing key and event_type are the
// same string.
//
// Who sends what to whom:
//
//	order.paid            Order   -> Catalog          write off the reservation
//	order.cancelled       Order   -> Catalog, Payment release or restock; refund
//	order.status_changed  Order   -> every Order copy push the status to SSE
//	payment.succeeded     Payment -> Order            result of a pending payment
//	payment.failed        Payment -> Order            result of a pending payment
//	payment.refunded      Payment -> Order            refund_status = refunded
//	catalog.item_changed  Catalog -> Catalog          drop the Redis cache
package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/correlation"
)

// Event types, also used as routing keys on exchange bloomy.events.
const (
	OrderPaid          = "order.paid"
	OrderCancelled     = "order.cancelled"
	OrderStatusChanged = "order.status_changed"
	PaymentSucceeded   = "payment.succeeded"
	PaymentFailed      = "payment.failed"
	PaymentRefunded    = "payment.refunded"
	CatalogItemChanged = "catalog.item_changed"
)

// SchemaVersion is the version of the event format, not the order's version.
// New payload fields must be optional; a breaking change is a new event type
// with the suffix .v2.
const SchemaVersion = 1

// Envelope wraps every event.
type Envelope struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	SchemaVersion int             `json:"schema_version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	CorrelationID string          `json:"correlation_id"`
	Payload       json.RawMessage `json:"payload"`
}

// NewEnvelope builds an event with a new id; the correlation id is taken from ctx.
func NewEnvelope(ctx context.Context, eventType string, payload any) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{
		EventID:       uuid.NewString(),
		EventType:     eventType,
		SchemaVersion: SchemaVersion,
		OccurredAt:    time.Now().UTC(),
		CorrelationID: correlation.FromContext(ctx),
		Payload:       raw,
	}, nil
}

// Decode fills v from the payload.
func (e Envelope) Decode(v any) error { return json.Unmarshal(e.Payload, v) }

// Item is a position of an order: item_id from Catalog and the quantity.
type Item struct {
	ItemID string `json:"item_id"`
	Qty    int    `json:"qty"`
}

// OrderPaidPayload: Catalog writes off the reservation of the order.
type OrderPaidPayload struct {
	OrderID string `json:"order_id"`
	Items   []Item `json:"items"`
}

// OrderCancelledPayload: cancelled_from is the status the order had. Restock is
// false before payment (Catalog only releases the reservation) and true after it
// (Catalog returns the flowers to stock, Payment makes a refund).
type OrderCancelledPayload struct {
	OrderID       string `json:"order_id"`
	UserID        string `json:"user_id"`
	CancelledFrom string `json:"cancelled_from"`
	Restock       bool   `json:"restock"`
}

// OrderStatusChangedPayload: user_id lets every Order copy find the buyer's SSE
// connections; version grows on every change of the order.
type OrderStatusChangedPayload struct {
	OrderID      string `json:"order_id"`
	UserID       string `json:"user_id"`
	Status       string `json:"status"`
	RefundStatus string `json:"refund_status"`
	Fulfillment  string `json:"fulfillment"`
	Version      int64  `json:"version"`
}

// PaymentResultPayload is for payment.succeeded, payment.failed and
// payment.refunded. Amount in kopecks.
type PaymentResultPayload struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}

// CatalogItemChangedPayload: version is the item's version.
type CatalogItemChangedPayload struct {
	ItemID  string `json:"item_id"`
	Version int64  `json:"version"`
}
