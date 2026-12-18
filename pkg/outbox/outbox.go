// Package outbox implements the transactional outbox (section 3.1 of the board).
//
// A service writes the event into outbox_events in the same transaction as the
// data change (Add), so the event is not lost when the service crashes or the
// broker is down. The Worker takes unpublished events once a second, publishes
// them with the broker's confirmation and sets published_at.
//
// Several replicas may run a worker: rows are taken with FOR UPDATE SKIP LOCKED,
// so a row goes to one worker, but events of one order may leave out of order.
// Consumers handle that with the order version (section 4.3).
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"bloomy.local/pkg/events"
)

const schema = `
CREATE TABLE IF NOT EXISTS outbox_events (
    id           bigserial PRIMARY KEY,
    event_id     uuid        NOT NULL UNIQUE,
    event_type   text        NOT NULL,
    envelope     jsonb       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX IF NOT EXISTS outbox_events_unpublished_idx ON outbox_events (id) WHERE published_at IS NULL;
`

// EnsureSchema creates the table if it does not exist. Call it at start, after db.Migrate.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

// Execer is satisfied by pgx.Tx and *pgxpool.Pool.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Add stores the event. Pass the transaction that changes the data.
func Add(ctx context.Context, q Execer, env events.Envelope) error {
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO outbox_events (event_id, event_type, envelope) VALUES ($1, $2, $3)`,
		env.EventID, env.EventType, raw)
	return err
}

// Publisher sends an event and returns only after the broker confirmed it.
// rabbitmq.Manager is one.
type Publisher interface {
	Publish(ctx context.Context, routingKey string, env events.Envelope) error
}

// Worker publishes outbox events.
type Worker struct {
	pool     *pgxpool.Pool
	pub      Publisher
	log      *slog.Logger
	Interval time.Duration // default 1s
	Batch    int           // default 50

	cancel    context.CancelFunc
	wg        sync.WaitGroup
	published prometheus.Counter // nil until Register
}

func NewWorker(pool *pgxpool.Pool, pub Publisher, log *slog.Logger) *Worker {
	return &Worker{pool: pool, pub: pub, log: log, Interval: time.Second, Batch: 50}
}

// Start runs the loop in the background.
func (w *Worker) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		t := time.NewTicker(w.Interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := w.PublishBatch(ctx); err != nil {
					w.log.WarnContext(ctx, "outbox publish failed, will retry", "published", n, "error", err)
				}
			}
		}
	}()
}

// Shutdown stops the loop and waits for the batch in progress.
func (w *Worker) Shutdown(ctx context.Context) error {
	if w.cancel != nil {
		w.cancel()
	}
	done := make(chan struct{})
	go func() { w.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// PublishBatch publishes up to Batch events and returns how many went out.
// On the first publish error it stops, keeps the ones already sent and returns the error.
func (w *Worker) PublishBatch(ctx context.Context) (int, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	rows, err := tx.Query(ctx, `
		SELECT id, envelope FROM outbox_events
		WHERE published_at IS NULL
		ORDER BY id
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, w.Batch)
	if err != nil {
		return 0, err
	}
	type row struct {
		id  int64
		env events.Envelope
	}
	var batch []row
	for rows.Next() {
		var r row
		var raw []byte
		if err := rows.Scan(&r.id, &raw); err != nil {
			rows.Close()
			return 0, err
		}
		if err := json.Unmarshal(raw, &r.env); err != nil {
			rows.Close()
			return 0, fmt.Errorf("outbox row %d: %w", r.id, err)
		}
		batch = append(batch, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var published []int64
	var pubErr error
	for _, r := range batch {
		if pubErr = w.pub.Publish(ctx, r.env.EventType, r.env); pubErr != nil {
			break
		}
		published = append(published, r.id)
	}
	if len(published) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = ANY($1)`, published); err != nil {
			return 0, errors.Join(pubErr, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return 0, errors.Join(pubErr, err)
		}
		if w.published != nil {
			w.published.Add(float64(len(published)))
		}
	}
	return len(published), pubErr
}

// Register adds the metrics of the asynchronous part to reg (Grafana row
// "Асинхронная часть"): bloomy_outbox_published_total — events sent to the broker;
// bloomy_outbox_pending — events written but not sent yet; bloomy_outbox_oldest_seconds —
// how long the oldest of them waits, that is the delay of the events. The two gauges are
// read from the table at every scrape, so every replica reports the same numbers.
func (w *Worker) Register(reg prometheus.Registerer, service string) {
	labels := prometheus.Labels{"service": service}
	w.published = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bloomy_outbox_published_total", Help: "Outbox events published to the broker.", ConstLabels: labels,
	})
	pending := func(col string) func() float64 {
		return func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var v float64
			if err := w.pool.QueryRow(ctx, `SELECT `+col+` FROM outbox_events WHERE published_at IS NULL`).Scan(&v); err != nil {
				return 0
			}
			return v
		}
	}
	reg.MustRegister(w.published,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "bloomy_outbox_pending", Help: "Outbox events not published yet.", ConstLabels: labels,
		}, pending("count(*)::float8")),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "bloomy_outbox_oldest_seconds", Help: "Age of the oldest unpublished outbox event, seconds (0 when none).", ConstLabels: labels,
		}, pending("coalesce(extract(epoch from now() - min(created_at)), 0)::float8")),
	)
}
