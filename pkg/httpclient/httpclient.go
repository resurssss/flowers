// Package httpclient is the client for calls between services (section 2.4 of
// the board): timeout per call, retries with growing pauses, optional circuit
// breaker, correlation id on every request.
//
// Defaults: 2 s per call, 3 attempts, pauses 200 ms and 400 ms. The whole saga
// has its own deadline: pass a context with it.
//
// What counts as a failure (retried, counted by the breaker) is decided by
// Options.Classify. By default: a transport error, a timeout or a 5xx answer.
// A 4xx answer (409 "not enough flowers") is a normal answer and is returned at
// once. Order uses its own Classify for POST /payments where a "pending" answer
// is also a failure.
package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sony/gobreaker/v2"

	"bloomy.local/pkg/correlation"
)

// ErrCircuitOpen is returned when the breaker does not let a request through
// (open, or half-open with the trial request already taken).
var ErrCircuitOpen = errors.New("circuit breaker is open")

// Response is the answer of the last attempt.
type Response struct {
	Status int
	Body   []byte
	// Attempts is how many requests were really sent. It is 0 when the breaker
	// rejected the call at once, and then nothing can have reached the other
	// service. If it is above 0 the request may have been processed even when
	// the call failed: after a timeout Order calls void, not "payment failed".
	Attempts int
	// Failed is true when the last attempt counted as a failure.
	Failed bool
}

// JSON decodes the body into v.
func (r *Response) JSON(v any) error { return json.Unmarshal(r.Body, v) }

// BreakerOptions: 5 failures in a row open the breaker for 30 s, then one trial request.
type BreakerOptions struct {
	ConsecutiveFailures uint32        // default 5
	OpenFor             time.Duration // default 30s
}

// Options of a Client.
type Options struct {
	Name     string        // target name for logs and metrics, e.g. "payment"
	Timeout  time.Duration // per attempt, default 2s
	Attempts int           // default 3
	Backoff  []time.Duration
	Breaker  *BreakerOptions // nil: no breaker
	// Classify says whether an attempt failed. err is non-nil for transport
	// errors and timeouts. Nil: err != nil or status >= 500.
	Classify func(status int, body []byte, err error) bool
	HTTP     *http.Client
}

// Client sends the calls. Safe for concurrent use.
type Client struct {
	opt      Options
	log      *slog.Logger
	cb       *gobreaker.CircuitBreaker[*Response]
	requests *prometheus.CounterVec
}

// New creates a client.
func New(log *slog.Logger, opt Options) *Client {
	if opt.Timeout == 0 {
		opt.Timeout = 2 * time.Second
	}
	if opt.Attempts == 0 {
		opt.Attempts = 3
	}
	if opt.Backoff == nil {
		opt.Backoff = []time.Duration{200 * time.Millisecond, 400 * time.Millisecond}
	}
	if opt.Classify == nil {
		opt.Classify = func(status int, _ []byte, err error) bool { return err != nil || status >= 500 }
	}
	if opt.HTTP == nil {
		opt.HTTP = newHTTP()
	}
	c := &Client{opt: opt, log: log}
	c.requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bloomy_outgoing_requests_total", Help: "Calls to other services by result (ok, failed, circuit_open).",
		ConstLabels: prometheus.Labels{"target": opt.Name},
	}, []string{"result"})
	if b := opt.Breaker; b != nil {
		n, open := b.ConsecutiveFailures, b.OpenFor
		if n == 0 {
			n = 5
		}
		if open == 0 {
			open = 30 * time.Second
		}
		c.cb = gobreaker.NewCircuitBreaker[*Response](gobreaker.Settings{
			Name:        opt.Name,
			MaxRequests: 1, // one trial request in half-open
			Timeout:     open,
			ReadyToTrip: func(counts gobreaker.Counts) bool { return counts.ConsecutiveFailures >= n },
			OnStateChange: func(name string, from, to gobreaker.State) {
				log.Warn("circuit breaker state changed", "target", name, "from", from.String(), "to", to.String())
			},
		})
	}
	return c
}

