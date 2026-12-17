// Package apptest has in-memory doubles of the Account store and mailer for
// tests of internal/app and internal/api: no database or SMTP needed.
package apptest

import (
	"context"
	"regexp"
	"sort"
	"sync"
	"time"

	"bloomy.local/pkg/domain"

	"bloomy.local/services/account/internal/app"
)

// Store keeps users, codes and addresses in maps. It mirrors the rules of the
// SQL store: unique email and phone, one unused code per user and purpose.
type Store struct {
	mu        sync.Mutex
	users     map[string]app.User
	codes     map[string]*code
	addresses map[string]map[string]app.Address // user id -> address id -> address
}

type code struct {
	app.Code
	attempts int
	used     bool
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{users: map[string]app.User{}, codes: map[string]*code{}, addresses: map[string]map[string]app.Address{}}
}

var _ app.Store = (*Store)(nil)

func (s *Store) taken(email, phone, except string) bool {
	for id, u := range s.users {
		if id != except && (u.Email == email || (phone != "" && u.Phone == phone)) {
			return true
		}
	}
	return false
}

func (s *Store) CreatePending(_ context.Context, u app.User, c app.Code) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, old := range s.users {
		if old.Status == domain.UserPending && (old.Email == u.Email || old.Phone == u.Phone) {
			delete(s.users, id)
		}
	}
	if s.taken(u.Email, "", "") {
		return app.ErrConflict
	}
	if s.taken("", u.Phone, "") {
		return app.ErrPhoneTaken
	}
	u.CreatedAt = time.Now()
	s.users[u.ID] = u
	s.saveCode(c)
	return nil
}

func (s *Store) UserByEmail(_ context.Context, email string) (app.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return app.User{}, app.ErrNotFound
}

func (s *Store) UserByID(_ context.Context, id string) (app.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return app.User{}, app.ErrNotFound
	}
	return u, nil
}

func (s *Store) UpsertStaff(_ context.Context, u app.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, old := range s.users {
		if old.Email == u.Email {
			old.PasswordHash, old.Role, old.Status = u.PasswordHash, u.Role, u.Status
			s.users[id] = old
			return nil
		}
	}
	s.users[u.ID] = u
	return nil
}

func (s *Store) update(id string, f func(*app.User) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return app.ErrNotFound
	}
	if err := f(&u); err != nil {
		return err
	}
	s.users[id] = u
	return nil
}

func (s *Store) ActivateUser(_ context.Context, id string) error {
	return s.update(id, func(u *app.User) error { u.Status = domain.UserActive; return nil })
}

func (s *Store) UpdatePassword(_ context.Context, id, hash string) error {
	return s.update(id, func(u *app.User) error { u.PasswordHash = hash; return nil })
}

func (s *Store) UpdateEmail(_ context.Context, id, email string) error {
	return s.update(id, func(u *app.User) error {
		if s.taken(email, "", id) {
			return app.ErrConflict
		}
		u.Email = email
		return nil
	})
}

func (s *Store) UpdateProfile(_ context.Context, id, name, phone string) error {
	return s.update(id, func(u *app.User) error {
		if phone != "" && s.taken("", phone, id) {
			return app.ErrConflict
		}
		u.Name, u.Phone = name, phone
		return nil
	})
}

func (s *Store) saveCode(c app.Code) {
	for id, old := range s.codes {
		if old.UserID == c.UserID && old.Purpose == c.Purpose && !old.used {
			delete(s.codes, id)
		}
	}
	s.codes[c.ID] = &code{Code: c}
}

func (s *Store) SaveCode(_ context.Context, c app.Code) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveCode(c)
	return nil
}

func (s *Store) ActiveCode(_ context.Context, userID, purpose string, now time.Time) (app.Code, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.codes {
		if c.UserID == userID && c.Purpose == purpose && !c.used && c.ExpiresAt.After(now) {
			return c.Code, nil
		}
	}
	return app.Code{}, app.ErrNotFound
}

func (s *Store) SpendAttempt(_ context.Context, codeID string, limit int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.codes[codeID]
	if !ok || c.attempts >= limit {
		return false, nil
	}
	c.attempts++
	return true, nil
}

func (s *Store) UseCode(_ context.Context, codeID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.codes[codeID]
	if !ok || c.used {
		return app.ErrNotFound
	}
	c.used = true
	return nil
}

func (s *Store) Addresses(_ context.Context, userID string) ([]app.Address, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []app.Address
	for _, a := range s.addresses[userID] {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

func (s *Store) CreateAddress(_ context.Context, userID string, a app.Address) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.addresses[userID] == nil {
		s.addresses[userID] = map[string]app.Address{}
	}
	s.addresses[userID][a.ID] = a
	return nil
}

func (s *Store) UpdateAddress(_ context.Context, userID string, a app.Address) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.addresses[userID][a.ID]; !ok {
		return app.ErrNotFound
	}
	s.addresses[userID][a.ID] = a
	return nil
}

func (s *Store) DeleteAddress(_ context.Context, userID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.addresses[userID][id]; !ok {
		return app.ErrNotFound
	}
	delete(s.addresses[userID], id)
	return nil
}

// Mailer remembers the last code sent to each address.
type Mailer struct {
	mu    sync.Mutex
	codes map[string]string
}

var codeRe = regexp.MustCompile(`\b\d{6}\b`)

// Send stores the 6-digit code from the body.
func (m *Mailer) Send(_ context.Context, to, _, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.codes == nil {
		m.codes = map[string]string{}
	}
	m.codes[to] = codeRe.FindString(body)
	return nil
}

// Code returns the last code sent to the address.
func (m *Mailer) Code(to string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.codes[to]
}
