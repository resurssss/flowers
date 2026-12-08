// Package events is the contract of RabbitMQ events (section 3.3 of the board):
// the envelope and the payload of each event. Routing key and event_type are the
// same string.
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
	OrderStatusChanged    = "order.status_changed"
	OrderCancelled        = "order.cancelled"
	DeliveryStatusChanged = "delivery.status_changed"
	PaymentRefunded       = "payment.refunded"
)

// SchemaVersion is the version of the event format, not the order's version.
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

// OrderStatusChangedPayload: user_id lets every Order replica find the buyer's
// SSE connections; version grows on every change of the order.
type OrderStatusChangedPayload struct {
	OrderID      string `json:"order_id"`
	UserID       string `json:"user_id"`
	Status       string `json:"status"`
	RefundStatus string `json:"refund_status"`
	DeliveryType string `json:"delivery_type"`
	Version      int64  `json:"version"`
}

type OrderCancelledPayload struct {
	OrderID       string `json:"order_id"`
	UserID        string `json:"user_id"`
	CancelledFrom string `json:"cancelled_from"`
	Restock       bool   `json:"restock"`
}

// DeliveryStatusChangedPayload: status is in_transit or delivered.
type DeliveryStatusChangedPayload struct {
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

// PaymentRefundedPayload: amount in kopecks.
type PaymentRefundedPayload struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}
