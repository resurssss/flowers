# Bloomy

Интернет-магазин цветов «Собери сам»: покупатель собирает букет в конструкторе, платит по СБП (имитация) и видит
статус заказа вживую. Один магазин, он же склад; доставку магазин делает сам, курьеров в системе нет.

Лабораторные 6 и 7 курса «Микросервисы» (ИТМО): Виктория Тарасова и Любовь Ерофеева. Проектирование (требования,
сценарии, сага, модель данных, API, компромиссы) на доске Miro, решения по ходу реализации: [docs/decisions.md](docs/decisions.md),
контракты между сервисами: [docs/api-contracts.md](docs/api-contracts.md).

![Конструктор букета](docs/screenshots/constructor.jpg)

## Роли

| Роль | Что делает |
|---|---|
| Покупатель (`buyer`) | Регистрируется с кодом на почту, собирает букет (цветы, упаковка, лента, дополнения, доставка или самовывоз), платит, следит за статусом без перезагрузки, отменяет заказ, пока его не передали в доставку |
| Флорист (`florist`) | Видит все заказы, двигает статусы («Собирается» → «Собран» → «Передан в доставку» → «Доставлен» или «Выдан»), ведёт остатки на складе |
| Админ (`admin`) | Наполняет витрину: товары, цены, описания, фото; снимает с продажи и возвращает. В заказы и остатки не вмешивается |

Учётки флориста и админа создаются при старте из `.env` (`FLORIST_*`, `ADMIN_*`), покупатели регистрируются сами.

## Архитектура

```mermaid
flowchart LR
  B[Браузер] -->|HTTP, SSE| N[Nginx: шлюз<br/>роутинг, 429, X-Request-ID]
  N --> A[Account]
  N --> C[Catalog]
  N --> O[Order]
  N --> P[Payment]
  N -->|/media| M[(MinIO)]
  O -->|резерв, sync| C
  O -->|платёж, sync| P
  C -. JWKS .-> A
  O -. JWKS .-> A
  P -. JWKS .-> A
  A --- AD[(account_db)]
  C --- CD[(catalog_db)]
  C --- R[(Redis)]
  O --- OD[(order_db)]
  P --- PD[(payment_db)]
  O <-->|события| Q{{RabbitMQ<br/>bloomy.events}}
  C <--> Q
  P <--> Q
  A -->|коды| MP[Mailpit]
```

| Сервис | Отвечает за |
|---|---|
| [Account](services/account) | регистрация с кодом, вход, JWT RS256 и JWKS, профиль, адреса, смена пароля и почты |
| [Catalog](services/catalog) | товары, цены, фото в MinIO, остатки, резервы под заказ на 15 минут, кеш витрины в Redis |
| [Order](services/order) | заказ со снимком состава и цен, промокоды, слоты, статусы как state machine, оркестратор саги, SSE |
| [Payment](services/payment) | имитация СБП, отмена (void) и возврат (refund) |

Синхронных вызовов два: Order → Catalog (резерв) и Order → Payment (платёж). Остальное события через RabbitMQ
(exchange `bloomy.events`, quorum-очереди, DLQ): `order.paid`, `order.cancelled` (его слушают Catalog и Payment),
`order.status_changed`, `payment.succeeded`, `payment.failed`, `payment.refunded`, `catalog.item_changed`.

Сага оформления в Order: резерв в Catalog → оплата (pivot) → подтверждение резерва событием. До оплаты отказ компенсируется
снятием резерва, после оплаты отмена идёт только вперёд: возврат денег в Payment и цветов на склад в Catalog.

## Запуск

Нужен Docker.

```bash
make up          # = cp .env.example .env (если нет) + docker compose up -d
```

Когда `docker compose ps` показывает у всех `healthy`:

| Что | Адрес |
|---|---|
| Сайт через шлюз | http://localhost:8080 |
| Swagger сервисов | http://localhost:8080/api/account/docs/ (так же `catalog`, `orders`, `payment`) |
| Mailpit (письма с кодами) | http://localhost:8025 |
| Grafana (дашборд Bloomy) | http://localhost:3000 |
| Prometheus | http://localhost:9090 |
| RabbitMQ | http://localhost:15672 |
| MinIO | http://localhost:9001 |

Логины и пароли для разработки в `.env.example`. Остановить: `make down`. Стереть все данные: `make reset`
(нужно и после изменения уже применённой миграции).

Kubernetes (Minikube): `make k8s-start`, `make k8s-deploy`, `make k8s-url`, подробности в
[infrastructure/k8s/README.md](infrastructure/k8s/README.md).

## Сценарий демо

1. **Регистрация.** http://localhost:8080 → «Регистрация», код из Mailpit. Код живёт 10 минут, 5 попыток, повторная отправка раз в минуту.
2. **Заказ.** Собрать букет, выбрать доставку и слот, промокод `LOVE10`, на странице «Оплата по СБП» нажать «Оплатить»: заказ «Принят», на складе
   (вход `florist@bloomy.local`) остаток уменьшился.
3. **Живые статусы.** Во второй вкладке флорист жмёт «следующий статус», у покупателя статус меняется без перезагрузки (SSE).
4. **Не хватает цветов.** Поставить больше, чем есть: 409, сайт показывает, чего не хватило, деньги не списываются.
5. **Отказ оплаты.** На странице «Оплата по СБП» нажать «Отклонить платёж» (или не отвечать 5 минут): заказ отменяется, резерв снят. Админ (`admin@bloomy.local`) может ещё включить флаг «Банк отклоняет платежи» на вкладке «Оплата»: заказ отменяется сразу, ответ 402.
6. **Отмена после оплаты.** «Отменить заказ»: статус «Отменён, деньги возвращены», цветы вернулись на склад.
7. **Админка.** Добавить товар, загрузить фото WebP до 1 МБ, снять с продажи: товар пропал с витрины.
8. **Отказ сервиса.** `docker compose stop catalog`: заказ получает 503 после 3 попыток и открытия circuit breaker,
   витрина недоступна, остальное работает. `docker compose stop redis`: витрина читает базу.
