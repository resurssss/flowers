// Package api registers the HTTP routes of Account (board, section 7 "API").
//
// Public port (through the gateway /api/account/...): registration with an
// email code, login, password and email changes, profile, addresses.
// Internal port: the JWKS that Catalog, Order and Payment use to check tokens.
package api

import (
	"log/slog"
	"net/http"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/httpx"
	"bloomy.local/pkg/server"

	"bloomy.local/services/account/internal/app"
	"bloomy.local/services/account/internal/keys"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
}

// Register adds the routes. v checks the tokens Account itself issued.
func Register(s *server.Server, svc *app.Service, v *auth.Verifier, key *keys.Key, log *slog.Logger) {
	h := handler{svc: svc, log: log}
	signedIn := v.Require()
	buyer := v.Require(domain.RoleBuyer)

	m := s.Public
	m.HandleFunc("POST /account/register", h.register)
	m.HandleFunc("POST /account/register/confirm", h.confirmRegister)
	m.HandleFunc("POST /account/login", h.login)
	m.HandleFunc("POST /account/password/forgot", h.forgotPassword)
	m.HandleFunc("POST /account/password/reset", h.resetPassword)
	m.Handle("PUT /account/password", signedIn(http.HandlerFunc(h.changePassword)))
	m.Handle("POST /account/email/change", signedIn(http.HandlerFunc(h.changeEmail)))
	m.Handle("POST /account/email/confirm", signedIn(http.HandlerFunc(h.confirmEmail)))
	m.Handle("GET /account/me", signedIn(http.HandlerFunc(h.me)))
	m.Handle("PUT /account/me", signedIn(http.HandlerFunc(h.updateMe)))
	m.Handle("GET /account/addresses", buyer(http.HandlerFunc(h.listAddresses)))
	m.Handle("POST /account/addresses", buyer(http.HandlerFunc(h.createAddress)))
	m.Handle("PUT /account/addresses/{id}", buyer(http.HandlerFunc(h.updateAddress)))
	m.Handle("DELETE /account/addresses/{id}", buyer(http.HandlerFunc(h.deleteAddress)))

	jwks := key.JWKS()
	s.Internal.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	})
}

// fail writes an app.Error with its status; anything else is logged and becomes 500.
func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := app.AsError(err); ok {
		status := map[app.Kind]int{
			app.KindInvalid:      http.StatusBadRequest,
			app.KindUnauthorized: http.StatusUnauthorized,
			app.KindNotFound:     http.StatusNotFound,
			app.KindConflict:     http.StatusConflict,
			app.KindTooMany:      http.StatusTooManyRequests,
		}[e.Kind]
		if e.Kind == app.KindTooMany {
			w.Header().Set("Retry-After", "60")
		}
		httpx.Error(w, status, e.Code, e.Message)
		return
	}
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "Что-то пошло не так, попробуйте ещё раз")
}

// decode reads the JSON body or answers 400.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := httpx.Decode(w, r, v); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", err.Error())
		return false
	}
	return true
}

func userID(r *http.Request) string {
	id, _ := auth.FromContext(r.Context())
	return id.UserID
}

// ErrorResponse is the shape of every error: {"error":{"code","message"}}.
type ErrorResponse struct {
	Error struct {
		Code    string `json:"code" example:"bad_code"`
		Message string `json:"message" example:"Неверный или просроченный код"`
	} `json:"error"`
}
