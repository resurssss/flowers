package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
)

func TestCreateHappyPath(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := input(uuid.NewString())
	in.PromoCode = "love10"

	o, err := e.svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != domain.OrderPaid {
		t.Fatalf("status %s", o.Status)
	}
	// 5 flowers + wrapping + ribbon + 1 addition, 100.00 each: 5*10000 + 3*10000
	if o.ItemsTotal != 80000 || o.Discount != 8000 || o.DeliveryPrice != DeliveryPrice || o.Total != 80000-8000+DeliveryPrice {
		t.Fatalf("totals: items %d discount %d delivery %d total %d", o.ItemsTotal, o.Discount, o.DeliveryPrice, o.Total)
	}
	if len(o.Items) != 4 {
		t.Fatalf("snapshot has %d items", len(o.Items))
	}
	types := map[string]int{}
	for _, it := range o.Items {
		types[it.Type] += it.Qty
	}
	if types[domain.ItemFlower] != 5 || types[domain.ItemWrapping] != 1 || types[domain.ItemRibbon] != 1 || types[domain.ItemAddon] != 1 {
		t.Fatalf("item types: %v", types)
	}
	if len(e.payments.charged) != 1 || e.payments.charged[0] != o.Total {
		t.Fatalf("payment asked for %v, order total %d", e.payments.charged, o.Total)
	}

	// The same key again: the same order, nothing new.
	again, err := e.svc.Create(ctx, in)
	if err != nil || again.ID != o.ID {
		t.Fatalf("repeat: %v, %v", again.ID, err)
	}
	if e.count(t, "orders") != 1 || len(e.payments.charged) != 1 || e.catalog.calls != 1 {
		t.Fatalf("a repeat made orders=%d charges=%d reservations=%d", e.count(t, "orders"), len(e.payments.charged), e.catalog.calls)
	}

	// Events: every status change, then order.paid with all the items.
	var changes []string
	for _, r := range e.eventsOf(t, events.OrderStatusChanged) {
		var p events.OrderStatusChangedPayload
		mustJSON(t, r.Payload, &p)
		changes = append(changes, p.Status)
	}
	want := []string{domain.OrderReserving, domain.OrderAwaitingPayment, domain.OrderPaid}
	if len(changes) != 3 || changes[0] != want[0] || changes[1] != want[1] || changes[2] != want[2] {
		t.Fatalf("status events %v, want %v", changes, want)
	}
	paid := e.eventsOf(t, events.OrderPaid)
	if len(paid) != 1 {
		t.Fatalf("%d order.paid events", len(paid))
	}
	var pp events.OrderPaidPayload
	mustJSON(t, paid[0].Payload, &pp)
	if pp.OrderID != o.ID || len(pp.Items) != 4 {
		t.Fatalf("order.paid payload: %+v", pp)
	}
	if n := e.count(t, "order_status_history"); n != 3 {
		t.Fatalf("history rows: %d", n)
	}
}

func TestCreatePickupHasNoDeliveryPrice(t *testing.T) {
	e := newEnv(t)
	in := input(uuid.NewString())
	in.Fulfillment, in.AddressText = domain.FulfillmentPickup, "must be dropped"
	o, err := e.svc.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if o.DeliveryPrice != 0 || o.Total != o.ItemsTotal || o.AddressText != "" {
		t.Fatalf("pickup: delivery %d total %d address %q", o.DeliveryPrice, o.Total, o.AddressText)
	}
}

func TestCreateValidatesBeforeTouchingAnyone(t *testing.T) {
	e := newEnv(t)
	in := input(uuid.NewString())
	in.PromoCode = "NOPE"
	_, err := e.svc.Create(context.Background(), in)
	var v *ValidationError
	if !errors.As(err, &v) || v.Code != "promo_invalid" {
		t.Fatalf("want promo_invalid, got %v", err)
	}
	if e.count(t, "orders") != 0 || e.catalog.calls != 0 {
		t.Fatal("a rejected request must leave no trace")
	}
}

