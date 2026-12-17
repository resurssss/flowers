# AT-GW-02 — steps

Исполнитель: tester-chaos (кейс tester-api). Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от предусловий: стенд не пересоздавался перед кейсом (`make reset` не делался), работал после других кейсов прогона. Шлюз — с боевым `infrastructure/nginx/nginx.conf` (смонтирован в контейнер, проверено `grep limit_req` внутри: api 10r/s burst 20, order_create 2r/s burst 5, auth 30r/m burst 10). Все запросы — с хоста (в логе nginx client 192.168.65.1).

До начала (11:12:50Z): `00-compose-ps-before.txt` — все сервисы Up, healthy (у кого есть healthcheck).

## Предусловие
- 11:12:50Z `register-buyer.sh at-gw-02@test.bloomy` → токен получен (регистрация + код из Mailpit, 11:12:51Z). Затем пауза 25 с, чтобы восстановилась корзина зоны auth после регистрации.

## Шаг 1. 60 × GET /api/catalog/items
- 11:13:31Z, 60 запросов из 30 потоков (python ThreadPoolExecutor), все отправлены за 0,033 с.
- Коды: 200 × 21, 429 × 39. `01-step1-codes.txt` (код и смещение по каждому запросу).

## Шаг 2. 15 × POST /api/orders
- 11:13:35Z (через 3 с после шага 1), 15 запросов параллельно за 0,012 с, токен at-gw-02, у каждого свой `Idempotency-Key`, тело `{"bad":` (невалидный JSON).
- Коды: 400 × 6, 429 × 9. `02-step2-codes.txt`.

## Шаг 3. 50 × POST /api/account/login с неверным паролем
- 11:13:37Z, по одному запросу каждые 0,2 с, всего 10,3 с; email at-gw-02@test.bloomy, пароль WrongPass1.
- Коды: 401 × 16, 429 × 34. 401 получили запросы № 0–11 (первые 2,4 с), затем № 20, 30, 39, 49 (примерно раз в 2 с). `03-step3-codes.txt`.

## Шаг 4. Через минуту GET /api/catalog/items
- 11:14:53Z `api.sh GET /api/catalog/items` → HTTP 200, X-Request-ID `af5219c34fd43db051f4082df7e07cb0`. `05-GET-catalog_items.txt` (номер 05 — так пронумеровал api.sh).

## Логи nginx
- `docker compose logs --since 5m nginx` → `05-logs-nginx.txt`; строки `limiting requests` отдельно → `06-nginx-limiting-requests.txt`.
- Строк `limiting requests`: 82 — zone "api" 39, zone "auth" 34, zone "order_create" 9 (совпадает с числом 429 по шагам 1, 3, 2). Пример: `[warn] ... limiting requests, excess: 20.910 by zone "api", client: 192.168.65.1, ... "GET /api/catalog/items HTTP/1.1"`.

## Вернуть стенд
Кейс стенд не менял. После шага 4 подождано > 1 мин после последних 429 (последний 429 в 11:13:47Z, следующий кейс начат позже 11:15Z).

`docker compose ps` (11:15Z):
```
SERVICE      STATUS
account      Up 21 minutes (healthy)
catalog      Up 21 minutes (healthy)
grafana      Up 21 minutes
mailpit      Up 21 minutes (healthy)
minio        Up 21 minutes (healthy)
nginx        Up 2 minutes (healthy)
order        Up 21 minutes (healthy)
payment      Up 21 minutes (healthy)
postgres     Up 21 minutes (healthy)
prometheus   Up 2 minutes
rabbitmq     Up 21 minutes (healthy)
redis        Up 21 minutes (healthy)
```
