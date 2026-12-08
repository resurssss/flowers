// Package logger builds the JSON slog logger shared by all services.
//
// Every line has time, level, msg and service. When the context carries a
// correlation id the line also has correlation_id, so always log with the
// context: log.InfoContext(ctx, "...").
package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"bloomy.local/pkg/correlation"
)

type ctxHandler struct{ slog.Handler }

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := correlation.FromContext(ctx); id != "" {
		r.AddAttrs(slog.String("correlation_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return ctxHandler{h.Handler.WithAttrs(attrs)}
}

func (h ctxHandler) WithGroup(name string) slog.Handler {
	return ctxHandler{h.Handler.WithGroup(name)}
}

// New writes JSON lines to w with the service name on every line.
func New(service string, w io.Writer, level slog.Level) *slog.Logger {
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(ctxHandler{base}).With("service", service)
}

// Setup creates the logger on stdout, level from LOG_LEVEL (debug, info, warn,
// error; info by default) and makes it the slog default.
func Setup(service string) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToUpper(os.Getenv("LOG_LEVEL")))); err != nil {
		level = slog.LevelInfo
	}
	log := New(service, os.Stdout, level)
	slog.SetDefault(log)
	return log
}
