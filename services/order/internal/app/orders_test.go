package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/services/order/internal/store"
)

func paidOrder(t *testing.T, e *env, mod func(*CreateInput)) store.Order {
	t.Helper()
	in := input(uuid.NewString())
	if mod != nil {
		mod(&in)
	}
	o, err := e.svc.Create(context.Background(), in)
	if err != nil || o.Status != domain.OrderPaid {
		t.Fatalf("setup: %s, %v", o.Status, err)
	}
	return o
}

func TestAdvanceDeliveryAndPickup(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*CreateInput)
		want []string
	}{
		{"delivery", nil, []string{domain.OrderAssembling, domain.OrderAssembled, domain.OrderHandedOver, domain.OrderDelivered}},
		{"pickup", func(in *CreateInput) { in.Fulfillment = domain.FulfillmentPickup },
			[]string{domain.OrderAssembling, domain.OrderAssembled, domain.OrderPickedUp}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			o := paidOrder(t, e, c.mod)
			for _, want := range c.want {
				next, err := e.svc.Advance(ctx, o.ID)
				if err != nil || next.Status != want {
					t.Fatalf("got %s, %v; want %s", next.Status, err, want)
				}
			}
			if _, err := e.svc.Advance(ctx, o.ID); !errors.Is(err, ErrAdvanceNotAllowed) {
				t.Fatalf("a final order cannot move: %v", err)
			}
			d, _ := e.svc.Get(ctx, o.ID, o.UserID, true)
			if d.Version != int64(3+len(c.want)) { // reserving, awaiting, paid, then the florist's steps
				t.Fatalf("version %d", d.Version)
			}
			if h := d.History[len(d.History)-1]; h.Actor != domain.ActorFlorist {
				t.Fatalf("last actor %s", h.Actor)
			}
		})
	}
}

func TestAdvanceUnpaidOrderIsRefused(t *testing.T) {
	e := newEnv(t)
	e.payments.set(returns(domain.PaymentPending), nil)
	o, _ := e.svc.Create(context.Background(), input(uuid.NewString()))
	if _, err := e.svc.Advance(context.Background(), o.ID); !errors.Is(err, ErrAdvanceNotAllowed) {
		t.Fatalf("got %v", err)
	}
	if _, err := e.svc.Advance(context.Background(), uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestCancelBeforePaymentVoidsIt(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.payments.set(returns(domain.PaymentPending), voidReturns(domain.PaymentVoided))
	o, _ := e.svc.Create(ctx, input(uuid.NewString()))

	c, err := e.svc.Cancel(ctx, o.ID, o.UserID)
	if err != nil || c.Status != domain.OrderCancelled || c.RefundStatus != domain.RefundNone {
		t.Fatalf("got %s/%s, %v", c.Status, c.RefundStatus, err)
	}
	cancelled := e.eventsOf(t, events.OrderCancelled)
	if len(cancelled) != 1 {
		t.Fatalf("%d order.cancelled", len(cancelled))
	}
	var p events.OrderCancelledPayload
	mustJSON(t, cancelled[0].Payload, &p)
	if p.Restock || p.CancelledFrom != domain.OrderAwaitingPayment {
		t.Fatalf("payload %+v: only the reservation is released", p)
	}
	// a second click is fine and changes nothing
	if _, err := e.svc.Cancel(ctx, o.ID, o.UserID); err != nil {
		t.Fatal(err)
	}
	if len(e.eventsOf(t, events.OrderCancelled)) != 1 {
		t.Fatal("a second cancel must not publish again")
	}
}

func TestCancelWhilePaymentGoesThrough(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.payments.set(returns(domain.PaymentPending), voidReturns(domain.PaymentSucceeded))
	o, _ := e.svc.Create(ctx, input(uuid.NewString()))

	c, err := e.svc.Cancel(ctx, o.ID, o.UserID)
	if err != nil || c.Status != domain.OrderCancelled || c.RefundStatus != domain.RefundPending {
		t.Fatalf("got %s/%s, %v", c.Status, c.RefundStatus, err)
	}
	if n := len(e.eventsOf(t, events.OrderPaid)); n != 1 {
		t.Fatalf("the order was paid for a moment: %d order.paid", n)
	}
	var p events.OrderCancelledPayload
	mustJSON(t, e.eventsOf(t, events.OrderCancelled)[0].Payload, &p)
	if !p.Restock || p.CancelledFrom != domain.OrderPaid {
		t.Fatalf("payload %+v: a refund is needed", p)
	}
}

func TestCancelPaymentUnavailableChangesNothing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.payments.set(returns(domain.PaymentPending), func(string) (string, error) {
		return "", &UnavailableError{Service: "payment", Sent: true, Cause: errors.New("down")}
	})
	o, _ := e.svc.Create(ctx, input(uuid.NewString()))
	if _, err := e.svc.Cancel(ctx, o.ID, o.UserID); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("got %v", err)
	}
	if d, _ := e.svc.Get(ctx, o.ID, o.UserID, false); d.Status != domain.OrderAwaitingPayment {
		t.Fatalf("status %s", d.Status)
	}
}

