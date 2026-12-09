# Сервисы

Здесь живут Account, Catalog, Order, Payment. Доставка не отдельный сервис, она внутри Order. Каждый это отдельный
Go-модуль в `services/<имя>/`. Заготовки всех четырёх уже есть: они собираются, поднимаются в compose, отдают
`/health`, `/ready`, `/metrics` и Swagger. Ниже как они устроены и как добавить новый, если понадобится.

| Сервис | Кто пишет | Префикс маршрутов | Swagger через шлюз |
|---|---|---|---|
| account | Виктория | `/account` | http://localhost:8080/api/account/docs/ |
| catalog | Виктория | `/catalog` | http://localhost:8080/api/catalog/docs/ |
| order | Люба | `/orders` | http://localhost:8080/api/orders/docs/ |
| payment | Люба | `/payment` | http://localhost:8080/api/payment/docs/ |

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

Все сервисы устроены одинаково, чтобы в любом было сразу понятно, где что:

```
services/catalog/
  main.go              только сборка: настройки, подключения, маршруты, запуск; общее описание API для Swagger
  compose.yaml         контейнер сервиса
  migrations/          0001_init.up.sql, 0001_init.down.sql ... (сейчас заглушка SELECT 1, замените своими таблицами)
  docs/swagger.json    спецификация, генерирует make docs, руками не правим
  internal/
    api/               HTTP-обработчики с комментариями swag, проверка ролей
    app/               бизнес-логика: лимиты, статусы, сага
    store/             SQL к своей базе
    consumer/          обработчики событий RabbitMQ (у Account нет)
```

Swagger: над обработчиком пишем комментарии, потом `make docs` обновляет `docs/swagger.json`:

```go
// listItems godoc
// @Summary  Витрина: товары в продаже
// @Tags     catalog
// @Param    type query string false "flower, wrapping, ribbon, addon"
// @Success  200 {array} Item
// @Router   /catalog/items [get]
```

Закрытые ручки помечаем `// @Security BearerAuth`: в Swagger UI появится кнопка Authorize для токена.

## 3. Скелет main.go

```go
//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	log := logger.Setup("catalog")
	cfg := config.New()
	dsn := cfg.Required("DATABASE_URL")
	issuer := cfg.Required("JWT_ISSUER")
	jwks := cfg.Required("JWKS_URL") // Account, внутренний порт 8081
	if err := cfg.Err(); err != nil { log.Error("config", "error", err); os.Exit(1) }

	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn, 60*time.Second) // ждёт PostgreSQL
	// ... db.Migrate(dsn, migrations, "migrations"), outbox.EnsureSchema, inbox.EnsureSchema

	verifier, err := auth.NewVerifier(ctx, issuer, jwks, 90*time.Second) // ждёт Account; ключи кешируются, упавший Account не мешает

	s := server.New(log, server.Options{Service: "catalog"})
	s.AddReadyCheck("postgres", pool.Ping)
	s.Public.Handle("GET /catalog/items", http.HandlerFunc(listItems))                    // без токена
	s.Public.Handle("POST /catalog/items", verifier.Require(domain.RoleAdmin)(createItem)) // только admin
	s.Internal.HandleFunc("POST /catalog/reservations", reserve)                           // порт 8081, без JWT

	mq := rabbitmq.NewManager(rabbitmqURL, log)
	mq.Consume(rabbitmq.QueueCatalog, handleEvent) // order.paid, order.cancelled, catalog.item_changed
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

- **Маршруты.** Nginx отрезает только `/api`: `/api/catalog/items` приходит в сервис как `/catalog/items`. Свой префикс (`/account`, `/catalog`, `/orders`, `/payment`) сервис держит в маршрутах сам, и на внутреннем порту тоже.
- **Событие и данные в одной транзакции:** `outbox.Add(ctx, tx, env)` внутри той же транзакции, что меняет данные.
- **Обработчик события** оборачивайте в `inbox.Handle`: дубль не выполнит обработчик второй раз.
- **Логи** только с контекстом: `log.InfoContext(ctx, ...)`, иначе пропадёт `correlation_id`.
- **Вызовы других сервисов:** `httpclient.New(log, httpclient.Options{Name: "catalog"})`; `Response.Attempts` и `ErrCircuitOpen` описаны в комментарии пакета (раздел 2.4 доски).
- **Account** сам подписывает токены (RS256), раздаёт ключи на `account:8081/.well-known/jwks.json`, свой токен проверяет через `auth.NewVerifierFromKeyfunc`, а не через свой же JWKS; `depends_on: account` ему не нужен. Событий у Account нет, очереди тоже.
- **SSE** (только Order): `hub.Serve(w, r, userID)` и `s.OnDrain("sse", ...)`, иначе остановка будет ждать открытые потоки.

## 4. Контейнер

`services/catalog/compose.yaml`:

```yaml
services:
  catalog:
    build:
      context: .
      dockerfile: infrastructure/Dockerfile
      args:
        SERVICE: catalog
    restart: unless-stopped
    environment:
      DATABASE_URL: ${CATALOG_DATABASE_URL}
      JWT_ISSUER: ${JWT_ISSUER}
      JWKS_URL: ${JWKS_URL}
      RABBITMQ_URL: ${RABBITMQ_URL}
      LOG_LEVEL: ${LOG_LEVEL}
    depends_on:
      postgres: { condition: service_healthy }
      rabbitmq: { condition: service_healthy }
      account: { condition: service_healthy }
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://localhost:8081/health"]
      interval: 10s
      timeout: 3s
      retries: 10
```

И одна строка в корневом `docker-compose.yml`:

```yaml
include:
  - path: infrastructure/compose.yaml
    project_directory: .
  - path: services/catalog/compose.yaml
    project_directory: .
```

`project_directory: .` у всех файлов: пути и переменные `${...}` берутся от корня репозитория и из корневого `.env`.
