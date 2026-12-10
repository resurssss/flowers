// Package app is the business logic of Order: the rules of an order, the
// checkout saga with its compensations, the state machine of the statuses and
// the handlers of events. Handlers in internal/api call it; it uses
// internal/store for the database.
package app

import (
	"slices"

	"bloomy.local/pkg/domain"
)

// transitions is the table of the state machine (board, section 5b). A move
// that is not here is a bug in the code or a conflict with the user (409).
//
//	system:  reserving -> awaiting_payment -> paid, payment_timeout; cancelled
//	florist: paid -> assembling -> assembled -> handed_over -> delivered
//	                                         \-> picked_up (pickup)
//	buyer:   awaiting_payment, payment_timeout, paid, assembling, assembled -> cancelled
var transitions = map[string][]string{
	domain.OrderReserving:       {domain.OrderAwaitingPayment, domain.OrderCancelled},
	domain.OrderAwaitingPayment: {domain.OrderPaid, domain.OrderCancelled, domain.OrderPaymentTimeout},
	domain.OrderPaymentTimeout:  {domain.OrderPaid, domain.OrderCancelled},
	domain.OrderPaid:            {domain.OrderAssembling, domain.OrderCancelled},
	domain.OrderAssembling:      {domain.OrderAssembled, domain.OrderCancelled},
	domain.OrderAssembled:       {domain.OrderHandedOver, domain.OrderPickedUp, domain.OrderCancelled},
	domain.OrderHandedOver:      {domain.OrderDelivered},
}

// CanTransition says whether the order may move from one status to another.
// Delivery orders are handed over, pickup orders are picked up.
func CanTransition(from, to, fulfillment string) bool {
	if !slices.Contains(transitions[from], to) {
		return false
	}
	switch to {
	case domain.OrderHandedOver:
		return fulfillment == domain.FulfillmentDelivery
	case domain.OrderPickedUp:
		return fulfillment == domain.FulfillmentPickup
	}
	return true
}

// NextByFlorist is the status the "Next status" button moves the order to.
// ok is false when the florist cannot move it (system statuses and final ones).
func NextByFlorist(status, fulfillment string) (next string, ok bool) {
	switch status {
	case domain.OrderPaid:
		return domain.OrderAssembling, true
	case domain.OrderAssembling:
		return domain.OrderAssembled, true
	case domain.OrderAssembled:
		if fulfillment == domain.FulfillmentPickup {
			return domain.OrderPickedUp, true
		}
		return domain.OrderHandedOver, true
	case domain.OrderHandedOver:
		return domain.OrderDelivered, true
	}
	return "", false
}

// IsPaidStatus reports whether the money was taken and the order is alive (or
// done): from paid to the final delivered and picked_up.
func IsPaidStatus(status string) bool {
	switch status {
	case domain.OrderPaid, domain.OrderAssembling, domain.OrderAssembled,
		domain.OrderHandedOver, domain.OrderDelivered, domain.OrderPickedUp:
		return true
	}
	return false
}

// RefundOnCancel reports whether cancelling an order in this status returns
// money and flowers to the stock: the order was paid and not yet handed over.
func RefundOnCancel(status string) bool {
	switch status {
	case domain.OrderPaid, domain.OrderAssembling, domain.OrderAssembled:
		return true
	}
	return false
}

// BeforePayment reports whether the money may not have been taken yet.
func BeforePayment(status string) bool {
	return status == domain.OrderAwaitingPayment || status == domain.OrderPaymentTimeout
}