func TestCreateOutOfStock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.catalog.fn = func(string, []events.Item) (Reservation, error) {
		return Reservation{}, &OutOfStockError{Items: []byte(`[{"item_id":"x","available":2}]`)}
	}
	in := input(uuid.NewString())

	_, err := e.svc.Create(ctx, in)
	var re *RejectError
	if !errors.As(err, &re) || re.Status != http.StatusConflict || re.Code != "out_of_stock" || string(re.Items) != `[{"item_id":"x","available":2}]` {
		t.Fatalf("got %#v", err)
	}
	var status, reason string
	if err := e.pool.QueryRow(ctx, `SELECT status, cancel_reason FROM orders WHERE id = $1::uuid`, re.OrderID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != domain.OrderCancelled || reason != ReasonOutOfStock {
		t.Fatalf("order is %s/%s", status, reason)
	}
	if n := len(e.eventsOf(t, events.OrderCancelled)); n != 0 {
		t.Fatalf("no reservation exists, so nothing to release; got %d order.cancelled", n)
	}
	if len(e.payments.charged) != 0 {
		t.Fatal("the buyer must not be charged")
	}

	// A repeat gives the same answer, no second order.
	_, err = e.svc.Create(ctx, in)
	if !errors.As(err, &re) || re.Code != "out_of_stock" || e.count(t, "orders") != 1 {
		t.Fatalf("repeat: %v, orders %d", err, e.count(t, "orders"))
	}
}

func TestCreateCatalogUnavailable(t *testing.T) {
	cases := []struct {
		name        string
		sent        bool
		wantRelease int
	}{
		{"timeout: a reservation may exist", true, 1},
		{"breaker open: nothing was sent", false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.catalog.fn = func(string, []events.Item) (Reservation, error) {
				return Reservation{}, &UnavailableError{Service: "catalog", Sent: c.sent, Cause: errors.New("timeout")}
			}
			_, err := e.svc.Create(context.Background(), input(uuid.NewString()))
			var re *RejectError
			if !errors.As(err, &re) || re.Status != http.StatusServiceUnavailable {
				t.Fatalf("got %v", err)
			}
			cancelled := e.eventsOf(t, events.OrderCancelled)
			if len(cancelled) != c.wantRelease {
				t.Fatalf("order.cancelled events: %d, want %d", len(cancelled), c.wantRelease)
			}
			if c.wantRelease == 1 {
				var p events.OrderCancelledPayload
				mustJSON(t, cancelled[0].Payload, &p)
				if p.Restock || p.CancelledFrom != domain.OrderReserving {
					t.Fatalf("payload %+v: before payment Catalog only releases", p)
				}
			}
		})
	}
}

func TestCreatePaymentFailed(t *testing.T) {
	e := newEnv(t)
	e.payments.set(returns(domain.PaymentFailed), nil)
	_, err := e.svc.Create(context.Background(), input(uuid.NewString()))
	var re *RejectError
	if !errors.As(err, &re) || re.Status != http.StatusPaymentRequired || re.Code != "payment_failed" {
		t.Fatalf("got %v", err)
	}
	cancelled := e.eventsOf(t, events.OrderCancelled)
	if len(cancelled) != 1 {
		t.Fatalf("the reservation must be released: %d order.cancelled", len(cancelled))
	}
	var p events.OrderCancelledPayload
	mustJSON(t, cancelled[0].Payload, &p)
	if p.Restock || p.CancelledFrom != domain.OrderAwaitingPayment {
		t.Fatalf("payload %+v", p)
	}
	if len(e.eventsOf(t, events.OrderPaid)) != 0 {
		t.Fatal("a declined payment must not publish order.paid")
	}
}

func TestCreatePaymentPendingThenSucceededEvent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.payments.set(returns(domain.PaymentPending), nil)

	o, err := e.svc.Create(ctx, input(uuid.NewString()))
	if err != nil || o.Status != domain.OrderAwaitingPayment {
		t.Fatalf("got %s, %v", o.Status, err)
	}

	ev := eventFrom(t, events.PaymentSucceeded, events.PaymentResultPayload{OrderID: o.ID, Amount: o.Total})
	for range 2 { // the broker may deliver it twice
		if err := e.svc.OnPaymentEvent(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	d, err := e.svc.Get(ctx, o.ID, o.UserID, false)
	if err != nil || d.Status != domain.OrderPaid {
		t.Fatalf("got %s, %v", d.Status, err)
	}
	if n := len(e.eventsOf(t, events.OrderPaid)); n != 1 {
		t.Fatalf("%d order.paid events, want 1", n)
	}
	// the result of the same payment, delivered as another event: no second change
	if err := e.svc.OnPaymentEvent(ctx, eventFrom(t, events.PaymentSucceeded, events.PaymentResultPayload{OrderID: o.ID, Amount: o.Total})); err != nil {
		t.Fatal(err)
	}
	if n := len(e.eventsOf(t, events.OrderPaid)); n != 1 {
		t.Fatalf("%d order.paid events after a replay, want 1", n)
	}
}

func TestCreatePaymentPendingThenFailedEvent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.payments.set(returns(domain.PaymentPending), nil)
	o, _ := e.svc.Create(ctx, input(uuid.NewString()))

	if err := e.svc.OnPaymentEvent(ctx, eventFrom(t, events.PaymentFailed, events.PaymentResultPayload{OrderID: o.ID, Amount: o.Total})); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Get(ctx, o.ID, o.UserID, false)
	if d.Status != domain.OrderCancelled || d.CancelReason != ReasonPaymentFailed {
		t.Fatalf("got %s/%s", d.Status, d.CancelReason)
	}
	if n := len(e.eventsOf(t, events.OrderCancelled)); n != 1 {
		t.Fatalf("%d order.cancelled events", n)
	}
}

