// Package api registers the HTTP routes of Catalog (board, section 7).
//
// Public port (through the gateway /api/catalog/...): check the token with
// v.Require(roles...). Internal port (8081, no JWT): calls from other services.
// Put each handler here with swag comments, then run `make docs`.
package api

import (
	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/server"
)

// Register adds the routes.
func Register(s *server.Server, v *auth.Verifier) {
	// GET  /catalog/items             no token
	// POST /catalog/items             v.Require(domain.RoleAdmin)
	// PUT  /catalog/items/{id}/stock  v.Require(domain.RoleFlorist)
	// internal: POST /catalog/reservations
}
