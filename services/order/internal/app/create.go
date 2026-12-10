package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/services/order/internal/store"
)

// Reasons an order was cancelled (orders.cancel_reason).
const (
	ReasonOutOfStock         = "out_of_stock"
	ReasonCatalogRejected    = "catalog_rejected"
	ReasonCatalogUnavailable = "catalog_unavailable"
	ReasonPaymentFailed      = "payment_failed"
	ReasonPaymentUnavailable = "payment_unavailable"
	ReasonPaymentTimeout     = "payment_timeout"
	ReasonBuyerCancelled     = "buyer_cancelled"
	ReasonStuck              = "stuck_reserving"
)

// RejectError: the order was not accepted (or was cancelled by the saga). The
// order exists in the database in the status cancelled; OrderID lets the site
// show it. Status is the HTTP code of the answer.
type RejectError struct {
	Status  int
	Code    string
	Message string
	OrderID string
	Items   json.RawMessage // out_of_stock: the items Catalog lacks
}

func (e *RejectError) Error() string { return e.Code + ": " + e.Message }

// rejection explains a cancelled order; it is the same answer for the first
// request and for a repeat with the same Idempotency-Key.
func rejection(o store.Order) *RejectError {
	e := &RejectError{OrderID: o.ID}
	switch o.CancelReason {
	case ReasonOutOfStock:
		e.Status, e.Code, e.Message = http.StatusConflict, "out_of_stock", "not enough flowers in stock"
	case ReasonCatalogRejected:
		e.Status, e.Code, e.Message = http.StatusBadRequest, "item_rejected", "the catalog does not accept an item of the order"
	case ReasonCatalogUnavailable:
		e.Status, e.Code, e.Message = http.StatusServiceUnavailable, "catalog_unavailable", "the catalog is not available, try again later"
	case ReasonPaymentFailed:
		e.Status, e.Code, e.Message = http.StatusPaymentRequired, "payment_failed", "the payment was declined"
	case ReasonPaymentUnavailable:
		e.Status, e.Code, e.Message = http.StatusServiceUnavailable, "payment_unavailable", "the payment service is not available, try again later"
	default:
		e.Status, e.Code, e.Message = http.StatusConflict, "order_cancelled", "the order is cancelled"
	}
	return e
}

var (
	errDuplicate   = errors.New("idempotency key is already used")
	errNotReserved = errors.New("the order is no longer reserving")
)

// PromoPercent returns the discount of a promo code in percent, 0 for an empty
// code. An unknown, switched off or expired code is a *ValidationError.
func (s *Service) PromoPercent(ctx context.Context, code string) (int, error) {
	code = NormalizePromo(code)
	if code == "" {
		return 0, nil
	}
	p, found, err := store.GetPromo(ctx, s.pool, code)
	if err != nil {
		return 0, err
	}
	if !found || !p.Active || (p.ValidUntil != nil && !p.ValidUntil.After(s.now())) {
		return 0, invalid("promo_invalid", "there is no such promo code or it has expired")
	}
	return p.Percent, nil
}

// Create places an order and runs the checkout saga (board, 5a): reserve the
// flowers in Catalog, take the payment in Payment (the pivot step), confirm.
// Before the payment a failure is compensated (the reservation is released, the
// order is cancelled); after it the saga only goes forward.
//
// The result: the order is paid (201); or its payment is still pending or being
// checked (202); or an error: *ValidationError (400), *RejectError (409, 402,
// 503 and so on; the order is cancelled). A repeat with the same idempotency
// key returns the same result and creates nothing.
func (s *Service) Create(ctx context.Context, in CreateInput) (store.Order, error) {
	req, err := in.validate(s.now(), s.loc)
	if err != nil {
		return store.Order{}, err
	}
	percent, err := s.PromoPercent(ctx, req.PromoCode)
	if err != nil {
		return store.Order{}, err
	}

	o, duplicate, err := s.begin(ctx, req)
	if err != nil {
		return store.Order{}, err
	}
	if duplicate != "" {
		return s.outcome(ctx, duplicate)
	}

	// Step 1: reserve.
	items := make([]events.Item, 0, len(req.Positions))
	for _, p := range req.Positions {
		items = append(items, events.Item{ItemID: p.ItemID, Qty: p.Qty})
	}
	res, err := s.catalog.Reserve(ctx, o.ID, items)
	if err != nil {
		return s.reserveFailed(ctx, o.ID, err)
	}
	snapshot, verr := snapshotOf(req, res)
	if verr != nil {
		// The reservation exists, Catalog answered something that does not fit the request.
		cancelled, err := s.cancelUnpaid(ctx, o.ID, verr.reason, true)
		var rejected *RejectError
		if err != nil && !errors.As(err, &rejected) {
			return store.Order{}, err
		}
		return cancelled, verr.err
	}

	var itemsTotal int64
	for _, it := range snapshot {
		itemsTotal += it.Price * int64(it.Qty)
	}
	discount := DiscountFor(itemsTotal, percent)
	delivery := int64(0)
	if req.Fulfillment == domain.FulfillmentDelivery {
		delivery = DeliveryPrice
	}

	// Step 2: price snapshot, awaiting_payment.
	err = s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		cur, err := lock(ctx, tx, o.ID)
		if err != nil {
			return err
		}
		if cur.Status != domain.OrderReserving {
			return errNotReserved
		}
		cur.Items = snapshot
		cur.ItemsTotal, cur.Discount, cur.DeliveryPrice = itemsTotal, discount, delivery
		cur.Total = itemsTotal - discount + delivery
		if err := store.ReplaceItems(ctx, tx, cur.ID, snapshot); err != nil {
			return err
		}
		if err := s.apply(ctx, tx, fx, &cur, domain.OrderAwaitingPayment, domain.ActorSystem, applyOpts{}); err != nil {
			return err
		}
		return store.SetSaga(ctx, tx, store.Saga{OrderID: cur.ID, Step: store.StepPayment, Deadline: s.now().Add(PaymentStale)})
	})
	if errors.Is(err, errNotReserved) {
		return s.outcome(ctx, o.ID) // the worker gave up on this order meanwhile
	}
	if err != nil {
		return store.Order{}, err
	}

	// Step 3: pay.
	return s.pay(ctx, o.ID)
}

