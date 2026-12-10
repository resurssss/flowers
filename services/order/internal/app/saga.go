package app

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/domain"
	"bloomy.local/services/order/internal/store"
)

// pay is the pivot of the saga: the payment. It is safe to call again for an
// order that is waiting for payment (Payment is idempotent by order id), so
// the worker uses it to finish an order whose request died halfway.
func (s *Service) pay(ctx context.Context, id string) (store.Order, error) {
	o, found, err := store.GetOrder(ctx, s.pool, id)
	if err != nil {
		return store.Order{}, err
	}
	if !found {
		return store.Order{}, ErrNotFound
	}
	if o.Status != domain.OrderAwaitingPayment {
		return s.outcome(ctx, id)
	}

	status, err := s.payments.Charge(ctx, id, o.Total)
	var un *UnavailableError
	switch {
	case errors.As(err, &un) && !un.Sent:
		// The circuit breaker is open: no money moved. Compensate.
		return s.cancelUnpaid(ctx, id, ReasonPaymentUnavailable, true)
	case errors.As(err, &un):
		// Timeout or 5xx: the payment may have gone through. Void decides.
		return s.voidAndResolve(ctx, id, ReasonPaymentUnavailable)
	case err != nil:
		return store.Order{}, err
	}

	switch status {
	case domain.PaymentSucceeded:
		return s.markPaid(ctx, id)
	case domain.PaymentPending:
		return s.markPending(ctx, id)
	default: // failed
		return s.cancelUnpaid(ctx, id, ReasonPaymentFailed, true)
	}
}

// markPaid moves an order that waits for payment to paid. For an order that is
// already paid or cancelled it changes nothing.
func (s *Service) markPaid(ctx context.Context, id string) (store.Order, error) {
	var res store.Order
	err := s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if BeforePayment(cur.Status) {
			if err := s.apply(ctx, tx, fx, &cur, domain.OrderPaid, domain.ActorSystem, applyOpts{}); err != nil {
				return err
			}
		}
		res = cur
		return nil
	})
	return res, err
}

// markPending keeps the order in awaiting_payment and gives the payment five
// minutes (board, 5b); after that the worker voids it.
func (s *Service) markPending(ctx context.Context, id string) (store.Order, error) {
	var res store.Order
	err := s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status == domain.OrderAwaitingPayment {
			if err := store.SetSaga(ctx, tx, store.Saga{OrderID: id, Step: store.StepPaymentPending, Deadline: s.now().Add(PendingTimeout)}); err != nil {
				return err
			}
		}
		res = cur
		return nil
	})
	return res, err
}

// cancelUnpaid is the compensation of the saga: the order, which has not been
// paid, becomes cancelled. release says whether a reservation may exist: then
// order.cancelled goes out and Catalog releases it. An order that is already
// paid or cancelled is left alone. The error is the *RejectError that explains
// the cancellation, so the caller can answer the buyer.
func (s *Service) cancelUnpaid(ctx context.Context, id, reason string, release bool) (store.Order, error) {
	var res store.Order
	err := s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status == domain.OrderReserving || BeforePayment(cur.Status) {
			if err := s.apply(ctx, tx, fx, &cur, domain.OrderCancelled, domain.ActorSystem,
				applyOpts{cancelReason: reason, skipCancelled: !release}); err != nil {
				return err
			}
		}
		res = cur
		return nil
	})
	if err != nil {
		return store.Order{}, err
	}
	if res.Status == domain.OrderCancelled {
		return res, rejection(res)
	}
	return res, nil
}

// voidAndResolve settles an order whose payment has an unknown fate: Payment
// is asked to void it. Voided or failed: the order is cancelled. Succeeded: the
// money is taken, the order is paid. Payment unreachable: the order waits in
// payment_timeout ("Проверяем платёж") and the worker asks again.
func (s *Service) voidAndResolve(ctx context.Context, id, reason string) (store.Order, error) {
	status, err := s.payments.Void(ctx, id)
	if err != nil {
		s.log.WarnContext(ctx, "cannot void the payment, will retry", "order_id", id, "error", err)
		return s.parkForVoid(ctx, id, err)
	}
	if status == domain.PaymentSucceeded {
		return s.markPaid(ctx, id)
	}
	return s.cancelUnpaid(ctx, id, reason, true)
}

// parkForVoid moves the order to payment_timeout and schedules the next void.
func (s *Service) parkForVoid(ctx context.Context, id string, cause error) (store.Order, error) {
	var res store.Order
	err := s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status == domain.OrderAwaitingPayment {
			if err := s.apply(ctx, tx, fx, &cur, domain.OrderPaymentTimeout, domain.ActorSystem, applyOpts{}); err != nil {
				return err
			}
		}
		if cur.Status == domain.OrderPaymentTimeout {
			if err := store.SetSaga(ctx, tx, store.Saga{
				OrderID: id, Step: store.StepPaymentTimeout, Deadline: s.now().Add(VoidRetry), LastError: cause.Error(),
			}); err != nil {
				return err
			}
		}
		res = cur
		return nil
	})
	return res, err
}
