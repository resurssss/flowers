# AT-RES-05 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала: `00-compose-ps-before.txt` — все сервисы Up, healthy.
Учётка RabbitMQ — `RABBITMQ_USER`/`RABBITMQ_PASSWORD` из `.env`, management API `http://localhost:15672`.

## Предусловие: заказы X и Y
Покупатель `at-res-05@test.bloomy` (user_id `c3f0b845-aaaa-4937-b426-86b56481e1a8`), состав: Тюльпан × 2, Крафт S, Коралловая, самовывоз.
- X: `POST /api/orders` → 202, id `36d756bd-504a-4e16-9edb-6dbf4f6e8dcc` (`02-POST-orders.txt`); `pay/confirm` → 200 `paid` (`03-…pay_confirm.txt`).
- Y: `POST /api/orders` → 202, id `03343dae-de32-43d5-a12e-89d1ca3598ae` (`04-POST-orders.txt`); `pay/decline` → 200 `cancelled` (`05-…pay_decline.txt`). Отменён до оплаты: исходное `order.cancelled` с `restock:false`, `cancelled_from:"awaiting_payment"` (`10-sql-outbox-order-cancelled-Y.txt`); платёж Y — `failed` (`11-sql-payment-Y-before.txt`).
- Время: 11:22:37–38Z.

## Шаг 1. Конверт order.paid заказа X
- 11:22:47Z `sql.sh order "SELECT … FROM outbox_events WHERE event_type='order.paid' AND envelope->'payload'->>'order_id'='36d756bd-…'"` → 1 строка, event_id `66776231-e3c6-4137-a33b-28ea03a747f7`, published_at 11:22:38.347Z. `05-sql-outbox-order-paid-X.txt`.
- Очереди до шагов (11:22:47Z): `bloomy.dlq` 0 сообщений, остальные 0. `06-queues-before.txt`.

## Шаг 2. Остаток до
- 11:22:56Z: Тюльпан 473 (version 52), Крафт 490, Коралловая 496; в inbox catalog событие `66776231-…` обработано в 11:22:38.363Z; резерв X `confirmed`, Y `released`. `07-stock-before.txt`.

## Шаг 3. Повторная публикация order.paid
- 11:23:03Z `POST /api/exchanges/%2F/bloomy.events/publish`, routing_key `order.paid`, payload — тот же конверт (тот же event_id), свойства как у outbox-публикатора (`content_type` application/json, `delivery_mode` 2, `message_id` = event_id, `type`, заголовок `x-correlation-id`). Ответ HTTP 200 `{"routed":true}`. `08-publish-order-paid-again.txt`.
- Лог catalog: 11:23:03.463Z «duplicate event skipped», event_id `66776231-…` (первичная обработка — «event applied» в 11:22:38.368Z).

## Шаг 4. Остаток после
- 11:23:08Z: Тюльпан 473 (version 52), Крафт 490, Коралловая 496 — как на шаге 2; запись inbox та же (processed_at 11:22:38.363Z). `09-stock-after.txt`.

## Шаг 5. order.cancelled с restock=true для Y
- Остаток перед публикацией: Тюльпан 473. `12-stock-before-step5.txt`.
- 11:23:23Z публикация routing_key `order.cancelled`, новый event_id `2c1faa7a-d5c8-4a6e-81e3-ad246d92ec83`, payload `{"order_id":"03343dae-…","user_id":"c3f0b845-…","cancelled_from":"awaiting_payment","restock":true}`, correlation_id `at-res-05-2c1faa7a`. Ответ HTTP 200 `{"routed":true}`. Полное тело — `13-publish-order-cancelled-Y.txt`.
- Лог payment (`16-logs-payment.txt`): ERROR «event handler failed» attempt 1/3 (11:23:23.659Z), 2/3 (11:23:24.667Z), 3/3 (11:23:25.673Z), ошибка `refund: payment of order 03343dae-… is failed, not succeeded`; 11:23:26.674Z ERROR «event goes to the dead letter queue».
- Лог catalog (`17-logs-catalog.txt`): 11:23:23.658Z «event applied», order.cancelled, event_id `2c1faa7a-…`.
- 11:24:01Z: Тюльпан 473, Крафт 490, Коралловая 496 (не изменились); inbox catalog содержит `2c1faa7a-…`; платёж Y по-прежнему `failed`. `18-stock-after-step5.txt`.

## Шаг 6. Очереди через 30 с
- 11:23:53Z `GET /api/queues`: `bloomy.dlq` messages 1, ready 1; `catalog.events`, `order.events`, `payment.events` — 0. `14-queues-after.txt`.
- 11:24:01Z просмотр DLQ без удаления (`POST /api/queues/%2F/bloomy.dlq/get`, `ackmode` `ack_requeue_true`): 1 сообщение, `message_id` `2c1faa7a-…`, `x-first-death-queue` `payment.events`, `x-first-death-reason` `rejected`, `x-retry-count` 2. `15-dlq-peek.txt`.

## Вернуть стенд
Сервисы не останавливались, флаги не менялись. В `bloomy.dlq` осталось 1 сообщение этого кейса (очередь не очищалась — среди разрешённых действий такого нет).

`docker compose ps` (2026-12-17T11:24:21Z):
```
SERVICE      STATUS
account      Up 2 minutes (healthy)
catalog      Up 5 minutes (healthy)
grafana      Up 31 minutes
mailpit      Up 31 minutes (healthy)
minio        Up 31 minutes (healthy)
nginx        Up 12 minutes (healthy)
order        Up 30 minutes (healthy)
payment      Up 4 minutes (healthy)
postgres     Up 31 minutes (healthy)
prometheus   Up 12 minutes
rabbitmq     Up 31 minutes (healthy)
redis        Up 7 minutes (healthy)
```
