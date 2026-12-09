// Package apidocs serves the API documentation of a service: the OpenAPI spec
// and Swagger UI, where every endpoint can be tried (Lab 7, block 4).
//
// The spec is generated from comments in the handlers by swag (make docs):
//
//	// @Summary  List items
//	// @Tags     catalog
//	// @Success  200 {array} Item
//	// @Router   /catalog/items [get]
//
// make docs writes services/<name>/docs/swagger.json; the service embeds it and
// registers it on its public port:
//
//	//go:embed docs/swagger.json
//	var spec []byte
//	...
//	apidocs.Register(s.Public, "/catalog", spec)
//
// The UI is then at /<prefix>/docs/, through the gateway /api/<prefix>/docs/.
// "Try it out" sends requests to the same gateway, so the spec's basePath is
// /api. The UI files are embedded (no internet is needed at the demo).
package apidocs

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed ui/swagger-ui-bundle.js ui/swagger-ui.css ui/favicon-32x32.png
var uiFiles embed.FS

const page = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>{{title}}</title>
  <link rel="icon" type="image/png" href="assets/favicon-32x32.png">
  <link rel="stylesheet" href="assets/swagger-ui.css">
</head>
<body>
  <div id="ui"></div>
  <script src="assets/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: "swagger.json",
      dom_id: "#ui",
      deepLinking: true,
      persistAuthorization: true
    });
  </script>
</body>
</html>
`

// Register adds the documentation routes under prefix (for example "/catalog"):
//
//	GET {prefix}/docs              redirect to {prefix}/docs/
//	GET {prefix}/docs/             Swagger UI
//	GET {prefix}/docs/swagger.json the spec
//	GET {prefix}/docs/assets/...   UI files
func Register(mux *http.ServeMux, prefix string, spec []byte) {
	prefix = strings.TrimSuffix(prefix, "/")
	title := strings.TrimPrefix(prefix, "/") + " API"
	html := []byte(strings.ReplaceAll(page, "{{title}}", title))

	assets, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err) // the files are embedded at build time, this cannot fail
	}

	// Relative redirect: behind the gateway the browser sees /api/<prefix>/docs,
	// the service only knows /<prefix>/docs.
	mux.HandleFunc("GET "+prefix+"/docs", func(w http.ResponseWriter, r *http.Request) {
		// not http.Redirect: it would turn "docs/" into an absolute path without /api
		w.Header().Set("Location", "docs/")
		w.WriteHeader(http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET "+prefix+"/docs/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(html)
	})
	mux.HandleFunc("GET "+prefix+"/docs/swagger.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(spec)
	})
	mux.Handle("GET "+prefix+"/docs/assets/",
		http.StripPrefix(prefix+"/docs/assets/", http.FileServerFS(assets)))
}
