package app

import (
	"testing"

	"bloomy.local/pkg/domain"
)

func TestTransitionsTable(t *testing.T) {
	d, p := domain.FulfillmentDelivery, domain.FulfillmentPickup
	allowed := []struct{ from, to, f string }{
		{domain.OrderReserving, domain.OrderAwaitingPayment, d},
		{domain.OrderReserving, domain.OrderCancelled, d},
		{domain.OrderAwaitingPayment, domain.OrderPaid, d},
		{domain.OrderAwaitingPayment, domain.OrderCancelled, d},
		{domain.OrderAwaitingPayment, domain.OrderPaymentTimeout, d},
		{domain.OrderPaymentTimeout, domain.OrderCancelled, d},
		{domain.OrderPaymentTimeout, domain.OrderPaid, d},
		{domain.OrderPaid, domain.OrderAssembling, d},
		{domain.OrderAssembling, domain.OrderAssembled, d},
		{domain.OrderAssembled, domain.OrderHandedOver, d},
		{domain.OrderHandedOver, domain.OrderDelivered, d},
		{domain.OrderAssembled, domain.OrderPickedUp, p},
		{domain.OrderPaid, domain.OrderCancelled, d},
		{domain.OrderAssembling, domain.OrderCancelled, p},
		{domain.OrderAssembled, domain.OrderCancelled, d},
	}
	for _, a := range allowed {
		if !CanTransition(a.from, a.to, a.f) {
			t.Errorf("%s -> %s (%s) must be allowed", a.from, a.to, a.f)
		}
	}
	forbidden := []struct{ from, to, f string }{
		{domain.OrderAssembled, domain.OrderPickedUp, d}, // delivery orders are not picked up
		{domain.OrderAssembled, domain.OrderHandedOver, p},
		{domain.OrderHandedOver, domain.OrderCancelled, d}, // cancel only until the handover
		{domain.OrderDelivered, domain.OrderCancelled, d},
		{domain.OrderPickedUp, domain.OrderCancelled, p},
		{domain.OrderCancelled, domain.OrderPaid, d}, // final
		{domain.OrderDelivered, domain.OrderAssembling, d},
		{domain.OrderReserving, domain.OrderPaid, d}, // payment comes after the reservation
		{domain.OrderPaid, domain.OrderDelivered, d}, // no skipping
		{domain.OrderPaid, domain.OrderPaid, d},
		{domain.OrderAwaitingPayment, domain.OrderAssembling, d},
		{domain.OrderPaymentTimeout, domain.OrderAwaitingPayment, d},
	}
	for _, a := range forbidden {
		if CanTransition(a.from, a.to, a.f) {
			t.Errorf("%s -> %s (%s) must be forbidden", a.from, a.to, a.f)
		}
	}
}

func TestEveryStatusIsInTheTableOrFinal(t *testing.T) {
	final := map[string]bool{domain.OrderDelivered: true, domain.OrderPickedUp: true, domain.OrderCancelled: true}
	for _, s := range AllStatuses {
		_, hasMoves := transitions[s]
		if hasMoves == final[s] {
			t.Errorf("%s: final=%v but has moves=%v", s, final[s], hasMoves)
		}
	}
}

func TestNextByFlorist(t *testing.T) {
	for _, c := range []struct {
		status, fulfillment, want string
	}{
		{domain.OrderPaid, domain.FulfillmentDelivery, domain.OrderAssembling},
		{domain.OrderAssembling, domain.FulfillmentPickup, domain.OrderAssembled},
		{domain.OrderAssembled, domain.FulfillmentDelivery, domain.OrderHandedOver},
		{domain.OrderAssembled, domain.FulfillmentPickup, domain.OrderPickedUp},
		{domain.OrderHandedOver, domain.FulfillmentDelivery, domain.OrderDelivered},
		{domain.OrderReserving, domain.FulfillmentDelivery, ""},
		{domain.OrderAwaitingPayment, domain.FulfillmentDelivery, ""},
		{domain.OrderPaymentTimeout, domain.FulfillmentDelivery, ""},
		{domain.OrderDelivered, domain.FulfillmentDelivery, ""},
		{domain.OrderCancelled, domain.FulfillmentPickup, ""},
	} {
		got, ok := NextByFlorist(c.status, c.fulfillment)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s/%s: got %q,%v want %q", c.status, c.fulfillment, got, ok, c.want)
		}
		if ok && !CanTransition(c.status, got, c.fulfillment) {
			t.Errorf("the florist's next step %s -> %s is not in the table", c.status, got)
		}
	}
}
