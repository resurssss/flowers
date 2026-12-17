// sseprobe measures how fast a new order status reaches the buyer over SSE
// (NFR 3 of the board: up to 2 s) and whether any event is lost.
//
// It logs in N seeded buyers (load-NNNN@test.bloomy, see tests/load/k6/seed-users.js),
// opens M streams GET /api/orders/stream spread over them (as the site does: fetch with
// Authorization: Bearer), gives every buyer a paid pickup order and then, as the
// florist, advances one order every -every. For each advance it waits for the event
// with the same order_id and version on every stream of that buyer.
//
// Latency = time the event arrived minus the time the advance request was sent.
// Exit code 1 when p95 is above -p95-max or an event is missing.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	base       = flag.String("base", envOr("BASE_URL", "http://nginx"), "gateway address")
	buyers     = flag.Int("buyers", 20, "buyers that place orders")
	listeners  = flag.Int("listeners", 200, "open SSE streams, spread over the buyers")
	userOffset = flag.Int("user-offset", 301, "number of the first seeded buyer (load-NNNN)")
	password   = flag.String("password", envOr("LOAD_PASSWORD", "Load2026x"), "password of the seeded buyers")
	every      = flag.Duration("every", time.Second, "one advance per this interval; 0: only hold the streams")
	duration   = flag.Duration("duration", 10*time.Minute, "how long to run")
	waitEvent  = flag.Duration("timeout", 10*time.Second, "an event later than this counts as missing")
	p95Max     = flag.Duration("p95-max", 2*time.Second, "threshold for p95 latency")
	out        = flag.String("out", "", "write the JSON summary here")
	itemID     = flag.String("item", "0b0e0000-0000-4000-8000-000000000108", "flower of the probe orders (tulip)")
)

const recipient = "sseprobe" // the k6 florist scenario skips orders with this recipient

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type client struct{ http *http.Client }

func (c client) do(ctx context.Context, method, path, token string, body any, hdr map[string]string, outv any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, *base+path, rd)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if outv != nil && len(data) > 0 {
		_ = json.Unmarshal(data, outv)
	}
	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("%s %s: HTTP %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return resp.StatusCode, nil
}

func (c client) login(ctx context.Context, email, pw string) (string, error) {
	var r struct{ Token string }
	_, err := c.do(ctx, "POST", "/api/account/login", "", map[string]string{"email": email, "password": pw}, nil, &r)
	return r.Token, err
}

type order struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}

// tomorrow in the shop time zone (Europe/Moscow, UTC+3 all year).
func tomorrow() string {
	return time.Now().UTC().Add(3*time.Hour).AddDate(0, 0, 1).Format(time.DateOnly)
}

func (c client) newPaidOrder(ctx context.Context, token string) (order, error) {
	body := map[string]any{
		"flowers":         []map[string]any{{"item_id": *itemID, "qty": 1}},
		"fulfillment":     "pickup",
		"recipient_name":  recipient,
		"recipient_phone": "+79990000000",
		"delivery_date":   tomorrow(),
		"slot":            "16-19",
	}
	var o order
	key := fmt.Sprintf("sseprobe-%d-%d", time.Now().UnixNano(), rand.Int63())
	code, err := c.do(ctx, "POST", "/api/orders", token, body, map[string]string{"Idempotency-Key": key}, &o)
	if err != nil {
		return o, err
	}
	if code == http.StatusAccepted && o.Status == "awaiting_payment" {
		if _, err := c.do(ctx, "POST", "/api/orders/"+o.ID+"/pay/confirm", token, nil, nil, &o); err != nil {
			return o, err
		}
	}
	for i := 0; i < 50 && o.Status != "paid"; i++ { // the payment result may come by event
		time.Sleep(200 * time.Millisecond)
		if _, err := c.do(ctx, "GET", "/api/orders/"+o.ID, token, nil, nil, &o); err != nil {
			return o, err
		}
	}
	if o.Status != "paid" {
		return o, fmt.Errorf("order %s is %s, not paid", o.ID, o.Status)
	}
	return o, nil
}

type key struct {
	order   string
	version int64
}

// waiter collects, for one advance, the arrival time on every stream of the buyer.
type waiter struct {
	sent    time.Time
	need    int
	arrived []time.Duration
	done    chan struct{}
}

type probe struct {
	mu        sync.Mutex
	waiting   map[key]*waiter
	early     map[key][]time.Time // events that arrived before the advance answered
	streams   map[int][]int       // buyer -> stream ids
	drops     atomic.Int64
	connected atomic.Int64
}

func (p *probe) event(stream int, k key, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if w, ok := p.waiting[k]; ok {
		w.arrived = append(w.arrived, at.Sub(w.sent))
		if len(w.arrived) == w.need {
			close(w.done)
			delete(p.waiting, k)
		}
		return
	}
	p.early[k] = append(p.early[k], at)
}

