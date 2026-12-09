// Package api registers the HTTP routes of Order (board, section 7).
//
// Public port (through the gateway /api/orders/...): check the token with
// v.Require(roles...). Internal port (8081, no JWT): calls from other services.
// Put each handler here with swag comments, then run `make docs`.
package api

import (
	"net/http"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"
)

// Register adds the routes.
func Register(s *server.Server, v *auth.Verifier, hub *sse.Hub) {
	// Live statuses. The site opens the stream with fetch and the header
	// Authorization: Bearer <token> (EventSource cannot send headers, and a token
	// in the URL would end up in the gateway logs).
	s.Public.Handle("GET /orders/stream", v.Require(domain.RoleBuyer)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			id, _ := auth.FromContext(r.Context())
			hub.Serve(w, r, id.UserID)
		})))

	// POST /orders                     v.Require(domain.RoleBuyer), Idempotency-Key
	// GET  /orders                     buyer: own orders, florist: all
	// POST /orders/{id}/advance        v.Require(domain.RoleFlorist)
}
