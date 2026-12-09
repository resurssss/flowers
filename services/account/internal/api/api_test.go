package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/server"

	"bloomy.local/services/account/internal/api"
	"bloomy.local/services/account/internal/app"
	"bloomy.local/services/account/internal/app/apptest"
	"bloomy.local/services/account/internal/keys"
)

type client struct {
	t    *testing.T
	pub  http.Handler
	in   http.Handler
	mail *apptest.Mailer
}

func setup(t *testing.T) client {
	t.Helper()
	key, err := keys.Load("")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mail := &apptest.Mailer{}
	svc := app.New(apptest.NewStore(), mail, key, "bloomy-account")
	if err := svc.EnsureStaff(t.Context(), "florist", "florist@bloomy.local", "florist-pass", "Флорист"); err != nil {
		t.Fatal(err)
	}
	v := auth.NewVerifierFromKeyfunc("bloomy-account", func(*jwt.Token) (any, error) { return &key.Private.PublicKey, nil })
	s := server.New(log, server.Options{Service: "account"})
	api.Register(s, svc, v, key, log)
	return client{t: t, pub: s.PublicHandler(), in: s.InternalHandler(), mail: mail}
}

// do sends a request and returns the status and the decoded JSON body (if any).
func (c client) do(method, path, token, body string) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	c.pub.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestStatusCodes(t *testing.T) {
	c := setup(t)
	reg := `{"name":"Анна","phone":"+79991234567","email":"anna@example.com","password":"rose2026"}`

	want := func(name string, got, status int) {
		t.Helper()
		if got != status {
			t.Errorf("%s: got %d, want %d", name, got, status)
		}
	}

	code, _ := c.do("POST", "/account/register", "", `{bad json`)
	want("bad json", code, 400)
	code, _ = c.do("POST", "/account/register", "", `{"name":"Анна","phone":"1","email":"a@b.cd","password":"rose2026"}`)
	want("bad phone", code, 400)
	code, _ = c.do("POST", "/account/register", "", reg)
	want("register", code, 202)
	code, _ = c.do("POST", "/account/register/confirm", "", `{"email":"anna@example.com","code":"abc"}`)
	want("wrong code", code, 400)
	code, body := c.do("POST", "/account/register/confirm", "", `{"email":"anna@example.com","code":"`+c.mail.Code("anna@example.com")+`"}`)
	want("confirm", code, 200)
	buyer, _ := body["token"].(string)
	code, _ = c.do("POST", "/account/register", "", reg)
	want("register twice", code, 409)

	code, _ = c.do("POST", "/account/login", "", `{"email":"anna@example.com","password":"nope"}`)
	want("bad login", code, 401)
	code, body = c.do("POST", "/account/login", "", `{"email":"florist@bloomy.local","password":"florist-pass"}`)
	want("florist login", code, 200)
	if body["role"] != "florist" {
		t.Errorf("florist role: %v", body["role"])
	}
	florist, _ := body["token"].(string)

	code, _ = c.do("GET", "/account/me", "", "")
	want("me without token", code, 401)
	code, body = c.do("GET", "/account/me", buyer, "")
	want("me", code, 200)
	if body["email"] != "anna@example.com" {
		t.Errorf("me: %v", body)
	}

	code, _ = c.do("GET", "/account/addresses", florist, "")
	want("addresses are for buyers", code, 403)
	code, body = c.do("POST", "/account/addresses", buyer, `{"label":"Дом","address_text":"Кронверкский пр., 49"}`)
	want("create address", code, 201)
	addr, _ := body["id"].(string)
	code, _ = c.do("PUT", "/account/addresses/"+addr, buyer, `{"label":"Работа","address_text":"Ломоносова, 9"}`)
	want("update address", code, 200)
	code, _ = c.do("PUT", "/account/addresses/00000000-0000-0000-0000-000000000000", buyer, `{"address_text":"x"}`)
	want("missing address", code, 404)
	code, _ = c.do("DELETE", "/account/addresses/"+addr, buyer, "")
	want("delete address", code, 204)

	code, _ = c.do("PUT", "/account/password", buyer, `{"old_password":"rose2026","new_password":"tulip2027"}`)
	want("change password", code, 204)
	code, _ = c.do("POST", "/account/password/forgot", "", `{"email":"nobody@example.com"}`)
	want("forgot, unknown email", code, 202)
}

func TestJWKSOnInternalPort(t *testing.T) {
	c := setup(t)
	rec := httptest.NewRecorder()
	c.in.ServeHTTP(rec, httptest.NewRequest("GET", "/.well-known/jwks.json", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"RS256"`) {
		t.Fatalf("jwks: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	c.pub.ServeHTTP(rec, httptest.NewRequest("GET", "/.well-known/jwks.json", nil))
	if rec.Code != 404 {
		t.Fatalf("jwks must not be public: %d", rec.Code)
	}
}
