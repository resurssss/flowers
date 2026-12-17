# AT-CAT-05 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала (11:16:34Z): `00-compose-ps-before.txt` — все сервисы Up, healthy.

## Шаг 1. Прогрев кеша
- 11:16:34Z `api.sh GET /api/catalog/items/0b0e…108` → HTTP 200, `price` 18000, `version` 40, X-Request-ID `eba6f42ad679b707c29a925fc5db8edd`. `02-GET-catalog_items_….txt`.
- Второй GET — первым действием скрипта шага 2 (11:16:35.10Z, в логе catalog correlation_id `382eb6d2…`), `price` 18000 (строка «before» в `03-step2-poll-timeline.txt`).
- Ошибка исполнения: первый вызов api.sh для прогрева упал на стороне curl (`option : blank argument`, лишний пустой аргумент `-w ''`), запрос не ушёл. Поэтому файл прогрева один.

## Шаг 2. PUT цены +1000 и опрос
- 11:16:35.108Z админ `PUT /api/catalog/items/0b0e…108` (та же карточка: type, name, description, attributes; `price` 19000) → 200 за 0,003 с, X-Request-ID `1d00ec327f8d0ec75ed9e0092a17c52f`, в ответе `price` 19000.
- Первый GET после ответа PUT (11:16:35.110Z, +0,000 с) → 200, `price` 19000. Опрос остановлен на первом же запросе. `03-step2-poll-timeline.txt`.
- В логе catalog строка «shop window cache dropped» для тюльпана (`version` 41, correlation_id PUT) — в 11:16:36.061Z, то есть примерно через 1 с после PUT и после того, как GET уже вернул новую цену (`08-logs-catalog.txt`).
- Ключи Redis перед остановкой (11:16:46Z, `redis-cli --scan --pattern 'catalog:*'`): только `catalog:v1:items:all`. `05-redis-keys-before-stop.txt`.

## Базовые времена (с Redis, после шага 2)
- 11:16:46Z 10 × `GET /api/catalog/items`: все 200, 0,0012–0,0075 с (9 из 10 — до 0,004 с); тела одинаковые (md5 `03353bb0…`). `04-baseline-times-with-redis.txt`.

## Шаг 3. docker compose stop redis
- 11:16:47Z `docker compose stop redis` → Stopped (меньше 1 с). `06-stop-redis.txt`.

## Шаг 4. 10 × GET без Redis
- 11:16:47Z: все 10 — HTTP 200; время 1,166 с (первый), остальные 0,849–0,880 с. Тела одинаковые между собой и с базовыми (md5 `03353bb0…`). `07-step4-times-redis-stopped.txt`.

## Шаг 5. Логи catalog
- 11:17:00Z `docker compose logs --since 2m catalog` → `08-logs-catalog.txt` (80 строк).
- WARN: 10 × «cache unavailable, reading the database» и 10 × «cannot fill the cache», key `catalog:v1:items:all`, error `dial tcp: lookup redis on 127.0.0.11:53: no such host`. Между парой строк одного запроса ≈ 0,43 с (например 11:16:48.221Z и 11:16:48.647Z).
- Строк с `panic`: 0. ERROR: 0. Сервис catalog в 11:17:00Z — `Up 23 minutes (healthy)` (не перезапускался).

## Шаг 6. docker compose start redis, 10 × GET
- 11:17:10Z `docker compose start redis`; healthy в 11:17:15Z (5 с). `09-start-redis.txt`.
- 11:17:15Z 10 × `GET /api/catalog/items`: все 200, 0,0013–0,0038 с; тела те же (md5 `03353bb0…`). `10-step6-times-redis-started.txt`.
- WARN/ERROR в логах catalog после 11:17:00Z: 0.

## Шаг 7. Вернуть цену
- 11:17:20Z админ `PUT /api/catalog/items/0b0e…108` с `price` 18000 → HTTP 200, X-Request-ID `dffcb6c413536a9dc62d6ba5de348408`. `11-PUT-….txt`.
- `GET /api/catalog/items/0b0e…108` → 200, `price` 18000. `12-GET-….txt`.

## Вернуть стенд
Redis запущен и healthy, цена тюльпана 18000 (исходная).

`docker compose ps` (2026-12-17T11:17:38Z):
```
SERVICE      STATUS
account      Up 24 minutes (healthy)
catalog      Up 24 minutes (healthy)
grafana      Up 24 minutes
mailpit      Up 24 minutes (healthy)
minio        Up 24 minutes (healthy)
nginx        Up 5 minutes (healthy)
order        Up 24 minutes (healthy)
payment      Up 24 minutes (healthy)
postgres     Up 24 minutes (healthy)
prometheus   Up 5 minutes
rabbitmq     Up 24 minutes (healthy)
redis        Up 28 seconds (healthy)
```
