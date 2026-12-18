// Package server is the HTTP skeleton of every service.
//
// A service listens on two ports (section 4.10 of the board):
//   - Public, :8080: the external API; Nginx proxies only this port. Use the auth
//     package to protect routes.
//   - Internal, :8081: calls between services, no JWT. Also /health, /ready and
//     /metrics; Nginx does not expose them.
//
// Both ports get the correlation id, panic recovery, an access log and metrics.
// Run blocks until SIGINT/SIGTERM and then stops everything in order (graceful
// shutdown): not ready, drain hooks (close SSE), HTTP, shutdown hooks (consumers,
// outbox worker, database, RabbitMQ).
package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"bloomy.local/pkg/correlation"
	"bloomy.local/pkg/httpx"
)

// Options of a service server. Empty fields get defaults.
type Options struct {
	Service         string
	PublicAddr      string        // default :8080
	InternalAddr    string        // default :8081
	ShutdownTimeout time.Duration // default 15s
}

type check struct {
	name string
	fn   func(ctx context.Context) error
}

type hook struct {
	name string
	fn   func(ctx context.Context) error
}

// Server holds both muxes; register routes on Public and Internal before Run.
type Server struct {
	Public   *http.ServeMux
	Internal *http.ServeMux
	// Registry is the Prometheus registry served on /metrics; register business
	// metrics (orders, revenue, ...) on it.
	Registry *prometheus.Registry

	opt          Options
	log          *slog.Logger
	checks       []check
	drain        []hook
	shutdown     []hook
	shuttingDown atomic.Bool

	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// New creates the server and registers /health, /ready and /metrics on Internal.

// latencyBuckets go from 0.1 ms to 10 s, six per tenfold (the E6 series 1, 1.5, 2.2,
// 3.2, 4.6, 6.8): every bucket is equally wide on a log scale, so the Grafana panel
// "Распределение времени ответа" draws the shape of the distribution, and requests
// of 0.5–3 ms do not all fall into one bucket as with the default 5 ms first bucket.
var latencyBuckets = func() []float64 {
	steps := []float64{1, 1.5, 2.2, 3.2, 4.6, 6.8}
	var b []float64
	for scale := 0.0001; scale < 10; scale *= 10 {
		for _, s := range steps {
			b = append(b, math.Round(s*scale*1e7)/1e7)
		}
	}
	return append(b, 10)
}()

func New(log *slog.Logger, opt Options) *Server {
	if opt.PublicAddr == "" {
		opt.PublicAddr = ":8080"
	}
	if opt.InternalAddr == "" {
		opt.InternalAddr = ":8081"
	}
	if opt.ShutdownTimeout == 0 {
		opt.ShutdownTimeout = 15 * time.Second
	}
	s := &Server{
		Public:   http.NewServeMux(),
		Internal: http.NewServeMux(),
		Registry: prometheus.NewRegistry(),
		opt:      opt,
		log:      log,
	}
	s.Registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	labels := prometheus.Labels{"service": opt.Service}
	s.requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bloomy_http_requests_total", Help: "HTTP requests by route and status code.", ConstLabels: labels,
	}, []string{"port", "method", "route", "code"})
	s.duration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "bloomy_http_request_duration_seconds", Help: "HTTP request duration.", ConstLabels: labels,
		Buckets: latencyBuckets,
	}, []string{"port", "method", "route"})
	s.Registry.MustRegister(s.requests, s.duration)

	s.Internal.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.Internal.HandleFunc("GET /ready", s.handleReady)
	s.Internal.Handle("GET /metrics", promhttp.HandlerFor(s.Registry, promhttp.HandlerOpts{}))
	return s
}

// AddReadyCheck adds a dependency /ready must verify (for example the database).
// Do not add RabbitMQ: the system has to keep working while the broker is down.
func (s *Server) AddReadyCheck(name string, fn func(ctx context.Context) error) {
	s.checks = append(s.checks, check{name, fn})
}

// OnDrain registers a hook that runs first on shutdown, before HTTP stops.
// Use it for long-lived connections such as the SSE hub: Shutdown would wait for them.
func (s *Server) OnDrain(name string, fn func(ctx context.Context) error) {
	s.drain = append(s.drain, hook{name, fn})
}

