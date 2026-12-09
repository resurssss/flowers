// Package db connects to PostgreSQL and applies migrations at start (sections
// 3.7 and 3.8 of the board).
//
// Each service has its own database and user (created by infrastructure/postgres/init-db.sh)
// and its own migrations in services/<name>/migrations, embedded in the binary:
//
//	//go:embed migrations/*.sql
//	var migrations embed.FS
//	...
//	err := db.Migrate(dsn, migrations, "migrations")
//
// Files are named 0001_init.up.sql / 0001_init.down.sql (golang-migrate).
// The tables outbox_events and inbox_events are not in the service migrations:
// outbox.EnsureSchema and inbox.EnsureSchema create them.
package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a pool and waits until the database answers (up to wait): the
// service may start before PostgreSQL has finished initialising.
func Connect(ctx context.Context, dsn string, wait time.Duration) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	deadline := time.Now().Add(wait)
	for {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			pool.Close()
			return nil, fmt.Errorf("database is not reachable: %w", err)
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Migrate applies all new migrations from dir of fsys. Several replicas may
// start at once: golang-migrate holds an advisory lock, the others wait.
func Migrate(dsn string, fsys fs.FS, dir string) error {
	src, err := iofs.New(fsys, dir)
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, toMigrateDSN(dsn))
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// toMigrateDSN turns postgres://... into pgx5://... which the pgx v5 driver expects.
func toMigrateDSN(dsn string) string {
	for _, prefix := range []string{"postgresql://", "postgres://"} {
		if rest, ok := strings.CutPrefix(dsn, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return dsn
}
