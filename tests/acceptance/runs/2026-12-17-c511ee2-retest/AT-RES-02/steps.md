# AT-RES-02 — шаги и наблюдения (повторный прогон)

Исполнитель: tester-chaos, 2026-12-17, коммит c511ee2. Стенд S1, compose-проект `bloomytest`.
Отклонение от предусловий: стенд не пересоздавался.
Покупатель `retest-res02-191546@test.bloomy` / `Bloomy2026` зарегистрирован `register-buyer.sh` в 19:15:46Z — до остановки payment.

## До начала
19:15:46Z `docker compose ps` — `00-compose-ps-before.txt`: все Up, с healthcheck — healthy (payment healthy).

## Шаг 1. docker compose stop payment
19:15:47Z → Stopped в 19:15:47Z, `payment Exited (0)`. Файл `01-stop-payment.txt`.

## Шаг 2. Вход и каталог (payment остановлен)
- 19:15:52Z `POST /api/account/login` → HTTP 200, токен в поле `token`. Файл `03-POST-account_login.txt`.
- 19:15:52Z ошибка исполнителя: скрипт ждал поле `access_token`, токен не извлёкся, и `POST /api/orders` ушёл без токена → HTTP 401 `unauthorized`. Заказ не создан, запрос до Order не дошёл. Файл сохранён как `04-POST-orders-aborted-no-token.txt`. На результат кейса не влияет.
- 19:16:06Z `GET /api/catalog/items` с токеном покупателя → HTTP 200, X-Request-ID `901e2e9c5494bf411dabd5c04e73953f`. Файл `05-GET-catalog_items.txt`.

## Шаг 3. POST /api/orders (payment остановлен)
2 тюльпана (`…0108`, qty 2), самовывоз, уникальный `Idempotency-Key`.
Отправлен 19:16:06.975Z, ответ 19:16:07.697Z (≈0,72 с; nginx `request_time 0.641`).
**HTTP 503**, X-Request-ID `a2fcadb0a1683b9b9b1d153235c1b2c0`, тело:
`{"error":{"code":"payment_unavailable","message":"the payment service is not available, try again later"},"order_id":"117d2bdd-a88e-4fd1-b5ed-15697a4ae5f7"}`. Файл `06-POST-orders.txt`.
Логи по id (`09-logs-by-request-id.txt`; полные логи `09-logs-order.txt`, `09-logs-catalog.txt` с 19:15:40Z):
- catalog 19:16:07.001Z `POST /catalog/reservations` 201;
- order: `POST http://payment:8081/payments` attempt 1/2/3 (19:16:07.008Z, .214Z, .624Z) — `lookup payment … no such host`, status 0; затем `POST /orders` 503, duration 638 мс;
- catalog 19:16:08.370Z `event applied`, `event_type: order.cancelled`, order_id 117d2bdd…;
- nginx: POST /api/orders 503.

## Шаг 4. SQL: заказ и резерв
19:16:12Z (`07-sql-order-reservation.txt`): заказ `cancelled`, `cancel_reason payment_unavailable`, version 3, updated 19:16:07.625Z; резерв `released`. (Запрос к таблице `outbox` в этом файле дал ошибку — таблица называется `outbox_events`.)
19:16:19Z (`08-sql-outbox-history.txt`): outbox — 3 × `order.status_changed` и `order.cancelled` (created 19:16:07.625Z, published 19:16:08.360Z); история reserving → awaiting_payment → cancelled (19:16:07.625Z); `saga_state` step `done`.

## Шаг 5. docker compose start payment
19:16:27Z `docker compose start payment`; healthy в 19:16:34Z. Файл `10-start-payment.txt`.
Ожидание 40 с, затем 19:17:20Z SQL (`11-sql-after-start.txt`):
- `payments` по заказу 117d2bdd…: **0 строк** (ни `succeeded`, ни других);
- заказ без изменений: `cancelled` / `payment_unavailable`, version 3;
- outbox без новых событий; резерв `released`.
Логи payment и order с 19:16:20Z (`12-logs-payment.txt`, `12-logs-order-after-start.txt`): строк с id заказа — 0.

## Вернуть стенд
Payment запущен, healthy. Флаги оплаты 19:17:24Z (админ): `{"payment_fail":false,"payment_slow":false}` — `13-GET-payment_flags.txt`.
`docker compose ps` (19:17:24Z, `99-compose-ps-after.txt`):
```
SERVICE             STATUS
account             Up 33 minutes (healthy)
catalog             Up 32 minutes (healthy)
grafana             Up 33 minutes
mailpit             Up 33 minutes (healthy)
minio               Up 33 minutes (healthy)
nginx               Up 32 minutes (healthy)
order               Up 33 minutes (healthy)
payment             Up 56 seconds (healthy)
postgres            Up 33 minutes (healthy)
postgres-exporter   Up 32 minutes
prometheus          Up 33 minutes
rabbitmq            Up 33 minutes (healthy)
redis               Up 33 minutes (healthy)
redis-exporter      Up 32 minutes
```
