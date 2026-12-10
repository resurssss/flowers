// Package api registers the HTTP routes of Payment (board, section 7).
//
// Public port (through the gateway /api/payment/...): only the demo flags, for
// the admin. Internal port (8081, no JWT): payment and void, called by Order.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/httpx"
	"bloomy.local/pkg/server"
	"bloomy.local/services/payment/internal/app"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
}

// Register adds the routes.
func Register(s *server.Server, v *auth.Verifier, svc *app.Service, log *slog.Logger) {
	h := &handler{svc: svc, log: log}
	admin := v.Require(domain.RoleAdmin)
	s.Public.Handle("GET /payment/flags", admin(http.HandlerFunc(h.getFlags)))
	s.Public.Handle("PUT /payment/flags", admin(http.HandlerFunc(h.putFlags)))

	s.Internal.HandleFunc("POST /payments", h.charge)
	s.Internal.HandleFunc("POST /payments/{order_id}/void", h.void)
	s.Internal.HandleFunc("POST /payments/{order_id}/confirm", h.confirm)
	s.Internal.HandleFunc("POST /payments/{order_id}/decline", h.decline)
}

// FlagsBody is the state of the demo flags.
type FlagsBody struct {
	PaymentFail bool `json:"payment_fail"`
	PaymentSlow bool `json:"payment_slow"`
}

// FlagsPatch changes the flags that are present.
type FlagsPatch struct {
	PaymentFail *bool `json:"payment_fail"`
	PaymentSlow *bool `json:"payment_slow"`
}

// ChargeRequest is the body of POST /payments.
type ChargeRequest struct {
	OrderID string `json:"order_id" example:"2f0f9a7e-3c1a-4a43-9a52-0d7d7a1c9b11"`
	Amount  int64  `json:"amount" example:"284000"` // kopecks
}

// StatusBody is the answer of POST /payments and of void.
type StatusBody struct {
	Status string `json:"status" enums:"pending,succeeded,failed,voided,refunded"`
}

// getFlags godoc
//
//	@Summary	Demo flags of the payment
//	@Tags		payment
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{object}	FlagsBody
//	@Failure	401	{object}	map[string]any
//	@Failure	403	{object}	map[string]any
//	@Router		/payment/flags [get]
func (h *handler) getFlags(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.Flags(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, FlagsBody{PaymentFail: f.Fail, PaymentSlow: f.Slow})
}

// putFlags godoc
//
//	@Summary		Switch the demo flags
//	@Description	payment_fail: new payments are declined. payment_slow: new payments hang in pending. Only payments created after the switch are affected.
//	@Tags			payment
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		FlagsPatch	true	"flags to change"
//	@Success		200		{object}	FlagsBody
//	@Failure		400		{object}	map[string]any
//	@Failure		401		{object}	map[string]any
//	@Failure		403		{object}	map[string]any
//	@Router			/payment/flags [put]
func (h *handler) putFlags(w http.ResponseWriter, r *http.Request) {
	var p FlagsPatch
	if err := httpx.Decode(w, r, &p); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	f, err := h.svc.SetFlags(r.Context(), p.PaymentFail, p.PaymentSlow)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, FlagsBody{PaymentFail: f.Fail, PaymentSlow: f.Slow})
}

// charge godoc
//
//	@Summary		Take the payment of an order (internal port 8081)
//	@Description	Imitation of an SBP payment. Idempotent by order_id: a repeated call returns the stored status. The flags payment_fail and payment_slow affect only a new payment. The result of a pending payment comes later as the event payment.succeeded.
//	@Tags			internal
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ChargeRequest	true	"order and amount in kopecks"
//	@Success		200		{object}	StatusBody
//	@Failure		400		{object}	map[string]any
//	@Failure		409		{object}	map[string]any	"the order has a payment of another amount"
//	@Router			/payments [post]
func (h *handler) charge(w http.ResponseWriter, r *http.Request) {
	var req ChargeRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !validID(req.OrderID) {
		httpx.Error(w, http.StatusBadRequest, "bad_order_id", "order_id must be a UUID")
		return
	}
	if req.Amount <= 0 {
		httpx.Error(w, http.StatusBadRequest, "bad_amount", "amount must be positive, in kopecks")
		return
	}
	status, err := h.svc.Charge(r.Context(), req.OrderID, req.Amount)
	switch {
	case errors.Is(err, app.ErrAmountMismatch):
		httpx.Error(w, http.StatusConflict, "amount_mismatch", err.Error())
	case err != nil:
		h.internal(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, StatusBody{Status: status})
	}
}

