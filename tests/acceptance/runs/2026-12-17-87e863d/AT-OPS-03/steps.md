# AT-OPS-03 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала: `00-compose-ps-before.txt` — все сервисы Up, healthy.
Покупатель `at-ops-03@test.bloomy` (register-buyer.sh).

## Шаг 1. SSE
- `TOKEN=… tests/acceptance/tools/sse-watch.sh 60` в фоне; 11:26:07.454Z «connected HTTP 200». `01-sse-watch.txt`.

## Шаг 2. docker compose stop order
- Команда запущена в 11:26:11.444Z, завершилась в 11:26:11.718Z — 0,229 с (меньше 10 с таймаута Docker). `02-stop-order.txt`.
- `docker inspect bloomytest-order-1`: `ExitCode=0`, `FinishedAt=2026-12-17T11:26:11.585Z`, `OOMKilled=false`. `03-docker-inspect-order.txt`.
- Поток SSE: sse-watch завершился в 11:26:11.575Z с кодом 0, раньше своего срока 60 с; строки «closed: <ошибка>» нет — поток закончился как обычное закрытие сервером (конец ответа), без исключения. `01-sse-watch.txt`.
- nginx: `GET /api/orders/stream` status 200, `request_time` 4.114, запись в 11:26:11Z. `05-logs-nginx-stream.txt`.

## Шаг 3. docker compose logs --since 2m order
`04-logs-order.txt`. Строки остановки по порядку:
1. 11:26:11.566080Z «shutdown signal received»
2. 11:26:11.566116Z «shutdown hook done» hook `sse`
3. 11:26:11.567384Z «shutdown hook done» hook `saga`
4. 11:26:11.567408Z «shutdown hook done» hook `outbox`
5. 11:26:11.572008Z «shutdown hook done» hook `rabbitmq`
6. 11:26:11.572188Z «shutdown hook done» hook `db`
7. 11:26:11.572368Z «stopped»

Строк `panic`: 0. Между SSE и outbox в логе есть хук `saga`.

## Шаг 4. docker compose start order, SQL
- 11:26:22Z `docker compose start order`, healthy в 11:26:29Z. `06-start-order.txt`.
- 11:26:29Z `sql.sh order "SELECT count(*) FROM outbox_events WHERE published_at IS NULL"` → 0. `07-sql-outbox-unpublished.txt`.

## Вернуть стенд
Order запущен и healthy.

`docker compose ps` (2026-12-17T11:26:40Z):
```
SERVICE      STATUS
account      Up 4 minutes (healthy)
catalog      Up 8 minutes (healthy)
grafana      Up 33 minutes
mailpit      Up 33 minutes (healthy)
minio        Up 33 minutes (healthy)
nginx        Up 14 minutes (healthy)
order        Up 16 seconds (healthy)
payment      Up 6 minutes (healthy)
postgres     Up 33 minutes (healthy)
prometheus   Up 14 minutes
rabbitmq     Up About a minute (healthy)
redis        Up 9 minutes (healthy)
```
