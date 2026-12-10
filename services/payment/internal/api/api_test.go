package api_test

import (
	"crypto/rand"
	"crypto/rsa"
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
	"bloomy.local/pkg/server"
	"bloomy.local/services/payment/internal/api"
	"bloomy.local/services/payment/internal/app"
)

type env struct {
	srv   *server.Server
	key   *rsa.PrivateKey
	token func(role string) string
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t, os.DirFS("../.."), "migrations")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := auth.NewVerifierFromKeyfunc("test", func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := server.New(log, server.Options{Service: "payment"})
	api.Register(s, v, app.New(pool, nil, 0), log)
	return &env{srv: s, key: key, token: func(role string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"sub": uuid.NewString(), "role": role, "iss": "test", "exp": time.Now().Add(time.Hour).Unix(),
		})
		raw, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}}
}

func call(h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestChargeAndVoidOverHTTP(t *testing.T) {
	e := setup(t)
	h := e.srv.InternalHandler()
	id := uuid.NewString()

	rec := call(h, "POST", "/payments", `{"order_id":"`+id+`","amount":150000}`, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"succeeded"`) {
		t.Fatalf("charge: %d %s", rec.Code, rec.Body)
	}
	rec = call(h, "POST", "/payments/"+id+"/void", "", "")
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), `"succeeded"`) {
		t.Fatalf("void of a paid order must be 409 succeeded: %d %s", rec.Code, rec.Body)
	}
	rec = call(h, "POST", "/payments", `{"order_id":"`+id+`","amount":1}`, "")
	if rec.Code != 409 {
		t.Fatalf("other amount: %d %s", rec.Code, rec.Body)
	}
}

func TestChargeValidation(t *testing.T) {
	h := setup(t).srv.InternalHandler()
	for name, body := range map[string]string{
		"not json":      `{`,
		"bad order id":  `{"order_id":"42","amount":100}`,
		"zero amount":   `{"order_id":"` + uuid.NewString() + `","amount":0}`,
		"negative":      `{"order_id":"` + uuid.NewString() + `","amount":-5}`,
		"missing order": `{"amount":100}`,
	} {
		if rec := call(h, "POST", "/payments", body, ""); rec.Code != 400 {
			t.Errorf("%s: got %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := call(h, "POST", "/payments/not-a-uuid/void", "", ""); rec.Code != 400 {
		t.Errorf("void with a bad id: %d", rec.Code)
	}
}

func TestFlagsAreForAdminOnly(t *testing.T) {
	e := setup(t)
	h := e.srv.PublicHandler()

	if rec := call(h, "GET", "/payment/flags", "", ""); rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
	if rec := call(h, "GET", "/payment/flags", "", e.token("buyer")); rec.Code != 403 {
		t.Errorf("buyer: %d", rec.Code)
	}
	admin := e.token("admin")
	rec := call(h, "PUT", "/payment/flags", `{"payment_slow":true}`, admin)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"payment_slow":true`) || !strings.Contains(rec.Body.String(), `"payment_fail":false`) {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	// the flag works on a new payment
	rec = call(e.srv.InternalHandler(), "POST", "/payments", `{"order_id":"`+uuid.NewString()+`","amount":100}`, "")
	if !strings.Contains(rec.Body.String(), `"pending"`) {
		t.Fatalf("payment_slow must hang the payment: %s", rec.Body)
	}
	if rec := call(h, "PUT", "/payment/flags", `{`, admin); rec.Code != 400 {
		t.Errorf("bad json: %d", rec.Code)
	}
}

func TestPaymentRoutesAreNotPublic(t *testing.T) {
	h := setup(t).srv.PublicHandler()
	if rec := call(h, "POST", "/payments", `{}`, ""); rec.Code != 404 && rec.Code != 405 {
		t.Fatalf("POST /payments must not be on the public port, got %d", rec.Code)
	}
}