func TestCancelPaidOrderRefunds(t *testing.T) {
	for _, upTo := range []int{0, 1, 2} { // paid, assembling, assembled
		e := newEnv(t)
		ctx := context.Background()
		o := paidOrder(t, e, nil)
		for range upTo {
			if _, err := e.svc.Advance(ctx, o.ID); err != nil {
				t.Fatal(err)
			}
		}
		c, err := e.svc.Cancel(ctx, o.ID, o.UserID)
		if err != nil || c.Status != domain.OrderCancelled || c.RefundStatus != domain.RefundPending {
			t.Fatalf("step %d: got %s/%s, %v", upTo, c.Status, c.RefundStatus, err)
		}
		var p events.OrderCancelledPayload
		mustJSON(t, e.eventsOf(t, events.OrderCancelled)[0].Payload, &p)
		if !p.Restock || p.UserID != o.UserID {
			t.Fatalf("payload %+v", p)
		}
		if e.payments.voidCalls != 0 {
			t.Fatal("a paid order is refunded by the event, not voided")
		}

		// Payment returns the money.
		refunded := eventFrom(t, events.PaymentRefunded, events.PaymentResultPayload{OrderID: o.ID, Amount: o.Total})
		for range 2 {
			if err := e.svc.OnPaymentEvent(ctx, refunded); err != nil {
				t.Fatal(err)
			}
		}
		d, _ := e.svc.Get(ctx, o.ID, o.UserID, false)
		if d.RefundStatus != domain.RefundRefunded || d.Status != domain.OrderCancelled {
			t.Fatalf("got %s/%s", d.Status, d.RefundStatus)
		}
		// the buyer's SSE is told about the refund: the last status event carries it
		evs := e.eventsOf(t, events.OrderStatusChanged)
		var last events.OrderStatusChangedPayload
		mustJSON(t, evs[len(evs)-1].Payload, &last)
		if last.RefundStatus != domain.RefundRefunded || last.Version != d.Version {
			t.Fatalf("last status event %+v, order version %d", last, d.Version)
		}
	}
}

