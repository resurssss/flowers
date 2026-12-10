package store_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/dbtest"
	"bloomy.local/pkg/domain"

	"bloomy.local/services/account/internal/app"
	"bloomy.local/services/account/internal/store"
)

// The migrations apply (including 0002), and a code keeps the time it was
// issued: the resend throttle (board, A1) reads it back.
func TestCodeKeepsIssueTime(t *testing.T) {
	pool := dbtest.New(t, os.DirFS("../.."), "migrations")
	st := store.New(pool)
	ctx := context.Background()

	u := app.User{ID: uuid.NewString(), Name: "Анна", Email: "anna@example.com", PasswordHash: "x", Role: domain.RoleBuyer, Status: domain.UserPending}
	issued := time.Now().Add(-30 * time.Second).UTC().Truncate(time.Microsecond)
	c := app.Code{ID: uuid.NewString(), UserID: u.ID, Purpose: app.PurposeRegister, Hash: "h", CreatedAt: issued, ExpiresAt: issued.Add(10 * time.Minute)}
	if err := st.CreatePending(ctx, u, c); err != nil {
		t.Fatal(err)
	}
	got, err := st.ActiveCode(ctx, u.ID, app.PurposeRegister, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !got.CreatedAt.Equal(issued) {
		t.Fatalf("created_at %v, want %v", got.CreatedAt, issued)
	}
	if _, err := st.ActiveCode(ctx, u.ID, app.PurposeReset, time.Now()); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another purpose: %v", err)
	}
}
