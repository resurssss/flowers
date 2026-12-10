package app

import "errors"

// Kind says which HTTP status an error becomes.
type Kind int

const (
	KindInvalid      Kind = iota + 1 // 400
	KindUnauthorized                 // 401
	KindNotFound                     // 404
	KindConflict                     // 409
	KindTooMany                      // 429
)

// Error is an expected failure the user can fix: bad input, a wrong code, a
// taken email. Anything else returned by the service is an internal error (500).
type Error struct {
	Kind    Kind
	Code    string // short machine-readable reason, e.g. "bad_code"
	Message string // text for the user
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func invalid(code, msg string) error  { return &Error{KindInvalid, code, msg} }
func conflict(code, msg string) error { return &Error{KindConflict, code, msg} }

var errCodeTooSoon = &Error{KindTooMany, "code_too_soon", "Код уже отправлен. Новый можно запросить через минуту"}

var (
	errBadCredentials = &Error{KindUnauthorized, "bad_credentials", "Неверная почта или пароль"}
	errBadCode        = &Error{KindInvalid, "bad_code", "Неверный или просроченный код"}
	errNoAddress      = &Error{KindNotFound, "not_found", "Адрес не найден"}
	errNoUser         = &Error{KindNotFound, "not_found", "Пользователь не найден"}
)

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
