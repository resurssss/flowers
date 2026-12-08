package correlation

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareKeepsIncomingID(t *testing.T) {
	var seen string
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = FromContext(r.Context()) }))
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(Header, "abc")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen != "abc" || rec.Header().Get(Header) != "abc" {
		t.Fatalf("seen=%q header=%q", seen, rec.Header().Get(Header))
	}
}

func TestMiddlewareCreatesID(t *testing.T) {
	var seen string
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = FromContext(r.Context()) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if seen == "" || rec.Header().Get(Header) != seen {
		t.Fatalf("seen=%q header=%q", seen, rec.Header().Get(Header))
	}
}
