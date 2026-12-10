package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/events"

	"bloomy.local/services/catalog/internal/app"
)

const wrapID = "0b0e0000-0000-4000-8000-000000000201"

func event(t *testing.T, typ string, payload any) events.Envelope {
	t.Helper()
	env, err := events.NewEnvelope(context.Background(), typ, payload)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestReserveIsAllOrNothingAndIdempotent(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	order := uuid.NewString()

	for i, in := range []app.ReserveInput{
		{OrderID: "x", Items: []app.Line{{ItemID: roseID, Qty: 1}}},
		{OrderID: order},
		{OrderID: order, Items: []app.Line{{ItemID: roseID, Qty: 0}}},
		{OrderID: order, Items: []app.Line{{ItemID: "rose", Qty: 1}}},
	} {
		if _, err := e.svc.Reserve(ctx, in); kind(err) != app.KindInvalid {
			t.Errorf("case %d: want invalid, got %v", i, err)
		}
	}

	// Kraft wrapping has stock 0: nothing is reserved, rose included (scenario 5).
	_, err := e.svc.Reserve(ctx, app.ReserveInput{OrderID: order, Items: []app.Line{{ItemID: roseID, Qty: 5}, {ItemID: wrapID, Qty: 1}}})
	var short *app.ShortageError
	if !errors.As(err, &short) || len(short.Items) != 1 || short.Items[0].ItemID != wrapID || short.Items[0].Available != 0 {
		t.Fatalf("shortage: %v %+v", err, short)
	}
	if _, ok := e.store.Reservation(order); ok {
		t.Fatal("a failed reservation must save nothing")
	}

	// The same item twice is summed.
	in := app.ReserveInput{OrderID: order, Items: []app.Line{{ItemID: roseID, Qty: 100}, {ItemID: roseID, Qty: 50}}}
	r, err := e.svc.Reserve(ctx, in)
	if err != nil || len(r.Items) != 1 || r.Items[0].Qty != 150 || r.Items[0].Price != 25000 || r.Items[0].Name != "Роза" {
		t.Fatalf("reserve: %+v %v", r, err)
	}
	if d := time.Until(r.ExpiresAt); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("reservation must live 15 minutes, got %v", d)
	}
	again, err := e.svc.Reserve(ctx, in)
	if err != nil || !again.ExpiresAt.Equal(r.ExpiresAt) {
		t.Fatalf("a repeat must return the same reservation: %+v %v", again, err)
	}

	it, _ := e.svc.Item(ctx, roseID)
	if it.Reserved != 150 {
		t.Fatalf("reserved on the item: %d", it.Reserved)
	}
	// 300 in stock, 150 held: another order cannot take 151.
	_, err = e.svc.Reserve(ctx, app.ReserveInput{OrderID: uuid.NewString(), Items: []app.Line{{ItemID: roseID, Qty: 151}}})
	if !errors.As(err, &short) || short.Items[0].Available != 150 {
		t.Fatalf("second order: %v", err)
	}
	// The florist cannot drop the stock below what is held.
	if _, err := e.svc.SetStock(ctx, roseID, 100); kind(err) != app.KindConflict {
		t.Fatalf("stock below reserved: %v", err)
	}
}

func TestOffSaleCannotBeReserved(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.SetActive(ctx, roseID, false); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Reserve(ctx, app.ReserveInput{OrderID: uuid.NewString(), Items: []app.Line{{ItemID: roseID, Qty: 1}}})
	var short *app.ShortageError
	if !errors.As(err, &short) {
		t.Fatalf("off sale: %v", err)
	}
}

func TestParallelOrdersNeverOversell(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.svc.Reserve(context.Background(), app.ReserveInput{OrderID: uuid.NewString(), Items: []app.Line{{ItemID: roseID, Qty: 121}}})
			if err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 2 {
		t.Fatalf("300 roses fit two bouquets of 121, reserved %d", ok)
	}
}

func TestPaidThenCancelledWithRestock(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	order := uuid.NewString()
	if _, err := e.svc.Reserve(ctx, app.ReserveInput{OrderID: order, Items: []app.Line{{ItemID: roseID, Qty: 21}}}); err != nil {
		t.Fatal(err)
	}

	paid := event(t, events.OrderPaid, events.OrderPaidPayload{OrderID: order})
	for i := 0; i < 2; i++ { // the second delivery is a duplicate
		if err := e.svc.OrderPaid(ctx, paid); err != nil {
			t.Fatal(err)
		}
	}
	it, _ := e.store.Get(ctx, roseID)
	if it.Stock != 279 || it.Reserved != 0 {
		t.Fatalf("after order.paid twice: stock %d reserved %d", it.Stock, it.Reserved)
	}

	cancel := event(t, events.OrderCancelled, events.OrderCancelledPayload{OrderID: order, Restock: true})
	for i := 0; i < 2; i++ {
		if err := e.svc.OrderCancelled(ctx, cancel); err != nil {
			t.Fatal(err)
		}
	}
	it, _ = e.store.Get(ctx, roseID)
	if it.Stock != 300 {
		t.Fatalf("restock must return the flowers once: %d", it.Stock)
	}
}

func TestCancelBeforePaymentReleases(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	order := uuid.NewString()
	if _, err := e.svc.Reserve(ctx, app.ReserveInput{OrderID: order, Items: []app.Line{{ItemID: roseID, Qty: 10}}}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.OrderCancelled(ctx, event(t, events.OrderCancelled, events.OrderCancelledPayload{OrderID: order})); err != nil {
		t.Fatal(err)
	}
	it, _ := e.store.Get(ctx, roseID)
	if it.Stock != 300 || it.Reserved != 0 {
		t.Fatalf("released: stock %d reserved %d", it.Stock, it.Reserved)
	}
	// An order cancelled without a reservation (scenario 5) is fine too.
	if err := e.svc.OrderCancelled(ctx, event(t, events.OrderCancelled, events.OrderCancelledPayload{OrderID: uuid.NewString()})); err != nil {
		t.Fatal(err)
	}
}
