# Bloomy

Интернет-магазин цветов с доставкой и самовывозом: 4 микросервиса на Go (Account, Catalog, Order, Payment),
Nginx как шлюз, PostgreSQL, Redis, RabbitMQ, MinIO, Mailpit, Prometheus и Grafana. Архитектура и все решения: доска Miro
(разделы 1–8: роли, требования, сценарии, архитектура, сага, статусы заказа, data model, API, события, компромиссы).

Коротко: свой Account выдаёт JWT (RS256) и раздаёт ключи JWKS, остальные сервисы проверяют токен сами. Синхронных вызовов
два (Order → Catalog: резерв, Order → Payment: платёж), всё остальное события через RabbitMQ с outbox и inbox.
Оркестратор саги оформления заказа: Order. Доставка живёт внутри Order, курьеров и уведомлений в системе нет.

Сейчас готов фундамент: общий пакет `pkg`, инфраструктура в Docker Compose, заготовки всех четырёх сервисов (запускаются,
отдают `/health`, `/ready`, `/metrics` и Swagger), сайт в `frontend/`, CI. Бизнес-логики в сервисах ещё нет.
Что поменялось и почему: [docs/decisions.md](docs/decisions.md).

## Запуск

```bash
cp .env.example .env     # или: make env
docker compose up -d     # или: make up
```

Когда `docker compose ps` показывает у всех `healthy`:

| Что | Адрес |
|---|---|
| Сайт через шлюз (Nginx) | http://localhost:8080 |
| Swagger сервисов | http://localhost:8080/api/account/docs/ (так же `catalog`, `orders`, `payment`) |
| Mailpit (письма с кодами) | http://localhost:8025 |
| RabbitMQ (интерфейс) | http://localhost:15672 |
| MinIO (консоль) | http://localhost:9001 |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 |
| PostgreSQL | localhost:5433 (5433, чтобы не конфликтовать с локальным Postgres на 5432) |

Логины и пароли для разработки: `.env.example`. Покупатели регистрируются сами (код приходит в Mailpit),
учётки флориста и админа Account создаёт при старте из переменных `FLORIST_*` и `ADMIN_*`.

Остановить: `docker compose down`. Стереть все данные (базы, очереди, фото): `docker compose down -v`.
Скрипт создания баз применяется только на пустых томах, после его изменения нужен `down -v`.

## Kubernetes (Minikube)

Тот же стек в кластере: `make k8s-start`, `make k8s-deploy`, `make k8s-url` (сайт на http://localhost:8080).
Подробности и принятые решения: [infrastructure/k8s/README.md](infrastructure/k8s/README.md).

## Устройство репозитория

```
pkg/               общий Go-код (модуль bloomy.local/pkg), его используют все сервисы
services/<имя>/    account, catalog, order, payment: каждый свой Go-модуль, миграции, Swagger, compose.yaml
frontend/          сайт: index.html и картинки, Nginx отдаёт папку как есть
infrastructure/    compose, Dockerfile, Nginx, PostgreSQL, RabbitMQ, Prometheus, Grafana
docs/              контракты между сервисами, журнал решений
.github/workflows/ CI: формат, vet, тесты, сборка образов на каждый push
go.work            Go workspace: pkg и все сервисы собираются вместе
```
Что есть в `pkg`:

| Пакет | Зачем |
|---|---|
| `config` | настройки из переменных окружения, ошибки по всем пропущенным сразу |
| `logger`, `correlation` | JSON-логи slog (time, level, service, correlation_id), X-Request-ID сквозь вызовы и сообщения |
| `server` | два порта (8080 внешний, 8081 внутренний), /health, /ready, /metrics, graceful shutdown |
| `auth` | проверка JWT от Account по JWKS (RS256), роль из claim `role` |
| `httpclient` | вызовы между сервисами: таймаут 2 с, 3 попытки, circuit breaker |
| `db` | подключение к PostgreSQL и миграции golang-migrate |
| `outbox`, `inbox` | надёжная публикация событий и идемпотентная обработка |
| `rabbitmq`, `events` | подключение с переподключением, очереди, повторы, DLQ; формат событий |
| `sse` | хаб Server-Sent Events |
| `domain`, `httpx` | роли, статусы заказа, резерва и платежа; JSON-ответы и ошибки |
| `apidocs` | Swagger UI и спецификация сервиса на `/<сервис>/docs/` (через шлюз `/api/<сервис>/docs/`) |

Как собрать сервис из этих частей: [services/README.md](services/README.md).

## Команды

```bash
make test               # модульные тесты pkg и сервисов
make docs               # пересобрать Swagger сервисов из комментариев в обработчиках
make test-integration   # тесты на настоящих PostgreSQL и RabbitMQ (сначала docker compose up -d)
make vet fmt tidy
make k8s-start k8s-deploy k8s-url k8s-status   # Kubernetes в Minikube
make help
```

## Как работаем вдвоём

[CONTRIBUTING.md](CONTRIBUTING.md).
