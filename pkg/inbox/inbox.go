// Package inbox makes event handling idempotent (section 3.2 of the board).
//
// RabbitMQ may deliver an event twice. Handle writes event_id into inbox_events
// in the same transaction as the handler's changes: a second delivery inserts 0
// rows, so the handler is skipped and the message is simply acknowledged.
package inbox

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/events"
)

const schema = `
CREATE TABLE IF NOT EXISTS inbox_events (
    event_id     uuid PRIMARY KEY,
    event_type   text        NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now()
);
`

// EnsureSchema creates the table if it does not exist. Call it at start, after db.Migrate.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

// Handle runs fn in a transaction once per event. duplicate is true when the
// event was already processed (fn did not run). When fn fails nothing is saved,
// the event stays unprocessed and the consumer retries it.
func Handle(ctx context.Context, pool *pgxpool.Pool, env events.Envelope, fn func(ctx context.Context, tx pgx.Tx) error) (duplicate bool, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	tag, err := tx.Exec(ctx,
		`INSERT INTO inbox_events (event_id, event_type) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		env.EventID, env.EventType)
	if err != nil {
		return false, fmt.Errorf("inbox insert: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return true, nil
	}
	if err := fn(ctx, tx); err != nil {
		return false, err
	}
	return false, tx.Commit(ctx)
}
