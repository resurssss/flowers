package api

import (
	"net/http"

	"bloomy.local/pkg/httpx"

	"bloomy.local/services/account/internal/app"
)

// ConfirmRegisterRequest is the body of POST /account/register/confirm.
type ConfirmRegisterRequest struct {
	Email string `json:"email" example:"anna@example.com"`
	Code  string `json:"code" example:"123456"`
}

// TokenResponse carries the access token (RS256, 1 hour).
type TokenResponse struct {
	Token string `json:"token"`
}

// LoginRequest is the body of POST /account/login.
type LoginRequest struct {
	Email    string `json:"email" example:"anna@example.com"`
	Password string `json:"password" example:"rose2026"`
}

// LoginResponse carries the token and the role, so the site knows which pages to show.
type LoginResponse struct {
	Token string `json:"token"`
	Role  string `json:"role" example:"buyer"`
}

// ForgotPasswordRequest is the body of POST /account/password/forgot.
type ForgotPasswordRequest struct {
	Email string `json:"email" example:"anna@example.com"`
}

// ResetPasswordRequest is the body of POST /account/password/reset.
type ResetPasswordRequest struct {
	Email       string `json:"email" example:"anna@example.com"`
	Code        string `json:"code" example:"123456"`
	NewPassword string `json:"new_password" example:"tulip2027"`
}

// register godoc
// @Summary      Регистрация покупателя
// @Description  Создаёт неподтверждённый аккаунт и отправляет 6-значный код на почту (живёт 10 минут, 5 попыток). Повторная регистрация с той же почтой до подтверждения заменяет прошлую попытку.
// @Tags         account
// @Accept       json
// @Param        body  body  app.RegisterInput  true  "Имя, телефон, почта, пароль"
// @Success      202
// @Failure      400  {object}  ErrorResponse
// @Failure      409  {object}  ErrorResponse  "почта или телефон уже заняты"
// @Failure      429  {object}  ErrorResponse  "код уже отправлен меньше минуты назад (code_too_soon)"
// @Router       /account/register [post]
func (h handler) register(w http.ResponseWriter, r *http.Request) {
	var in app.RegisterInput
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.Register(r.Context(), in); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// confirmRegister godoc
// @Summary      Подтверждение регистрации кодом
// @Tags         account
// @Accept       json
// @Produce      json
// @Param        body  body      ConfirmRegisterRequest  true  "Почта и код из письма"
// @Success      200   {object}  TokenResponse
// @Failure      400   {object}  ErrorResponse  "неверный или просроченный код"
// @Router       /account/register/confirm [post]
func (h handler) confirmRegister(w http.ResponseWriter, r *http.Request) {
	var in ConfirmRegisterRequest
	if !decode(w, r, &in) {
		return
	}
	token, err := h.svc.ConfirmRegister(r.Context(), in.Email, in.Code)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, TokenResponse{Token: token})
}

// login godoc
// @Summary      Вход
// @Description  Покупатель, флорист или админ. Токен передавайте в заголовке Authorization: Bearer <token>.
// @Tags         account
// @Accept       json
// @Produce      json
// @Param        body  body      LoginRequest  true  "Почта и пароль"
// @Success      200   {object}  LoginResponse
// @Failure      401   {object}  ErrorResponse
// @Router       /account/login [post]
func (h handler) login(w http.ResponseWriter, r *http.Request) {
	var in LoginRequest
	if !decode(w, r, &in) {
		return
	}
	token, role, err := h.svc.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, LoginResponse{Token: token, Role: role})
}

// forgotPassword godoc
// @Summary      Забыли пароль: код на почту
// @Description  Отвечает 202 всегда, даже если такой почты нет: так нельзя узнать, кто зарегистрирован.
// @Tags         account
// @Accept       json
// @Param        body  body  ForgotPasswordRequest  true  "Почта"
// @Success      202
// @Failure      400  {object}  ErrorResponse
// @Router       /account/password/forgot [post]
func (h handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in ForgotPasswordRequest
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), in.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// resetPassword godoc
// @Summary      Забыли пароль: новый пароль по коду
// @Tags         account
// @Accept       json
// @Param        body  body  ResetPasswordRequest  true  "Почта, код, новый пароль"
// @Success      200
// @Failure      400  {object}  ErrorResponse
// @Router       /account/password/reset [post]
func (h handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in ResetPasswordRequest
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.ResetPassword(r.Context(), in.Email, in.Code, in.NewPassword); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
