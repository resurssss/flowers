package sse

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newServer(h *Hub, user string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.Serve(w, r, user) }))
}

func readUntil(t *testing.T, br *bufio.Reader, want string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	got := make(chan string, 1)
	go func() {
		var sb strings.Builder
		for {
			line, err := br.ReadString('\n')
			sb.WriteString(line)
			if strings.Contains(sb.String(), want) || err != nil {
				got <- sb.String()
				return
			}
		}
	}()
	select {
	case s := <-got:
		if !strings.Contains(s, want) {
			t.Fatalf("stream ended without %q: %q", want, s)
		}
	case <-deadline:
		t.Fatalf("timeout waiting for %q", want)
	}
}

func TestSendReachesAllTabsOfTheUser(t *testing.T) {
	h := NewHub()
	srv := newServer(h, "u1")
	defer srv.Close()

	var readers []*bufio.Reader
	for i := 0; i < 2; i++ { // two tabs
		resp, err := http.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		br := bufio.NewReader(resp.Body)
		readUntil(t, br, ": connected")
		readers = append(readers, br)
	}
	if h.Connections() != 2 {
		t.Fatalf("connections = %d", h.Connections())
	}
	h.Send("u1", "order", []byte(`{"status":"paid"}`))
	h.Send("someone-else", "order", []byte(`{"status":"x"}`))
	for _, br := range readers {
		readUntil(t, br, `data: {"status":"paid"}`)
	}
}

func TestCloseEndsStreams(t *testing.T) {
	h := NewHub()
	srv := newServer(h, "u1")
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	readUntil(t, br, ": connected")

	h.Close()
	done := make(chan struct{})
	go func() { _, _ = br.ReadString('\n'); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream was not closed")
	}
	for i := 0; i < 100 && h.Connections() != 0; i++ { // the server side removes the client a moment later
		time.Sleep(10 * time.Millisecond)
	}
	if h.Connections() != 0 {
		t.Fatalf("connections = %d", h.Connections())
	}
}
