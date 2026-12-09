// Package api registers the HTTP routes of Account.
//
// Public port (through the gateway /api/account/...): register, login, codes,
// profile, addresses (board, section 7). Put each handler here with swag
// comments, then run `make docs`.
// Internal port: the JWKS that Catalog, Order and Payment use to check tokens.
package api

import (
	"net/http"

	"bloomy.local/pkg/server"

	"bloomy.local/services/account/internal/keys"
)

// Register adds the routes.
func Register(s *server.Server, key *keys.Key) {
	jwks := key.JWKS()
	s.Internal.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
}