func (p *probe) listen(ctx context.Context, c client, id int, token string) {
	for ctx.Err() == nil {
		req, _ := http.NewRequestWithContext(ctx, "GET", *base+"/api/orders/stream", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "text/event-stream")
		resp, err := c.http.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			if ctx.Err() == nil {
				p.drops.Add(1)
				time.Sleep(time.Second)
			}
			continue
		}
		p.connected.Add(1)
		sc := bufio.NewScanner(resp.Body)
		var ev string
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event:"):
				ev = strings.TrimSpace(line[6:])
			case strings.HasPrefix(line, "data:") && ev == "status":
				var e struct {
					OrderID string `json:"order_id"`
					Version int64  `json:"version"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(line[5:])), &e) == nil {
					p.event(id, key{e.OrderID, e.Version}, time.Now())
				}
			case line == "":
				ev = ""
			}
		}
		resp.Body.Close()
		p.connected.Add(-1)
		if ctx.Err() == nil {
			p.drops.Add(1) // the server closed the stream: the site would reconnect
		}
	}
}

type summary struct {
	Advances        int     `json:"advances"`
	Expected        int     `json:"expected_deliveries"`
	Received        int     `json:"received"`
	Missing         int     `json:"missing"`
	P50ms           float64 `json:"p50_ms"`
	P95ms           float64 `json:"p95_ms"`
	P99ms           float64 `json:"p99_ms"`
	MaxMs           float64 `json:"max_ms"`
	StreamDrops     int64   `json:"stream_drops"`
	Streams         int     `json:"streams"`
	AdvanceErrors   int     `json:"advance_errors"`
	ThresholdP95ms  float64 `json:"threshold_p95_ms"`
	Passed          bool    `json:"passed"`
	DurationSeconds float64 `json:"duration_seconds"`
}

func pct(d []time.Duration, q float64) float64 {
	if len(d) == 0 {
		return 0
	}
	i := int(q*float64(len(d))+0.5) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(d) {
		i = len(d) - 1
	}
	return float64(d[i].Microseconds()) / 1000
}

func main() {
	flag.Parse()
	log.SetFlags(log.Ltime)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := client{http: &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}}

	florist, err := c.login(ctx, envOr("FLORIST_EMAIL", "florist@bloomy.local"), os.Getenv("FLORIST_PASSWORD"))
	if err != nil {
		log.Fatalf("florist login (set FLORIST_EMAIL and FLORIST_PASSWORD): %v", err)
	}
	tokens := make([]string, *buyers)
	for i := range tokens {
		email := fmt.Sprintf("load-%04d@test.bloomy", *userOffset+i)
		if tokens[i], err = c.login(ctx, email, *password); err != nil {
			log.Fatalf("buyer %s (run tests/load/run.sh seed first): %v", email, err)
		}
	}

	p := &probe{waiting: map[key]*waiter{}, early: map[key][]time.Time{}, streams: map[int][]int{}}
	sctx, cancelStreams := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for s := 0; s < *listeners; s++ {
		b := s % *buyers
		p.streams[b] = append(p.streams[b], s)
		wg.Add(1)
		go func(s int, tok string) { defer wg.Done(); p.listen(sctx, c, s, tok) }(s, tokens[b])
	}
	for t := time.Now(); p.connected.Load() < int64(*listeners) && time.Since(t) < 30*time.Second; {
		time.Sleep(100 * time.Millisecond)
	}
	log.Printf("streams open: %d of %d", p.connected.Load(), *listeners)

	orders := make([]order, *buyers)
	if *every > 0 {
		for i := range orders {
			if orders[i], err = c.newPaidOrder(ctx, tokens[i]); err != nil {
				log.Fatalf("buyer %d order: %v", i, err)
			}
		}
		log.Printf("paid orders ready: %d", len(orders))
	}

	start := time.Now()
	var all []time.Duration
	var advances, expected, missing, advErrs int
	deadline := time.After(*duration)
	var tick <-chan time.Time
	if *every > 0 {
		t := time.NewTicker(*every)
		defer t.Stop()
		tick = t.C
	}
	next := 0
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-deadline:
			break loop
		case <-tick:
		}
		b := next % *buyers
		next++
		o := orders[b]
		if o.Status == "picked_up" || o.Status == "cancelled" {
			if orders[b], err = c.newPaidOrder(ctx, tokens[b]); err != nil {
				log.Printf("new order for buyer %d: %v", b, err)
				advErrs++
				continue
			}
			o = orders[b]
		}
		sent := time.Now()
		var res order
		if _, err := c.do(ctx, "POST", "/api/orders/"+o.ID+"/advance", florist, nil, nil, &res); err != nil {
			log.Printf("advance: %v", err)
			advErrs++
			_, _ = c.do(ctx, "GET", "/api/orders/"+o.ID, tokens[b], nil, nil, &orders[b]) // resync
			continue
		}
		orders[b] = res
		advances++
		k := key{res.ID, res.Version}
		w := &waiter{sent: sent, need: len(p.streams[b]), done: make(chan struct{})}
		p.mu.Lock()
		for _, at := range p.early[k] {
			w.arrived = append(w.arrived, at.Sub(sent))
		}
		delete(p.early, k)
		if len(w.arrived) >= w.need {
			close(w.done)
		} else {
			p.waiting[k] = w
		}
		p.mu.Unlock()
		expected += w.need
		select {
		case <-w.done:
		case <-time.After(*waitEvent):
			p.mu.Lock()
			delete(p.waiting, k)
			p.mu.Unlock()
		}
		p.mu.Lock()
		missing += w.need - len(w.arrived)
		all = append(all, w.arrived...)
		p.mu.Unlock()
	}
	cancelStreams()
	wg.Wait()

	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	s := summary{
		Advances: advances, Expected: expected, Received: len(all), Missing: missing,
		P50ms: pct(all, 0.50), P95ms: pct(all, 0.95), P99ms: pct(all, 0.99), MaxMs: pct(all, 1),
		StreamDrops: p.drops.Load(), Streams: *listeners, AdvanceErrors: advErrs,
		ThresholdP95ms: float64(p95Max.Milliseconds()), DurationSeconds: time.Since(start).Seconds(),
	}
	s.Passed = missing == 0 && (advances == 0 || s.P95ms <= s.ThresholdP95ms)
	b, _ := json.MarshalIndent(s, "", "  ")
	fmt.Println(string(b))
	if *out != "" {
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			log.Print(errors.Join(errors.New("write summary"), err))
		}
	}
	if !s.Passed {
		os.Exit(1)
	}
}
