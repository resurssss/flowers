// Integration tests against real PostgreSQL and RabbitMQ from docker compose.
// They are skipped unless BLOOMY_TEST_PG and BLOOMY_TEST_AMQP are set:
//
//	docker compose up -d postgres rabbitmq
//	make test-integration
//
// make test-integration points them at their own database (catalog_it) and
// RabbitMQ vhost (bloomy_it): the tests create and drop tables, purge queues and
// close connections, and must not touch the running stand.
package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"bloomy.local/pkg/db"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/outbox"
	"bloomy.local/pkg/rabbitmq"
)

// quiet hides the logs; set BLOOMY_TEST_VERBOSE=1 to see them.
func quiet() *slog.Logger {
	if os.Getenv("BLOOMY_TEST_VERBOSE") != "" {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func env(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Skipf("%s is not set", key)
	}
	return v
}

func pgPool(t *testing.T) (*pgxpool.Pool, string) {
	dsn := env(t, "BLOOMY_TEST_PG")
	pool, err := db.Connect(context.Background(), dsn, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, dsn
}

func TestMigrateAndSchemas(t *testing.T) {
	pool, dsn := pgPool(t)
	ctx := context.Background()
	t.Cleanup(func() {
		pool.Exec(ctx, `DROP TABLE IF EXISTS it_items, schema_migrations`)
	})
	pool.Exec(ctx, `DROP TABLE IF EXISTS it_items, schema_migrations`)

	fsys := fstest.MapFS{
		"migrations/0001_items.up.sql":   {Data: []byte(`CREATE TABLE it_items (id bigserial PRIMARY KEY, name text NOT NULL)`)},
		"migrations/0001_items.down.sql": {Data: []byte(`DROP TABLE it_items`)},
	}
	for i := 0; i < 2; i++ { // the second run applies nothing and must not fail
		if err := db.Migrate(dsn, fsys, "migrations"); err != nil {
			t.Fatalf("migrate run %d: %v", i+1, err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO it_items (name) VALUES ('rose')`); err != nil {
		t.Fatal(err)
	}
	if err := outbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := inbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// calling again is fine
	if err := outbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
}

func newMQ(t *testing.T) *rabbitmq.Manager {
	m := rabbitmq.NewManager(env(t, "BLOOMY_TEST_AMQP"), quiet())
	return m
}

func purge(t *testing.T, queues ...string) {
	conn, err := amqp.Dial(env(t, "BLOOMY_TEST_AMQP"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, _ := conn.Channel()
	defer ch.Close()
	for _, q := range queues {
		if _, err := ch.QueuePurge(q, false); err != nil {
			// the queue does not exist yet on a fresh broker; the manager creates it
			ch, _ = conn.Channel()
		}
	}
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for: %s", what)
}

// outbox -> RabbitMQ -> consumer -> inbox, and a duplicate is dropped by the inbox.
func TestOutboxToConsumerWithInboxDedup(t *testing.T) {
	pool, _ := pgPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := outbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := inbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	pool.Exec(ctx, `DELETE FROM outbox_events`)
	pool.Exec(ctx, `DELETE FROM inbox_events`)

	mq := newMQ(t)
	mq.Start(ctx) // declares the topology
	if err := mq.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
	mq.Shutdown(ctx)
	purge(t, rabbitmq.QueuePayment)

	var handled atomic.Int32
	mq = newMQ(t)
	if err := mq.Consume(rabbitmq.QueuePayment, func(ctx context.Context, e events.Envelope) error {
		var p events.OrderCancelledPayload
		if err := e.Decode(&p); err != nil {
			return err
		}
		_, err := inbox.Handle(ctx, pool, e, func(ctx context.Context, tx pgx.Tx) error {
			handled.Add(1)
			return nil
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mq.Start(ctx)
	defer mq.Shutdown(context.Background())
	if err := mq.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}

	// The event is written in the same transaction as the "data change".
	env, _ := events.NewEnvelope(ctx, events.OrderCancelled, events.OrderCancelledPayload{OrderID: "o-1", UserID: "u-1", CancelledFrom: "paid", Restock: true})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := outbox.Add(ctx, tx, env); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	w := outbox.NewWorker(pool, mq, quiet())
	waitFor(t, "outbox publishes the event", 10*time.Second, func() bool {
		n, err := w.PublishBatch(ctx)
		return err == nil && n >= 1
	})
	waitFor(t, "consumer handles it", 10*time.Second, func() bool { return handled.Load() == 1 })

	var unpublished int
	pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE published_at IS NULL`).Scan(&unpublished)
	if unpublished != 0 {
		t.Fatalf("%d events left unpublished", unpublished)
	}

	// RabbitMQ delivers the same event again: the handler must not run a second time.
	for i := 0; i < 2; i++ {
		if err := mq.Publish(ctx, events.OrderCancelled, env); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(1500 * time.Millisecond)
	if handled.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", handled.Load())
	}
}

// A failing handler: 3 deliveries in total (first + x-delivery-limit 2), then the DLQ.
func TestFailingHandlerGoesToDLQAfterThreeDeliveries(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	mq := newMQ(t)
	mq.Start(ctx)
	if err := mq.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
	mq.Shutdown(ctx)
	purge(t, rabbitmq.QueueCatalog, rabbitmq.DeadQueue)

	var calls atomic.Int32
	mq = newMQ(t)
	mq.Consume(rabbitmq.QueueCatalog, func(ctx context.Context, e events.Envelope) error {
		calls.Add(1)
		return context.DeadlineExceeded
	})
	mq.Start(ctx)
	defer mq.Shutdown(context.Background())
	if err := mq.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
	env, _ := events.NewEnvelope(ctx, events.OrderCancelled, events.OrderCancelledPayload{OrderID: "o-dlq"})
	if err := mq.Publish(ctx, events.OrderCancelled, env); err != nil {
		t.Fatal(err)
	}

	conn, err := amqp.Dial(os.Getenv("BLOOMY_TEST_AMQP"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, _ := conn.Channel()
	var dead amqp.Delivery
	waitFor(t, "message in bloomy.dlq", 20*time.Second, func() bool {
		d, ok, err := ch.Get(rabbitmq.DeadQueue, true)
		if err == nil && ok {
			dead = d
		}
		return err == nil && ok
	})
	time.Sleep(2500 * time.Millisecond) // it must not be delivered again
	if calls.Load() != 3 {
		t.Fatalf("handler called %d times, want exactly 3", calls.Load())
	}
	var got events.Envelope
	if err := json.Unmarshal(dead.Body, &got); err != nil || got.EventID != env.EventID {
		t.Fatalf("dead message is not ours: %v %+v", err, got)
	}
	if _, ok := dead.Headers["x-death"]; !ok {
		t.Error("no x-death header: the name of the original queue is lost")
	}
}

// Temporary queues: each "replica" gets every event.
func TestTemporaryQueuesGetEveryEvent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var a, b atomic.Int32
	m1, m2 := newMQ(t), newMQ(t)
	m1.ConsumeTemporary([]string{events.OrderStatusChanged}, func(ctx context.Context, e events.Envelope) error { a.Add(1); return nil })
	m2.ConsumeTemporary([]string{events.OrderStatusChanged}, func(ctx context.Context, e events.Envelope) error { b.Add(1); return nil })
	m1.Start(ctx)
	m2.Start(ctx)
	defer m1.Shutdown(context.Background())
	defer m2.Shutdown(context.Background())
	for _, m := range []*rabbitmq.Manager{m1, m2} {
		if err := m.WaitConnected(ctx); err != nil {
			t.Fatal(err)
		}
	}
	env, _ := events.NewEnvelope(ctx, events.OrderStatusChanged, events.OrderStatusChangedPayload{OrderID: "o", UserID: "u", Status: "paid", Version: 2})
	if err := m1.Publish(ctx, events.OrderStatusChanged, env); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both replicas get the event", 10*time.Second, func() bool { return a.Load() == 1 && b.Load() == 1 })
}

// The broker closes our connection: the manager reconnects, declares everything again and keeps consuming.
func TestReconnectAfterConnectionIsClosedByBroker(t *testing.T) {
	api := os.Getenv("BLOOMY_TEST_RABBIT_API") // e.g. http://bloomy:bloomy@localhost:15672
	if api == "" {
		t.Skip("BLOOMY_TEST_RABBIT_API is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var got atomic.Int32
	mq := newMQ(t)
	mq.ConsumeTemporary([]string{events.PaymentRefunded}, func(ctx context.Context, e events.Envelope) error { got.Add(1); return nil })
	mq.Start(ctx)
	defer mq.Shutdown(context.Background())
	if err := mq.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}

	closeAllConnections(t, api)

	// Events published while the temporary queue is not recreated yet are lost for
	// SSE by design (the browser re-reads the list); keep publishing until one arrives.
	env, _ := events.NewEnvelope(ctx, events.PaymentRefunded, events.PaymentResultPayload{OrderID: "o", Amount: 100})
	waitFor(t, "an event reaches the consumer after the reconnect", 40*time.Second, func() bool {
		_ = mq.Publish(ctx, events.PaymentRefunded, env)
		time.Sleep(200 * time.Millisecond)
		return got.Load() >= 1
	})
}

func closeAllConnections(t *testing.T, api string) {
	t.Helper()
	req, _ := http.NewRequest("GET", api+"/api/connections", nil)
	user, pass, _ := strings.Cut(strings.TrimPrefix(strings.SplitN(api, "@", 2)[0], "http://"), ":")
	base := "http://" + strings.SplitN(api, "@", 2)[1]
	// only the connections of the test vhost: the running services keep theirs
	vhost := "%2F"
	if u, err := url.Parse(os.Getenv("BLOOMY_TEST_AMQP")); err == nil && strings.Trim(u.Path, "/") != "" {
		vhost = url.PathEscape(strings.Trim(u.Path, "/"))
	}
	req, _ = http.NewRequest("GET", base+"/api/vhosts/"+vhost+"/connections", nil)
	req.SetBasicAuth(user, pass)
	var conns []struct {
		Name string `json:"name"`
	}
	// the management API lists connections with a delay of a few seconds
	for i := 0; i < 20 && len(conns) == 0; i++ {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		json.NewDecoder(resp.Body).Decode(&conns)
		resp.Body.Close()
		if len(conns) == 0 {
			time.Sleep(time.Second)
		}
	}
	if len(conns) == 0 {
		t.Fatal("no connections to close")
	}
	for _, c := range conns {
		del, _ := http.NewRequest("DELETE", base+"/api/connections/"+strings.ReplaceAll(c.Name, " ", "%20"), nil)
		del.SetBasicAuth(user, pass)
		r, err := http.DefaultClient.Do(del)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}
}
