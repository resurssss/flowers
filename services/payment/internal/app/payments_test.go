package app_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/dbtest"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/services/payment/internal/app"
)

func setup(t *testing.T, slowSettle time.Duration) (*app.Service, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.New(t, os.DirFS("../.."), "migrations")
	return app.New(pool, nil, slowSettle), pool
}

func flags(t *testing.T, svc *app.Service, fail, slow bool) {
	t.Helper()
	if _, err := svc.SetFlags(context.Background(), &fail, &slow); err != nil {
		t.Fatal(err)
	}
}

func outboxTypes(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT event_type FROM outbox_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func cancelled(t *testing.T, orderID string, restock bool) events.Envelope {
	t.Helper()
	env, err := events.NewEnvelope(context.Background(), events.OrderCancelled, events.OrderCancelledPayload{
		OrderID: orderID, UserID: uuid.NewString(), CancelledFrom: domain.OrderPaid, Restock: restock,
	})
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestChargeFlags(t *testing.T) {
	svc, _ := setup(t, 0)
	ctx := context.Background()

	cases := []struct {
		name       string
		fail, slow bool
		want       string
	}{
		{"normal", false, false, domain.PaymentSucceeded},
		{"fail flag", true, false, domain.PaymentFailed},
		{"slow flag", false, true, domain.PaymentPending},
		{"fail beats slow", true, true, domain.PaymentFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			flags(t, svc, c.fail, c.slow)
			got, err := svc.Charge(ctx, uuid.NewString(), 150000)
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestChargeIsIdempotentAndKeepsFirstOutcome(t *testing.T) {
	svc, _ := setup(t, 0)
	ctx := context.Background()
	id := uuid.NewString()

	first, err := svc.Charge(ctx, id, 150000)
	if err != nil || first != domain.PaymentSucceeded {
		t.Fatalf("first: %q, %v", first, err)
	}
	flags(t, svc, true, false) // a flag switched later must not change an old payment
	again, err := svc.Charge(ctx, id, 150000)
	if err != nil || again != domain.PaymentSucceeded {
		t.Fatalf("repeat: %q, %v", again, err)
	}
	if _, err := svc.Charge(ctx, id, 99); !errors.Is(err, app.ErrAmountMismatch) {
		t.Fatalf("other amount: want ErrAmountMismatch, got %v", err)
	}
}

func TestVoid(t *testing.T) {
	svc, _ := setup(t, 0)
	ctx := context.Background()

	t.Run("pending becomes voided", func(t *testing.T) {
		flags(t, svc, false, true)
		id := uuid.NewString()
		if st, _ := svc.Charge(ctx, id, 100); st != domain.PaymentPending {
			t.Fatalf("setup: %q", st)
		}
		for range 2 { // idempotent
			if st, err := svc.Void(ctx, id); err != nil || st != domain.PaymentVoided {
				t.Fatalf("void: %q, %v", st, err)
			}
		}
		if st, _ := svc.Charge(ctx, id, 100); st != domain.PaymentVoided {
			t.Fatalf("a voided payment must stay voided, got %q", st)
		}
	})

	t.Run("succeeded cannot be voided", func(t *testing.T) {
		flags(t, svc, false, false)
		id := uuid.NewString()
		_, _ = svc.Charge(ctx, id, 100)
		st, err := svc.Void(ctx, id)
		if !errors.Is(err, app.ErrNotVoidable) || st != domain.PaymentSucceeded {
			t.Fatalf("got %q, %v", st, err)
		}
	})

	t.Run("failed stays failed", func(t *testing.T) {
		flags(t, svc, true, false)
		id := uuid.NewString()
		_, _ = svc.Charge(ctx, id, 100)
		if st, err := svc.Void(ctx, id); err != nil || st != domain.PaymentFailed {
			t.Fatalf("got %q, %v", st, err)
		}
	})

	t.Run("unknown order: a late payment is not taken", func(t *testing.T) {
		flags(t, svc, false, false)
		id := uuid.NewString()
		if st, err := svc.Void(ctx, id); err != nil || st != domain.PaymentVoided {
			t.Fatalf("void: %q, %v", st, err)
		}
		if st, err := svc.Charge(ctx, id, 100); err != nil || st != domain.PaymentVoided {
			t.Fatalf("late charge: %q, %v", st, err)
		}
	})
}

func TestRefundOnOrderCancelled(t *testing.T) {
	svc, pool := setup(t, 0)
	ctx := context.Background()
	id := uuid.NewString()
	if st, _ := svc.Charge(ctx, id, 250000); st != domain.PaymentSucceeded {
		t.Fatal("setup failed")
	}

	// Cancelled before payment: nothing to return.
	if err := svc.OnOrderCancelled(ctx, cancelled(t, id, false)); err != nil {
		t.Fatal(err)
	}
	if got := outboxTypes(t, pool); len(got) != 0 {
		t.Fatalf("restock=false must not refund, outbox: %v", got)
	}

	env := cancelled(t, id, true)
	if err := svc.OnOrderCancelled(ctx, env); err != nil {
		t.Fatal(err)
	}
	if err := svc.OnOrderCancelled(ctx, env); err != nil { // the same event again
		t.Fatal(err)
	}
	// The same order cancelled by another event (a replay): still one refund.
	if err := svc.OnOrderCancelled(ctx, cancelled(t, id, true)); err != nil {
		t.Fatal(err)
	}
	got := outboxTypes(t, pool)
	if len(got) != 1 || got[0] != events.PaymentRefunded {
		t.Fatalf("want exactly one payment.refunded, got %v", got)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM payments WHERE order_id = $1::uuid`, id).Scan(&status); err != nil || status != domain.PaymentRefunded {
		t.Fatalf("status %q, %v", status, err)
	}
}

func TestRefundNeedsSucceededPayment(t *testing.T) {
	svc, _ := setup(t, 0)
	ctx := context.Background()

	if err := svc.OnOrderCancelled(ctx, cancelled(t, uuid.NewString(), true)); err == nil {
		t.Fatal("unknown payment: the event must fail so that it is retried")
	}

	flags(t, svc, false, true)
	id := uuid.NewString()
	_, _ = svc.Charge(ctx, id, 100)
	if err := svc.OnOrderCancelled(ctx, cancelled(t, id, true)); err == nil {
		t.Fatal("pending payment: the event must fail so that it is retried")
	}
}

func TestSettlePending(t *testing.T) {
	svc, pool := setup(t, time.Millisecond)
	ctx := context.Background()
	flags(t, svc, false, true)
	hung, voided := uuid.NewString(), uuid.NewString()
	_, _ = svc.Charge(ctx, hung, 777)
	_, _ = svc.Charge(ctx, voided, 100)
	if _, err := svc.Void(ctx, voided); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)

	n, err := svc.SettlePending(ctx)
	if err != nil || n != 1 {
		t.Fatalf("settled %d, %v; want 1", n, err)
	}
	if got := outboxTypes(t, pool); len(got) != 1 || got[0] != events.PaymentSucceeded {
		t.Fatalf("outbox: %v", got)
	}
	if st, _ := svc.Charge(ctx, hung, 777); st != domain.PaymentSucceeded {
		t.Fatalf("hung payment: %q", st)
	}
	if n, _ := svc.SettlePending(ctx); n != 0 {
		t.Fatalf("second pass settled %d", n)
	}
}

func TestSettleDisabledByDefault(t *testing.T) {
	svc, _ := setup(t, 0)
	flags(t, svc, false, true)
	_, _ = svc.Charge(context.Background(), uuid.NewString(), 100)
	time.Sleep(10 * time.Millisecond)
	if n, err := svc.SettlePending(context.Background()); err != nil || n != 0 {
		t.Fatalf("got %d, %v", n, err)
	}
}

// With confirmation on, a new payment waits for the buyer on the bank page.
func TestBankPageConfirmAndDecline(t *testing.T) {
	svc, pool := setup(t, 0)
	svc.RequireConfirmation(true)
	ctx := context.Background()
	paid, refused, failed := uuid.NewString(), uuid.NewString(), uuid.NewString()

	for _, id := range []string{paid, refused} {
		if st, err := svc.Charge(ctx, id, 50000); err != nil || st != domain.PaymentPending {
			t.Fatalf("a new payment waits for the buyer: %s, %v", st, err)
		}
	}
	// the demo flag still declines at once
	flags(t, svc, true, false)
	if st, _ := svc.Charge(ctx, failed, 50000); st != domain.PaymentFailed {
		t.Fatalf("payment_fail: %s", st)
	}
	flags(t, svc, false, false)

	if st, err := svc.Confirm(ctx, paid); err != nil || st != domain.PaymentSucceeded {
		t.Fatalf("confirm: %s, %v", st, err)
	}
	if st, err := svc.Confirm(ctx, paid); err != nil || st != domain.PaymentSucceeded {
		t.Fatalf("a second click must be harmless: %s, %v", st, err)
	}
	if _, err := svc.Decline(ctx, paid); !errors.Is(err, app.ErrNotPending) {
		t.Fatalf("decline of a paid payment: %v", err)
	}

	if st, err := svc.Decline(ctx, refused); err != nil || st != domain.PaymentFailed {
		t.Fatalf("decline: %s, %v", st, err)
	}
	if _, err := svc.Confirm(ctx, refused); !errors.Is(err, app.ErrNotPending) {
		t.Fatalf("confirm of a refused payment: %v", err)
	}
	if _, err := svc.Confirm(ctx, uuid.NewString()); !errors.Is(err, app.ErrNoPayment) {
		t.Fatalf("no such payment: %v", err)
	}

	// a voided payment (the five minutes ran out) cannot be confirmed
	late := uuid.NewString()
	if _, err := svc.Charge(ctx, late, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Void(ctx, late); err != nil {
		t.Fatal(err)
	}
	if st, err := svc.Confirm(ctx, late); !errors.Is(err, app.ErrNotPending) || st != domain.PaymentVoided {
		t.Fatalf("confirm after void: %s, %v", st, err)
	}

	// exactly one event per decision, none for repeated clicks
	got := map[string]int{}
	for _, ty := range outboxTypes(t, pool) {
		got[ty]++
	}
	if got[events.PaymentSucceeded] != 1 || got[events.PaymentFailed] != 1 {
		t.Fatalf("events: %v", got)
	}
}
