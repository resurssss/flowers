package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"bloomy.local/pkg/events"
)

// Catalog is the synchronous call Order makes to Catalog (docs/api-contracts.md).
type Catalog interface {
	// Reserve holds the flowers for 15 minutes and returns the current prices.
	// Repeating it with the same orderID returns the same reservation.
	// Errors: *OutOfStockError (409), *RejectedError (another 4xx),
	// *UnavailableError (timeout, 5xx, open circuit breaker).
	Reserve(ctx context.Context, orderID string, items []events.Item) (Reservation, error)
}

// Payments is the synchronous call Order makes to Payment.
type Payments interface {
	// Charge takes the money. The status is pending, succeeded or failed.
	// Idempotent by orderID. Error: *UnavailableError.
	Charge(ctx context.Context, orderID string, amount int64) (status string, err error)
	// Void cancels a payment that has not gone through. The status is voided or
	// failed (the order may be cancelled) or succeeded (the money is taken).
	// Error: *UnavailableError.
	Void(ctx context.Context, orderID string) (status string, err error)
	// Confirm and Decline are the buyer's answer on the bank page: the pending
	// payment succeeds or fails. The status is the state after the call
	// (a payment that is already voided or failed answers that status, no error).
	// Error: *UnavailableError.
	Confirm(ctx context.Context, orderID string) (status string, err error)
	Decline(ctx context.Context, orderID string) (status string, err error)
}

// ReservedItem is a position of a reservation with the current catalog data.
// Type and Size are optional fields of the answer: when Catalog sends them,
// Order checks them against the request.
type ReservedItem struct {
	ItemID string
	Name   string
	Price  int64
	Qty    int
	Type   string
	Size   string
}

// Reservation is the answer of Catalog.
type Reservation struct {
	ExpiresAt time.Time
	Items     []ReservedItem
}

// OutOfStockError: Catalog has not enough flowers or an item is off sale. No
// reservation exists. Items is the body of the 409 answer as it came.
type OutOfStockError struct{ Items json.RawMessage }

func (e *OutOfStockError) Error() string { return "not enough flowers in stock" }

// RejectedError: Catalog does not accept the request (for example an unknown item).
type RejectedError struct {
	Status  int
	Message string
}

func (e *RejectedError) Error() string {
	return fmt.Sprintf("catalog rejected the request: %d %s", e.Status, e.Message)
}

// UnavailableError: the other service did not give a usable answer. Sent is
// true when a request may have reached it, so it may have done the work (a
// reservation, a payment) even though we saw a failure; false when nothing was
// sent (the circuit breaker is open).
type UnavailableError struct {
	Service string
	Sent    bool
	Cause   error
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("%s is unavailable: %v", e.Service, e.Cause)
}

func (e *UnavailableError) Unwrap() error { return e.Cause }
