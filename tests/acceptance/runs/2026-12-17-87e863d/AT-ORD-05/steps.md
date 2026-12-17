# AT-ORD-05 — steps

Исполнитель: tester-chaos (кейс tester-buyer + tester-staff). Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонения: стенд не пересоздавался перед кейсом. Браузера нет — шаги «на сайте» и «Админ: вкладка Оплата» выполнены через API вместо браузера теми же запросами, что шлёт `frontend/index.html` (`POST /api/orders` с `Idempotency-Key`; кнопка «Отклонить платёж» → `POST /api/orders/<id>/pay/decline`; флаги → `GET/PUT /api/payment/flags` с токеном админа). Скриншотов нет.

Покупатель `at-ord-05@test.bloomy` (register-buyer.sh, 11:15:27Z), админ — `login.sh admin`.
Состав заказа (`02-POST-orders.txt`): Пион `…106` × 3, Крафт S, лента Коралловая, самовывоз, 2026-12-18, слот 16-19.

## Шаг 0. Флаги до кейса
- 11:15:28Z `GET /api/payment/flags` (админ) → 200 `{"payment_fail":false,"payment_slow":false}`. `01-GET-payment_flags.txt`.

## Шаг 1. Заказ и «Отклонить платёж» (через API вместо браузера)
- 11:15:28Z `POST /api/orders` → HTTP 202, id `b93a8bbf-b791-4dde-b333-dd78c3c4d209`, `status` `awaiting_payment`, `total` 177300. X-Request-ID `c60d69d6ac68f86ec5b0dd1ac9106e80`. `02-POST-orders.txt`.
- 11:15:33Z `POST /api/orders/b93a8bbf-…/pay/decline` → HTTP 200, `status` `cancelled`, `cancel_reason` `payment_failed`, `version` 3. `03-…pay_decline.txt`.
- `GET /api/orders/b93a8bbf-…` → HTTP 200, `cancelled`. `04-GET-orders_b93a8bbf….txt`.
- SQL 11:15:37Z (`06-sql-payment-order1.txt`): payments — `failed | 177300`; orders — `cancelled | payment_failed`. Записи `succeeded` нет.

## Шаг 2. Резерв
- 11:15:41Z `sql.sh catalog "SELECT … FROM reservations WHERE order_id='b93a8bbf-…'"` → `released`. Остаток пиона 500. `05-sql-reservation-order1.txt` (первый запрос с колонкой `updated_at` вернул ошибку «column does not exist», повторён с `created_at`).

## Шаг 3. Включить payment_fail (через API вместо браузера)
- 11:15:46Z `PUT /api/payment/flags {"payment_fail":true}` (админ) → HTTP 200 `{"payment_fail":true,"payment_slow":false}`. `07-PUT-payment_flags.txt`.

## Шаг 4. Такой же заказ ещё раз
- 11:15:46Z `POST /api/orders` (то же тело, новый Idempotency-Key) → HTTP 402 Payment Required, тело `{"error":{"code":"payment_failed","message":"the payment was declined"},"order_id":"fb4e8094-38b8-4100-b2a7-aaf48ef8742a"}`, X-Request-ID `f99fa29e7696aebf01ff7d5bd5f6119c`. Ответ пришёл в ту же секунду (11:15:46Z до и после). `08-POST-orders.txt` — в строке «HTTP» кода нет (ошибка вызова: лишний `-w` перебил формат api.sh), код виден в строке заголовков `HTTP/1.1 402 Payment Required`.
- `GET /api/orders/fb4e8094-…` → HTTP 200, `cancelled`, `cancel_reason` `payment_failed`. `09-GET-orders_fb4e8094….txt`.
- SQL 11:15:55Z (`10-sql-order2.txt`): резерв `released`; payments `failed | 177300`; orders `cancelled | payment_failed`; остаток пиона 500.

## Шаг 5. Выключить флаг
- 11:15:56Z `PUT /api/payment/flags {"payment_fail":false}` → HTTP 200 `{"payment_fail":false,"payment_slow":false}`. `11-PUT-payment_flags.txt`.
- `GET /api/payment/flags` → HTTP 200 `{"payment_fail":false,"payment_slow":false}`. `12-GET-payment_flags.txt`.

## Вернуть стенд
`payment_fail` и `payment_slow` выключены (`12-GET-payment_flags.txt`). Оба заказа уже отменены, ожидающих оплаты нет.

`docker compose ps` (2026-12-17T11:16:13Z):
```
SERVICE      STATUS
account      Up 22 minutes (healthy)
catalog      Up 22 minutes (healthy)
grafana      Up 22 minutes
mailpit      Up 22 minutes (healthy)
minio        Up 22 minutes (healthy)
nginx        Up 3 minutes (healthy)
order        Up 22 minutes (healthy)
payment      Up 22 minutes (healthy)
postgres     Up 22 minutes (healthy)
prometheus   Up 3 minutes
rabbitmq     Up 22 minutes (healthy)
redis        Up 22 minutes (healthy)
```
