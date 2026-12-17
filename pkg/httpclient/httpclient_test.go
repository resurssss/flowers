package httpclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func fast(o Options) Options {
	o.Backoff = []time.Duration{time.Millisecond, time.Millisecond}
	return o
}

func TestRetriesServerErrorsThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t"}))
	res, err := c.Do(context.Background(), http.MethodPost, srv.URL, map[string]int{"a": 1})
	if err != nil || res.Status != 201 || res.Failed || res.Attempts != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestClientErrorIsAnAnswerNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusConflict)
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t"}))
	res, err := c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil || res.Status != 409 || res.Failed || calls.Load() != 1 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, calls.Load())
	}
}

func TestTimeoutIsRetriedAndReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t", Timeout: 20 * time.Millisecond}))
	res, err := c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if err == nil || !res.Failed || res.Attempts != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// Section 2.4: "pending" is a failure for the breaker, and Do returns the answer.
func TestCustomClassifyTreatsPendingAsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"pending"}`))
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t", Classify: func(status int, body []byte, err error) bool {
		return err != nil || status >= 500 || string(body) == `{"status":"pending"}`
	}}))
	res, err := c.Do(context.Background(), http.MethodPost, srv.URL, nil)
	if err != nil || !res.Failed || res.Attempts != 3 || res.Status != 200 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestBreakerOpensAndRejectsWithoutSending(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(500)
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t", Attempts: 1, Breaker: &BreakerOptions{ConsecutiveFailures: 5, OpenFor: time.Hour}}))
	for i := 0; i < 5; i++ {
		c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	}
	if !c.BreakerOpen() {
		t.Fatal("breaker should be open after 5 failures")
	}
	res, err := c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if !errors.Is(err, ErrCircuitOpen) || res.Attempts != 0 || calls.Load() != 5 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, calls.Load())
	}
}

// Section 2.4: the breaker opens between retries of one call. The first
// attempts were sent, so the caller must call void instead of "payment failed".
func TestBreakerOpensBetweenRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t", Breaker: &BreakerOptions{ConsecutiveFailures: 5, OpenFor: time.Hour}}))
	c.Do(context.Background(), http.MethodGet, srv.URL, nil) // 3 failures
	res, err := c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if !errors.Is(err, ErrCircuitOpen) || res.Attempts != 2 {
		t.Fatalf("want ErrCircuitOpen after 2 sent attempts, got res=%+v err=%v", res, err)
	}
}

func TestBreakerHalfOpenAllowsOneTrialThenCloses(t *testing.T) {
	var healthy atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !healthy.Load() {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()

	c := New(quiet(), fast(Options{Name: "t", Attempts: 1, Breaker: &BreakerOptions{ConsecutiveFailures: 2, OpenFor: 50 * time.Millisecond}}))
	c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if !c.BreakerOpen() {
		t.Fatal("breaker should be open")
	}
	healthy.Store(true)
	time.Sleep(80 * time.Millisecond)
	res, err := c.Do(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil || res.Failed || c.BreakerOpen() {
		t.Fatalf("trial request should close the breaker: res=%+v err=%v", res, err)
	}
}

// A service that is down (connection refused, name not resolved) cannot have
// processed the request: Attempts stays 0, so the caller may answer "unavailable".
func TestUnreachableIsNotSent(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c := New(quiet(), fast(Options{Name: "t"}))
	for _, u := range []string{url, "http://bloomy-no-such-host.invalid/x"} {
		res, err := c.Do(context.Background(), http.MethodPost, u, nil)
		if err == nil || res.Attempts != 0 {
			t.Fatalf("%s: want an error and 0 sent attempts, got res=%+v err=%v", u, res, err)
		}
	}
}

// One copy that never accepts the connection costs dialTimeout, not the attempt:
// the next address is tried.
func TestSpreadDialSkipsDeadCopy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	// 10.255.255.1 is not routed: a dial there hangs like a copy whose network is not ready
	var conns, dead int
	for i := 0; i < 20; i++ {
		start := time.Now()
		conn, err := dialList(context.Background(), "tcp", []string{"10.255.255.1", "127.0.0.1"}, port)
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		conns++
		if time.Since(start) >= dialTimeout {
			dead++
		}
		if time.Since(start) > dialTimeout+time.Second {
			t.Fatalf("dial took %v", time.Since(start))
		}
	}
	if dead == 0 || dead == conns {
		t.Fatalf("addresses are not shuffled: %d of %d dials went to the dead copy first", dead, conns)
	}
}
