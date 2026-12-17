# AT-GW-03 — шаги и наблюдения (повторный прогон)

Исполнитель: tester-chaos (по поручению координатора), 2026-12-17, коммит c511ee2. Стенд S1, compose-проект `bloomytest`.
Отклонение от предусловий: стенд не пересоздавался (`make reset` не делался), стенд уже был поднят с этим кодом.

## До начала
19:14:24Z `docker compose ps` — все сервисы Up, с healthcheck — healthy. Файл `00-compose-ps-before.txt`.
```
SERVICE             STATUS
account             Up 30 minutes (healthy)
catalog             Up 29 minutes (healthy)
grafana             Up 30 minutes
mailpit             Up 30 minutes (healthy)
minio               Up 30 minutes (healthy)
nginx               Up 29 minutes (healthy)
order               Up 30 minutes (healthy)
payment             Up 8 minutes (healthy)
postgres            Up 30 minutes (healthy)
postgres-exporter   Up 29 minutes
prometheus          Up 30 minutes
rabbitmq            Up 30 minutes (healthy)
redis               Up 30 minutes (healthy)
redis-exporter      Up 29 minutes
```
Покупатель `retest-gw03-191424@test.bloomy` / `Bloomy2026` — `register-buyer.sh` (19:14:24Z).

## Шаг 1. POST /api/orders
19:14:28Z, 1 тюльпан (`…0108`), самовывоз, 2026-12-18, слот 13-16, уникальный `Idempotency-Key`.
HTTP 202, `X-Request-ID: 11f84d5643a76d229c4ca3715c1a14e7`, заказ `a7046995-9b49-41d8-9f7c-12eb81762e5f`, `awaiting_payment`, total 18100. Файл `02-POST-orders.txt`.

## Шаг 2. POST /api/orders/{id}/pay/confirm
19:14:31Z — HTTP 200, `X-Request-ID: caf09475579c238c428b608af7663e4f`, `status: paid`, version 3, `updated_at 19:14:31.905589Z`. Файл `03-POST-orders_…_pay_confirm.txt`.
Контроль 19:14:36Z `GET /api/orders/{id}` — 200, `paid`, история reserving → awaiting_payment → paid. Файл `04-GET-orders_….txt`.

## Шаг 3. logs.sh (19:14:39Z)

### Первый id `11f84d56…` — `logs-create-11f84d56.txt`
| Сервис | Строки | Содержание |
| --- | --- | --- |
| nginx | 1 | JSON, `correlation_id`, POST /api/orders, 202 |
| order | 1 | JSON, `http request`, port public, POST /orders, 202 |
| catalog | 2 | JSON, `http request`, port internal, `POST /catalog/reservations`, 201; `shop window cache dropped`, item …0108 |
| payment | 1 | JSON, `http request`, port internal, `POST /payments`, 200 |

### Второй id `caf09475…` — `logs-confirm-caf09475.txt`
| Сервис | Строки | Содержание |
| --- | --- | --- |
| nginx | 1 | JSON, POST …/pay/confirm, 200 |
| order | 1 | JSON, `http request`, POST /orders/{id}/pay/confirm, 200 |
| payment | 1 | JSON, `http request`, port internal, `POST /payments/{order_id}/confirm`, 200 |
| catalog | 2 | `event applied`, `event_type: order.paid`, order_id a7046995…; `shop window cache dropped` |

Все строки — JSON с полями `time`, `level`, `service`, `correlation_id` (значение равно X-Request-ID).

## Дополнительно
19:14:45Z SQL (`sql-payment-reservation.txt`): платёж заказа 18100 `succeeded` (created 19:14:28.483, updated 19:14:31.903); резерв `confirmed` (created 19:14:28.477).
Ответ `pay/confirm` теперь содержит `updated_at` = времени оплаты (19:14:31.905589Z), совпадает с последующим GET.

## Стенд после кейса
Стенд не менялся. Флаги оплаты (админ, `GET /api/payment/flags`): `{"payment_fail":false,"payment_slow":false}`.
`docker compose ps` (`99-compose-ps-after.txt`):
```
SERVICE             STATUS
account             Up 30 minutes (healthy)
catalog             Up 30 minutes (healthy)
grafana             Up 30 minutes
mailpit             Up 30 minutes (healthy)
minio               Up 30 minutes (healthy)
nginx               Up 30 minutes (healthy)
order               Up 30 minutes (healthy)
payment             Up 8 minutes (healthy)
postgres            Up 30 minutes (healthy)
postgres-exporter   Up 30 minutes
prometheus          Up 30 minutes
rabbitmq            Up 30 minutes (healthy)
redis               Up 30 minutes (healthy)
redis-exporter      Up 30 minutes
```
