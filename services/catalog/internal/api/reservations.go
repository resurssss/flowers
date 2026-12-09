package api

import (
	"errors"
	"net/http"

	"bloomy.local/pkg/httpx"

	"bloomy.local/services/catalog/internal/app"
)

// ShortageResponse is the 409 of POST /catalog/reservations: what is missing.
type ShortageResponse struct {
	Error struct {
		Code    string `json:"code" example:"out_of_stock"`
		Message string `json:"message" example:"Не хватает товаров на складе"`
	} `json:"error"`
	Items []app.Shortage `json:"items"`
}

// reserve godoc
// @Summary      Резерв под заказ (внутренний порт 8081, вызывает Order)
// @Description  Держит товары 15 минут, всё или ничего. Цены и названия на момент резерва. Повтор с тем же order_id возвращает тот же резерв. Списание и снятие только событиями order.paid и order.cancelled.
// @Tags         internal
// @Accept       json
// @Produce      json
// @Param        body  body      app.ReserveInput  true  "Заказ и позиции"
// @Success      201   {object}  app.Reservation
// @Failure      400   {object}  ErrorResponse
// @Failure      409   {object}  ShortageResponse  "не хватает или снят с продажи"
// @Router       /catalog/reservations [post]
func (h handler) reserve(w http.ResponseWriter, r *http.Request) {
	var in app.ReserveInput
	if !decode(w, r, &in) {
		return
	}
	res, err := h.svc.Reserve(r.Context(), in)
	var short *app.ShortageError
	if errors.As(err, &short) {
		var out ShortageResponse
		out.Error.Code = "out_of_stock"
		out.Error.Message = "Не хватает товаров на складе"
		out.Items = short.Items
		httpx.WriteJSON(w, http.StatusConflict, out)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}
