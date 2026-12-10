package api

import (
	"net/http"

	"bloomy.local/pkg/httpx"

	"bloomy.local/services/account/internal/app"
)

// ChangePasswordRequest is the body of PUT /account/password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" example:"rose2026"`
	NewPassword string `json:"new_password" example:"tulip2027"`
}

// ChangeEmailRequest is the body of POST /account/email/change.
type ChangeEmailRequest struct {
	NewEmail string `json:"new_email" example:"anna.new@example.com"`
	Password string `json:"password" example:"rose2026"`
}

// ConfirmEmailRequest is the body of POST /account/email/confirm.
type ConfirmEmailRequest struct {
	Code string `json:"code" example:"123456"`
}

// UpdateMeRequest is the body of PUT /account/me.
type UpdateMeRequest struct {
	Name  string `json:"name" example:"Анна"`
	Phone string `json:"phone" example:"+79991234567"`
}

// changePassword godoc
// @Summary   Смена пароля
// @Tags      account
// @Security  BearerAuth
// @Accept    json
// @Param     body  body  ChangePasswordRequest  true  "Текущий и новый пароль"
// @Success   204
// @Failure   400  {object}  ErrorResponse
// @Failure   401  {object}  ErrorResponse
// @Router    /account/password [put]
func (h handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in ChangePasswordRequest
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), userID(r), in.OldPassword, in.NewPassword); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeEmail godoc
// @Summary      Смена почты: код на новую почту
// @Description  Почта меняется только после POST /account/email/confirm.
// @Tags         account
// @Security     BearerAuth
// @Accept       json
// @Param        body  body  ChangeEmailRequest  true  "Новая почта и пароль"
// @Success      202
// @Failure      400  {object}  ErrorResponse
// @Failure      401  {object}  ErrorResponse
// @Failure      409  {object}  ErrorResponse  "почта занята"
// @Failure      429  {object}  ErrorResponse  "код уже отправлен меньше минуты назад (code_too_soon)"
// @Router       /account/email/change [post]
func (h handler) changeEmail(w http.ResponseWriter, r *http.Request) {
	var in ChangeEmailRequest
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ChangeEmail(r.Context(), userID(r), in.NewEmail, in.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// confirmEmail godoc
// @Summary   Смена почты: подтверждение кодом
// @Tags      account
// @Security  BearerAuth
// @Accept    json
// @Param     body  body  ConfirmEmailRequest  true  "Код из письма"
// @Success   204
// @Failure   400  {object}  ErrorResponse
// @Failure   401  {object}  ErrorResponse
// @Failure   409  {object}  ErrorResponse
// @Router    /account/email/confirm [post]
func (h handler) confirmEmail(w http.ResponseWriter, r *http.Request) {
	var in ConfirmEmailRequest
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ConfirmEmail(r.Context(), userID(r), in.Code); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// me godoc
// @Summary   Профиль
// @Tags      account
// @Security  BearerAuth
// @Produce   json
// @Success   200  {object}  app.Profile
// @Failure   401  {object}  ErrorResponse
// @Router    /account/me [get]
func (h handler) me(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Me(r.Context(), userID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// updateMe godoc
// @Summary   Изменить имя и телефон
// @Tags      account
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     body  body      UpdateMeRequest  true  "Имя и телефон"
// @Success   200   {object}  app.Profile
// @Failure   400   {object}  ErrorResponse
// @Failure   401   {object}  ErrorResponse
// @Failure   409   {object}  ErrorResponse  "телефон занят"
// @Router    /account/me [put]
func (h handler) updateMe(w http.ResponseWriter, r *http.Request) {
	var in UpdateMeRequest
	if !decode(w, r, &in) {
		return
	}
	p, err := h.svc.UpdateMe(r.Context(), userID(r), in.Name, in.Phone)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// listAddresses godoc
// @Summary   Мои адреса
// @Tags      addresses
// @Security  BearerAuth
// @Produce   json
// @Success   200  {array}   app.Address
// @Failure   401  {object}  ErrorResponse
// @Failure   403  {object}  ErrorResponse  "только покупатель"
// @Router    /account/addresses [get]
func (h handler) listAddresses(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Addresses(r.Context(), userID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

// createAddress godoc
// @Summary   Добавить адрес
// @Tags      addresses
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     body  body      app.AddressInput  true  "Адрес"
// @Success   201   {object}  app.Address
// @Failure   400   {object}  ErrorResponse
// @Failure   401   {object}  ErrorResponse
// @Failure   403   {object}  ErrorResponse
// @Router    /account/addresses [post]
func (h handler) createAddress(w http.ResponseWriter, r *http.Request) {
	var in app.AddressInput
	if !decode(w, r, &in) {
		return
	}
	a, err := h.svc.CreateAddress(r.Context(), userID(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
}

// updateAddress godoc
// @Summary   Изменить адрес
// @Tags      addresses
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     id    path      string            true  "id адреса"
// @Param     body  body      app.AddressInput  true  "Адрес"
// @Success   200   {object}  app.Address
// @Failure   400   {object}  ErrorResponse
// @Failure   404   {object}  ErrorResponse  "нет такого адреса у этого пользователя"
// @Router    /account/addresses/{id} [put]
func (h handler) updateAddress(w http.ResponseWriter, r *http.Request) {
	var in app.AddressInput
	if !decode(w, r, &in) {
		return
	}
	a, err := h.svc.UpdateAddress(r.Context(), userID(r), r.PathValue("id"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a)
}

// deleteAddress godoc
// @Summary   Удалить адрес
// @Tags      addresses
// @Security  BearerAuth
// @Param     id  path  string  true  "id адреса"
// @Success   204
// @Failure   404  {object}  ErrorResponse
// @Router    /account/addresses/{id} [delete]
func (h handler) deleteAddress(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteAddress(r.Context(), userID(r), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