// begin stores the order in the status reserving together with the idempotency
// key. When the key was used before, duplicate is the id of that order and
// nothing is stored.
func (s *Service) begin(ctx context.Context, req *request) (o store.Order, duplicate string, err error) {
	o = store.Order{
		ID: uuid.NewString(), UserID: req.UserID, Status: domain.OrderReserving, RefundStatus: domain.RefundNone,
		Fulfillment: req.Fulfillment, PromoCode: req.PromoCode, AddressText: req.AddressText,
		RecipientName: req.RecipientName, RecipientPhone: req.RecipientPhone, DeliveryDate: req.Date,
		Slot: req.Slot, CardText: req.CardText, Version: 1,
	}
	err = s.tx(ctx, func(tx pgx.Tx, fx *effects) error {
		if err := store.InsertOrder(ctx, tx, o); err != nil {
			return err
		}
		claimed, existing, err := store.ClaimKey(ctx, tx, o.UserID, req.IdempotencyKey, o.ID)
		if err != nil {
			return err
		}
		if !claimed {
			duplicate = existing
			return errDuplicate // rolls the new order back
		}
		if err := store.AddHistory(ctx, tx, o.ID, "", o.Status, domain.ActorBuyer); err != nil {
			return err
		}
		if err := store.SetSaga(ctx, tx, store.Saga{OrderID: o.ID, Step: store.StepReserving, Deadline: s.now().Add(ReserveStale)}); err != nil {
			return err
		}
		fx.add(s.metrics.created.Inc)
		return emit(ctx, tx, events.OrderStatusChanged, statusChanged(&o))
	})
	if errors.Is(err, errDuplicate) {
		return store.Order{}, duplicate, nil
	}
	return o, "", err
}

// reserveFailed compensates a failed reservation: the order is cancelled and,
// when a reservation may exist, order.cancelled makes Catalog release it.
func (s *Service) reserveFailed(ctx context.Context, orderID string, err error) (store.Order, error) {
	var (
		stock *OutOfStockError
		rej   *RejectedError
		un    *UnavailableError
	)
	switch {
	case errors.As(err, &stock):
		o, cerr := s.cancelUnpaid(ctx, orderID, ReasonOutOfStock, false)
		if cerr != nil {
			var re *RejectError
			if errors.As(cerr, &re) {
				re.Items = stock.Items
			}
		}
		return o, cerr
	case errors.As(err, &rej):
		return s.cancelUnpaid(ctx, orderID, ReasonCatalogRejected, false)
	case errors.As(err, &un):
		return s.cancelUnpaid(ctx, orderID, ReasonCatalogUnavailable, un.Sent)
	}
	return store.Order{}, err
}

type snapshotError struct {
	reason string
	err    error
}

// snapshotOf builds the items of the order from the answer of Catalog: names
// and prices from Catalog (they are current), types and quantities from the
// request. It also checks what Catalog says about the type and size of items.
func snapshotOf(req *request, res Reservation) ([]store.Item, *snapshotError) {
	byID := make(map[string]ReservedItem, len(res.Items))
	for _, it := range res.Items {
		byID[it.ItemID] = it
	}
	wrapSize := ""
	if req.Wrapping != nil {
		wrapSize = req.Wrapping.Size
	}
	out := make([]store.Item, 0, len(req.Positions))
	for _, p := range req.Positions {
		it, ok := byID[p.ItemID]
		if !ok || it.Qty != p.Qty || it.Price < 0 {
			return nil, &snapshotError{ReasonCatalogUnavailable, &RejectError{
				Status: http.StatusServiceUnavailable, Code: "catalog_bad_answer",
				Message: fmt.Sprintf("the catalog answer does not match item %s", p.ItemID),
			}}
		}
		if it.Type != "" && it.Type != p.Type {
			return nil, &snapshotError{ReasonCatalogRejected, invalid("wrong_item_type", "item %s is %s, not %s", p.ItemID, it.Type, p.Type)}
		}
		if p.Type == domain.ItemWrapping && it.Size != "" && it.Size != wrapSize {
			return nil, &snapshotError{ReasonCatalogRejected, invalid("wrap_size_mismatch", "the wrapping is size %s, not %s", it.Size, wrapSize)}
		}
		out = append(out, store.Item{ItemID: p.ItemID, Type: p.Type, Name: it.Name, Price: it.Price, Qty: p.Qty})
	}
	return out, nil
}

// outcome is the answer for an order that already exists: a cancelled order is
// a RejectError again, any other is returned as it is.
func (s *Service) outcome(ctx context.Context, id string) (store.Order, error) {
	o, found, err := store.GetOrder(ctx, s.pool, id)
	if err != nil {
		return store.Order{}, err
	}
	if !found {
		return store.Order{}, ErrNotFound
	}
	if o.Status == domain.OrderCancelled {
		return o, rejection(o)
	}
	return o, nil
}
