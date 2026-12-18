// Order: orders, delivery and pickup, promo codes, the checkout saga (orchestrator), statuses, SSE, florist panel.
//
// @title          Bloomy Order API
// @version        1.0
// @description    Заказы, доставка и самовывоз, промокоды, сага оформления, статусы, SSE, панель флориста.
// @BasePath       /api
// @securityDefinitions.apikey BearerAuth
// @in             header
// @name           Authorization
// @description    Токен из POST /api/account/login. Формат: Bearer <токен>
package main

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"bloomy.local/pkg/apidocs"
	"bloomy.local/pkg/auth"
	"bloomy.local/pkg/config"
	"bloomy.local/pkg/db"
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/logger"
	"bloomy.local/pkg/outbox"
	"bloomy.local/pkg/rabbitmq"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"

	"bloomy.local/services/order/internal/api"
	"bloomy.local/services/order/internal/app"
	"bloomy.local/services/order/internal/clients"
	"bloomy.local/services/order/internal/consumer"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed docs/swagger.json
var spec []byte

func main() {
	log := logger.Setup("order")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	issuer := cfg.Required("JWT_ISSUER")
	jwksURL := cfg.Required("JWKS_URL") // Account, internal port 8081
	rabbitURL := cfg.Required("RABBITMQ_URL")
	catalogURL := cfg.Required("CATALOG_URL")
	paymentURL := cfg.Required("PAYMENT_URL")
	tz := cfg.String("STORE_TZ", "Europe/Moscow")
	if err := cfg.Err(); err != nil {
		fail(log, "bad configuration", err)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		fail(log, "bad configuration", fmt.Errorf("STORE_TZ: %w", err))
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

	s := server.New(log, server.Options{Service: "order"})
	s.AddReadyCheck("postgres", pool.Ping) // not RabbitMQ: the service keeps working while the broker is down
	apidocs.Register(s.Public, "/orders", spec)
	hub := sse.NewHub()
	s.OnDrain("sse", func(context.Context) error { hub.Close(); return nil })
	s.Registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "bloomy_sse_connections", Help: "Open SSE streams on this replica.",
	}, func() float64 { return float64(hub.Connections()) }))

	catalog, err := clients.NewCatalog(log, catalogURL, s.Registry)
	if err != nil {
		fail(log, "catalog client", err)
	}
	payment, err := clients.NewPayment(log, paymentURL, s.Registry)
	if err != nil {
		fail(log, "payment client", err)
	}
	svc := app.New(pool, catalog, payment, app.NewMetrics(s.Registry), log, app.Options{Location: loc})
	api.Register(s, verifier, hub, svc, log)

	mq := rabbitmq.NewManager(rabbitURL, log)
	if err := mq.Consume(rabbitmq.QueueOrder, consumer.Handler(log, svc)); err != nil {
		fail(log, "rabbitmq consumer", err)
	}
	mq.ConsumeTemporary([]string{events.OrderStatusChanged}, consumer.StatusToSSE(hub))
	mq.Start(ctx)
	worker := outbox.NewWorker(pool, mq, log)
	worker.Register(s.Registry, "order")
	worker.Start(ctx)
	sagas := app.NewWorker(svc, log)
	sagas.Start(ctx)

	// Stop order = registration order: saga worker, outbox, broker, database.
	s.OnShutdown("saga", sagas.Shutdown)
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
