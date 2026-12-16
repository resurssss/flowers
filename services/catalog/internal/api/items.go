package api

import (
	"net/http"

	"bloomy.local/pkg/httpx"

	"bloomy.local/services/catalog/internal/app"
)

// StockRequest is the body of PUT /catalog/items/{id}/stock.
type StockRequest struct {
	Stock int `json:"stock" example:"120"`
}

// PhotoUploadedRequest is the body of POST /catalog/items/{id}/photo-uploaded.
type PhotoUploadedRequest struct {
	Key string `json:"key" example:"items/0b0e0000-0000-4000-8000-000000000101/5f1c.../photo.webp"`
}

// PhotoURLResponse is the address of the attached photo.
type PhotoURLResponse struct {
	PhotoURL string `json:"photo_url" example:"/media/bloomy-media/items/.../photo.webp"`
}

// list godoc
// @Summary      Витрина
// @Description  Товары в продаже, без токена. Кешируется в Redis на 5 минут (cache-aside), сбрасывается событием catalog.item_changed.
// @Tags         catalog
// @Produce      json
// @Param        type  query     string  false  "flower, wrapping, ribbon или addon"
// @Success      200   {array}   app.Item
// @Failure      400   {object}  ErrorResponse
// @Router       /catalog/items [get]
func (h handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.Items(r.Context(), r.URL.Query().Get("type"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items)
}

// get godoc
// @Summary   Товар витрины
// @Tags      catalog
// @Produce   json
// @Param     id   path      string  true  "id товара"
// @Success   200  {object}  app.Item
// @Failure   404  {object}  ErrorResponse  "нет или снят с продажи"
// @Router    /catalog/items/{id} [get]
func (h handler) get(w http.ResponseWriter, r *http.Request) {
	it, err := h.svc.Item(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}

// adminList godoc
// @Summary      Все товары для админа
// @Description  Включая снятые с продажи, без кеша.
// @Tags         admin
// @Security     BearerAuth
// @Produce      json
// @Param        type  query     string  false  "flower, wrapping, ribbon или addon"
// @Success      200   {array}   app.Item
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Router       /catalog/admin/items [get]
func (h handler) adminList(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.AdminItems(r.Context(), r.URL.Query().Get("type"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items)
}

// create godoc
// @Summary      Добавить товар
// @Description  Остаток нового товара 0, его ставит флорист. Цена в копейках. Фото по желанию: сначала POST /catalog/photo-upload, загрузить файл, потом передать key в photo_key — товар и фото сохраняются вместе.
// @Tags         admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body      app.ItemInput  true  "Товар"
// @Success      201   {object}  app.Item
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      403   {object}  ErrorResponse
// @Router       /catalog/items [post]
func (h handler) create(w http.ResponseWriter, r *http.Request) {
	var in app.ItemInput
	if !decode(w, r, &in) {
		return
	}
	it, err := h.svc.CreateItem(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, it)
}

// update godoc
// @Summary   Изменить товар
// @Tags      admin
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     id    path      string         true  "id товара"
// @Param     body  body      app.ItemInput  true  "Товар"
// @Success   200   {object}  app.Item
// @Failure   400   {object}  ErrorResponse
// @Failure   404   {object}  ErrorResponse
// @Router    /catalog/items/{id} [put]
func (h handler) update(w http.ResponseWriter, r *http.Request) {
	var in app.ItemInput
	if !decode(w, r, &in) {
		return
	}
	it, err := h.svc.UpdateItem(r.Context(), r.PathValue("id"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}

// deactivate godoc
// @Summary      Снять с продажи
// @Description  Товар пропадает с витрины, но остаётся в базе: старые заказы хранят свой снимок, товар можно вернуть.
// @Tags         admin
// @Security     BearerAuth
// @Param        id   path  string  true  "id товара"
// @Success      204
// @Failure      404  {object}  ErrorResponse
// @Router       /catalog/items/{id} [delete]
func (h handler) deactivate(w http.ResponseWriter, r *http.Request) {
	if _, err := h.svc.SetActive(r.Context(), r.PathValue("id"), false); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// restore godoc
// @Summary   Вернуть в продажу
// @Tags      admin
// @Security  BearerAuth
// @Produce   json
// @Param     id   path      string  true  "id товара"
// @Success   200  {object}  app.Item
// @Failure   404  {object}  ErrorResponse
// @Router    /catalog/items/{id}/restore [post]
func (h handler) restore(w http.ResponseWriter, r *http.Request) {
	it, err := h.svc.SetActive(r.Context(), r.PathValue("id"), true)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}

// newPhotoUpload godoc
// @Summary      Фото нового товара: ссылка для загрузки
// @Description  То же, что photo-upload, но товара ещё нет: админ сначала загружает файл, потом отправляет его key вместе с данными товара в POST /catalog/items (поле photo_key), и товар появляется сразу с фото.
// @Tags         admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body      app.PhotoUploadInput  true  "Тип и размер файла"
// @Success      200   {object}  app.PhotoUpload
// @Failure      400   {object}  ErrorResponse  "только image/webp до 1 МБ"
// @Router       /catalog/photo-upload [post]
func (h handler) newPhotoUpload(w http.ResponseWriter, r *http.Request) {
	var in app.PhotoUploadInput
	if !decode(w, r, &in) {
		return
	}
	up, err := h.svc.StartNewPhotoUpload(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, up)
}

// photoUpload godoc
// @Summary      Фото: ссылка для загрузки
// @Description  Подписанная ссылка PUT в MinIO на 5 минут. Браузер загружает файл по ней сам, потом вызывает photo-uploaded.
// @Tags         admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path      string                true  "id товара"
// @Param        body  body      app.PhotoUploadInput  true  "Тип и размер файла"
// @Success      200   {object}  app.PhotoUpload
// @Failure      400   {object}  ErrorResponse  "только image/webp до 1 МБ"
// @Failure      404   {object}  ErrorResponse
// @Router       /catalog/items/{id}/photo-upload [post]
func (h handler) photoUpload(w http.ResponseWriter, r *http.Request) {
	var in app.PhotoUploadInput
	if !decode(w, r, &in) {
		return
	}
	up, err := h.svc.StartPhotoUpload(r.Context(), r.PathValue("id"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, up)
}

// photoUploaded godoc
// @Summary      Фото: загружено
// @Description  Catalog проверяет файл в MinIO (WebP, до 1 МБ, до 2000×2000) и привязывает к товару. Плохой файл удаляется.
// @Tags         admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path      string                true  "id товара"
// @Param        body  body      PhotoUploadedRequest  true  "Ключ из photo-upload"
// @Success      200   {object}  PhotoURLResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Router       /catalog/items/{id}/photo-uploaded [post]
func (h handler) photoUploaded(w http.ResponseWriter, r *http.Request) {
	var in PhotoUploadedRequest
	if !decode(w, r, &in) {
		return
	}
	it, err := h.svc.PhotoUploaded(r.Context(), r.PathValue("id"), in.Key)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, PhotoURLResponse{PhotoURL: it.PhotoURL})
}

// setStock godoc
// @Summary   Остаток на складе
// @Tags      florist
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     id    path      string        true  "id товара"
// @Param     body  body      StockRequest  true  "Сколько штук в магазине"
// @Success   200   {object}  app.Item
// @Failure   400   {object}  ErrorResponse
// @Failure   403   {object}  ErrorResponse  "только флорист"
// @Failure   404   {object}  ErrorResponse
// @Failure   409   {object}  ErrorResponse  "меньше, чем в резерве под заказы"
// @Router    /catalog/items/{id}/stock [put]
func (h handler) setStock(w http.ResponseWriter, r *http.Request) {
	var in StockRequest
	if !decode(w, r, &in) {
		return
	}
	it, err := h.svc.SetStock(r.Context(), r.PathValue("id"), in.Stock)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}
