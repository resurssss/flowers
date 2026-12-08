# Bloomy

Сервис доставки цветов: 4 микросервиса на Go (Catalog, Order, Payment, Delivery), Nginx как API Gateway,
Keycloak, PostgreSQL, Redis, RabbitMQ, MinIO. Архитектура и все решения: доска Miro, разделы 6 и 7.

Сейчас готов общий каркас: общий Go-пакет `pkg`, инфраструктура в Docker Compose, Nginx, Keycloak.
Сервисов ещё нет.

## Запуск

```bash
cp .env.example .env     # или: make env
docker compose up -d     # или: make up
```

Первый запуск скачивает образы, Keycloak стартует 30–60 секунд. Когда `docker compose ps` показывает у всех `healthy`:

| Что | Адрес |
|---|---|
| Gateway (Nginx), будущий сайт | http://localhost:8080 |
| Keycloak (вход, админка) | http://localhost:8180 |
| RabbitMQ (интерфейс) | http://localhost:15672 |
| MinIO (консоль) | http://localhost:9001 |
| PostgreSQL | localhost:5433 (5433, чтобы не конфликтовать с локальным Postgres на 5432) |

Логины и пароли для разработки: `.env.example` (инфраструктура) и `infra/keycloak/realm-export.json`
(тестовые пользователи с ролями admin, florist, courier, buyer; покупатели регистрируются сами).

Остановить: `docker compose down`. Стереть все данные (базы, очереди, фото, пользователей Keycloak): `docker compose down -v`.
Скрипт создания баз и realm Keycloak применяются только на пустых томах, после их изменения нужен `down -v`.

## Устройство репозитория

```
pkg/               общий Go-код (модуль bloomy.local/pkg), его используют все сервисы
services/<имя>/    сервисы: каждый свой Go-модуль, свои миграции, свой compose.yaml
infra/             инфраструктура: compose, Nginx, Keycloak, PostgreSQL, RabbitMQ
build/Dockerfile   один Dockerfile на все сервисы
docs/              контракты внутренних вызовов между сервисами
go.work            Go workspace: pkg и все сервисы собираются вместе
```

Что есть в `pkg`:

| Пакет | Зачем |
|---|---|
| `config` | настройки из переменных окружения, ошибки по всем пропущенным сразу |
| `logger`, `correlation` | JSON-логи slog (time, level, service, correlation_id), X-Request-ID сквозь вызовы и сообщения |
| `server` | два порта (8080 внешний, 8081 внутренний), /health, /ready, /metrics, graceful shutdown |
| `auth` | проверка JWT Keycloak, роли из `realm_access.roles` |
| `httpclient` | вызовы между сервисами: таймаут 2 с, 3 попытки, circuit breaker |
| `db` | подключение к PostgreSQL и миграции golang-migrate |
| `outbox`, `inbox` | надёжная публикация событий и идемпотентная обработка |
| `rabbitmq`, `events` | подключение с переподключением, очереди, повторы, DLQ; формат событий |
| `sse` | хаб Server-Sent Events |
| `domain`, `httpx` | названия ролей и статусов; JSON-ответы и ошибки |

Как собрать сервис из этих частей: [services/README.md](services/README.md).

## Команды

```bash
make test               # модульные тесты pkg
make test-integration   # тесты на настоящих PostgreSQL и RabbitMQ (сначала docker compose up -d)
make vet fmt tidy
make help
```

## Как работаем вдвоём

[CONTRIBUTING.md](CONTRIBUTING.md).
