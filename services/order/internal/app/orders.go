package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/domain"
	"bloomy.local/services/order/internal/store"
)

// Cancel is the cancellation by the buyer (board, 5a). Before the payment it
// voids the payment in Payment and cancels, Catalog releases the reservation.
// After the payment, until the handover, it cancels, returns the flowers to the
// stock and Payment makes a refund (refund_status pending, then refunded).
// Cancelling a cancelled order again is fine; other cases are
// ErrCancelNotAllowed. If Payment cannot be asked, ErrPaymentUnavailable and
// the order stays as it was.
func (s *Service) Cancel(ctx context.Context, id, userID string) (store.Order, error) {
	o, found, err := store.GetOrder(ctx, s.pool, id)
	if err != nil {
		return store.Order{}, err
	}
	if !found || o.UserID != userID {
		return store.Order{}, ErrNotFound
	}

	voided := ""
	if BeforePayment(o.Status) {
		// Outside the transaction: no row lock is held during a network call.
		if voided, err = s.payments.Void(ctx, id); err != nil {
			s.log.WarnContext(ctx, "cancel: cannot void the payment", "order_id", id, "error", err)
			return store.Order{}, ErrPaymentUnavailable
		}
	}

	var res store.Order
	err = s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		res = cur
		switch {
		case cur.Status == domain.OrderCancelled:
			if cur.CancelReason == ReasonBuyerCancelled {
				return nil // a second click
			}
			return ErrCancelNotAllowed
		case BeforePayment(cur.Status):
			if voided == "" {
				return ErrCancelNotAllowed // the status changed after we looked
			}
			if voided != domain.PaymentSucceeded {
				return s.apply(ctx, tx, fx, &res, domain.OrderCancelled, domain.ActorBuyer, applyOpts{cancelReason: ReasonBuyerCancelled})
			}
			// The payment went through while the buyer was cancelling: it is paid
			// now, and a paid order is cancelled with a refund.
			if err := s.apply(ctx, tx, fx, &res, domain.OrderPaid, domain.ActorSystem, applyOpts{}); err != nil {
				return err
			}
		}
		if !RefundOnCancel(res.Status) {
			return ErrCancelNotAllowed
		}
		return s.apply(ctx, tx, fx, &res, domain.OrderCancelled, domain.ActorBuyer,
			applyOpts{cancelReason: ReasonBuyerCancelled, refund: domain.RefundPending})
	})
	if err != nil {
		return store.Order{}, err
	}
	return res, nil
}

// PayAnswer is the answer of the buyer on the bank page: "I paid" (confirm) or
// "decline". The buyer must own the order and it must wait for the payment.
// Payment takes the answer and publishes the result; Order moves the order at
// once as well (the event that follows finds it moved and does nothing).
func (s *Service) PayAnswer(ctx context.Context, id, userID string, confirm bool) (store.Order, error) {
	o, found, err := store.GetOrder(ctx, s.pool, id)
	if err != nil {
		return store.Order{}, err
	}
	if !found || o.UserID != userID {
		return store.Order{}, ErrNotFound
	}
	if o.Status != domain.OrderAwaitingPayment {
		// a second click: the answer is already applied
		if (confirm && IsPaidStatus(o.Status)) ||
			(!confirm && o.Status == domain.OrderCancelled && o.CancelReason == ReasonPaymentFailed) {
			return o, nil
		}
		return store.Order{}, ErrPayNotAllowed
	}

	answer := s.payments.Decline
	if confirm {
		answer = s.payments.Confirm
	}
	status, err := answer(ctx, id)
	if err != nil {
		s.log.WarnContext(ctx, "pay answer: payment does not answer", "order_id", id, "error", err)
		return store.Order{}, ErrPaymentUnavailable
	}
	switch status {
	case domain.PaymentSucceeded:
		return s.markPaid(ctx, id)
	case domain.PaymentFailed:
		o, err = s.cancelUnpaid(ctx, id, ReasonPaymentFailed, true)
	default: // voided: the five minutes ran out
		o, err = s.cancelUnpaid(ctx, id, ReasonPaymentTimeout, true)
	}
	var rej *RejectError
	if errors.As(err, &rej) {
		err = nil // the cancellation is the answer, the order shows it
	}
	return o, err
}

// Advance is the button "Next status" of the florist.
func (s *Service) Advance(ctx context.Context, id string) (store.Order, error) {
	var res store.Order
	err := s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		next, ok := NextByFlorist(cur.Status, cur.Fulfillment)
		if !ok {
			return ErrAdvanceNotAllowed
		}
		if err := s.apply(ctx, tx, fx, &cur, next, domain.ActorFlorist, applyOpts{}); err != nil {
			return err
		}
		res = cur
		return nil
	})
	return res, err
}

// Detail is an order with its history of statuses.
type Detail struct {
	store.Order
	History []store.HistoryEntry
}

// Get returns an order. A buyer sees only their own (someone else's is
// ErrNotFound), a florist sees all (staff is true).
func (s *Service) Get(ctx context.Context, id, userID string, staff bool) (Detail, error) {
	o, found, err := store.GetOrder(ctx, s.pool, id)
	if err != nil {
		return Detail{}, err
	}
	if !found || (!staff && o.UserID != userID) || (staff && !paidBefore(o)) {
		return Detail{}, ErrNotFound
	}
	h, err := store.History(ctx, s.pool, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Order: o, History: h}, nil
}

// paidBefore says whether the order was ever paid: it is paid or later, or it was
// cancelled after the payment (then there is a refund).
func paidBefore(o store.Order) bool {
	return IsPaidStatus(o.Status) || (o.Status == domain.OrderCancelled && o.RefundStatus != domain.RefundNone)
}

// ListQuery selects orders.
type ListQuery struct {
	UserID string
	Staff  bool   // true: all orders, false: only UserID's
	Status string // empty: any
	Limit  int    // default 50, at most 200
	Offset int
}

// List returns orders, newest first. Orders that are still being reserved are
// not shown: the buyer does not know their id yet.
func (s *Service) List(ctx context.Context, q ListQuery) ([]store.Order, error) {
	if q.Status != "" && !slices.Contains(AllStatuses, q.Status) {
		return nil, invalid("bad_status", "unknown status %q", q.Status)
	}
	if q.Limit <= 0 {
		q.Limit = 50
	}
	q.Limit = min(q.Limit, 200)
	q.Offset = max(q.Offset, 0)
	f := store.ListFilter{Status: q.Status, Limit: q.Limit, Offset: q.Offset}
	if q.Staff {
		f.PaidOnly = true // the florist works only with orders that were paid
	} else {
		f.UserID = q.UserID
	}
	return store.ListOrders(ctx, s.pool, f)
}

// AllStatuses are the statuses of an order.
var AllStatuses = []string{
	domain.OrderReserving, domain.OrderAwaitingPayment, domain.OrderPaymentTimeout, domain.OrderPaid,
	domain.OrderAssembling, domain.OrderAssembled, domain.OrderHandedOver, domain.OrderDelivered,
	domain.OrderPickedUp, domain.OrderCancelled,
}

// Slots lists the delivery slots of a day.
func (s *Service) Slots(date string) ([]SlotInfo, error) { return Slots(date, s.now(), s.loc) }

// Now is the current time of the service (tests and handlers use one clock).
func (s *Service) Now() time.Time { return s.now() }
