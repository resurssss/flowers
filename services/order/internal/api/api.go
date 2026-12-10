// Package api registers the HTTP routes of Order (board, section 7).
//
// Public port (through the gateway /api/orders/...): check the token with
// v.Require(roles...). The buyer sees only their own orders (someone else's is
// 404), the florist sees all. The service has no internal routes: Catalog and
// Payment are called by Order, nobody calls Order.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/httpx"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"
	"bloomy.local/services/order/internal/app"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
	hub *sse.Hub
}

// Register adds the routes.
func Register(s *server.Server, v *auth.Verifier, hub *sse.Hub, svc *app.Service, log *slog.Logger) {
	h := &handler{svc: svc, log: log, hub: hub}
	buyer := v.Require(domain.RoleBuyer)
	florist := v.Require(domain.RoleFlorist)
	staffOrBuyer := v.Require(domain.RoleBuyer, domain.RoleFlorist)

	s.Public.Handle("GET /orders/stream", buyer(http.HandlerFunc(h.stream)))
	s.Public.Handle("POST /orders", buyer(http.HandlerFunc(h.create)))
	s.Public.Handle("POST /orders/promo/check", buyer(http.HandlerFunc(h.promoCheck)))
	s.Public.Handle("GET /orders/slots", buyer(http.HandlerFunc(h.slots)))
	s.Public.Handle("GET /orders", staffOrBuyer(http.HandlerFunc(h.list)))
	s.Public.Handle("GET /orders/{id}", staffOrBuyer(http.HandlerFunc(h.get)))
	s.Public.Handle("POST /orders/{id}/cancel", buyer(http.HandlerFunc(h.cancel)))
	s.Public.Handle("POST /orders/{id}/pay/confirm", buyer(http.HandlerFunc(h.payConfirm)))
	s.Public.Handle("POST /orders/{id}/pay/decline", buyer(http.HandlerFunc(h.payDecline)))
	s.Public.Handle("POST /orders/{id}/advance", florist(http.HandlerFunc(h.advance)))
}

// stream godoc
//
//	@Summary		Live statuses of the buyer's orders (SSE)
//	@Description	Server-Sent Events. The site opens it with fetch and the header Authorization: Bearer (EventSource cannot send headers; a token in the URL would end up in the gateway logs). The event "status" carries order_id, status, refund_status, fulfillment and version of an order of this buyer. After a reconnect read GET /orders again: events are not replayed. The token is checked when the stream opens.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		text/event-stream
//	@Success		200	{string}	string	"stream"
//	@Failure		401	{object}	map[string]any
//	@Router			/orders/stream [get]
func (h *handler) stream(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.FromContext(r.Context())
	h.hub.Serve(w, r, id.UserID)
}

// rejectBody is the error answer of POST /orders for a cancelled order: the
// usual error plus the id of the order and, for out_of_stock, the lacking items.
type rejectBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	OrderID string          `json:"order_id,omitempty"`
	Items   json.RawMessage `json:"items,omitempty"`
}

// create godoc
//
//	@Summary		Place an order
//	@Description	Runs the checkout saga: reserves the flowers, takes the payment by SBP, confirms. Needs the header Idempotency-Key (any unique string, for example a UUID): a repeat with the same key returns the same result and creates no second order.
//	@Description	201: paid, status paid ("Принят"). 202: the payment is pending or being checked, the result comes by SSE. 400: a rule is broken (code: too_many_flowers, wrap_size_mismatch, slot_too_soon, promo_invalid ...). 402: the payment was declined. 409: not enough flowers (the answer lists them in items). 503: Catalog or Payment does not answer. In 402, 409 and 503 the order exists as cancelled, its id is in order_id.
//	@Tags			orders
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			Idempotency-Key	header		string				true	"unique key of this attempt"
//	@Param			body			body		CreateOrderRequest	true	"order"
//	@Success		201				{object}	OrderBody
//	@Success		202				{object}	OrderBody
//	@Failure		400				{object}	map[string]any
//	@Failure		401				{object}	map[string]any
//	@Failure		402				{object}	map[string]any
//	@Failure		403				{object}	map[string]any
//	@Failure		409				{object}	map[string]any
//	@Failure		503				{object}	map[string]any
//	@Router			/orders [post]
func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		httpx.Error(w, http.StatusBadRequest, "idempotency_key_required", "send the header Idempotency-Key, up to 128 characters")
		return
	}
	var req CreateOrderRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	id, _ := auth.FromContext(r.Context())

	o, err := h.svc.Create(r.Context(), req.input(id.UserID, key))
	var (
		invalid *app.ValidationError
		reject  *app.RejectError
	)
	switch {
	case errors.As(err, &invalid):
		httpx.Error(w, http.StatusBadRequest, invalid.Code, invalid.Message)
	case errors.As(err, &reject):
		var b rejectBody
		b.Error.Code, b.Error.Message, b.OrderID, b.Items = reject.Code, reject.Message, reject.OrderID, reject.Items
		httpx.WriteJSON(w, reject.Status, b)
	case err != nil:
		h.internal(w, r, err)
	case app.IsPaidStatus(o.Status):
		httpx.WriteJSON(w, http.StatusCreated, orderBody(o))
	default:
		httpx.WriteJSON(w, http.StatusAccepted, orderBody(o))
	}
}

