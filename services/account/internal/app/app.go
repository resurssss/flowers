// Package app is the business logic of Account: registration with an email
// code, login, JWT, password and email changes, profile and addresses
// (board, sections 3, 6 and 7). Handlers in internal/api call it; it uses a
// Store for the database and a Mailer for the codes.
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"bloomy.local/pkg/domain"

	"bloomy.local/services/account/internal/keys"
)

const (
	codeTTL     = 10 * time.Minute
	codeTries   = 5           // attempts per code, then a new code is needed
	codeResend  = time.Minute // a new code of the same kind not earlier than this (board, A1)
	tokenTTL    = time.Hour
	bcryptCost  = bcrypt.DefaultCost
	maxAddrText = 300
)

// Service is Account. Create it with New.
type Service struct {
	store  Store
	mail   Mailer
	key    *keys.Key
	issuer string
	now    func() time.Time
	// dummyHash is compared when the email is unknown, so login takes the same
	// time whether the account exists or not.
	dummyHash []byte
}

// New makes the service. issuer is JWT_ISSUER, the same value pkg/auth checks.
func New(store Store, mail Mailer, key *keys.Key, issuer string) *Service {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password-1"), bcryptCost)
	return &Service{store: store, mail: mail, key: key, issuer: issuer, now: time.Now, dummyHash: dummy}
}

// SetClock replaces time.Now; for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// ---- registration and login ----

// RegisterInput is the body of POST /account/register.
type RegisterInput struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Register creates an unconfirmed buyer and emails a code. Registering again
// with the same email before confirming replaces the old attempt.
func (s *Service) Register(ctx context.Context, in RegisterInput) error {
	name, err := normName(in.Name)
	if err != nil {
		return err
	}
	phone, err := normPhone(in.Phone, false)
	if err != nil {
		return err
	}
	email, err := normEmail(in.Email)
	if err != nil {
		return err
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return err
	}
	u := User{
		ID: uuid.NewString(), Name: name, Phone: phone, Email: email, PasswordHash: string(hash),
		Role: domain.RoleBuyer, Status: domain.UserPending,
	}
	// Registering again before confirming replaces the attempt, but not more often than once a minute.
	if old, err := s.store.UserByEmail(ctx, email); err == nil && old.Status == domain.UserPending {
		if err := s.codeThrottle(ctx, old.ID, PurposeRegister); err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	code, c, err := s.newCode(u.ID, PurposeRegister, "")
	if err != nil {
		return err
	}
	if err := s.store.CreatePending(ctx, u, c); err != nil {
		if errors.Is(err, ErrPhoneTaken) {
			return conflict("phone_taken", "Этот телефон уже привязан к другому аккаунту. Войдите в него или укажите другой номер")
		}
		if errors.Is(err, ErrConflict) {
			return conflict("already_registered", "Эта почта уже зарегистрирована. Войдите или восстановите пароль")
		}
		return err
	}
	return s.sendCode(ctx, email, PurposeRegister, code)
}

// ConfirmRegister checks the code, activates the user and returns a token.
func (s *Service) ConfirmRegister(ctx context.Context, email, code string) (string, error) {
	u, err := s.store.UserByEmail(ctx, normEmailLoose(email))
	if err != nil || u.Status != domain.UserPending {
		if err != nil && !errors.Is(err, ErrNotFound) {
			return "", err
		}
		return "", errBadCode
	}
	if _, err := s.checkCode(ctx, u.ID, PurposeRegister, code); err != nil {
		return "", err
	}
	if err := s.store.ActivateUser(ctx, u.ID); err != nil {
		return "", err
	}
	return s.issue(u.ID, u.Role)
}

// Login checks the password of an active user and returns a token and the role.
func (s *Service) Login(ctx context.Context, email, password string) (token, role string, err error) {
	u, err := s.store.UserByEmail(ctx, normEmailLoose(email))
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return "", "", err
		}
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return "", "", errBadCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil || u.Status != domain.UserActive {
		return "", "", errBadCredentials
	}
	token, err = s.issue(u.ID, u.Role)
	return token, u.Role, err
}

// ---- forgotten password ----

