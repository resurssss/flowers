# AT-RES-06 — шаги и наблюдения (повторный прогон, шаги 1–5 на compose)

Исполнитель: tester-chaos, 2026-12-17, коммит c511ee2. Стенд S1, compose-проект `bloomytest`.
Отклонение от предусловий: стенд не пересоздавался. Шаг 6 (Kubernetes, S2) в этом прогоне не выполнялся по указанию координатора — он выполнен ранее (`runs/2026-12-17-87e863d/AT-RES-06/`).
Покупатель `retest-res06-191844@test.bloomy` / `Bloomy2026` — `register-buyer.sh` в 19:18:44Z.
Заказ A — `e0623f48-8e14-45ad-9f7a-91485e918e80`, заказ B — `c02717dd-48af-4c16-9fa3-30465b0ee4bb`.

## До начала
19:18:43Z `docker compose ps` — `00-compose-ps-before.txt`: все Up, с healthcheck — healthy.

## Шаг 1. Оформить заказ A
19:18:44Z `POST /api/orders`, 1 тюльпан, самовывоз, уникальный `Idempotency-Key` → **HTTP 202**, `awaiting_payment`, total 18100, X-Request-ID `ec60d99f7c48aedb65eee12b032c2085`. Файл `01-POST-orders.txt`.

## Шаг 2. docker compose restart order
19:18:48Z restart; в логе order (`13-logs-order.txt`) 19:18:48.416Z `shutdown signal received` → хуки sse, saga, outbox, rabbitmq, db → `stopped` → 19:18:48.587Z `listening`. healthy в 19:18:54Z. Файл `02-restart-order.txt`.

## Шаг 3. pay/confirm заказа A
19:18:55Z `POST /api/orders/e0623f48…/pay/confirm` → **HTTP 200**, `status: paid`, version 3, X-Request-ID `7cc2bdb01d1a84a285460ae307a1ea4f` (`03-POST-…pay_confirm.txt`).
19:18:59Z `GET /api/orders/e0623f48…` → 200, `paid` (`04-GET-orders_e0623f48….txt`).
Лог payment: 19:18:54.992Z `POST /payments/e0623f48…/confirm` 200 (`13-logs-payment.txt`).

## Шаг 4. payment_slow, заказ B, restart order, флаг выключен
Время по часам исполнителя (UTC, мс):
- 19:19:06.624 `PUT /api/payment/flags {"payment_slow":true}` (админ) → 200, `{"payment_fail":false,"payment_slow":true}` (`06-PUT-payment_flags.txt`).
- 19:19:06.680 → 19:19:06.753 `POST /api/orders` (1 тюльпан, самовывоз) → **HTTP 202**, `awaiting_payment`, X-Request-ID `82e00f1ffb786eca9f894c1eaf28c335` (`07-POST-orders.txt`).
- 19:19:06.771 `docker compose restart order` (сразу после ответа), вернулся в 19:19:07.214 (`08-restart-order.txt`). Лог order: 19:19:07.004Z `shutdown signal received` … `stopped`, 19:19:07.183Z `listening`. healthy в 19:19:13Z.
- 19:19:07.238 `PUT /api/payment/flags {"payment_slow":false}` → 200, `{"payment_fail":false,"payment_slow":false}` (`09-PUT-payment_flags.txt`).

Снимок сразу после рестарта, 19:19:13Z (`10-sql-after-restart.txt`): платёж B `pending`; заказ B `awaiting_payment`, version 2; `saga_state` B — step `payment_pending`, deadline 19:24:06.711Z; резерв B `active`. Заказ A `paid`, платёж A `succeeded`, резерв A `confirmed`.

## Шаг 5. Через 6 минут
Ожидание с 19:19:13Z до 19:25:35Z.
- 19:25:42Z `GET /api/orders/c02717dd…` → 200, **`cancelled`, `cancel_reason: payment_timeout`**, version 4; история: awaiting_payment → payment_timeout (19:24:07.189Z) → cancelled (19:24:07.200Z) (`11-GET-orders_c02717dd….txt`).
- 19:25:42Z SQL (`12-sql-after-6min.txt`):
  - платёж B: **`voided`**, updated 19:24:07.198Z; платёж A: `succeeded`;
  - `succeeded` на заказ: A — 1 из 1 строки, B — 0 из 1;
  - `saga_state` B: step `done`, last_error «the payment was pending for more than five minutes»;
  - outbox B: `order.status_changed` ×2 и `order.cancelled` в 19:24:07.200Z, опубликованы в 19:24:08.186Z;
  - резерв B: **`released`**; резерв A: `confirmed`.
- Лог order (`13-logs-order.txt`, с 19:18:40Z): 19:24:07.188Z `saga recovery`, order_id c02717dd…, step `payment_pending`, attempt 1. Лог payment (`13-logs-payment.txt`): 19:24:07.200Z `POST /payments/c02717dd…/void` 200.

## Вернуть стенд
Флаг `payment_slow` выключен в 19:19:07Z; проверка 19:25:48Z (админ): `{"payment_fail":false,"payment_slow":false}` (`14-GET-payment_flags.txt`). Order healthy.
`docker compose ps` (19:25:48Z, `99-compose-ps-after.txt`):
```
SERVICE             STATUS
account             Up 7 minutes (healthy)
catalog             Up 41 minutes (healthy)
grafana             Up 41 minutes
mailpit             Up 41 minutes (healthy)
minio               Up 41 minutes (healthy)
nginx               Up 41 minutes (healthy)
order               Up 6 minutes (healthy)
payment             Up 9 minutes (healthy)
postgres            Up 41 minutes (healthy)
postgres-exporter   Up 41 minutes
prometheus          Up 41 minutes
rabbitmq            Up 41 minutes (healthy)
redis               Up 41 minutes (healthy)
redis-exporter      Up 41 minutes
```