// promoCheck godoc
//
//	@Summary	Check a promo code
//	@Tags		orders
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		PromoCheckRequest	true	"promo code"
//	@Success	200		{object}	PromoCheckBody
//	@Failure	400		{object}	map[string]any	"no such code or it has expired"
//	@Router		/orders/promo/check [post]
func (h *handler) promoCheck(w http.ResponseWriter, r *http.Request) {
	var req PromoCheckRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if app.NormalizePromo(req.Code) == "" {
		httpx.Error(w, http.StatusBadRequest, "promo_invalid", "enter a promo code")
		return
	}
	percent, err := h.svc.PromoPercent(r.Context(), req.Code)
	h.reply(w, r, err, func() { httpx.WriteJSON(w, http.StatusOK, PromoCheckBody{Percent: percent}) })
}

// slots godoc
//
//	@Summary		Delivery slots of a day
//	@Description	A slot is available when it starts at least two hours from now and the day is within seven days. Slots have no capacity.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			date	query		string	true	"day, 2026-12-12"
//	@Success		200		{array}		SlotBody
//	@Failure		400		{object}	map[string]any
//	@Router			/orders/slots [get]
func (h *handler) slots(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Slots(r.URL.Query().Get("date"))
	h.reply(w, r, err, func() {
		out := make([]SlotBody, 0, len(list))
		for _, s := range list {
			out = append(out, SlotBody{Slot: s.Slot, Available: s.Available})
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	})
}

// list godoc
//
//	@Summary		Orders
//	@Description	The buyer gets their own orders, the florist only the orders that were paid (including paid ones cancelled later). Newest first.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			status	query		string	false	"only this status"
//	@Param			limit	query		int		false	"default 50, at most 200"
//	@Param			offset	query		int		false	"default 0"
//	@Success		200		{array}		OrderBody
//	@Failure		400		{object}	map[string]any
//	@Router			/orders [get]
func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.FromContext(r.Context())
	q := r.URL.Query()
	limit, err1 := intParam(q.Get("limit"))
	offset, err2 := intParam(q.Get("offset"))
	if err1 != nil || err2 != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "limit and offset must be integers")
		return
	}
	orders, err := h.svc.List(r.Context(), app.ListQuery{
		UserID: id.UserID, Staff: id.Role == domain.RoleFlorist, Status: q.Get("status"), Limit: limit, Offset: offset,
	})
	h.reply(w, r, err, func() {
		out := make([]OrderBody, 0, len(orders))
		for _, o := range orders {
			out = append(out, orderBody(o))
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	})
}

// get godoc
//
//	@Summary	An order with the history of its statuses
//	@Tags		orders
//	@Security	BearerAuth
//	@Produce	json
//	@Param		id	path		string	true	"order id"
//	@Success	200	{object}	OrderBody
//	@Failure	404	{object}	map[string]any	"no such order or it is someone else's"
//	@Router		/orders/{id} [get]
func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.FromContext(r.Context())
	orderID, ok := orderID(w, r)
	if !ok {
		return
	}
	d, err := h.svc.Get(r.Context(), orderID, id.UserID, id.Role == domain.RoleFlorist)
	h.reply(w, r, err, func() { httpx.WriteJSON(w, http.StatusOK, detailBody(d)) })
}

// payConfirm godoc
//
//	@Summary		Bank page: "I paid" (buyer)
//	@Description	The buyer confirms the payment of an order that waits for it (awaiting_payment). The order becomes paid. A second call on a paid order answers 200 again.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			id	path		string	true	"order id"
//	@Success		200	{object}	OrderBody
//	@Failure		404	{object}	map[string]any
//	@Failure		409	{object}	map[string]any	"pay_not_allowed: the order does not wait for payment (it was cancelled or the five minutes ran out)"
//	@Failure		503	{object}	map[string]any	"payment service does not answer, nothing changed"
//	@Router			/orders/{id}/pay/confirm [post]
func (h *handler) payConfirm(w http.ResponseWriter, r *http.Request) { h.payAnswer(w, r, true) }

