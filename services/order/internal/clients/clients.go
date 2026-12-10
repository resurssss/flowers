// Package clients are the HTTP clients of Order for the internal calls to
// Catalog and Payment (docs/api-contracts.md): timeout 2 s, three attempts, a
// circuit breaker, all from pkg/httpclient.
package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/httpclient"
	"bloomy.local/services/order/internal/app"
)

// Catalog calls Catalog on its internal port.
type Catalog struct {
	base string
	c    *httpclient.Client
}

// Payment calls Payment on its internal port.
type Payment struct {
	base string
	c    *httpclient.Client
}

func newClient(log *slog.Logger, name string, reg prometheus.Registerer) (*httpclient.Client, error) {
	c := httpclient.New(log, httpclient.Options{Name: name, Breaker: &httpclient.BreakerOptions{}})
	if reg != nil {
		if err := c.Register(reg); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// NewCatalog creates the client; base is CATALOG_URL, for example http://catalog:8081.
func NewCatalog(log *slog.Logger, base string, reg prometheus.Registerer) (*Catalog, error) {
	c, err := newClient(log, "catalog", reg)
	return &Catalog{base: strings.TrimRight(base, "/"), c: c}, err
}

// NewPayment creates the client; base is PAYMENT_URL, for example http://payment:8081.
func NewPayment(log *slog.Logger, base string, reg prometheus.Registerer) (*Payment, error) {
	c, err := newClient(log, "payment", reg)
	return &Payment{base: strings.TrimRight(base, "/"), c: c}, err
}

// unavailable turns a failed call into the error the saga understands.
func unavailable(service string, res *httpclient.Response, err error) *app.UnavailableError {
	if err == nil {
		err = fmt.Errorf("status %d", res.Status)
	}
	return &app.UnavailableError{Service: service, Sent: res.Attempts > 0 && !errors.Is(err, httpclient.ErrCircuitOpen), Cause: err}
}

type reserveRequest struct {
	OrderID string        `json:"order_id"`
	Items   []events.Item `json:"items"`
}

type reserveResponse struct {
	ExpiresAt time.Time `json:"expires_at"`
	Items     []struct {
		ItemID string `json:"item_id"`
		Name   string `json:"name"`
		Price  int64  `json:"price"`
		Qty    int    `json:"qty"`
		Type   string `json:"type"` // optional
		Size   string `json:"size"` // optional
	} `json:"items"`
}

// Reserve is POST /catalog/reservations.
func (c *Catalog) Reserve(ctx context.Context, orderID string, items []events.Item) (app.Reservation, error) {
	res, err := c.c.Do(ctx, http.MethodPost, c.base+"/catalog/reservations", reserveRequest{OrderID: orderID, Items: items})
	if err != nil || res.Failed {
		return app.Reservation{}, unavailable("catalog", res, err)
	}
	switch {
	case res.Status == http.StatusCreated || res.Status == http.StatusOK:
		var body reserveResponse
		if err := res.JSON(&body); err != nil {
			return app.Reservation{}, &app.UnavailableError{Service: "catalog", Sent: true, Cause: fmt.Errorf("bad answer: %w", err)}
		}
		out := app.Reservation{ExpiresAt: body.ExpiresAt}
		for _, it := range body.Items {
			out.Items = append(out.Items, app.ReservedItem{ItemID: it.ItemID, Name: it.Name, Price: it.Price, Qty: it.Qty, Type: it.Type, Size: it.Size})
		}
		return out, nil
	case res.Status == http.StatusConflict:
		var body struct {
			Items json.RawMessage `json:"items"`
		}
		_ = res.JSON(&body)
		return app.Reservation{}, &app.OutOfStockError{Items: body.Items}
	default:
		return app.Reservation{}, &app.RejectedError{Status: res.Status, Message: errorMessage(res.Body)}
	}
}

type statusBody struct {
	Status string `json:"status"`
}

// Charge is POST /payments.
func (p *Payment) Charge(ctx context.Context, orderID string, amount int64) (string, error) {
	res, err := p.c.Do(ctx, http.MethodPost, p.base+"/payments", map[string]any{"order_id": orderID, "amount": amount})
	if err != nil || res.Failed {
		return "", unavailable("payment", res, err)
	}
	var body statusBody
	if res.Status != http.StatusOK || res.JSON(&body) != nil {
		return "", &app.UnavailableError{Service: "payment", Sent: true, Cause: fmt.Errorf("unexpected answer %d: %s", res.Status, errorMessage(res.Body))}
	}
	switch body.Status {
	case domain.PaymentSucceeded, domain.PaymentFailed, domain.PaymentPending:
		return body.Status, nil
	case domain.PaymentVoided:
		return domain.PaymentFailed, nil // the order was voided before: the money will not be taken
	}
	return "", &app.UnavailableError{Service: "payment", Sent: true, Cause: fmt.Errorf("unknown status %q", body.Status)}
}

// Void is POST /payments/{order_id}/void.
func (p *Payment) Void(ctx context.Context, orderID string) (string, error) {
	res, err := p.c.Do(ctx, http.MethodPost, p.base+"/payments/"+url.PathEscape(orderID)+"/void", nil)
	if err != nil || res.Failed {
		return "", unavailable("payment", res, err)
	}
	var body statusBody
	if (res.Status != http.StatusOK && res.Status != http.StatusConflict) || res.JSON(&body) != nil {
		return "", &app.UnavailableError{Service: "payment", Sent: true, Cause: fmt.Errorf("unexpected answer %d: %s", res.Status, errorMessage(res.Body))}
	}
	if res.Status == http.StatusConflict && body.Status != domain.PaymentSucceeded {
		// refunded: the money was taken and has been returned since; for the order it is "paid".
		body.Status = domain.PaymentSucceeded
	}
	return body.Status, nil
}

// Confirm is POST /payments/{order_id}/confirm: the buyer paid on the bank page.
func (p *Payment) Confirm(ctx context.Context, orderID string) (string, error) {
	return p.answer(ctx, orderID, "confirm")
}

// Decline is POST /payments/{order_id}/decline: the buyer refused to pay.
func (p *Payment) Decline(ctx context.Context, orderID string) (string, error) {
	return p.answer(ctx, orderID, "decline")
}

func (p *Payment) answer(ctx context.Context, orderID, action string) (string, error) {
	res, err := p.c.Do(ctx, http.MethodPost, p.base+"/payments/"+url.PathEscape(orderID)+"/"+action, nil)
	if err != nil || res.Failed {
		return "", unavailable("payment", res, err)
	}
	var body statusBody
	if (res.Status != http.StatusOK && res.Status != http.StatusConflict) || res.JSON(&body) != nil {
		return "", &app.UnavailableError{Service: "payment", Sent: true, Cause: fmt.Errorf("unexpected answer %d: %s", res.Status, errorMessage(res.Body))}
	}
	return body.Status, nil
}

func errorMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	if len(body) > 200 {
		body = body[:200]
	}
	return string(body)
}
