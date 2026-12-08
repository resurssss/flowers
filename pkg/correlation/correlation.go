// Package correlation carries the request id (X-Request-ID) through a request,
// its log lines, outgoing HTTP calls and RabbitMQ message headers.
//
// Nginx creates the id ($request_id); services reuse it, or create one when a
// call comes from a background job.
package correlation

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

// Header is the HTTP header that carries the id.
const Header = "X-Request-ID"

// MessageHeader is the RabbitMQ message header that carries the id.
const MessageHeader = "x-correlation-id"

type ctxKey struct{}

// New creates a fresh id.
func New() string { return uuid.NewString() }

// WithID returns a context that carries id.
func WithID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the id or an empty string.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// Ensure returns ctx with an id: the existing one, or a new one.
func Ensure(ctx context.Context) context.Context {
	if FromContext(ctx) != "" {
		return ctx
	}
	return WithID(ctx, New())
}

// Middleware takes the id from the request header (or creates one), puts it into
// the request context and echoes it in the response header.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(Header)
		if id == "" || len(id) > 128 {
			id = New()
		}
		w.Header().Set(Header, id)
		next.ServeHTTP(w, r.WithContext(WithID(r.Context(), id)))
	})
}
