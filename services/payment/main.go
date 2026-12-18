// Payment: SBP payment imitation, void, refund, demo flags.
//
// @title          Bloomy Payment API
// @version        1.0
// @description    Имитация оплаты по СБП, void, refund, флаги демо.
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
	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/config"
	"bloomy.local/pkg/db"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/logger"
	"bloomy.local/pkg/outbox"
	"bloomy.local/pkg/rabbitmq"
	"bloomy.local/pkg/server"

	"bloomy.local/services/payment/internal/api"
	"bloomy.local/services/payment/internal/app"
	"bloomy.local/services/payment/internal/consumer"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed docs/swagger.json
var spec []byte

func main() {
	log := logger.Setup("payment")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	issuer := cfg.Required("JWT_ISSUER")
	jwksURL := cfg.Required("JWKS_URL") // Account, internal port 8081
	rabbitURL := cfg.Required("RABBITMQ_URL")
	// How long a payment hung by payment_slow stays pending before it succeeds
	// on its own. 0 (default): never, Order voids it after its five-minute timeout.
	slowSettle := cfg.Duration("PAYMENT_SLOW_SETTLE", 0)
	// true: a new payment waits for the buyer on the bank page (confirm or
	// refuse). false: it succeeds at once (the old behaviour).
	confirm := cfg.Bool("PAYMENT_CONFIRM", false)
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
	if err := outbox.EnsureSchema(ctx, pool); err != nil {
		fail(log, "outbox table", err)
	}
	if err := inbox.EnsureSchema(ctx, pool); err != nil {
		fail(log, "inbox table", err)
	}

	// Waits for Account; the keys are cached, so a later Account outage does not
	// break tokens that were already issued.
	verifier, err := auth.NewVerifier(ctx, issuer, jwksURL, 90*time.Second)
	if err != nil {
		fail(log, "jwks", err)
	}

	s := server.New(log, server.Options{Service: "payment"})
	s.AddReadyCheck("postgres", pool.Ping) // not RabbitMQ: the service keeps working while the broker is down
	apidocs.Register(s.Public, "/payment", spec)
	svc := app.New(pool, app.NewMetrics(s.Registry), slowSettle)
	svc.RequireConfirmation(confirm)
	api.Register(s, verifier, svc, log)

	mq := rabbitmq.NewManager(rabbitURL, log)
	if err := mq.Consume(rabbitmq.QueuePayment, consumer.Handler(log, svc)); err != nil {
		fail(log, "rabbitmq consumer", err)
	}
	mq.Start(ctx)
	worker := outbox.NewWorker(pool, mq, log)
	worker.Register(s.Registry, "payment")
	worker.Start(ctx)
	settler := app.NewSettler(svc, log)
	settler.Start(ctx)

	// Stop order = registration order: settler, outbox, broker, database.
	s.OnShutdown("settler", settler.Shutdown)
	s.OnShutdown("outbox", worker.Shutdown)
	s.OnShutdown("rabbitmq", mq.Shutdown)
	s.OnShutdown("db", func(context.Context) error { pool.Close(); return nil })
	if err := s.Run(ctx); err != nil {
		os.Exit(1)
	}
}

func fail(log *slog.Logger, what string, err error) {
	log.Error("cannot start", "step", what, "error", err)
	os.Exit(1)
}
