# AT-RES-03 — шаги и наблюдения (повторный прогон)

Исполнитель: tester-chaos, 2026-12-17, коммит c511ee2. Стенд S1, compose-проект `bloomytest`.
Отклонение от предусловий: стенд не пересоздавался. `JWT_PRIVATE_KEY` задан в окружении стенда (файл окружения координатора).
Покупатель `retest-res03-191750@test.bloomy` / `Bloomy2026` — `register-buyer.sh` в 19:17:50Z.

## До начала
19:17:49Z `docker compose ps` — `00-compose-ps-before.txt`: все Up, с healthcheck — healthy.

## Шаг 1. Вход и GET /api/orders
- 19:17:50Z `POST /api/account/login` → HTTP 200, токен (`02-POST-account_login.txt`).
- 19:17:50Z `GET /api/orders` с токеном → HTTP 200, `[]` (`03-GET-orders.txt`).

## Шаг 2. docker compose stop account
19:17:55Z → Stopped, `account Exited (0)`. Файл `04-stop-account.txt`.

## Шаг 3. POST /api/account/login (account остановлен)
- 19:17:56Z две попытки curl: 503 за 0,200 с и 503 за 0,005 с (`05-login-timing.txt`).
- 19:17:56Z `api.sh POST /api/account/login` → **HTTP 503**, X-Request-ID `12d7316579e8fbb1216e3986a54f412b`, тело `{"error":{"code":"service_unavailable","message":"the service is not available, try again later"}}` (`06-POST-account_login.txt`).
- В логе nginx (`10-logs-nginx.txt`) три строки `POST /api/account/login` со `status 503` и пустым `upstream`.

## Шаг 4. С токеном из шага 1 (account остановлен)
- 19:18:00Z `GET /api/catalog/items` → **HTTP 200** (`07-GET-catalog_items.txt`).
- 19:18:00Z `GET /api/orders` → **HTTP 200**, `[]` (`08-GET-orders.txt`).
- Повтор curl: catalog 200 за 0,0035 с, orders 200 за 0,0026 с (`09-token-timing.txt`).
- В это время `account Exited (0)`. Лог order с 19:17:45Z — `10-logs-order.txt` (3 строки, ошибок нет).

## Шаг 5. docker compose start account
19:18:05Z `docker compose start account`, healthy в 19:18:12Z (`11-start-account.txt`).
19:18:16Z `POST /api/account/login` → **HTTP 200**, новый токен (`13-POST-account_login.txt`); с ним `GET /api/account/me` → 200, роль buyer (`14-GET-account_me.txt`), `GET /api/orders` → 200 (`15-GET-orders.txt`). Лог account после старта — `16-logs-account.txt`.

## Вернуть стенд
Account запущен, healthy. Флаги оплаты 19:18:20Z: `{"payment_fail":false,"payment_slow":false}`.
`docker compose ps` (19:18:20Z, `99-compose-ps-after.txt`):
```
SERVICE             STATUS
account             Up 14 seconds (healthy)
catalog             Up 33 minutes (healthy)
grafana             Up 34 minutes
mailpit             Up 34 minutes (healthy)
minio               Up 34 minutes (healthy)
nginx               Up 33 minutes (healthy)
order               Up 33 minutes (healthy)
payment             Up About a minute (healthy)
postgres            Up 34 minutes (healthy)
postgres-exporter   Up 33 minutes
prometheus          Up 34 minutes
rabbitmq            Up 34 minutes (healthy)
redis               Up 34 minutes (healthy)
redis-exporter      Up 33 minutes
```