// void godoc
//
//	@Summary		Cancel a payment that has not gone through (internal port 8081)
//	@Description	Returns voided (also for an order Payment has not seen yet: a late payment for it will not be taken) or failed. If the payment already succeeded, 409 with status succeeded: Order then treats the order as paid.
//	@Tags			internal
//	@Produce		json
//	@Param			order_id	path		string	true	"order id"
//	@Success		200			{object}	StatusBody
//	@Failure		400			{object}	map[string]any
//	@Failure		409			{object}	StatusBody
//	@Router			/payments/{order_id}/void [post]
func (h *handler) void(w http.ResponseWriter, r *http.Request) {
	orderID := r.PathValue("order_id")
	if !validID(orderID) {
		httpx.Error(w, http.StatusBadRequest, "bad_order_id", "order_id must be a UUID")
		return
	}
	status, err := h.svc.Void(r.Context(), orderID)
	switch {
	case errors.Is(err, app.ErrNotVoidable):
		httpx.WriteJSON(w, http.StatusConflict, StatusBody{Status: status})
	case err != nil:
		h.internal(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, StatusBody{Status: status})
	}
}

// confirm godoc
//
//	@Summary		The buyer confirms the payment on the bank page (internal port 8081)
//	@Description	A pending payment becomes succeeded and payment.succeeded goes to Order. Called by Order after it checked that the order is the buyer's. Idempotent.
//	@Tags			internal
//	@Produce		json
//	@Param			order_id	path		string	true	"order id"
//	@Success		200			{object}	StatusBody
//	@Failure		404			{object}	map[string]any
//	@Failure		409			{object}	StatusBody	"the payment is failed, voided or refunded"
//	@Router			/payments/{order_id}/confirm [post]
func (h *handler) confirm(w http.ResponseWriter, r *http.Request) { h.settle(w, r, h.svc.Confirm) }

// decline godoc
//
//	@Summary		The buyer refuses the payment on the bank page (internal port 8081)
//	@Description	A pending payment becomes failed and payment.failed goes to Order, which cancels the order. Idempotent.
//	@Tags			internal
//	@Produce		json
//	@Param			order_id	path		string	true	"order id"
//	@Success		200			{object}	StatusBody
//	@Failure		404			{object}	map[string]any
//	@Failure		409			{object}	StatusBody	"the payment is succeeded, voided or refunded"
//	@Router			/payments/{order_id}/decline [post]
func (h *handler) decline(w http.ResponseWriter, r *http.Request) { h.settle(w, r, h.svc.Decline) }

func (h *handler) settle(w http.ResponseWriter, r *http.Request, do func(context.Context, string) (string, error)) {
	orderID := r.PathValue("order_id")
	if !validID(orderID) {
		httpx.Error(w, http.StatusBadRequest, "bad_order_id", "order_id must be a UUID")
		return
	}
	status, err := do(r.Context(), orderID)
	switch {
	case errors.Is(err, app.ErrNoPayment):
		httpx.Error(w, http.StatusNotFound, "no_payment", err.Error())
	case errors.Is(err, app.ErrNotPending):
		httpx.WriteJSON(w, http.StatusConflict, StatusBody{Status: status})
	case err != nil:
		h.internal(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, StatusBody{Status: status})
	}
}

func validID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

func (h *handler) internal(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "internal error")
}
