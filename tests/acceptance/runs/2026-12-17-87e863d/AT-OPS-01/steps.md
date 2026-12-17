# AT-OPS-01 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d. Последний кейс этапа.
Окружение: `. env.sh` стенда — `COMPOSE_PROJECT_NAME=bloomytest` (перекрывает `name: bloomy` в docker-compose.yml; `docker compose config` → `name: bloomytest`), `JWT_PRIVATE_KEY` задан, `PAYMENT_CONFIRM=true`. `.env` есть.
До начала (11:26:52Z): `00-compose-ps-before.txt` — проект bloomytest, 12 контейнеров running, все healthy; `docker compose ls` — только bloomytest.

## Шаг 1. make reset && make up
- Старт 11:26:59Z, `make reset && make up` завершилась с кодом 0 в 11:27:16Z — **17 с**. `01-make-reset-up.txt` (303 строки).
- В выводе: удалены контейнеры, тома `bloomytest_rabbitmqdata`, `bloomytest_pgdata`, `bloomytest_prometheusdata`, `bloomytest_miniodata`, `bloomytest_grafanadata` и сеть `bloomytest_default`; образы `bloomytest-account`, `-order`, `-payment`, `-catalog` — Built; тома созданы заново. Ручных действий не было.

## Шаг 2. docker compose ps до healthy
- Первая же проверка в 11:27:21Z (22 с от старта): нет сервисов без `(healthy)` среди тех, у кого есть healthcheck (без healthcheck: grafana, prometheus; minio-init — одноразовый). `02-wait-healthy.txt`.
- `docker compose ps -a` 11:27:21Z: account, catalog, mailpit, minio, nginx, order, payment, postgres, rabbitmq, redis — `(healthy)`; grafana, prometheus — Up; minio-init — Exited (0). `03-compose-ps-healthy.txt`.

## Шаг 3. schema_migrations
11:27:27Z `sql.sh <db> "SELECT version, dirty FROM schema_migrations"` (`04-sql-schema-migrations.txt`):
| БД | version | dirty |
| --- | --- | --- |
| account | 2 | f |
| catalog | 3 | f |
| order | 1 | f |
| payment | 1 | f |

## Шаг 4. GET http://localhost:8080/
- 11:27:27Z → HTTP 200, `Content-Type: text/html`, 149517 байт, `<title>Bloomy — собери букет</title>`, 0,004 с. `05-GET-root.txt`.

## После кейса: остатки (по указанию координатора)
- 11:27:32Z `tests/acceptance/tools/seed-stock.sh` → 21 товар HTTP 200, на `…404` — **HTTP 429**, скрипт завершился с ошибкой (`error: could not set stock of 0b0e0000-0000-4000-8000-000000000404`, exit 1); товары `…403`, `…405` не обработаны. `06-seed-stock.txt`. (Скрипт шлёт PUT подряд без пауз, лимит шлюза — 10 запр/с, burst 20.)
- 11:27:44Z повтор для трёх оставшихся: `seed-stock.sh 500 …403 …404 …405` → все HTTP 200, exit 0. `07-seed-stock-retry.txt`.
- 11:27:45Z `SELECT min(stock), max(stock), count(*) FROM items` → 500 | 500 | 24. `08-sql-stock-after-seed.txt`.
- Флаги оплаты: `GET /api/payment/flags` (админ) → 200 `{"payment_fail":false,"payment_slow":false}`. `10-GET-payment_flags.txt`.

## Вернуть стенд
Стенд пересоздан с чистыми томами, все сервисы healthy, остатки 500, флаги выключены. Данные предыдущих кейсов (пользователи, заказы, сообщение в `bloomy.dlq` от AT-RES-05) удалены вместе с томами.

`docker compose ps` (2026-12-17T11:28:04Z):
```
SERVICE      STATUS
account      Up 54 seconds (healthy)
catalog      Up 48 seconds (healthy)
grafana      Up 59 seconds
mailpit      Up 59 seconds (healthy)
minio        Up 59 seconds (healthy)
nginx        Up 59 seconds (healthy)
order        Up 48 seconds (healthy)
payment      Up 48 seconds (healthy)
postgres     Up 59 seconds (healthy)
prometheus   Up 59 seconds
rabbitmq     Up 59 seconds (healthy)
redis        Up 59 seconds (healthy)
```