// Register exposes the client metrics: calls by result and the breaker state
// (0 closed, 1 half-open, 2 open).
func (c *Client) Register(reg prometheus.Registerer) error {
	if err := reg.Register(c.requests); err != nil {
		return err
	}
	if c.cb == nil {
		return nil
	}
	return reg.Register(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "bloomy_circuit_breaker_state", Help: "0 closed, 1 half-open, 2 open.",
		ConstLabels: prometheus.Labels{"target": c.opt.Name},
	}, func() float64 {
		switch c.cb.State() {
		case gobreaker.StateHalfOpen:
			return 1
		case gobreaker.StateOpen:
			return 2
		}
		return 0
	}))
}

// BreakerOpen reports whether the breaker is open right now (false without a breaker).
func (c *Client) BreakerOpen() bool { return c.cb != nil && c.cb.State() == gobreaker.StateOpen }

// Do sends the request with retries. body is encoded as JSON (nil: no body).
//
// The result is never nil. The error is set when the last attempt got no HTTP
// answer (timeout, network) or the breaker rejected the call (ErrCircuitOpen);
// a failed but received answer (5xx, "pending") comes with Response.Failed and no error.
func (c *Client) Do(ctx context.Context, method, url string, body any) (*Response, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return &Response{}, fmt.Errorf("encode body: %w", err)
		}
	}

	res := &Response{}
	var lastErr error
	for attempt := 0; attempt < c.opt.Attempts; attempt++ {
		if attempt > 0 {
			pause := c.opt.Backoff[min(attempt-1, len(c.opt.Backoff)-1)]
			select {
			case <-ctx.Done():
				return res, ctx.Err()
			case <-time.After(pause):
			}
		}

		sent := false
		call := func() (*Response, error) {
			r, err := c.once(ctx, method, url, payload)
			// a request that never got a connection (name not resolved,
			// connection refused) cannot have been processed by the other side
			sent = err == nil || !notConnected(err)
			if err != nil || r.Failed {
				// Tell the breaker this was a failure; the answer is kept in r.
				return r, errAttemptFailed{err}
			}
			return r, nil
		}
		var (
			r   *Response
			err error
		)
		if c.cb != nil {
			r, err = c.cb.Execute(call)
		} else {
			r, err = call()
		}
		if sent {
			res.Attempts++
		}

		var failed errAttemptFailed
		switch {
		case errors.Is(err, gobreaker.ErrOpenState), errors.Is(err, gobreaker.ErrTooManyRequests):
			c.requests.WithLabelValues("circuit_open").Inc()
			c.log.WarnContext(ctx, "call rejected by circuit breaker", "target", c.opt.Name, "attempts_sent", res.Attempts)
			res.Failed = true
			return res, ErrCircuitOpen
		case errors.As(err, &failed):
			c.requests.WithLabelValues("failed").Inc()
			res.Status, res.Body, res.Failed = r.Status, r.Body, true
			lastErr = failed.cause
			c.log.WarnContext(ctx, "call failed", "target", c.opt.Name, "method", method, "url", url,
				"attempt", attempt+1, "status", r.Status, "error", failed.cause)
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			continue
		case err != nil:
			return res, err
		}
		c.requests.WithLabelValues("ok").Inc()
		res.Status, res.Body, res.Failed = r.Status, r.Body, false
		return res, nil
	}
	return res, lastErr
}

// notConnected reports an error raised before the request was written: the
// name did not resolve or the connection was not established.
func notConnected(err error) bool {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

// errAttemptFailed marks a failed attempt for the breaker and carries the cause.
type errAttemptFailed struct{ cause error }

func (e errAttemptFailed) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return "attempt failed"
}

func (e errAttemptFailed) Unwrap() error { return e.cause }

func (c *Client) once(ctx context.Context, method, url string, payload []byte) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, c.opt.Timeout)
	defer cancel()
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return &Response{Failed: true}, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if id := correlation.FromContext(ctx); id != "" {
		req.Header.Set(correlation.Header, id)
	}
	resp, err := c.opt.HTTP.Do(req)
	if err != nil {
		return &Response{Failed: c.opt.Classify(0, nil, err)}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &Response{Status: resp.StatusCode, Failed: true}, err
	}
	return &Response{Status: resp.StatusCode, Body: data, Failed: c.opt.Classify(resp.StatusCode, data, nil)}, nil
}