9. **Наблюдаемость.** Grafana, дашборд Bloomy: RPS, ошибки, задержки по сервисам, заказы и выручка. Логи
   `docker compose logs order` в JSON с `correlation_id`, тот же id в логах Catalog и Payment.

## Пункты Лабы 7

Обязательные пункты всех блоков выполнены; ниже дополнительные, по которым считаем баллы.

### Блок 1. Межсервисное взаимодействие: 15

| Пункт | Баллы | Где |
|---|---|---|
| API Gateway с роутингом, все запросы через него | 5 | [nginx.conf](infrastructure/nginx/nginx.conf) |
| RabbitMQ: producer и consumer | 5 | [pkg/rabbitmq](pkg/rabbitmq), [pkg/outbox](pkg/outbox), consumer в каждом сервисе |
| Publish/subscribe: `order.cancelled` слушают Catalog и Payment | 4 | [catalog consumer](services/catalog/internal/consumer/consumer.go), [payment consumer](services/payment/internal/consumer/consumer.go) |
| Rate limiting на шлюзе, ответ 429 | 4 | `limit_req_zone` в [nginx.conf](infrastructure/nginx/nginx.conf): вход и коды 30/мин, API 10/с, заказы 2/с |

Обязательное: 4 сервиса; REST с GET/POST/PUT/DELETE (админка каталога, адреса); синхронные вызовы Order → Catalog и
Order → Payment; коды 200, 201, 202, 204, 400, 401, 402, 403, 404, 409, 429, 500, 503.

### Блок 2. Данные и consistency: 14

| Пункт | Баллы | Где |
|---|---|---|
| Outbox | 5 | [pkg/outbox](pkg/outbox): запись в одной транзакции с данными, воркер с `FOR UPDATE SKIP LOCKED` |
| Saga, оркестрация в Order | 5 | [saga.go](services/order/internal/app/saga.go), [create.go](services/order/internal/app/create.go), состояние саги в БД |
| Компенсации | 5 | снятие резерва и отмена платежа до pivot, возврат денег и цветов после: [reservations](services/catalog/internal/store/reservations.go), [payments](services/payment/internal/app/payments.go) |
| Inbox | 4 | [pkg/inbox](pkg/inbox): сначала INSERT, повтор события ничего не меняет |
| Redis-кеш каталога, cache-aside | 4 | [catalog app.go](services/catalog/internal/app/app.go): TTL 5 мин, сброс событием `catalog.item_changed`, singleflight |

Обязательное: своя БД и свой пользователь у каждого сервиса; миграции в `services/<имя>/migrations`, применяются
при старте; eventual consistency: кеш витрины, списание остатка и возврат денег приходят событиями.

### Блок 3. Resilience и Observability: 15

| Пункт | Баллы | Где |
|---|---|---|
| Circuit breaker | 5 | [pkg/httpclient](pkg/httpclient) (gobreaker) |
| Retry с exponential backoff | 4 | [pkg/httpclient](pkg/httpclient): 3 попытки, 200 и 400 мс; повторы событий в [pkg/rabbitmq](pkg/rabbitmq) |
| Timeout policies | 3 | 2 с на вызов между сервисами, таймауты Redis, SMTP, БД |
| Prometheus + Grafana dashboard | 5 | `/metrics` у каждого сервиса, [дашборд](infrastructure/grafana/dashboards/bloomy.json) |
| Запас: business-метрики (заказы, выручка, отмены) | 4 | [order metrics.go](services/order/internal/app/metrics.go) |

Обязательное: JSON-логи в stdout с `time`, `level`, `service`, `correlation_id` ([pkg/logger](pkg/logger));
`/health` и `/ready`; graceful shutdown с закрытием брокера и БД ([pkg/server](pkg/server)); `X-Request-ID`
проходит через шлюз, вызовы и события.

### Блок 4. Security и Production: 14

| Пункт | Баллы | Где |
|---|---|---|
| JWT из своего Account + роли buyer, florist, admin | 5 | [account](services/account), проверка по JWKS в каждом сервисе: [pkg/auth](pkg/auth); покупатель видит только свои заказы |
| Kubernetes-манифесты и Minikube | 5 | [infrastructure/k8s](infrastructure/k8s) |
| CI в GitHub Actions: сборка и тесты на push, деплой в dev | 5 | [ci.yml](.github/workflows/ci.yml): gofmt, vet, тесты, сборка образов, `deploy-dev` в Minikube со smoke-проверкой |
| Liveness и readiness probes | 3 | `livenessProbe` и `readinessProbe` в манифестах сервисов |

Обязательное: вся конфигурация через env, секретов в коде нет; `docker compose up` поднимает всё; `.env` в
`.gitignore`, есть `.env.example`; Swagger UI у каждого сервиса.

**Итого: 15 + 14 + 15 + 14 = 58.**

## Скриншоты

| | |
|---|---|
| ![Главная](docs/screenshots/home.jpg) | ![Мои заказы](docs/screenshots/orders.jpg) |
| Главная | Мои заказы: статус обновляется по SSE |
| ![Флорист](docs/screenshots/florist.jpg) | ![Админ](docs/screenshots/admin.jpg) |
| Флорист: заказы и склад | Админ: товары и фото |

<img src="docs/screenshots/mobile.jpg" alt="Конструктор на телефоне" width="260">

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
