// Package dbtest gives integration tests of a service a private PostgreSQL
// schema with the service's migrations applied, so tests never touch the data
// of the development database and can run side by side.
//
// Tests are skipped unless BLOOMY_TEST_PG is set to any database the user can
// create schemas in (see `make test-integration`):
//
//	docker compose up -d postgres
//	BLOOMY_TEST_PG='postgres://order:order@localhost:5433/order_db?sslmode=disable' go test ./services/order/...
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/db"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/outbox"
)

// New creates a schema, applies the migrations from dir of fsys, creates the
// outbox and inbox tables and returns a pool that works inside that schema. The
// schema is dropped when the test ends.
func New(t *testing.T, fsys fs.FS, dir string) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("BLOOMY_TEST_PG")
	if base == "" {
		t.Skip("BLOOMY_TEST_PG is not set")
	}
	ctx := context.Background()

	admin, err := db.Connect(ctx, base, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	schema := "t_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	dsn := u.String()

	if err := db.Migrate(dsn, fsys, dir); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := outbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := inbox.EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