func TestPaymentEventForUnknownOrderIsRetried(t *testing.T) {
	e := newEnv(t)
	err := e.svc.OnPaymentEvent(context.Background(),
		eventFrom(t, events.PaymentSucceeded, events.PaymentResultPayload{OrderID: uuid.NewString(), Amount: 1}))
	if err == nil {
		t.Fatal("an event for an order we do not have must fail so that the consumer retries it")
	}
}

func TestPendingTimeoutVoidsThePayment(t *testing.T) {
	cases := []struct {
		name       string
		void       string
		wantStatus string
	}{
		{"void passes", domain.PaymentVoided, domain.OrderCancelled},
		{"payment slipped through", domain.PaymentSucceeded, domain.OrderPaid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			e.payments.set(returns(domain.PaymentPending), voidReturns(c.void))
			o, _ := e.svc.Create(ctx, input(uuid.NewString()))

			e.clock.Advance(4 * time.Minute)
			if n, _ := e.svc.RecoverSagas(ctx); n != 0 {
				t.Fatalf("nothing is due after 4 minutes, handled %d", n)
			}
			e.clock.Advance(2 * time.Minute)
			if n, err := e.svc.RecoverSagas(ctx); err != nil || n != 1 {
				t.Fatalf("handled %d, %v", n, err)
			}
			d, _ := e.svc.Get(ctx, o.ID, o.UserID, false)
			if d.Status != c.wantStatus {
				t.Fatalf("status %s, want %s", d.Status, c.wantStatus)
			}
			var path []string
			for _, h := range d.History {
				path = append(path, h.To)
			}
			if path[len(path)-2] != domain.OrderPaymentTimeout {
				t.Fatalf("the order must pass payment_timeout: %v", path)
			}
			if e.payments.voidCalls != 1 {
				t.Fatalf("%d void calls", e.payments.voidCalls)
			}
		})
	}
}

func TestPaymentTimesOutAndVoidFailsThenRecovers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	down := errors.New("connection refused")
	// Payment answers nothing useful: the charge times out, the void fails too.
	e.payments.set(
		func(string, int64) (string, error) {
			return "", &UnavailableError{Service: "payment", Sent: true, Cause: down}
		},
		func(string) (string, error) {
			return "", &UnavailableError{Service: "payment", Sent: true, Cause: down}
		})

	o, err := e.svc.Create(ctx, input(uuid.NewString()))
	if err != nil || o.Status != domain.OrderPaymentTimeout {
		t.Fatalf("got %s, %v: the order must wait in payment_timeout", o.Status, err)
	}

	// Still down after the retry pause: still waiting.
	e.clock.Advance(VoidRetry + time.Second)
	_, _ = e.svc.RecoverSagas(ctx)
	if d, _ := e.svc.Get(ctx, o.ID, o.UserID, false); d.Status != domain.OrderPaymentTimeout {
		t.Fatalf("status %s", d.Status)
	}

	// Payment is back.
	e.payments.set(nil, voidReturns(domain.PaymentVoided))
	e.clock.Advance(claimLease + time.Second)
	_, _ = e.svc.RecoverSagas(ctx)
	d, _ := e.svc.Get(ctx, o.ID, o.UserID, false)
	if d.Status != domain.OrderCancelled || d.CancelReason != ReasonPaymentTimeout {
		t.Fatalf("got %s/%s", d.Status, d.CancelReason)
	}
	if n := len(e.eventsOf(t, events.OrderCancelled)); n != 1 {
		t.Fatalf("%d order.cancelled events: the reservation must be released once", n)
	}
}

