package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/domain"

	"bloomy.local/services/account/internal/app"
	"bloomy.local/services/account/internal/app/apptest"
	"bloomy.local/services/account/internal/keys"
)

const issuer = "bloomy-account"

type env struct {
	svc   *app.Service
	mail  *apptest.Mailer
	v     *auth.Verifier
	clock *time.Time
}

func setup(t *testing.T) env {
	t.Helper()
	key, err := keys.Load("")
	if err != nil {
		t.Fatal(err)
	}
	mail := &apptest.Mailer{}
	svc := app.New(apptest.NewStore(), mail, key, issuer)
	now := time.Now()
	svc.SetClock(func() time.Time { return now })
	v := auth.NewVerifierFromKeyfunc(issuer, func(*jwt.Token) (any, error) { return &key.Private.PublicKey, nil })
	return env{svc: svc, mail: mail, v: v, clock: &now}
}

func kind(err error) app.Kind {
	if e, ok := app.AsError(err); ok {
		return e.Kind
	}
	return 0
}

var anna = app.RegisterInput{Name: "Анна", Phone: "8 (999) 123-45-67", Email: "Anna@Example.com", Password: "rose2026"}

// signUp registers and confirms anna, returning her identity.
func signUp(t *testing.T, e env) auth.Identity {
	t.Helper()
	ctx := context.Background()
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.ConfirmRegister(ctx, "anna@example.com", e.mail.Code("anna@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.v.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRegisterConfirmLogin(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Login(ctx, anna.Email, anna.Password); kind(err) != app.KindUnauthorized {
		t.Fatalf("login before confirmation: %v", err)
	}
	id := func() auth.Identity {
		tok, err := e.svc.ConfirmRegister(ctx, "anna@example.com", e.mail.Code("anna@example.com"))
		if err != nil {
			t.Fatal(err)
		}
		id, err := e.v.Verify(tok)
		if err != nil {
			t.Fatalf("token from Account must pass pkg/auth: %v", err)
		}
		return id
	}()
	if id.Role != domain.RoleBuyer {
		t.Fatalf("role %q", id.Role)
	}
	tok, role, err := e.svc.Login(ctx, " ANNA@example.com ", anna.Password)
	if err != nil || role != domain.RoleBuyer || tok == "" {
		t.Fatalf("login: %v %q", err, role)
	}
	if _, _, err := e.svc.Login(ctx, anna.Email, "wrong-pass1"); kind(err) != app.KindUnauthorized {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := e.svc.Login(ctx, "nobody@example.com", "x"); kind(err) != app.KindUnauthorized {
		t.Fatalf("unknown email: %v", err)
	}
	me, err := e.svc.Me(ctx, id.UserID)
	if err != nil || me.Phone != "+79991234567" || me.Email != "anna@example.com" {
		t.Fatalf("me: %+v %v", me, err)
	}
}

func TestRegisterValidationAndConflicts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	bad := []app.RegisterInput{
		{Name: "", Phone: anna.Phone, Email: anna.Email, Password: anna.Password},
		{Name: "А", Phone: "12345", Email: anna.Email, Password: anna.Password},
		{Name: "А", Phone: anna.Phone, Email: "not-an-email", Password: anna.Password},
		{Name: "А", Phone: anna.Phone, Email: anna.Email, Password: "short1"},
		{Name: "А", Phone: anna.Phone, Email: anna.Email, Password: "noDigitsHere"},
		{Name: "А", Phone: anna.Phone, Email: anna.Email, Password: "with space1"},
	}
	for i, in := range bad {
		if err := e.svc.Register(ctx, in); kind(err) != app.KindInvalid {
			t.Errorf("case %d: want invalid, got %v", i, err)
		}
	}

	// A second unconfirmed attempt replaces the first one.
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	*e.clock = e.clock.Add(time.Minute)
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatalf("re-register before confirmation: %v", err)
	}
	signUpCode := e.mail.Code("anna@example.com")
	if _, err := e.svc.ConfirmRegister(ctx, anna.Email, signUpCode); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Register(ctx, anna); kind(err) != app.KindConflict {
		t.Fatalf("same email after confirmation: %v", err)
	}
	other := anna
	other.Email = "other@example.com"
	if err := e.svc.Register(ctx, other); kind(err) != app.KindConflict {
		t.Fatalf("same phone: %v", err)
	}
}

func TestCodeRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	good := e.mail.Code("anna@example.com")
	wrong := "000000"
	if wrong == good {
		wrong = "000001"
	}
	for i := 0; i < 5; i++ {
		if _, err := e.svc.ConfirmRegister(ctx, anna.Email, wrong); kind(err) != app.KindInvalid {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	if _, err := e.svc.ConfirmRegister(ctx, anna.Email, good); kind(err) != app.KindInvalid {
		t.Fatalf("after 5 wrong attempts the right code must be refused: %v", err)
	}

	// A new code (a minute later); it expires after 10 minutes.
	*e.clock = e.clock.Add(time.Minute)
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	*e.clock = e.clock.Add(11 * time.Minute)
	if _, err := e.svc.ConfirmRegister(ctx, anna.Email, e.mail.Code("anna@example.com")); kind(err) != app.KindInvalid {
		t.Fatalf("expired code: %v", err)
	}
}

func TestForgotAndResetPassword(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	signUp(t, e)
	if err := e.svc.ForgotPassword(ctx, "unknown@example.com"); err != nil {
		t.Fatalf("unknown email must look the same: %v", err)
	}
	if e.mail.Code("unknown@example.com") != "" {
		t.Fatal("no letter for an unknown email")
	}
	if err := e.svc.ForgotPassword(ctx, anna.Email); err != nil {
		t.Fatal(err)
	}
	code := e.mail.Code("anna@example.com")
	if err := e.svc.ResetPassword(ctx, anna.Email, code, "weak"); kind(err) != app.KindInvalid {
		t.Fatalf("weak password: %v", err)
	}
	if err := e.svc.ResetPassword(ctx, anna.Email, code, "tulip2027"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(ctx, anna.Email, code, "tulip2028"); kind(err) != app.KindInvalid {
		t.Fatalf("a code works once: %v", err)
	}
	if _, _, err := e.svc.Login(ctx, anna.Email, "tulip2027"); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
}

func TestChangePasswordAndEmail(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := signUp(t, e)

	if err := e.svc.ChangePassword(ctx, id.UserID, "wrong-pass1", "tulip2027"); kind(err) != app.KindInvalid {
		t.Fatalf("wrong old password: %v", err)
	}
	if err := e.svc.ChangePassword(ctx, id.UserID, anna.Password, "tulip2027"); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.EnsureStaff(ctx, domain.RoleFlorist, "florist@bloomy.local", "florist-pass", "Флорист"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ChangeEmail(ctx, id.UserID, "florist@bloomy.local", "tulip2027"); kind(err) != app.KindConflict {
		t.Fatalf("taken email: %v", err)
	}
	if err := e.svc.ChangeEmail(ctx, id.UserID, "anna.new@example.com", "rose2026"); kind(err) != app.KindInvalid {
		t.Fatalf("old password must not work: %v", err)
	}
	if err := e.svc.ChangeEmail(ctx, id.UserID, "Anna.New@example.com", "tulip2027"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ConfirmEmail(ctx, id.UserID, e.mail.Code("anna.new@example.com")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Login(ctx, "anna.new@example.com", "tulip2027"); err != nil {
		t.Fatalf("login with the new email: %v", err)
	}
}

func TestStaffAndProfile(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if err := e.svc.EnsureStaff(ctx, domain.RoleAdmin, "admin@bloomy.local", "first-pass", "Администратор"); err != nil {
		t.Fatal(err)
	}
	// Restart with a new password from env: the account is updated, not duplicated.
	if err := e.svc.EnsureStaff(ctx, domain.RoleAdmin, "admin@bloomy.local", "second-pass", "Администратор"); err != nil {
		t.Fatal(err)
	}
	_, role, err := e.svc.Login(ctx, "admin@bloomy.local", "second-pass")
	if err != nil || role != domain.RoleAdmin {
		t.Fatalf("admin login: %v %q", err, role)
	}

	id := signUp(t, e)
	if _, err := e.svc.UpdateMe(ctx, id.UserID, "Анна", ""); kind(err) != app.KindInvalid {
		t.Fatalf("a buyer needs a phone: %v", err)
	}
	p, err := e.svc.UpdateMe(ctx, id.UserID, " Анна Петрова ", "+7 999 000-00-00")
	if err != nil || p.Name != "Анна Петрова" || p.Phone != "+79990000000" {
		t.Fatalf("update: %+v %v", p, err)
	}
}

func TestAddressesBelongToTheirOwner(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := signUp(t, e)

	if _, err := e.svc.CreateAddress(ctx, id.UserID, app.AddressInput{Label: "Дом"}); kind(err) != app.KindInvalid {
		t.Fatalf("empty address: %v", err)
	}
	a, err := e.svc.CreateAddress(ctx, id.UserID, app.AddressInput{Label: "Дом", AddressText: "Кронверкский пр., 49"})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := e.svc.Addresses(ctx, id.UserID)
	if len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("list: %+v", list)
	}
	if empty, _ := e.svc.Addresses(ctx, "someone-else"); empty == nil || len(empty) != 0 {
		t.Fatalf("someone else sees %+v", empty)
	}
	if _, err := e.svc.UpdateAddress(ctx, "someone-else", a.ID, app.AddressInput{AddressText: "x"}); kind(err) != app.KindNotFound {
		t.Fatalf("someone else's address must be 404: %v", err)
	}
	if err := e.svc.DeleteAddress(ctx, "someone-else", a.ID); kind(err) != app.KindNotFound {
		t.Fatalf("delete by someone else: %v", err)
	}
	if err := e.svc.DeleteAddress(ctx, id.UserID, "not-a-uuid"); kind(err) != app.KindNotFound {
		t.Fatalf("bad id: %v", err)
	}
	if err := e.svc.DeleteAddress(ctx, id.UserID, a.ID); err != nil {
		t.Fatal(err)
	}
}

// Board A1: a new code of the same kind is not sent more often than once a minute.
func TestCodeResendThrottle(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// registration
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatal(err)
	}
	first := e.mail.Code("anna@example.com")
	err := e.svc.Register(ctx, anna)
	if ae, ok := app.AsError(err); !ok || ae.Kind != app.KindTooMany || ae.Code != "code_too_soon" {
		t.Fatalf("second register within a minute: %v", err)
	}
	if e.mail.Code("anna@example.com") != first {
		t.Fatal("no new letter while throttled")
	}
	*e.clock = e.clock.Add(59 * time.Second)
	if kind(e.svc.Register(ctx, anna)) != app.KindTooMany {
		t.Fatal("59 seconds is still too soon")
	}
	*e.clock = e.clock.Add(time.Second)
	if err := e.svc.Register(ctx, anna); err != nil {
		t.Fatalf("after a minute: %v", err)
	}
	tok, err := e.svc.ConfirmRegister(ctx, anna.Email, e.mail.Code("anna@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.v.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}

	// forgotten password: the answer is the same, the letter is not sent
	if err := e.svc.ForgotPassword(ctx, anna.Email); err != nil {
		t.Fatal(err)
	}
	reset := e.mail.Code("anna@example.com")
	if err := e.svc.ForgotPassword(ctx, anna.Email); err != nil {
		t.Fatalf("throttled forgot must still look like success: %v", err)
	}
	if e.mail.Code("anna@example.com") != reset {
		t.Fatal("no second letter within a minute")
	}
	*e.clock = e.clock.Add(time.Minute)
	if err := e.svc.ForgotPassword(ctx, anna.Email); err != nil {
		t.Fatal(err)
	}

	// email change
	if err := e.svc.ChangeEmail(ctx, id.UserID, "anna.new@example.com", "rose2026"); err != nil {
		t.Fatal(err)
	}
	if kind(e.svc.ChangeEmail(ctx, id.UserID, "anna.new@example.com", "rose2026")) != app.KindTooMany {
		t.Fatal("email change code within a minute must be refused")
	}
	*e.clock = e.clock.Add(time.Minute)
	if err := e.svc.ChangeEmail(ctx, id.UserID, "anna.new@example.com", "rose2026"); err != nil {
		t.Fatal(err)
	}
}

// A taken phone and a taken email answer differently, so the user does not try
// to restore a password on an email that has no account.
func TestRegisterConflictSaysWhichField(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	signUp(t, e)
	code := func(err error) string {
		t.Helper()
		ae, ok := app.AsError(err)
		if !ok || ae.Kind != app.KindConflict {
			t.Fatalf("want conflict, got %v", err)
		}
		return ae.Code
	}
	samePhone := anna
	samePhone.Email = "other@example.com"
	if c := code(e.svc.Register(ctx, samePhone)); c != "phone_taken" {
		t.Fatalf("same phone: code %q", c)
	}
	sameEmail := anna
	sameEmail.Phone = "+7 999 000-00-00"
	if c := code(e.svc.Register(ctx, sameEmail)); c != "already_registered" {
		t.Fatalf("same email: code %q", c)
	}
}
