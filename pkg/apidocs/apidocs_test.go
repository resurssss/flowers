package apidocs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegister(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, "/catalog", []byte(`{"swagger":"2.0"}`))

	get := func(path string) *http.Response {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Result()
	}

	if r := get("/catalog/docs"); r.StatusCode != http.StatusMovedPermanently || r.Header.Get("Location") != "docs/" {
		t.Fatalf("redirect: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r := get("/catalog/docs/")
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusOK || !strings.Contains(string(body), "SwaggerUIBundle") || !strings.Contains(string(body), "catalog API") {
		t.Fatalf("page: %d %s", r.StatusCode, body)
	}
	r = get("/catalog/docs/swagger.json")
	body, _ = io.ReadAll(r.Body)
	if r.StatusCode != http.StatusOK || string(body) != `{"swagger":"2.0"}` {
		t.Fatalf("spec: %d %s", r.StatusCode, body)
	}
	for _, f := range []string{"swagger-ui-bundle.js", "swagger-ui.css"} {
		if r := get("/catalog/docs/assets/" + f); r.StatusCode != http.StatusOK {
			t.Fatalf("asset %s: %d", f, r.StatusCode)
		}
	}
	if r := get("/catalog/docs/assets/VERSION"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("only UI files are served, VERSION: %d", r.StatusCode)
	}
}
