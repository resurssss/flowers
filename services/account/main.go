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

	"bloomy.local/pkg/apidocs"
	"bloomy.local/pkg/config"
	"bloomy.local/pkg/db"
	"bloomy.local/pkg/logger"
	"bloomy.local/pkg/server"

	"bloomy.local/services/account/internal/api"
	"bloomy.local/services/account/internal/keys"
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

	s := server.New(log, server.Options{Service: "account"})
	s.AddReadyCheck("postgres", pool.Ping)
	apidocs.Register(s.Public, "/account", spec)
	api.Register(s, key)

	s.OnShutdown("db", func(context.Context) error { pool.Close(); return nil })
	if err := s.Run(ctx); err != nil {
		os.Exit(1)
	}
}

func fail(log *slog.Logger, what string, err error) {
	log.Error("cannot start", "step", what, "error", err)
	os.Exit(1)
}
