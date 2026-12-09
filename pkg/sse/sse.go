// Package sse is the hub of Server-Sent Events (section 4.3 of the board).
//
// Every Order replica keeps its own hub in memory: the connections of its
// buyers, several per user (several tabs). A RabbitMQ consumer calls Send for
// each order.status_changed event; every replica gets the event and sends it to
// its own connections, so no sticky sessions are needed.
//
// A client that cannot keep up (its buffer is full) is dropped: the browser
// reconnects and re-reads GET /api/orders, so no event has to be replayed.
//
// Two rules for the users of the hub:
//   - The site opens the stream with fetch and Authorization: Bearer <token>,
//     not with EventSource: EventSource cannot send headers, and a token in the
//     URL would end up in the gateway logs (lectures 6 and 7). The token is
//     checked when the stream opens; after it expires the next reconnect gets
//     401 and the site asks to log in again.
//   - The consumer of order.status_changed calls Send directly, not through
//     inbox.Handle: order_db is shared by the replicas, so the inbox would let
//     only one of them see the event.
package sse

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type message struct{ event, data string }

type client struct {
	ch   chan message
	done chan struct{}
	once sync.Once
}

func (c *client) close() { c.once.Do(func() { close(c.done) }) }

// Hub holds the connections of one process.
type Hub struct {
	// PingEvery is the keep-alive comment interval, 20 s by default.
	PingEvery time.Duration

	mu      sync.Mutex
	clients map[string]map[*client]struct{}
	closed  bool
}

func NewHub() *Hub {
	return &Hub{PingEvery: 20 * time.Second, clients: map[string]map[*client]struct{}{}}
}

// Send delivers the event to all connections of the user (on this replica).
func (h *Hub) Send(userID, event string, data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients[userID] {
		select {
		case c.ch <- message{event, string(data)}:
		default:
			c.close() // too slow: drop, the browser reconnects and re-reads the list
		}
	}
}

// Connections is the number of open streams (for metrics and tests).
func (h *Hub) Connections() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.clients {
		n += len(set)
	}
	return n
}

func (h *Hub) add(userID string) (*client, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, false
	}
	c := &client{ch: make(chan message, 32), done: make(chan struct{})}
	if h.clients[userID] == nil {
		h.clients[userID] = map[*client]struct{}{}
	}
	h.clients[userID][c] = struct{}{}
	return c, true
}

func (h *Hub) remove(userID string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients[userID], c)
	if len(h.clients[userID]) == 0 {
		delete(h.clients, userID)
	}
}

// Serve streams events to one connection until the browser leaves, the client
// is dropped or the hub is closed. userID comes from the verified token.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, userID string) {
	rc := http.NewResponseController(w)
	c, ok := h.add(userID)
	if !ok {
		http.Error(w, "shutting down", http.StatusServiceUnavailable)
		return
	}
	defer h.remove(userID, c)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // Nginx: do not buffer the stream
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	ping := time.NewTicker(h.PingEvery)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-c.done:
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case m := <-c.ch:
			if _, err := fmt.Fprint(w, format(m)); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

func format(m message) string {
	var b strings.Builder
	if m.event != "" {
		b.WriteString("event: " + m.event + "\n")
	}
	for _, line := range strings.Split(m.data, "\n") {
		b.WriteString("data: " + line + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// Close ends all streams and refuses new ones. Register it with Server.OnDrain:
// http.Server.Shutdown would wait for the open streams forever.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, set := range h.clients {
		for c := range set {
			c.close()
		}
	}
}
