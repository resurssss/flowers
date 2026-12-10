package api_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/dbtest"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"
	"bloomy.local/services/order/internal/api"
	"bloomy.local/services/order/internal/app"
)

type catalog struct {
	fn func([]events.Item) (app.Reservation, error)
}

func (c *catalog) Reserve(_ context.Context, _ string, items []events.Item) (app.Reservation, error) {
	if c.fn != nil {
		return c.fn(items)
	}
	var r app.Reservation
	for _, it := range items {
		r.Items = append(r.Items, app.ReservedItem{ItemID: it.ItemID, Name: "item", Price: 10000, Qty: it.Qty})
	}
	return r, nil
}

type payments struct{ charge, void string }

func (p *payments) Charge(context.Context, string, int64) (string, error) { return p.charge, nil }
func (p *payments) Void(context.Context, string) (string, error)          { return p.void, nil }
func (p *payments) Confirm(context.Context, string) (string, error)       { return "succeeded", nil }
func (p *payments) Decline(context.Context, string) (string, error)       { return "failed", nil }

type fixture struct {
	h        http.Handler
	cat      *catalog
	pay      *payments
	token    func(role, user string) string
	tomorrow string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.New(t, os.DirFS("../.."), "migrations")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := auth.NewVerifierFromKeyfunc("test", func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := &fixture{cat: &catalog{}, pay: &payments{charge: domain.PaymentSucceeded, void: domain.PaymentVoided}}
	svc := app.New(pool, f.cat, f.pay, nil, log, app.Options{})
	s := server.New(log, server.Options{Service: "order"})
	api.Register(s, v, sse.NewHub(), svc, log)
	f.h = s.PublicHandler()
	f.tomorrow = time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	f.token = func(role, user string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"sub": user, "role": role, "iss": "test", "exp": time.Now().Add(time.Hour).Unix(),
		})
		raw, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	return f
}

