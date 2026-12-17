# AT-RES-02 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала: `00-compose-ps-before.txt` — все сервисы Up, healthy.
Покупатель `at-res-02@test.bloomy` зарегистрирован `register-buyer.sh` до остановки payment (11:19:40Z).

## Шаг 1. docker compose stop payment
- 11:19:40Z → Stopped в 11:19:41Z. `01-stop-payment.txt`.

## Шаг 2. Вход и каталог
- 11:19:41Z `POST /api/account/login` → HTTP 200, токен. `03-POST-account_login.txt`.
- 11:19:41Z `GET /api/catalog/items` (токен покупателя) → HTTP 200. `04-GET-catalog_items.txt`.

## Шаг 3. POST /api/orders
- 11:19:41.289Z → 11:19:42.621Z (≈1,3 с) `POST /api/orders` (Тюльпан × 2, Крафт S, Коралловая, самовывоз, новый Idempotency-Key) → **HTTP 202**, X-Request-ID `36f208f25851ffcb9a05f7042c108ebc`. Тело: id `6c5d25ff-ec69-4116-af15-3b8a6b4b8f2c`, `status` `payment_timeout`, `cancel_reason` "", version 3. Ответа 503 `payment_unavailable` нет. `05-POST-orders.txt`.
- Лог order (`06-logs-order.txt`): `POST http://payment:8081/payments` attempt 1, 2, 3 (11:19:41.327Z, .533Z, .940Z) — `lookup payment … no such host`; затем `POST …/payments/6c5d25ff-…/void` attempt 1, 2; «call rejected by circuit breaker» (attempts_sent 2); «cannot void the payment, will retry» (11:19:42.557Z); «http request … POST /orders status 202 duration_ms 1247».

## Шаг 4. SQL: заказ и резерв
- 11:19:47Z и 11:19:57Z (`05-sql-order-reservation-1.txt`, перезаписан вторым запросом, в файле 11:19:57Z): order `payment_timeout`, version 3; резерв `active` (expires_at 11:34:41Z); outbox — 3 события `order.status_changed`, все опубликованы. (Первый вариант запроса к outbox с колонкой `payload` дал ошибку — колонка называется `envelope`.)

## Шаг 5. docker compose start payment
- 11:19:57Z `docker compose start payment`, healthy в 11:20:04Z. `07-start-payment.txt`.
- Опрос раз в 5 с (`08-poll-order-status.txt`): 11:20:09Z order `payment_timeout`, резерв `active`; 11:20:14Z order `cancelled` / `payment_timeout`, резерв `active`; 11:20:19Z резерв `released`.
- Лог order: «saga recovery» step `payment_timeout` attempt 1 в 11:20:13.351Z (`06-logs-order.txt`).
- SQL 11:20:25Z (`09-sql-after-start.txt`):
  - order: `cancelled`, `cancel_reason` `payment_timeout`, version 4, updated_at 11:20:13.357Z;
  - reservation: `released`;
  - outbox: +`order.status_changed` и `order.cancelled` (11:20:13.357Z), опубликованы;
  - payments по заказу: одна строка `voided`, amount 0, created_at 11:20:13.353Z. Строк `succeeded` нет.
- Логи payment с 11:18:25Z: `10-logs-payment.txt`.

## Вернуть стенд
Payment запущен и healthy.

`docker compose ps` (2026-12-17T11:20:39Z):
```
SERVICE      STATUS
account      Up 27 minutes (healthy)
catalog      Up 2 minutes (healthy)
grafana      Up 27 minutes
mailpit      Up 27 minutes (healthy)
minio        Up 27 minutes (healthy)
nginx        Up 8 minutes (healthy)
order        Up 27 minutes (healthy)
payment      Up 40 seconds (healthy)
postgres     Up 27 minutes (healthy)
prometheus   Up 8 minutes
rabbitmq     Up 27 minutes (healthy)
redis        Up 3 minutes (healthy)
```
