package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"bloomy.local/pkg/correlation"
	"bloomy.local/services/order/internal/store"
)

const (
	workerInterval = 5 * time.Second
	workerBatch    = 20
	// claimLease: how long a replica keeps a saga it took; a crash gives the
	// saga to another replica after this time.
	claimLease = 30 * time.Second
)

// RecoverSagas takes the sagas whose deadline has passed and finishes them. It
// is what makes the saga survive a crash and a slow payment:
//
//	reserving         the request died after the order was stored: cancel, release the reservation
//	payment           the request died around the payment: ask Payment again (idempotent)
//	payment_pending   the payment hangs for five minutes: move to payment_timeout, void it
//	payment_timeout   Payment did not answer to the void: void again
//
// It returns how many sagas were handled.
func (s *Service) RecoverSagas(ctx context.Context) (int, error) {
	due, err := s.store.ClaimDueSagas(ctx, s.now(), claimLease, workerBatch)
	if err != nil {
		return 0, err
	}
	for _, g := range due {
		ctx := correlation.Ensure(ctx)
		s.log.InfoContext(ctx, "saga recovery", "order_id", g.OrderID, "step", g.Step, "attempt", g.Attempts)
		if err := s.recoverOne(ctx, g); err != nil && ctx.Err() == nil {
			// A RejectError only says the order was cancelled: that is a result.
			var rejected *RejectError
			if !errors.As(err, &rejected) {
				s.log.WarnContext(ctx, "saga recovery failed, will retry", "order_id", g.OrderID, "step", g.Step, "error", err)
			}
		}
	}
	return len(due), nil
}

func (s *Service) recoverOne(ctx context.Context, g store.Saga) error {
	var err error
	switch g.Step {
	case store.StepReserving:
		_, err = s.cancelUnpaid(ctx, g.OrderID, ReasonStuck, true)
	case store.StepPayment:
		_, err = s.pay(ctx, g.OrderID)
	case store.StepPaymentPending:
		_, err = s.parkForVoid(ctx, g.OrderID, errPendingTooLong)
		if err == nil {
			_, err = s.voidAndResolve(ctx, g.OrderID, ReasonPaymentTimeout)
		}
	case store.StepPaymentTimeout:
		_, err = s.voidAndResolve(ctx, g.OrderID, ReasonPaymentTimeout)
	}
	return err
}

var errPendingTooLong = errors.New("the payment was pending for more than five minutes")

// Worker runs RecoverSagas in the background.
type Worker struct {
	svc    *Service
	log    *slog.Logger
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewWorker(svc *Service, log *slog.Logger) *Worker { return &Worker{svc: svc, log: log} }

// Start runs the loop.
func (w *Worker) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		t := time.NewTicker(workerInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if _, err := w.svc.RecoverSagas(ctx); err != nil && ctx.Err() == nil {
					w.log.WarnContext(ctx, "saga worker pass failed", "error", err)
				}
			}
		}
	}()
}

// Shutdown stops the loop and waits for the pass in progress.
func (w *Worker) Shutdown(ctx context.Context) error {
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
