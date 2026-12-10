// Account: registration with an email code, login, JWT (RS256), JWKS, profile
// and addresses. No events: Account neither publishes nor consumes.
//
// @title          Bloomy Account API
// @version        1.0
// @description    Регистрация с кодом на почту, вход, JWT (RS256), JWKS, профиль и адреса.
// @BasePath       /api
// @securityDefinitions.apikey BearerAuth
// @in             header
// @name           Authorization
// @description    Токен из POST /api/account/login. Формат: Bearer <токен>
package main

import (
	"context"
	"embed"
	"log/slog"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"bloomy.local/pkg/apidocs"
	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/config"
	"bloomy.local/pkg/db"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/logger"
	"bloomy.local/pkg/server"

	"bloomy.local/services/account/internal/api"
	"bloomy.local/services/account/internal/app"
	"bloomy.local/services/account/internal/keys"
	"bloomy.local/services/account/internal/mail"
	"bloomy.local/services/account/internal/store"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed docs/swagger.json
var spec []byte

func main() {
	log := logger.Setup("account")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	privateKey := cfg.String("JWT_PRIVATE_KEY", "")
	issuer := cfg.Required("JWT_ISSUER")
	smtp := mail.SMTP{Addr: cfg.Required("SMTP_ADDR"), From: cfg.Required("SMTP_FROM")}
	staff := []struct{ role, email, password, name string }{
		{domain.RoleFlorist, cfg.String("FLORIST_EMAIL", ""), cfg.String("FLORIST_PASSWORD", ""), "Флорист"},
		{domain.RoleAdmin, cfg.String("ADMIN_EMAIL", ""), cfg.String("ADMIN_PASSWORD", ""), "Администратор"},
	}
	if err := cfg.Err(); err != nil {
		fail(log, "bad configuration", err)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn, 60*time.Second)
	if err != nil {
		fail(log, "database", err)
	}
	if err := db.Migrate(dsn, migrations, "migrations"); err != nil {
		fail(log, "migrations", err)
	}

	key, err := keys.Load(privateKey)
	if err != nil {
		fail(log, "signing key", err)
	}
	if key.Generated {
		log.Warn("JWT_PRIVATE_KEY is not set, using a temporary key: tokens stop working after a restart")
	}

	svc := app.New(store.New(pool), smtp, key, issuer)
	for _, st := range staff {
		if st.email == "" {
			log.Warn("staff account is not configured", "role", st.role)
			continue
		}
		if err := svc.EnsureStaff(ctx, st.role, st.email, st.password, st.name); err != nil {
			fail(log, "staff account", err)
		}
	}
	// Account checks its own tokens with its own key, without calling its JWKS.
	verifier := auth.NewVerifierFromKeyfunc(issuer, func(*jwt.Token) (any, error) {
		return &key.Private.PublicKey, nil
	})

	s := server.New(log, server.Options{Service: "account"})
	s.AddReadyCheck("postgres", pool.Ping)
	apidocs.Register(s.Public, "/account", spec)
	api.Register(s, svc, verifier, key, log)

	s.OnShutdown("db", func(context.Context) error { pool.Close(); return nil })
	if err := s.Run(ctx); err != nil {
		os.Exit(1)
	}
}

func fail(log *slog.Logger, what string, err error) {
	log.Error("cannot start", "step", what, "error", err)
	os.Exit(1)
}
