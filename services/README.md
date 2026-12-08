# Как добавить сервис

Здесь живут Catalog, Order, Payment, Delivery. Каждый это отдельный Go-модуль в `services/<имя>/`.

## 1. Модуль

`services/catalog/go.mod`:

```
module bloomy.local/services/catalog

go 1.26.0

require bloomy.local/pkg v0.0.0

replace bloomy.local/pkg => ../../pkg
```

Строка `replace` обязательна: без неё `go mod tidy` пытается скачать `bloomy.local/pkg` из интернета.
Добавьте модуль в `go.work`:

```
use (
	./pkg
	./services/catalog
)
```

## 2. Папки сервиса

```
services/catalog/
  main.go            настройки, подключения, маршруты, запуск
  migrations/        0001_init.up.sql, 0001_init.down.sql ...
  compose.yaml       контейнер сервиса
  ...                остальное по своему вкусу (internal/...)
```

## 3. Скелет main.go

```go
//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	log := logger.Setup("catalog")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	issuer := cfg.Required("KEYCLOAK_ISSUER")
	jwks := cfg.Required("KEYCLOAK_JWKS_URL")
	if err := cfg.Err(); err != nil { log.Error("config", "error", err); os.Exit(1) }

	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn, 60*time.Second) // ждёт PostgreSQL
	// ... db.Migrate(dsn, migrations, "migrations"), outbox.EnsureSchema, inbox.EnsureSchema

	verifier, err := auth.NewVerifier(ctx, issuer, jwks, 90*time.Second) // ждёт Keycloak

	s := server.New(log, server.Options{Service: "catalog"})
	s.AddReadyCheck("postgres", pool.Ping)
	s.Public.Handle("GET /catalog/items", http.HandlerFunc(listItems))                    // без токена
	s.Public.Handle("POST /catalog/items", verifier.Require(domain.RoleAdmin)(createItem)) // только admin
	s.Internal.HandleFunc("POST /catalog/reservations", reserve)                           // порт 8081, без JWT

	mq := rabbitmq.NewManager(rabbitmqURL, log)
	mq.Consume(rabbitmq.QueueCatalog, handleOrderCancelled)
	mq.Start(ctx)
	worker := outbox.NewWorker(pool, mq, log)
	worker.Start(ctx)

	s.OnShutdown("outbox", worker.Shutdown)      // порядок остановки = порядок регистрации
	s.OnShutdown("rabbitmq", mq.Shutdown)
	s.OnShutdown("db", func(context.Context) error { pool.Close(); return nil })
	if err := s.Run(ctx); err != nil { os.Exit(1) }
}
```

Что важно не забыть:

- **Маршруты.** Nginx отрезает только `/api`: `/api/catalog/items` приходит в сервис как `/catalog/items`. Свой префикс (`/catalog`, `/orders`, `/delivery`, `/payment`) сервис держит в маршрутах сам, и на внутреннем порту тоже.
- **Событие и данные в одной транзакции:** `outbox.Add(ctx, tx, env)` внутри той же транзакции, что меняет данные.
- **Обработчик события** оборачивайте в `inbox.Handle`: дубль не выполнит обработчик второй раз.
- **Логи** только с контекстом: `log.InfoContext(ctx, ...)`, иначе пропадёт `correlation_id`.
- **Вызовы других сервисов:** `httpclient.New(log, httpclient.Options{Name: "catalog"})`; `Response.Attempts` и `ErrCircuitOpen` описаны в комментарии пакета (раздел 2.4 доски).
- **SSE** (только Order): `hub.Serve(w, r, userID)` и `s.OnDrain("sse", ...)`, иначе остановка будет ждать открытые потоки.

## 4. Контейнер

`services/catalog/compose.yaml`:

```yaml
services:
  catalog:
    build:
      context: ../..
      dockerfile: build/Dockerfile
      args:
        SERVICE: catalog
        EXTRA_PACKAGES: libwebp-tools   # только Catalog: утилита cwebp
    restart: unless-stopped
    environment:
      DATABASE_URL: ${CATALOG_DATABASE_URL}
      KEYCLOAK_ISSUER: ${KEYCLOAK_ISSUER}
      KEYCLOAK_JWKS_URL: ${KEYCLOAK_JWKS_URL}
      RABBITMQ_URL: ${RABBITMQ_URL}
      LOG_LEVEL: ${LOG_LEVEL}
    depends_on:
      postgres: { condition: service_healthy }
      rabbitmq: { condition: service_healthy }
      keycloak: { condition: service_healthy }
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://localhost:8081/health"]
      interval: 10s
      timeout: 3s
      retries: 10
```

И одна строка в корневом `docker-compose.yml`:

```yaml
include:
  - path: infra/compose.yaml
    project_directory: .
  - path: services/catalog/compose.yaml
    project_directory: services/catalog
```