func TestPaymentUnavailableBreakerOpen(t *testing.T) {
	e := newEnv(t)
	e.payments.set(func(string, int64) (string, error) {
		return "", &UnavailableError{Service: "payment", Sent: false, Cause: errors.New("circuit breaker is open")}
	}, nil)
	_, err := e.svc.Create(context.Background(), input(uuid.NewString()))
	var re *RejectError
	if !errors.As(err, &re) || re.Status != http.StatusServiceUnavailable || re.Code != "payment_unavailable" {
		t.Fatalf("got %v", err)
	}
	if e.payments.voidCalls != 0 {
		t.Fatal("nothing reached Payment, there is nothing to void")
	}
	if n := len(e.eventsOf(t, events.OrderCancelled)); n != 1 {
		t.Fatalf("the reservation must be released: %d order.cancelled", n)
	}
}

func TestPaymentTimeoutCallThenVoidAnswers(t *testing.T) {
	// The charge call timed out, the void answers "voided": cancelled, 503.
	e := newEnv(t)
	e.payments.set(func(string, int64) (string, error) {
		return "", &UnavailableError{Service: "payment", Sent: true, Cause: errors.New("timeout")}
	}, voidReturns(domain.PaymentVoided))
	_, err := e.svc.Create(context.Background(), input(uuid.NewString()))
	var re *RejectError
	if !errors.As(err, &re) || re.Code != "payment_unavailable" {
		t.Fatalf("got %v", err)
	}
	// ... or the void says the payment did go through: the order is paid.
	e2 := newEnv(t)
	e2.payments.set(func(string, int64) (string, error) {
		return "", &UnavailableError{Service: "payment", Sent: true, Cause: errors.New("timeout")}
	}, voidReturns(domain.PaymentSucceeded))
	o, err := e2.svc.Create(context.Background(), input(uuid.NewString()))
	if err != nil || o.Status != domain.OrderPaid {
		t.Fatalf("got %s, %v", o.Status, err)
	}
}

func TestStuckReservingIsCancelled(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	req, err := input(uuid.NewString()).validate(e.clock.Now(), moscow)
	if err != nil {
		t.Fatal(err)
	}
	o, dup, err := e.svc.begin(ctx, req) // the request "dies" right after this
	if err != nil || dup != "" {
		t.Fatal(err, dup)
	}
	e.clock.Advance(ReserveStale + time.Second)
	if n, err := e.svc.RecoverSagas(ctx); err != nil || n != 1 {
		t.Fatalf("handled %d, %v", n, err)
	}
	d, _ := e.svc.Get(ctx, o.ID, o.UserID, false)
	if d.Status != domain.OrderCancelled || d.CancelReason != ReasonStuck {
		t.Fatalf("got %s/%s", d.Status, d.CancelReason)
	}
	if n := len(e.eventsOf(t, events.OrderCancelled)); n != 1 {
		t.Fatalf("a reservation may exist: %d order.cancelled", n)
	}
}

func TestWorkerRedrivesAnOrderWhoseRequestDied(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// The first call to Payment hangs for the request; the order stays in awaiting_payment.
	e.payments.set(func(string, int64) (string, error) { return "", context.DeadlineExceeded }, nil)
	o, err := e.svc.Create(ctx, input(uuid.NewString()))
	if err == nil {
		t.Fatalf("a plain error must not be hidden, got order %s", o.Status)
	}
	var id string
	if err := e.pool.QueryRow(ctx, `SELECT id::text FROM orders`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.payments.set(nil, nil) // Payment works again and charges
	e.clock.Advance(PaymentStale + time.Second)
	if n, _ := e.svc.RecoverSagas(ctx); n != 1 {
		t.Fatalf("handled %d", n)
	}
	d, _ := e.svc.Get(ctx, id, o.UserID, true)
	if d.Status != domain.OrderPaid {
		t.Fatalf("status %s", d.Status)
	}
}

func mustJSON(t *testing.T, raw []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentRepeatsCreateOneOrder(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := input(uuid.NewString())

	const n = 6
	ids := make(chan string, n)
	errs := make(chan error, n)
	for range n {
		go func() {
			o, err := e.svc.Create(ctx, in)
			ids <- o.ID
			errs <- err
		}()
	}
	seen := map[string]bool{}
	for range n {
		seen[<-ids] = true
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 1 || e.count(t, "orders") != 1 {
		t.Fatalf("%d different orders answered, %d stored", len(seen), e.count(t, "orders"))
	}
	if len(e.payments.charged) != 1 {
		t.Fatalf("the buyer was charged %d times", len(e.payments.charged))
	}
}
