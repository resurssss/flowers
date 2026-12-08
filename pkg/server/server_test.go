package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestHealthReadyMetricsAndCorrelation(t *testing.T) {
	s := New(quiet(), Options{Service: "test"})
	s.Public.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hi")) })
	failing := true
	s.AddReadyCheck("db", func(ctx context.Context) error {
		if failing {
			return context.DeadlineExceeded
		}
		return nil
	})
	pub := httptest.NewServer(s.PublicHandler())
	defer pub.Close()
	in := httptest.NewServer(s.InternalHandler())
	defer in.Close()

	get := func(base, path string) (*http.Response, string) {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}

	if r, _ := get(in.URL, "/health"); r.StatusCode != 200 {
		t.Fatalf("health %d", r.StatusCode)
	}
	if r, _ := get(in.URL, "/ready"); r.StatusCode != 503 {
		t.Fatalf("ready should fail while a check fails: %d", r.StatusCode)
	}
	failing = false
	if r, _ := get(in.URL, "/ready"); r.StatusCode != 200 {
		t.Fatalf("ready %d", r.StatusCode)
	}
	// The ports are separate: health/metrics are not on the public one.
	if r, _ := get(pub.URL, "/health"); r.StatusCode != 404 {
		t.Fatalf("public port must not serve /health: %d", r.StatusCode)
	}
	r, body := get(pub.URL, "/hello")
	if r.StatusCode != 200 || body != "hi" || r.Header.Get("X-Request-ID") == "" {
		t.Fatalf("hello: %d %q %v", r.StatusCode, body, r.Header)
	}
	_, metrics := get(in.URL, "/metrics")
	if !strings.Contains(metrics, `bloomy_http_requests_total{code="200",method="GET",port="public",route="GET /hello",service="test"} 1`) {
		t.Fatalf("metrics lack the request counter:\n%s", metrics)
	}
}

func TestPanicBecomes500(t *testing.T) {
	s := New(quiet(), Options{Service: "test"})
	s.Public.HandleFunc("GET /boom", func(w http.ResponseWriter, r *http.Request) { panic("boom") })
	pub := httptest.NewServer(s.PublicHandler())
	defer pub.Close()
	resp, err := http.Get(pub.URL + "/boom")
	if err != nil || resp.StatusCode != 500 {
		t.Fatalf("err=%v resp=%v", err, resp)
	}
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestRunShutsDownInOrder(t *testing.T) {
	s := New(quiet(), Options{Service: "test", PublicAddr: freeAddr(t), InternalAddr: freeAddr(t), ShutdownTimeout: 3 * time.Second})
	var order []string
	s.OnDrain("sse", func(ctx context.Context) error { order = append(order, "drain"); return nil })
	s.OnShutdown("consumers", func(ctx context.Context) error { order = append(order, "consumers"); return nil })
	s.OnShutdown("db", func(ctx context.Context) error { order = append(order, "db"); return nil })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if len(order) != 3 || order[0] != "drain" || order[1] != "consumers" || order[2] != "db" {
		t.Fatalf("order = %v", order)
	}
}