// OnShutdown registers a hook that runs after HTTP has stopped, in the order
// registered: stop consumers and the outbox worker, then close RabbitMQ and the database.
func (s *Server) OnShutdown(name string, fn func(ctx context.Context) error) {
	s.shutdown = append(s.shutdown, hook{name, fn})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if s.shuttingDown.Load() {
		httpx.Error(w, http.StatusServiceUnavailable, "shutting_down", "service is shutting down")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	failed := map[string]string{}
	for _, c := range s.checks {
		if err := c.fn(ctx); err != nil {
			failed[c.name] = err.Error()
		}
	}
	if len(failed) > 0 {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not ready", "failed": failed})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// PublicHandler is Public wrapped with the middleware; Run uses it, tests can too.
func (s *Server) PublicHandler() http.Handler { return s.wrap("public", s.Public, true) }

// InternalHandler is Internal wrapped with the middleware. Calls between the
// services are logged (with the correlation id); probes and scrapes are not.
func (s *Server) InternalHandler() http.Handler { return s.wrap("internal", s.Internal, true) }

// probeRoutes are polled by Kubernetes, Docker and Prometheus every few seconds.
var probeRoutes = map[string]bool{"GET /health": true, "GET /ready": true, "GET /metrics": true}

// Run starts both ports and blocks until ctx is cancelled or SIGINT/SIGTERM
// arrives, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// No WriteTimeout: SSE responses live for hours.
	pub := &http.Server{Addr: s.opt.PublicAddr, Handler: s.PublicHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	internal := &http.Server{Addr: s.opt.InternalAddr, Handler: s.InternalHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}

	errCh := make(chan error, 2)
	for name, srv := range map[string]*http.Server{"public": pub, "internal": internal} {
		go func() {
			s.log.Info("listening", "port", name, "addr", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- errors.New(name + " server: " + err.Error())
			}
		}()
	}

	var runErr error
	select {
	case <-ctx.Done():
		s.log.Info("shutdown signal received")
	case runErr = <-errCh:
		s.log.Error("server failed", "error", runErr)
	}

	s.shuttingDown.Store(true)
	sctx, cancel := context.WithTimeout(context.Background(), s.opt.ShutdownTimeout)
	defer cancel()

	s.runHooks(sctx, s.drain)
	if err := pub.Shutdown(sctx); err != nil {
		s.log.Error("public server shutdown", "error", err)
		runErr = errors.Join(runErr, err)
	}
	s.runHooks(sctx, s.shutdown)
	if err := internal.Shutdown(sctx); err != nil {
		s.log.Error("internal server shutdown", "error", err)
		runErr = errors.Join(runErr, err)
	}
	s.log.Info("stopped")
	return runErr
}

func (s *Server) runHooks(ctx context.Context, hooks []hook) {
	for _, h := range hooks {
		if err := h.fn(ctx); err != nil {
			s.log.Error("shutdown hook failed", "hook", h.name, "error", err)
		} else {
			s.log.Info("shutdown hook done", "hook", h.name)
		}
	}
}

// wrap: correlation id -> panic recovery -> access log and metrics -> mux.
func (s *Server) wrap(port string, mux *http.ServeMux, withLog bool) http.Handler {
	observed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		mux.ServeHTTP(rec, r)
		route := r.Pattern // set by the mux while routing
		if route == "" {
			route = "unmatched"
		}
		elapsed := time.Since(start)
		s.requests.WithLabelValues(port, r.Method, route, strconv.Itoa(rec.status)).Inc()
		s.duration.WithLabelValues(port, r.Method, route).Observe(elapsed.Seconds())
		if withLog && !probeRoutes[route] || rec.status >= 500 {
			s.log.InfoContext(r.Context(), "http request",
				"port", port, "method", r.Method, "path", r.URL.Path, "route", route,
				"status", rec.status, "duration_ms", elapsed.Milliseconds())
		}
	})
	return correlation.Middleware(s.recoverer(observed))
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.ErrorContext(r.Context(), "panic in handler", "panic", v, "path", r.URL.Path)
				httpx.Error(w, http.StatusInternalServerError, "internal", "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// statusRecorder remembers the status; Flush and Unwrap keep SSE working.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