// ForgotPassword emails a reset code if an active account has this email.
// It answers the same either way, so nobody can test which emails are registered.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.store.UserByEmail(ctx, normEmailLoose(email))
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != domain.UserActive) {
		return nil
	}
	if err != nil {
		return err
	}
	// Too soon: answer the same 202 and send nothing, so the answer does not
	// show which emails exist, and the mailbox is not flooded.
	if err := s.codeThrottle(ctx, u.ID, PurposeReset); err != nil {
		if e, ok := AsError(err); ok && e.Kind == KindTooMany {
			return nil
		}
		return err
	}
	code, c, err := s.newCode(u.ID, PurposeReset, "")
	if err != nil {
		return err
	}
	if err := s.store.SaveCode(ctx, c); err != nil {
		return err
	}
	return s.sendCode(ctx, u.Email, PurposeReset, code)
}

// ResetPassword sets a new password with a code from ForgotPassword.
func (s *Service) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	if err := checkPassword(newPassword); err != nil {
		return err
	}
	u, err := s.store.UserByEmail(ctx, normEmailLoose(email))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return errBadCode
		}
		return err
	}
	if _, err := s.checkCode(ctx, u.ID, PurposeReset, code); err != nil {
		return err
	}
	return s.setPassword(ctx, u.ID, newPassword)
}

// ---- signed-in user ----

// ChangePassword needs the current password.
func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	u, err := s.user(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPassword)) != nil {
		return invalid("wrong_password", "Неверный текущий пароль")
	}
	if err := checkPassword(newPassword); err != nil {
		return err
	}
	return s.setPassword(ctx, u.ID, newPassword)
}

// ChangeEmail checks the password and sends a code to the new address; the
// email changes only after ConfirmEmail.
func (s *Service) ChangeEmail(ctx context.Context, userID, newEmail, password string) error {
	u, err := s.user(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return invalid("wrong_password", "Неверный пароль")
	}
	email, err := normEmail(newEmail)
	if err != nil {
		return err
	}
	if email == u.Email {
		return invalid("same_email", "Это ваша текущая почта")
	}
	if _, err := s.store.UserByEmail(ctx, email); err == nil {
		return conflict("email_taken", "Эта почта уже занята другим аккаунтом")
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := s.codeThrottle(ctx, u.ID, PurposeEmailChange); err != nil {
		return err
	}
	code, c, err := s.newCode(u.ID, PurposeEmailChange, email)
	if err != nil {
		return err
	}
	if err := s.store.SaveCode(ctx, c); err != nil {
		return err
	}
	return s.sendCode(ctx, email, PurposeEmailChange, code)
}

// ConfirmEmail applies the new email with the code sent to it.
func (s *Service) ConfirmEmail(ctx context.Context, userID, code string) error {
	c, err := s.checkCode(ctx, userID, PurposeEmailChange, code)
	if err != nil {
		return err
	}
	if err := s.store.UpdateEmail(ctx, userID, c.NewEmail); err != nil {
		if errors.Is(err, ErrConflict) {
			return conflict("email_taken", "Эта почта уже занята другим аккаунтом")
		}
		return err
	}
	return nil
}

// Profile is the answer of GET /account/me.
type Profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Me returns the profile of the signed-in user.
func (s *Service) Me(ctx context.Context, userID string) (Profile, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	return Profile{ID: u.ID, Name: u.Name, Phone: u.Phone, Email: u.Email, Role: u.Role}, nil
}

// UpdateMe changes the name and phone. Buyers must keep a phone; staff may have none.
func (s *Service) UpdateMe(ctx context.Context, userID, name, phone string) (Profile, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	if name, err = normName(name); err != nil {
		return Profile{}, err
	}
	if phone, err = normPhone(phone, u.Role != domain.RoleBuyer); err != nil {
		return Profile{}, err
	}
	if err := s.store.UpdateProfile(ctx, userID, name, phone); err != nil {
		if errors.Is(err, ErrConflict) {
			return Profile{}, conflict("phone_taken", "Этот телефон уже используется другим аккаунтом")
		}
		return Profile{}, err
	}
	return Profile{ID: u.ID, Name: name, Phone: phone, Email: u.Email, Role: u.Role}, nil
}

// ---- staff ----

// EnsureStaff creates or updates a florist or admin from env at start. There
// is no public sign-up for these roles.
func (s *Service) EnsureStaff(ctx context.Context, role, email, password, name string) error {
	email, err := normEmail(email)
	if err != nil {
		return fmt.Errorf("%s email: %w", role, err)
	}
	if password == "" {
		return fmt.Errorf("%s password is empty", role)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	return s.store.UpsertStaff(ctx, User{
		ID: uuid.NewString(), Name: name, Email: email, PasswordHash: string(hash),
		Role: role, Status: domain.UserActive,
	})
}

// ---- helpers ----

func (s *Service) user(ctx context.Context, id string) (User, error) {
	u, err := s.store.UserByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return User{}, errNoUser
	}
	return u, err
}

func (s *Service) setPassword(ctx context.Context, userID, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return err
	}
	return s.store.UpdatePassword(ctx, userID, string(hash))
}

