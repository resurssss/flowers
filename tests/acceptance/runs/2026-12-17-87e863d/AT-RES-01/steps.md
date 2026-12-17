# AT-RES-01 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала (11:17:48Z): `00-compose-ps-before.txt` — все сервисы Up, healthy.
Покупатель `at-res-01@test.bloomy` (register-buyer.sh), флорист — `login.sh florist`. Тело заказа: Тюльпан `…108` × 1, Крафт S, Коралловая, самовывоз 2026-12-18 16-19.
Номера файлов: api.sh нумерует по числу файлов в папке, поэтому некоторые номера повторяются (03, 09) — у файлов разные имена.

## Предусловие: оплаченный заказ
- 11:17:49Z `POST /api/orders` → 202, id `bad9c919-17a3-4a9d-aaa3-50090a26528e`, `awaiting_payment`. `02-POST-orders.txt`.
- 11:17:52Z `POST /api/orders/bad9c919-…/pay/confirm` → 200, `paid`. `03-POST-…pay_confirm.txt`.
- `prom.sh 'bloomy_circuit_breaker_state'`: order→catalog 0, order→payment 0. `03-prom-breaker-before.txt`.

## Шаг 1. docker compose stop catalog
- 11:18:00Z → Stopped. `04-stop-catalog.txt`.

## Шаг 2. POST /api/orders × 3 подряд
Время — от запуска api.sh до его завершения (включая запуск самого скрипта). `05-step2-timings.txt`, ответы `07-`, `08-`, `09-POST-orders.txt`.
| # | начало (UTC) | время | код | тело |
| --- | --- | --- | --- | --- |
| 1 | 11:18:00.381 | 0,706 с | 503 | `catalog_unavailable`, `order_id` `ecab7b76-f713-4a07-a165-ed8e50bda951` |
| 2 | 11:18:01.125 | 0,703 с | 503 | `catalog_unavailable`, `order_id` `1e4d109f-9f83-4e3b-b512-0d63956e8c98` |
| 3 | 11:18:01.868 | 0,075 с | 503 | `catalog_unavailable`, `order_id` `2538fe0c-8de8-4d31-961b-848780f95cca` |

Лог order (`15-logs-order.txt`):
- запрос 1: «call failed» attempt 1, 2, 3 (11:18:00.409Z, .612Z, 11:18:01.018Z), ошибка `dial tcp: lookup catalog on 127.0.0.11:53: no such host`;
- запрос 2: attempt 1 (11:18:01.150Z), «circuit breaker state changed» closed → open (11:18:01.354Z), attempt 2, затем «call rejected by circuit breaker» `attempts_sent`:2 (11:18:01.754Z);
- запрос 3: «call rejected by circuit breaker» `attempts_sent`:0 (11:18:01.894Z).
- SQL (`21-sql-orders.txt`): все три заказа `cancelled`, `cancel_reason` `catalog_unavailable`.

## Шаг 3. Чтение и advance при остановленном catalog
- 11:18:07Z `GET /api/orders` → 200: три новых заказа `cancelled`, `bad9c919-…` `paid`. `10-GET-orders.txt`.
- 11:18:07Z `GET /api/orders/bad9c919-…` → 200, `paid`, version 3. `11-GET-….txt`.
- 11:18:07Z флорист `POST /api/orders/bad9c919-…/advance` → 200, `status` `assembling`, version 4. `12-POST-…advance.txt`.

## Шаг 4. Метрика breaker
- 11:18:07Z `prom.sh 'bloomy_circuit_breaker_state'` → target=catalog **0**, payment 0. `09-prom-breaker-catalog-down.txt`. На этот момент Prometheus ещё не снял метрики после открытия breaker (последний scrape order в 11:18:10Z по `/api/v1/targets`).
- 11:18:14Z напрямую `docker compose exec order wget -qO- localhost:8081/metrics`: `bloomy_circuit_breaker_state{target="catalog"} 2` (2 = open), payment 0; `bloomy_outgoing_requests_total{result="circuit_open",target="catalog"} 2`. `13-order-metrics-direct.txt`.
- 11:18:14Z `prom.sh` повторно → target=catalog **2**; `max_over_time(...[2m])` → 2. `14-prom-breaker-again.txt`.

## Шаг 5. docker compose start catalog, через 30 с POST
- 11:18:23Z `docker compose start catalog`, healthy в 11:18:30Z (≈7 с). `16-start-catalog.txt`.
- Лог order: open → half-open в 11:18:40.192Z, half-open → closed в 11:19:00.526Z (на POST ниже).
- 11:19:00Z `POST /api/orders` → HTTP 202, id `dc1884d8-53e5-4cd9-be3a-2aab9cd90efb`, `awaiting_payment`. `18-POST-orders.txt`.
- Заказ отклонён, чтобы не висел: `POST /api/orders/dc1884d8-…/pay/decline` → 200, `cancelled`. `19-…pay_decline.txt`.
- 11:19:07Z: в Prometheus target=catalog 1 (ещё не обновлён), напрямую в /metrics — 0. `20-breaker-after.txt`.

## Вернуть стенд
Catalog запущен и healthy. Заказ `bad9c919-…` остался в статусе `assembling` (его сдвинул шаг 3).

`docker compose ps` (2026-12-17T11:19:30Z):
```
SERVICE      STATUS
account      Up 26 minutes (healthy)
catalog      Up About a minute (healthy)
grafana      Up 26 minutes
mailpit      Up 26 minutes (healthy)
minio        Up 26 minutes (healthy)
nginx        Up 7 minutes (healthy)
order        Up 26 minutes (healthy)
payment      Up 26 minutes (healthy)
postgres     Up 26 minutes (healthy)
prometheus   Up 7 minutes
rabbitmq     Up 26 minutes (healthy)
redis        Up 2 minutes (healthy)
```
