package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/outbox"
	"bloomy.local/services/payment/internal/store"
)

const settleBatch = 20

// SettlePending succeeds the payments that hung (payment_slow) for longer than
// the settle delay and publishes payment.succeeded for each, which is how the
// result of a pending payment reaches Order. It returns how many were settled.
// With delay 0 it does nothing.
func (s *Service) SettlePending(ctx context.Context) (int, error) {
	if s.slowSettle <= 0 {
		return 0, nil
	}
	var done []store.Payment
	err := s.store.Tx(ctx, func(tx pgx.Tx) error {
		done = nil
		list, err := store.LockPendingOlderThan(ctx, tx, time.Now().Add(-s.slowSettle), settleBatch)
		if err != nil {
			return err
		}
		for _, p := range list {
			if err := store.SetStatus(ctx, tx, p.OrderID, domain.PaymentSucceeded); err != nil {
				return err
			}
			env, err := events.NewEnvelope(ctx, events.PaymentSucceeded, events.PaymentResultPayload{OrderID: p.OrderID, Amount: p.Amount})
			if err != nil {
				return err
			}
			if err := outbox.Add(ctx, tx, env); err != nil {
				return err
			}
			done = append(done, p)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, p := range done {
		s.metrics.settled(p.Amount)
	}
	return len(done), nil
}

// Settler runs SettlePending once a second in the background.
type Settler struct {
	svc    *Service
	log    *slog.Logger
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewSettler(svc *Service, log *slog.Logger) *Settler { return &Settler{svc: svc, log: log} }

// Start runs the loop.
func (w *Settler) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if _, err := w.svc.SettlePending(ctx); err != nil && ctx.Err() == nil {
					w.log.WarnContext(ctx, "settling pending payments failed, will retry", "error", err)
				}
			}
		}
	}()
}

// Shutdown stops the loop and waits for the pass in progress.
func (w *Settler) Shutdown(ctx context.Context) error {
	if w.cancel != nil {
		w.cancel()
	}
	done := make(chan struct{})
	go func() { w.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
