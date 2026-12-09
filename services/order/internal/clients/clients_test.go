package clients_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/services/order/internal/app"
	"bloomy.local/services/order/internal/clients"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func server(t *testing.T, h http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestReserve(t *testing.T) {
	items := []events.Item{{ItemID: "a", Qty: 2}}

	t.Run("201 gives the items with prices", func(t *testing.T) {
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if r.URL.Path != "/catalog/reservations" || body["order_id"] != "o1" {
				t.Errorf("request: %s %v", r.URL.Path, body)
			}
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"expires_at":"2026-12-10T10:00:00Z","items":[{"item_id":"a","name":"Rose","price":15000,"qty":2,"type":"flower"}]}`)
		})
		c, _ := clients.NewCatalog(quiet, srv.URL+"/", nil)
		res, err := c.Reserve(context.Background(), "o1", items)
		if err != nil || len(res.Items) != 1 || res.Items[0].Price != 15000 || res.Items[0].Name != "Rose" || res.Items[0].Type != "flower" {
			t.Fatalf("%+v, %v", res, err)
		}
	})

	t.Run("409 is out of stock, not retried", func(t *testing.T) {
		srv, calls := server(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(409)
			_, _ = io.WriteString(w, `{"items":[{"item_id":"a","available":1}]}`)
		})
		c, _ := clients.NewCatalog(quiet, srv.URL, nil)
		_, err := c.Reserve(context.Background(), "o1", items)
		var oos *app.OutOfStockError
		if !errors.As(err, &oos) || !strings.Contains(string(oos.Items), `"available":1`) || calls.Load() != 1 {
			t.Fatalf("%v, %d calls", err, calls.Load())
		}
	})

	t.Run("another 4xx is a rejection", func(t *testing.T) {
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":{"code":"bad","message":"unknown item"}}`)
		})
		c, _ := clients.NewCatalog(quiet, srv.URL, nil)
		_, err := c.Reserve(context.Background(), "o1", items)
		var rej *app.RejectedError
		if !errors.As(err, &rej) || rej.Message != "unknown item" {
			t.Fatalf("%v", err)
		}
	})

	t.Run("5xx is retried, then unavailable and sent", func(t *testing.T) {
		srv, calls := server(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
		c, _ := clients.NewCatalog(quiet, srv.URL, nil)
		_, err := c.Reserve(context.Background(), "o1", items)
		var un *app.UnavailableError
		if !errors.As(err, &un) || !un.Sent || calls.Load() != 3 {
			t.Fatalf("%v, %d calls", err, calls.Load())
		}
	})

	t.Run("nobody listens: unavailable", func(t *testing.T) {
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {})
		url := srv.URL
		srv.Close()
		c, _ := clients.NewCatalog(quiet, url, nil)
		_, err := c.Reserve(context.Background(), "o1", items)
		var un *app.UnavailableError
		if !errors.As(err, &un) {
			t.Fatalf("%v", err)
		}
	})
}

func TestPayment(t *testing.T) {
	answer := func(status int, body string) *httptest.Server {
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		})
		return srv
	}

	for _, c := range []struct{ body, want string }{
		{`{"status":"succeeded"}`, domain.PaymentSucceeded},
		{`{"status":"pending"}`, domain.PaymentPending},
		{`{"status":"failed"}`, domain.PaymentFailed},
		{`{"status":"voided"}`, domain.PaymentFailed},
	} {
		p, _ := clients.NewPayment(quiet, answer(200, c.body).URL, nil)
		got, err := p.Charge(context.Background(), "o1", 1000)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v", c.body, got, err)
		}
	}

	t.Run("charge sends the order and the amount", func(t *testing.T) {
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			if r.URL.Path != "/payments" || b["order_id"] != "o1" || b["amount"] != float64(1000) {
				t.Errorf("request: %s %v", r.URL.Path, b)
			}
			_, _ = io.WriteString(w, `{"status":"succeeded"}`)
		})
		p, _ := clients.NewPayment(quiet, srv.URL, nil)
		if _, err := p.Charge(context.Background(), "o1", 1000); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("pending is an answer, not a failure: one call", func(t *testing.T) {
		srv, calls := server(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, `{"status":"pending"}`) })
		p, _ := clients.NewPayment(quiet, srv.URL, nil)
		_, _ = p.Charge(context.Background(), "o1", 1000)
		if calls.Load() != 1 {
			t.Fatalf("%d calls", calls.Load())
		}
	})

	t.Run("void", func(t *testing.T) {
		for _, c := range []struct {
			code int
			body string
			want string
		}{
			{200, `{"status":"voided"}`, domain.PaymentVoided},
			{200, `{"status":"failed"}`, domain.PaymentFailed},
			{409, `{"status":"succeeded"}`, domain.PaymentSucceeded},
			{409, `{"status":"refunded"}`, domain.PaymentSucceeded},
		} {
			p, _ := clients.NewPayment(quiet, answer(c.code, c.body).URL, nil)
			got, err := p.Void(context.Background(), "o1")
			if err != nil || got != c.want {
				t.Errorf("%d %s: got %q, %v", c.code, c.body, got, err)
			}
		}
		srv, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/payments/o1/void" || r.Method != "POST" {
				t.Errorf("request: %s %s", r.Method, r.URL.Path)
			}
			_, _ = io.WriteString(w, `{"status":"voided"}`)
		})
		p, _ := clients.NewPayment(quiet, srv.URL, nil)
		_, _ = p.Void(context.Background(), "o1")
	})

	t.Run("5xx is unavailable", func(t *testing.T) {
		p, _ := clients.NewPayment(quiet, answer(503, ``).URL, nil)
		var un *app.UnavailableError
		if _, err := p.Charge(context.Background(), "o1", 1); !errors.As(err, &un) || !un.Sent {
			t.Fatalf("%v", err)
		}
		if _, err := p.Void(context.Background(), "o1"); !errors.As(err, &un) {
			t.Fatalf("%v", err)
		}
	})

	t.Run("the breaker opens after five failures and then nothing is sent", func(t *testing.T) {
		srv, calls := server(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
		p, _ := clients.NewPayment(quiet, srv.URL, nil)
		for range 3 {
			_, _ = p.Charge(context.Background(), "o1", 1)
		}
		before := calls.Load()
		_, err := p.Charge(context.Background(), "o1", 1)
		var un *app.UnavailableError
		if !errors.As(err, &un) || un.Sent || calls.Load() != before {
			t.Fatalf("%v sent=%v calls %d -> %d", err, un != nil && un.Sent, before, calls.Load())
		}
	})
}
