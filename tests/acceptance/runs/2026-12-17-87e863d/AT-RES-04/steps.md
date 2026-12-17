# AT-RES-04 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: план требует чистый стенд — `make reset` НЕ делался (по указанию координатора); состояние снято до и после по своему заказу. До начала: `00-compose-ps-before.txt` — все сервисы Up, healthy. В `bloomy.dlq` до кейса лежало 1 сообщение от AT-RES-05.
Покупатель `at-res-04@test.bloomy` (register-buyer.sh). Заказ: Тюльпан × 4, Крафт S, Коралловая, самовывоз 2026-12-18 16-19.

## Шаг 1. Остаток до
- 11:24:32Z: order outbox без `published_at` — 0; catalog outbox без `published_at` — 0; Тюльпан stock 473, version 52. `01-state-before.txt`.

## Шаг 2. docker compose stop rabbitmq
- 11:24:38Z → Stopped (в ту же секунду). `02-stop-rabbitmq.txt` (с `docker compose ps` после).

## Шаг 3. Оформить и оплатить (API)
- 11:24:38Z `POST /api/orders` → HTTP 202, id `7e55d5e5-8adc-47af-a296-c6adaabf4477`, `awaiting_payment`. X-Request-ID `ad033a54f507b4ecff913dd5c128ed3c`. `04-POST-orders.txt`.
- 11:24:38Z `POST /api/orders/7e55d5e5-…/pay/confirm` → HTTP 200, `paid`. X-Request-ID `4cab129ea656f160a5f5c8f4f428dd1e`. `05-POST-…pay_confirm.txt`.
- 11:24:48Z `/ready` (порт 8081 изнутри контейнеров): order, catalog, payment, account — `{"status":"ready"}`. `06-ready.txt`.

## Шаг 4. SQL и остаток при остановленном RabbitMQ
11:24:47Z, `05-state-rabbitmq-stopped.txt`:
- `SELECT count(*) FROM outbox_events WHERE published_at IS NULL` (order) → **4**: события заказа 198–200 `order.status_changed` и 201 `order.paid`, `published_at` пусто.
- catalog outbox без `published_at` → 3.
- Тюльпан stock **473**, version 53 (была 52); резерв заказа `active`; заказ `paid`, version 3.

## Шаг 5. docker compose start rabbitmq, 30 с
- 11:24:55Z `docker compose start rabbitmq`, healthy в 11:25:01Z. `07-start-rabbitmq.txt`.
- Логи (`10-logs-order.txt`, `10-logs-catalog.txt`, `10-logs-payment.txt`): пока брокер был остановлен — WARN «rabbitmq connection lost, reconnecting» (по 5 в каждом сервисе) и «outbox publish failed, will retry» раз в секунду с ошибкой `rabbitmq: not connected` (order 32, catalog 33, payment 32). Последнее «outbox publish failed» в order — 11:25:10.346Z. `panic` — 0. ERROR в payment (3 × «event handler failed» и «event goes to the dead letter queue») относятся к AT-RES-05 (11:23:23–26Z).

## Шаг 6. SQL, остаток, статус после
11:25:31Z, `08-state-after-start.txt`:
- order outbox без `published_at` → **0**; события 198–201 опубликованы в 11:25:11.344Z (≈10 с после healthy RabbitMQ, ≈33 с после создания).
- catalog outbox без `published_at` → 0.
- Тюльпан stock **469** (473 → 469, −4), version 54; резерв `confirmed`.
- Заказ `paid`, version 3. `GET /api/orders/7e55d5e5-…` → HTTP 200, `paid` (`10-GET-orders_….txt`).
- 11:25:42Z `GET /api/queues` (`11-queues-after.txt`): consumers по 1 на `catalog.events`, `order.events`, `payment.events`, сообщений 0; `bloomy.dlq` — 1 (сообщение AT-RES-05 пережило перезапуск брокера).

## Вернуть стенд
RabbitMQ запущен и healthy, все сервисы healthy.

`docker compose ps` (2026-12-17T11:25:58Z):
```
SERVICE      STATUS
account      Up 3 minutes (healthy)
catalog      Up 7 minutes (healthy)
grafana      Up 32 minutes
mailpit      Up 32 minutes (healthy)
minio        Up 32 minutes (healthy)
nginx        Up 13 minutes (healthy)
order        Up 32 minutes (healthy)
payment      Up 5 minutes (healthy)
postgres     Up 32 minutes (healthy)
prometheus   Up 13 minutes
rabbitmq     Up About a minute (healthy)
redis        Up 8 minutes (healthy)
```