// issue signs a JWT the way pkg/auth checks it: RS256, kid, iss, sub, role, exp.
func (s *Service) issue(userID, role string) (string, error) {
	now := s.now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":  s.issuer,
		"sub":  userID,
		"role": role,
		"iat":  now.Unix(),
		"exp":  now.Add(tokenTTL).Unix(),
	})
	tok.Header["kid"] = s.key.ID
	return tok.SignedString(s.key.Private)
}

// newCode makes a random 6-digit code and the row that stores its hash.
func (s *Service) newCode(userID, purpose, newEmail string) (string, Code, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", Code{}, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return code, Code{
		ID: uuid.NewString(), UserID: userID, Purpose: purpose, Hash: hashCode(code),
		NewEmail: newEmail, CreatedAt: s.now(), ExpiresAt: s.now().Add(codeTTL),
	}, nil
}

// codeThrottle refuses a new code while the last unused one is younger than
// codeResend (A1). Only an unused unexpired code counts: a used one means the
// user finished that step.
func (s *Service) codeThrottle(ctx context.Context, userID, purpose string) error {
	last, err := s.store.ActiveCode(ctx, userID, purpose, s.now())
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.now().Sub(last.CreatedAt) < codeResend {
		return errCodeTooSoon
	}
	return nil
}

// checkCode spends one attempt and accepts the code if it matches. A used,
// expired or exhausted code is refused the same way as a wrong one.
func (s *Service) checkCode(ctx context.Context, userID, purpose, code string) (Code, error) {
	c, err := s.store.ActiveCode(ctx, userID, purpose, s.now())
	if errors.Is(err, ErrNotFound) {
		return Code{}, errBadCode
	}
	if err != nil {
		return Code{}, err
	}
	ok, err := s.store.SpendAttempt(ctx, c.ID, codeTries)
	if err != nil {
		return Code{}, err
	}
	if !ok || subtle.ConstantTimeCompare([]byte(hashCode(code)), []byte(c.Hash)) != 1 {
		return Code{}, errBadCode
	}
	if err := s.store.UseCode(ctx, c.ID, s.now()); err != nil {
		return Code{}, err
	}
	return c, nil
}

func (s *Service) sendCode(ctx context.Context, to, purpose, code string) error {
	subjects := map[string]string{
		PurposeRegister:    "Код подтверждения регистрации",
		PurposeReset:       "Код для смены пароля",
		PurposeEmailChange: "Код для смены почты",
	}
	body := fmt.Sprintf("Ваш код: %s\n\nОн действует 10 минут. Если вы не запрашивали код, просто не обращайте внимания на это письмо.\n\nBloomy", code)
	if err := s.mail.Send(ctx, to, "Bloomy: "+subjects[purpose], body); err != nil {
		return fmt.Errorf("send code: %w", err)
	}
	return nil
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// normEmailLoose lowercases an email for a lookup without validating it: a
// malformed email simply finds nobody.
func normEmailLoose(s string) string {
	e, err := normEmail(s)
	if err != nil {
		return s
	}
	return e
}
