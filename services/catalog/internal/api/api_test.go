package api_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"

	"bloomy.local/services/catalog/internal/api"
	"bloomy.local/services/catalog/internal/app"
	"bloomy.local/services/catalog/internal/app/apptest"
)

const roseID = "0b0e0000-0000-4000-8000-000000000101"

func TestStatusCodes(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	token := func(role string) string {
		s, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "bloomy-account", "sub": "u-" + role, "role": role, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString(key)
		return s
	}
	v := auth.NewVerifierFromKeyfunc("bloomy-account", func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := apptest.NewStore(app.Item{ID: roseID, Type: "flower", Name: "Роза", Price: 25000, Stock: 10, Attributes: json.RawMessage(`{}`), IsActive: true})
	svc := app.New(store, &apptest.Cache{}, &apptest.Photos{}, log)
	s := server.New(log, server.Options{Service: "catalog"})
	api.Register(s, svc, v, sse.NewHub(), log)
	h := s.PublicHandler()

	do := func(method, path, tok, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	admin, florist, buyer := token("admin"), token("florist"), token("buyer")
	newItem := `{"type":"addon","name":"Ваза","price":129000}`

	cases := []struct {
		name, method, path, tok, body string
		want                          int
	}{
		{"shop window, no token", "GET", "/catalog/items", "", "", 200},
		{"shop window by type", "GET", "/catalog/items?type=flower", "", "", 200},
		{"bad type", "GET", "/catalog/items?type=cake", "", "", 400},
		{"one item", "GET", "/catalog/items/" + roseID, "", "", 200},
		{"missing item", "GET", "/catalog/items/0b0e0000-0000-4000-8000-0000000009ff", "", "", 404},
		{"create without token", "POST", "/catalog/items", "", newItem, 401},
		{"create as buyer", "POST", "/catalog/items", buyer, newItem, 403},
		{"create as florist", "POST", "/catalog/items", florist, newItem, 403},
		{"create bad json", "POST", "/catalog/items", admin, `{`, 400},
		{"create invalid", "POST", "/catalog/items", admin, `{"type":"addon","name":"","price":1}`, 400},
		{"create", "POST", "/catalog/items", admin, newItem, 201},
		{"update", "PUT", "/catalog/items/" + roseID, admin, `{"type":"flower","name":"Роза Pink","price":26000}`, 200},
		{"admin list", "GET", "/catalog/admin/items", admin, "", 200},
		{"admin list as florist", "GET", "/catalog/admin/items", florist, "", 403},
		{"stock as admin", "PUT", "/catalog/items/" + roseID + "/stock", admin, `{"stock":5}`, 403},
		{"stock negative", "PUT", "/catalog/items/" + roseID + "/stock", florist, `{"stock":-5}`, 400},
		{"stock", "PUT", "/catalog/items/" + roseID + "/stock", florist, `{"stock":5}`, 200},
		{"new photo as buyer", "POST", "/catalog/photo-upload", buyer, `{"content_type":"image/webp","size":10}`, 403},
		{"new photo png", "POST", "/catalog/photo-upload", admin, `{"content_type":"image/png","size":10}`, 400},
		{"new photo url", "POST", "/catalog/photo-upload", admin, `{"content_type":"image/webp","size":10}`, 200},
		{"create with a photo that is not uploaded", "POST", "/catalog/items", admin, `{"type":"addon","name":"Открытка","price":1,"photo_key":"items/new/5f1c0000-0000-4000-8000-000000000001/photo.webp"}`, 400},
		{"photo png", "POST", "/catalog/items/" + roseID + "/photo-upload", admin, `{"content_type":"image/png","size":10}`, 400},
		{"photo url", "POST", "/catalog/items/" + roseID + "/photo-upload", admin, `{"content_type":"image/webp","size":10}`, 200},
		{"take off sale", "DELETE", "/catalog/items/" + roseID, admin, "", 204},
		{"restore", "POST", "/catalog/items/" + roseID + "/restore", admin, "", 200},
		{"delete missing", "DELETE", "/catalog/items/0b0e0000-0000-4000-8000-0000000009ff", admin, "", 404},
	}
	for _, c := range cases {
		if got, body := do(c.method, c.path, c.tok, c.body); got != c.want {
			t.Errorf("%s: got %d, want %d (%v)", c.name, got, c.want, body)
		}
	}

	// Internal port: reservations for Order; the public port does not have them.
	in := s.InternalHandler()
	reserve := func(body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		in.ServeHTTP(rec, httptest.NewRequest("POST", "/catalog/reservations", strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	order := `"order_id":"7d1c4c8e-0000-4000-8000-000000000001"`
	if code, _ := do("POST", "/catalog/reservations", "", `{`+order+`}`); code != 404 && code != 405 {
		t.Errorf("reservations must not be on the public port: %d", code)
	}
	if code, body := reserve(`{` + order + `,"items":[]}`); code != 400 {
		t.Errorf("empty reservation: %d %v", code, body)
	}
	if code, body := reserve(`{` + order + `,"items":[{"item_id":"` + roseID + `","qty":6}]}`); code != 409 || body["items"] == nil {
		t.Errorf("more than in stock: %d %v", code, body)
	}
	if code, body := reserve(`{` + order + `,"items":[{"item_id":"` + roseID + `","qty":5}]}`); code != 201 || body["expires_at"] == nil {
		t.Errorf("reserve: %d %v", code, body)
	}
}