func TestCancelAfterHandoverIsRefused(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	o := paidOrder(t, e, nil)
	for range 3 { // assembling, assembled, handed_over
		if _, err := e.svc.Advance(ctx, o.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Cancel(ctx, o.ID, o.UserID); !errors.Is(err, ErrCancelNotAllowed) {
		t.Fatalf("got %v", err)
	}
}

func TestCancelSomeoneElsesOrderIsNotFound(t *testing.T) {
	e := newEnv(t)
	o := paidOrder(t, e, nil)
	if _, err := e.svc.Cancel(context.Background(), o.ID, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestGetAndListRespectOwnership(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob := uuid.NewString(), uuid.NewString()
	a1 := paidOrder(t, e, func(in *CreateInput) { in.UserID = alice })
	paidOrder(t, e, func(in *CreateInput) { in.UserID = alice })
	b1 := paidOrder(t, e, func(in *CreateInput) { in.UserID = bob })
	if _, err := e.svc.Advance(ctx, a1.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Get(ctx, a1.ID, bob, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob reads alice's order: %v", err)
	}
	if d, err := e.svc.Get(ctx, a1.ID, "florist-id", true); err != nil || d.ID != a1.ID {
		t.Fatalf("florist: %v", err)
	}
	mine, _ := e.svc.List(ctx, ListQuery{UserID: alice})
	if len(mine) != 2 {
		t.Fatalf("alice sees %d orders", len(mine))
	}
	for _, o := range mine {
		if o.UserID != alice || len(o.Items) == 0 {
			t.Fatalf("bad order in the list: %+v", o)
		}
	}
	all, _ := e.svc.List(ctx, ListQuery{Staff: true})
	if len(all) != 3 {
		t.Fatalf("florist sees %d orders", len(all))
	}
	assembling, _ := e.svc.List(ctx, ListQuery{Staff: true, Status: domain.OrderAssembling})
	if len(assembling) != 1 || assembling[0].ID != a1.ID {
		t.Fatalf("filter by status: %d orders", len(assembling))
	}
	if _, err := e.svc.List(ctx, ListQuery{Staff: true, Status: "nonsense"}); err == nil {
		t.Fatal("an unknown status must be refused")
	}
	_ = b1
}

func TestListHidesOrdersBeingReserved(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	user := uuid.NewString()
	req, _ := input(user).validate(e.clock.Now(), moscow)
	if _, _, err := e.svc.begin(ctx, req); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.List(ctx, ListQuery{UserID: user}); len(list) != 0 {
		t.Fatalf("an order in reserving is not shown, got %d", len(list))
	}
}

func TestPromoPercent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if p, err := e.svc.PromoPercent(ctx, " love10 "); err != nil || p != 10 {
		t.Fatalf("got %d, %v", p, err)
	}
	if p, err := e.svc.PromoPercent(ctx, ""); err != nil || p != 0 {
		t.Fatalf("no code: %d, %v", p, err)
	}
	for _, q := range []string{
		`UPDATE promo_codes SET active = false`,
		`UPDATE promo_codes SET active = true, valid_until = '2026-12-01'`,
	} {
		if _, err := e.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.PromoPercent(ctx, "LOVE10"); err == nil {
			t.Fatalf("%s: the code must be refused", q)
		}
	}
	if _, err := e.svc.PromoPercent(ctx, "NOPE"); err == nil {
		t.Fatal("unknown code")
	}
}

func TestCatalogAnswerIsChecked(t *testing.T) {
	cases := map[string]func(items []events.Item) Reservation{
		"missing item": func(items []events.Item) Reservation {
			r := Reservation{}
			for _, it := range items[1:] {
				r.Items = append(r.Items, ReservedItem{ItemID: it.ItemID, Name: "x", Price: 100, Qty: it.Qty})
			}
			return r
		},
		"wrong quantity": func(items []events.Item) Reservation {
			r := Reservation{}
			for _, it := range items {
				r.Items = append(r.Items, ReservedItem{ItemID: it.ItemID, Name: "x", Price: 100, Qty: it.Qty + 1})
			}
			return r
		},
		"wrong type": func(items []events.Item) Reservation {
			r := Reservation{}
			for _, it := range items {
				r.Items = append(r.Items, ReservedItem{ItemID: it.ItemID, Name: "x", Price: 100, Qty: it.Qty, Type: domain.ItemRibbon})
			}
			return r
		},
		"wrapping of another size": func(items []events.Item) Reservation {
			r := Reservation{}
			for _, it := range items {
				r.Items = append(r.Items, ReservedItem{ItemID: it.ItemID, Name: "x", Price: 100, Qty: it.Qty, Size: WrapL})
			}
			return r
		},
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.catalog.fn = func(_ string, items []events.Item) (Reservation, error) { return answer(items), nil }
			_, err := e.svc.Create(context.Background(), input(uuid.NewString()))
			if err == nil {
				t.Fatal("an answer that does not fit the request must not become an order")
			}
			if len(e.payments.charged) != 0 {
				t.Fatal("must not charge")
			}
			if n := len(e.eventsOf(t, events.OrderCancelled)); n != 1 {
				t.Fatalf("the reservation must be released: %d order.cancelled", n)
			}
		})
	}
}

// The florist works only with orders that were paid: an order that waits for the
// payment, or was cancelled before it, is not in the list and cannot be opened.
func TestFloristSeesOnlyPaidOrders(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	user := uuid.NewString()

	paid := paidOrder(t, e, func(in *CreateInput) { in.UserID = user })
	cancelledAfter := paidOrder(t, e, func(in *CreateInput) { in.UserID = user })
	if _, err := e.svc.Cancel(ctx, cancelledAfter.ID, user); err != nil {
		t.Fatal(err)
	}

	e.payments.set(returns(domain.PaymentPending), voidReturns(domain.PaymentVoided))
	waiting, err := e.svc.Create(ctx, input(user))
	if err != nil {
		t.Fatal(err)
	}
	cancelledBefore, err := e.svc.Create(ctx, input(user))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Cancel(ctx, cancelledBefore.ID, user); err != nil {
		t.Fatal(err)
	}

	list, err := e.svc.List(ctx, ListQuery{Staff: true})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, o := range list {
		got[o.ID] = true
	}
	if !got[paid.ID] || !got[cancelledAfter.ID] || got[waiting.ID] || got[cancelledBefore.ID] || len(list) != 2 {
		t.Fatalf("florist list: %v", got)
	}
	if _, err := e.svc.Get(ctx, waiting.ID, "florist", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("florist opens an unpaid order: %v", err)
	}
	if _, err := e.svc.Get(ctx, paid.ID, "florist", true); err != nil {
		t.Fatal(err)
	}
	// the buyer still sees all of their own orders
	if mine, _ := e.svc.List(ctx, ListQuery{UserID: user}); len(mine) != 4 {
		t.Fatalf("the buyer sees %d orders, want 4", len(mine))
	}
}