// payDecline godoc
//
//	@Summary		Bank page: "decline the payment" (buyer)
//	@Description	The buyer refuses to pay: the payment fails, the order is cancelled (cancel_reason payment_failed) and the reservation is released.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			id	path		string	true	"order id"
//	@Success		200	{object}	OrderBody
//	@Failure		404	{object}	map[string]any
//	@Failure		409	{object}	map[string]any	"pay_not_allowed"
//	@Failure		503	{object}	map[string]any
//	@Router			/orders/{id}/pay/decline [post]
func (h *handler) payDecline(w http.ResponseWriter, r *http.Request) { h.payAnswer(w, r, false) }

func (h *handler) payAnswer(w http.ResponseWriter, r *http.Request, confirm bool) {
	id, _ := auth.FromContext(r.Context())
	orderID, ok := orderID(w, r)
	if !ok {
		return
	}
	o, err := h.svc.PayAnswer(r.Context(), orderID, id.UserID, confirm)
	h.reply(w, r, err, func() { httpx.WriteJSON(w, http.StatusOK, orderBody(o)) })
}

// cancel godoc
//
//	@Summary		Cancel an order (buyer)
//	@Description	Before the handover to delivery or the pickup. An unpaid order is cancelled and the reservation is released. A paid one is cancelled, the flowers return to the stock and the money is refunded: refund_status becomes pending, then refunded (it comes by SSE).
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			id	path		string	true	"order id"
//	@Success		200	{object}	OrderBody
//	@Failure		404	{object}	map[string]any
//	@Failure		409	{object}	map[string]any	"cancel_not_allowed"
//	@Failure		503	{object}	map[string]any	"payment service does not answer, nothing changed"
//	@Router			/orders/{id}/cancel [post]
func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	id, _ := auth.FromContext(r.Context())
	orderID, ok := orderID(w, r)
	if !ok {
		return
	}
	o, err := h.svc.Cancel(r.Context(), orderID, id.UserID)
	h.reply(w, r, err, func() { httpx.WriteJSON(w, http.StatusOK, orderBody(o)) })
}

// advance godoc
//
//	@Summary		Move an order to the next status (florist)
//	@Description	paid, assembling, assembled, then handed_over and delivered for delivery or picked_up for pickup.
//	@Tags			orders
//	@Security		BearerAuth
//	@Produce		json
//	@Param			id	path		string	true	"order id"
//	@Success		200	{object}	OrderBody
//	@Failure		404	{object}	map[string]any
//	@Failure		409	{object}	map[string]any	"advance_not_allowed"
//	@Router			/orders/{id}/advance [post]
func (h *handler) advance(w http.ResponseWriter, r *http.Request) {
	orderID, ok := orderID(w, r)
	if !ok {
		return
	}
	o, err := h.svc.Advance(r.Context(), orderID)
	h.reply(w, r, err, func() { httpx.WriteJSON(w, http.StatusOK, orderBody(o)) })
}

// reply answers a service error in the usual way, or calls ok when there is none.
func (h *handler) reply(w http.ResponseWriter, r *http.Request, err error, ok func()) {
	var invalid *app.ValidationError
	switch {
	case err == nil:
		ok()
	case errors.As(err, &invalid):
		httpx.Error(w, http.StatusBadRequest, invalid.Code, invalid.Message)
	case errors.Is(err, app.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "order not found")
	case errors.Is(err, app.ErrCancelNotAllowed):
		httpx.Error(w, http.StatusConflict, "cancel_not_allowed", "the order cannot be cancelled in its status")
	case errors.Is(err, app.ErrPayNotAllowed):
		httpx.Error(w, http.StatusConflict, "pay_not_allowed", "the order is not waiting for payment")
	case errors.Is(err, app.ErrAdvanceNotAllowed):
		httpx.Error(w, http.StatusConflict, "advance_not_allowed", "the order cannot be moved from its status")
	case errors.Is(err, app.ErrPaymentUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "payment_unavailable", "the payment service does not answer, try again later")
	default:
		h.internal(w, r, err)
	}
}

func (h *handler) internal(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "internal error")
}

// orderID reads {id}; something that is not a UUID is an order that does not exist.
func orderID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "order not found")
		return "", false
	}
	return id, true
}

func intParam(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.Atoi(s)
}
