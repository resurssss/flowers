# AT-RES-03 — steps

Исполнитель: tester-chaos. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение: стенд не пересоздавался перед кейсом. До начала: `00-compose-ps-before.txt` — все сервисы Up, healthy. `JWT_PRIVATE_KEY` задан (env.sh стенда).
Покупатель `at-res-03@test.bloomy` зарегистрирован `register-buyer.sh` перед шагом 1.

## Шаг 1. Вход, GET /api/orders
- 11:20:54Z `POST /api/account/login` → HTTP 200, токен; X-Request-ID `cc21344da430637def7f0404e93207b2`. `02-POST-account_login.txt`.
- 11:20:54Z `GET /api/orders` (токен) → HTTP 200 `[]`. `03-GET-orders.txt`.

## Шаг 2. docker compose stop account
- 11:20:54Z → Stopped. `03-stop-account.txt`.

## Шаг 3. POST /api/account/login
- Запрос отправлен в 11:20:54Z, ответ в 11:21:54Z: **HTTP 504 Gateway Time-out** (страница nginx), X-Request-ID `f3921c36d211b6eff02166689041f471`. `05-POST-account_login.txt` (время в файле — момент записи, 11:21:54Z).
- Лог nginx (`09-logs-nginx.txt`): `upstream timed out (110: Operation timed out) while connecting to upstream … upstream: "http://172.18.0.10:8080/account/login"`; строка доступа: status 504, `request_time` 60.007.

## Шаг 4. С токеном: каталог и заказы
- 11:21:54Z `GET /api/catalog/items` → HTTP 200 (список товаров). `06-GET-catalog_items.txt`.
- 11:21:54Z `GET /api/orders` → HTTP 200 `[]`. `07-GET-orders.txt`.
- Дополнительно (вне шагов кейса) 11:21:54Z `GET /api/account/me` → HTTP 502 Bad Gateway за 0,004 с; в логе nginx `account could not be resolved (3: Host not found)`. `08-GET-account_me.txt`, `09-logs-nginx.txt`.

## Шаг 5. docker compose start account
- 11:22:03Z `docker compose start account`, healthy в 11:22:09Z. `10-start-account.txt`.
- `POST /api/account/login` → HTTP 200, токен, менее 1 с (11:22:09Z); X-Request-ID `077f903c311fbf9b2954057acc0303f4`. `11-POST-account_login.txt`.

## Вернуть стенд
Account запущен и healthy.

`docker compose ps` (2026-12-17T11:22:21Z):
```
SERVICE      STATUS
account      Up 17 seconds (healthy)
catalog      Up 3 minutes (healthy)
grafana      Up 29 minutes
mailpit      Up 29 minutes (healthy)
minio        Up 29 minutes (healthy)
nginx        Up 10 minutes (healthy)
order        Up 28 minutes (healthy)
payment      Up 2 minutes (healthy)
postgres     Up 29 minutes (healthy)
prometheus   Up 10 minutes
rabbitmq     Up 29 minutes (healthy)
redis        Up 5 minutes (healthy)
```
