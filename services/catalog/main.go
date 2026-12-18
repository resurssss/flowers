// Catalog: showcase, admin of items, photos in MinIO, stock, reservations for orders, Redis cache.
//
// @title          Bloomy Catalog API
// @version        1.0
// @description    Витрина, админка товаров, фото в MinIO, остатки, резервы под заказ, кеш Redis.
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
	"bloomy.local/pkg/events"
	"bloomy.local/pkg/inbox"
	"bloomy.local/pkg/logger"
	"bloomy.local/pkg/outbox"
	"bloomy.local/pkg/rabbitmq"
	"bloomy.local/pkg/server"
	"bloomy.local/pkg/sse"

	"bloomy.local/services/catalog/internal/api"
	"bloomy.local/services/catalog/internal/app"
	"bloomy.local/services/catalog/internal/cache"
	"bloomy.local/services/catalog/internal/consumer"
	"bloomy.local/services/catalog/internal/photos"
	"bloomy.local/services/catalog/internal/store"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed docs/swagger.json
var spec []byte

func main() {
	log := logger.Setup("catalog")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	issuer := cfg.Required("JWT_ISSUER")
	jwksURL := cfg.Required("JWKS_URL") // Account, internal port 8081
	rabbitURL := cfg.Required("RABBITMQ_URL")
	redisAddr := cfg.Required("REDIS_ADDR")
	minioEndpoint := cfg.Required("MINIO_ENDPOINT")
	minioAccess := cfg.Required("MINIO_ACCESS_KEY")
	minioSecret := cfg.Required("MINIO_SECRET_KEY")
	minioBucket := cfg.Required("MINIO_BUCKET")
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

	media, err := photos.New(minioEndpoint, minioAccess, minioSecret, minioBucket)
	if err != nil {
		fail(log, "minio", err)
	}
	// Redis is not a readiness check: without it the shop window reads the database.
	rdb := cache.New(redisAddr)
	svc := app.New(store.New(pool), rdb, media, log)

	s := server.New(log, server.Options{Service: "catalog"})
	s.AddReadyCheck("postgres", pool.Ping) // not RabbitMQ: the service keeps working while the broker is down
	apidocs.Register(s.Public, "/catalog", spec)
	hub := sse.NewHub()
	s.OnDrain("sse", func(context.Context) error { hub.Close(); return nil })
	api.Register(s, svc, verifier, hub, log)

	mq := rabbitmq.NewManager(rabbitURL, log)
	if err := mq.Consume(rabbitmq.QueueCatalog, consumer.Handler(log, svc)); err != nil {
		fail(log, "rabbitmq consumer", err)
	}
	// Every replica needs every change for its own open streams.
	mq.ConsumeTemporary([]string{events.CatalogItemChanged}, consumer.ChangesToSSE(log, svc, hub, api.StreamGroup))
	mq.Start(ctx)
	worker := outbox.NewWorker(pool, mq, log)
	worker.Register(s.Registry, "catalog")
	worker.Start(ctx)
	expiryCtx, stopExpiry := context.WithCancel(ctx)
	go svc.RunExpiry(expiryCtx, 30*time.Second)

	// Stop order = registration order: outbox, broker, database.
	s.OnShutdown("reservation expiry", func(context.Context) error { stopExpiry(); return nil })
	s.OnShutdown("outbox", worker.Shutdown)
	s.OnShutdown("rabbitmq", mq.Shutdown)
	s.OnShutdown("redis", func(context.Context) error { return rdb.Close() })
	s.OnShutdown("db", func(context.Context) error { pool.Close(); return nil })
	if err := s.Run(ctx); err != nil {
		os.Exit(1)
	}
}

func fail(log *slog.Logger, what string, err error) {
	log.Error("cannot start", "step", what, "error", err)
	os.Exit(1)
}
