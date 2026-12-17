package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// User is a row of users. Phone is empty for staff created from env.
type User struct {
	ID           string
	Name         string
	Phone        string
	Email        string
	PasswordHash string
	Role         string
	Status       string
	CreatedAt    time.Time
}

// Code purposes (email_codes.purpose).
const (
	PurposeRegister    = "register"
	PurposeReset       = "reset"
	PurposeEmailChange = "email_change"
)

// Code is a 6-digit email code; only its hash is stored.
type Code struct {
	ID        string
	UserID    string
	Purpose   string
	Hash      string
	NewEmail  string // only for PurposeEmailChange
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Address is a delivery address of a buyer.
type Address struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	AddressText    string `json:"address_text"`
	RecipientName  string `json:"recipient_name"`
	RecipientPhone string `json:"recipient_phone"`
	Comment        string `json:"comment"`
}

// Store errors. The store returns them, the service turns them into Error.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("unique value is taken")
	// ErrPhoneTaken is the ErrConflict of the phone column: errors.Is matches both.
	ErrPhoneTaken = fmt.Errorf("phone: %w", ErrConflict)
)

// Store is account_db. internal/store implements it with PostgreSQL, apptest in memory.
type Store interface {
	// CreatePending removes unconfirmed users with the same email or phone and
	// inserts u (status pending) with its registration code, in one transaction.
	// ErrConflict: an active user already has this email; ErrPhoneTaken: this phone.
	CreatePending(ctx context.Context, u User, c Code) error
	UserByEmail(ctx context.Context, email string) (User, error)
	UserByID(ctx context.Context, id string) (User, error)
	// UpsertStaff creates or updates a florist or admin by email (active).
	UpsertStaff(ctx context.Context, u User) error
	ActivateUser(ctx context.Context, id string) error
	UpdatePassword(ctx context.Context, id, hash string) error
	UpdateEmail(ctx context.Context, id, email string) error         // ErrConflict
	UpdateProfile(ctx context.Context, id, name, phone string) error // ErrConflict

	// SaveCode replaces unused codes of the same user and purpose with c.
	SaveCode(ctx context.Context, c Code) error
	// ActiveCode is the last unused, unexpired code. ErrNotFound if none.
	ActiveCode(ctx context.Context, userID, purpose string, now time.Time) (Code, error)
	// SpendAttempt adds an attempt and reports false if the limit was already reached.
	SpendAttempt(ctx context.Context, codeID string, limit int) (bool, error)
	UseCode(ctx context.Context, codeID string, now time.Time) error

	Addresses(ctx context.Context, userID string) ([]Address, error)
	CreateAddress(ctx context.Context, userID string, a Address) error
	UpdateAddress(ctx context.Context, userID string, a Address) error // ErrNotFound
	DeleteAddress(ctx context.Context, userID, id string) error        // ErrNotFound
}

// Mailer sends an email with a code.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}
