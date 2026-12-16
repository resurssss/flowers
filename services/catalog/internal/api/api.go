// Package api registers the HTTP routes of Catalog (board, section 7 "API").
//
// Public port (through the gateway /api/catalog/...): the shop window without a
// token, the assortment for the admin, the stock for the florist, photos.
// Internal port (no JWT, not proxied by Nginx): reservations for Order.
package api

import (
	"log/slog"
	"net/http"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/httpx"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"

	"bloomy.local/services/catalog/internal/app"
)

type handler struct {
	svc *app.Service
	log *slog.Logger
	hub *sse.Hub
}

// Register adds the routes.
func Register(s *server.Server, svc *app.Service, v *auth.Verifier, hub *sse.Hub, log *slog.Logger) {
	h := handler{svc: svc, log: log, hub: hub}
	admin := v.Require(domain.RoleAdmin)
	florist := v.Require(domain.RoleFlorist)

	m := s.Public
	m.HandleFunc("GET /catalog/stream", h.stream)
	m.HandleFunc("GET /catalog/items", h.list)
	m.HandleFunc("GET /catalog/items/{id}", h.get)
	m.Handle("GET /catalog/admin/items", admin(http.HandlerFunc(h.adminList)))
	m.Handle("POST /catalog/items", admin(http.HandlerFunc(h.create)))
	m.Handle("PUT /catalog/items/{id}", admin(http.HandlerFunc(h.update)))
	m.Handle("DELETE /catalog/items/{id}", admin(http.HandlerFunc(h.deactivate)))
	m.Handle("POST /catalog/items/{id}/restore", admin(http.HandlerFunc(h.restore)))
	m.Handle("POST /catalog/photo-upload", admin(http.HandlerFunc(h.newPhotoUpload)))
	m.Handle("POST /catalog/items/{id}/photo-upload", admin(http.HandlerFunc(h.photoUpload)))
	m.Handle("POST /catalog/items/{id}/photo-uploaded", admin(http.HandlerFunc(h.photoUploaded)))
	m.Handle("PUT /catalog/items/{id}/stock", florist(http.HandlerFunc(h.setStock)))

	s.Internal.HandleFunc("POST /catalog/reservations", h.reserve)
}

// fail writes an app.Error with its status; anything else is logged and becomes 500.
func (h handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := app.AsError(err); ok {
		status := map[app.Kind]int{
			app.KindInvalid:  http.StatusBadRequest,
			app.KindNotFound: http.StatusNotFound,
			app.KindConflict: http.StatusConflict,
		}[e.Kind]
		httpx.Error(w, status, e.Code, e.Message)
		return
	}
	h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "Что-то пошло не так, попробуйте ещё раз")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := httpx.Decode(w, r, v); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", err.Error())
		return false
	}
	return true
}

// ErrorResponse is the shape of every error: {"error":{"code","message"}}.
type ErrorResponse struct {
	Error struct {
		Code    string `json:"code" example:"not_found"`
		Message string `json:"message" example:"Товар не найден"`
	} `json:"error"`
}

// StreamGroup is the one SSE group of the shop window: every open page of the site is in it.
const StreamGroup = "shop"

// stream godoc
// @Summary      Витрина вживую (SSE)
// @Description  Server-Sent Events, без токена: витрина публичная. Событие "item" приходит, когда товар добавлен, изменён, снят с продажи, возвращён или изменился остаток; в нём item_id и version. После события сайт заново читает GET /catalog/items. События не повторяются: после переподключения тоже прочитайте список.
// @Tags         catalog
// @Produce      text/event-stream
// @Success      200  {string}  string  "stream"
// @Router       /catalog/stream [get]
func (h handler) stream(w http.ResponseWriter, r *http.Request) {
	h.hub.Serve(w, r, StreamGroup)
}