func (f *fixture) do(method, path, body, token string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) body(mod func(map[string]any)) string {
	m := map[string]any{
		"flowers":         []map[string]any{{"item_id": uuid.NewString(), "qty": 5}},
		"wrapping":        map[string]any{"item_id": uuid.NewString(), "size": "S"},
		"ribbon":          map[string]any{"item_id": uuid.NewString()},
		"card_text":       "С днём рождения",
		"fulfillment":     "delivery",
		"address_text":    "Санкт-Петербург, Невский пр., 12",
		"recipient_name":  "Мария",
		"recipient_phone": "+7 921 000-00-00",
		"delivery_date":   f.tomorrow,
		"slot":            "13-16",
	}
	if mod != nil {
		mod(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON: %q", rec.Body)
	}
	return m
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	e, _ := decode(t, rec)["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestCreateOrderAnswers(t *testing.T) {
	f := setup(t)
	user := uuid.NewString()
	tok := f.token("buyer", user)
	post := func(body string, key string) *httptest.ResponseRecorder {
		return f.do("POST", "/orders", body, tok, "Idempotency-Key", key)
	}

	t.Run("paid: 201", func(t *testing.T) {
		rec := post(f.body(nil), uuid.NewString())
		if rec.Code != 201 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		o := decode(t, rec)
		// 5 flowers + wrapping + ribbon at 100.00 = 700.00, delivery 300.00
		if o["status"] != "paid" || o["items_total"].(float64) != 70000 || o["total"].(float64) != 100000 || len(o["items"].([]any)) != 3 {
			t.Fatalf("order: %v", o)
		}
	})

	t.Run("no Idempotency-Key: 400", func(t *testing.T) {
		rec := f.do("POST", "/orders", f.body(nil), tok)
		if rec.Code != 400 || errCode(t, rec) != "idempotency_key_required" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})

	t.Run("broken rule: 400 with the code", func(t *testing.T) {
		rec := post(f.body(func(m map[string]any) {
			m["flowers"] = []map[string]any{{"item_id": uuid.NewString(), "qty": 122}}
			delete(m, "wrapping")
		}), uuid.NewString())
		if rec.Code != 400 || errCode(t, rec) != "too_many_flowers" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		rec = post(f.body(func(m map[string]any) { m["wrapping"] = map[string]any{"item_id": uuid.NewString(), "size": "L"} }), uuid.NewString())
		if rec.Code != 400 || errCode(t, rec) != "wrap_size_mismatch" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})

	t.Run("not JSON: 400", func(t *testing.T) {
		if rec := post(`{`, uuid.NewString()); rec.Code != 400 {
			t.Fatalf("%d", rec.Code)
		}
	})

	t.Run("pending: 202", func(t *testing.T) {
		f.pay.charge = domain.PaymentPending
		defer func() { f.pay.charge = domain.PaymentSucceeded }()
		rec := post(f.body(nil), uuid.NewString())
		if rec.Code != 202 || decode(t, rec)["status"] != "awaiting_payment" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})

	t.Run("declined: 402 with the order id", func(t *testing.T) {
		f.pay.charge = domain.PaymentFailed
		defer func() { f.pay.charge = domain.PaymentSucceeded }()
		rec := post(f.body(nil), uuid.NewString())
		b := decode(t, rec)
		if rec.Code != 402 || errCode(t, rec) != "payment_failed" || b["order_id"] == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})

	t.Run("out of stock: 409 lists the items, a repeat answers the same without them", func(t *testing.T) {
		f.cat.fn = func([]events.Item) (app.Reservation, error) {
			return app.Reservation{}, &app.OutOfStockError{Items: json.RawMessage(`[{"item_id":"r","available":3}]`)}
		}
		defer func() { f.cat.fn = nil }()
		key := uuid.NewString()
		rec := post(f.body(nil), key)
		first := decode(t, rec)
		if rec.Code != 409 || errCode(t, rec) != "out_of_stock" || first["items"] == nil || first["order_id"] == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		rec = post(f.body(nil), key)
		again := decode(t, rec)
		if rec.Code != 409 || errCode(t, rec) != "out_of_stock" || again["order_id"] != first["order_id"] {
			t.Fatalf("repeat: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("catalog down: 503", func(t *testing.T) {
		f.cat.fn = func([]events.Item) (app.Reservation, error) {
			return app.Reservation{}, &app.UnavailableError{Service: "catalog", Sent: true, Cause: errors.New("timeout")}
		}
		defer func() { f.cat.fn = nil }()
		if rec := post(f.body(nil), uuid.NewString()); rec.Code != 503 || errCode(t, rec) != "catalog_unavailable" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
}

func TestRolesAndOwnership(t *testing.T) {
	f := setup(t)
	alice, bob := uuid.NewString(), uuid.NewString()
	aliceTok, bobTok := f.token("buyer", alice), f.token("buyer", bob)
	florist, admin := f.token("florist", uuid.NewString()), f.token("admin", uuid.NewString())

	rec := f.do("POST", "/orders", f.body(nil), aliceTok, "Idempotency-Key", uuid.NewString())
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	id := decode(t, rec)["id"].(string)

	for name, c := range map[string]struct {
		method, path, token string
		want                int
	}{
		"no token":                {"GET", "/orders", "", 401},
		"admin cannot list":       {"GET", "/orders", admin, 403},
		"florist cannot place":    {"POST", "/orders", florist, 403},
		"buyer cannot advance":    {"POST", "/orders/" + id + "/advance", aliceTok, 403},
		"florist cannot cancel":   {"POST", "/orders/" + id + "/cancel", florist, 403},
		"bob cannot read":         {"GET", "/orders/" + id, bobTok, 404},
		"bob cannot cancel":       {"POST", "/orders/" + id + "/cancel", bobTok, 404},
		"florist reads any order": {"GET", "/orders/" + id, florist, 200},
		"alice reads her order":   {"GET", "/orders/" + id, aliceTok, 200},
		"not a uuid":              {"GET", "/orders/42", aliceTok, 404},
		"unknown order":           {"GET", "/orders/" + uuid.NewString(), aliceTok, 404},
		"advance unknown":         {"POST", "/orders/" + uuid.NewString() + "/advance", florist, 404},
	} {
		if got := f.do(c.method, c.path, "", c.token); got.Code != c.want {
			t.Errorf("%s: got %d want %d (%s)", name, got.Code, c.want, got.Body)
		}
	}

	var list []map[string]any
	if err := json.Unmarshal(f.do("GET", "/orders", "", bobTok).Body.Bytes(), &list); err != nil || len(list) != 0 {
		t.Fatalf("bob's list: %v %v", list, err)
	}
	if err := json.Unmarshal(f.do("GET", "/orders", "", florist).Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("florist's list: %v %v", list, err)
	}
	if rec := f.do("GET", "/orders?status=nonsense", "", florist); rec.Code != 400 {
		t.Fatalf("bad filter: %d", rec.Code)
	}
	if rec := f.do("GET", "/orders?limit=abc", "", florist); rec.Code != 400 {
		t.Fatalf("bad limit: %d", rec.Code)
	}
}

func TestFloristPanelAndCancel(t *testing.T) {
	f := setup(t)
	user := uuid.NewString()
	buyer, florist := f.token("buyer", user), f.token("florist", uuid.NewString())
	rec := f.do("POST", "/orders", f.body(nil), buyer, "Idempotency-Key", uuid.NewString())
	id := decode(t, rec)["id"].(string)

	for _, want := range []string{"assembling", "assembled", "handed_over", "delivered"} {
		rec := f.do("POST", "/orders/"+id+"/advance", "", florist)
		if rec.Code != 200 || decode(t, rec)["status"] != want {
			t.Fatalf("%d %s, want %s", rec.Code, rec.Body, want)
		}
	}
	if rec := f.do("POST", "/orders/"+id+"/advance", "", florist); rec.Code != 409 || errCode(t, rec) != "advance_not_allowed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := f.do("POST", "/orders/"+id+"/cancel", "", buyer); rec.Code != 409 || errCode(t, rec) != "cancel_not_allowed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	d := decode(t, f.do("GET", "/orders/"+id, "", buyer))
	if h, _ := d["history"].([]any); len(h) != 7 { // reserving, awaiting, paid, 4 steps = 7
		t.Fatalf("history: %v", d["history"])
	}

	// another order, cancelled after payment
	rec = f.do("POST", "/orders", f.body(nil), buyer, "Idempotency-Key", uuid.NewString())
	id2 := decode(t, rec)["id"].(string)
	rec = f.do("POST", "/orders/"+id2+"/cancel", "", buyer)
	o := decode(t, rec)
	if rec.Code != 200 || o["status"] != "cancelled" || o["refund_status"] != "pending" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestPromoAndSlots(t *testing.T) {
	f := setup(t)
	tok := f.token("buyer", uuid.NewString())

	rec := f.do("POST", "/orders/promo/check", `{"code":"love10"}`, tok)
	if rec.Code != 200 || decode(t, rec)["percent"].(float64) != 10 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, body := range []string{`{"code":"NOPE"}`, `{"code":""}`, `{`} {
		if rec := f.do("POST", "/orders/promo/check", body, tok); rec.Code != 400 {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}

	rec = f.do("GET", "/orders/slots?date="+f.tomorrow, "", tok)
	var slots []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &slots); err != nil || rec.Code != 200 || len(slots) != 4 || slots[0]["slot"] != "10-13" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := f.do("GET", "/orders/slots?date=bad", "", tok); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := f.do("GET", "/orders/slots", "", tok); rec.Code != 400 {
		t.Fatalf("no date: %d", rec.Code)
	}
}

// The bank page: a payment that waits for the buyer is confirmed or refused by
// the buyer, and only by its owner.
func TestBankPageConfirmAndDecline(t *testing.T) {
	f := setup(t)
	f.pay.charge, f.pay.void = "pending", "voided"
	user := uuid.NewString()
	tok := f.token("buyer", user)
	place := func() string {
		rec := f.do("POST", "/orders", f.body(nil), tok, "Idempotency-Key", uuid.NewString())
		if rec.Code != 202 || decode(t, rec)["status"] != "awaiting_payment" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return decode(t, rec)["id"].(string)
	}

	paid, refused := place(), place()

	if rec := f.do("POST", "/orders/"+paid+"/pay/confirm", "", f.token("buyer", uuid.NewString())); rec.Code != 404 {
		t.Fatalf("someone else's order: %d %s", rec.Code, rec.Body)
	}
	rec := f.do("POST", "/orders/"+paid+"/pay/confirm", "", tok)
	if rec.Code != 200 || decode(t, rec)["status"] != "paid" {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("POST", "/orders/"+paid+"/pay/confirm", "", tok); rec.Code != 200 {
		t.Fatalf("a second click: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("POST", "/orders/"+paid+"/pay/decline", "", tok); rec.Code != 409 || errCode(t, rec) != "pay_not_allowed" {
		t.Fatalf("decline of a paid order: %d %s", rec.Code, rec.Body)
	}

	rec = f.do("POST", "/orders/"+refused+"/pay/decline", "", tok)
	if o := decode(t, rec); rec.Code != 200 || o["status"] != "cancelled" || o["cancel_reason"] != "payment_failed" {
		t.Fatalf("decline: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("POST", "/orders/"+refused+"/pay/confirm", "", tok); rec.Code != 409 {
		t.Fatalf("confirm of a cancelled order: %d %s", rec.Code, rec.Body)
	}
}
