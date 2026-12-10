package app

import "errors"

// Kind says which HTTP status an error becomes.
type Kind int

const (
	KindInvalid  Kind = iota + 1 // 400
	KindNotFound                 // 404
	KindConflict                 // 409
)

// Error is an expected failure: bad input, a missing item. Anything else the
// service returns is an internal error (500).
type Error struct {
	Kind    Kind
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func invalid(code, msg string) error { return &Error{KindInvalid, code, msg} }

var errNoItem = &Error{KindNotFound, "not_found", "Товар не найден"}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
