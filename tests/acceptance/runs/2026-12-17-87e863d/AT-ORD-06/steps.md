# AT-ORD-06 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от плана: браузера (Playwright MCP) на машине нет. Шаги «на сайте» выполнены через API вместо браузера — теми же запросами, что шлёт сайт: оформление `POST /api/orders`, «Мои заказы» `GET /api/orders?limit=200` и `GET /api/orders/<id>` для отменённых, «Оплатить» `POST /api/orders/<id>/pay/confirm`. Скриншотов нет.

Покупатель `at-ord-06@test.bloomy` (register-buyer.sh). Заказ `96243557-da0a-4d66-82b3-55f8e4872dbc`.

## Шаг 1. Оформить и ничего не нажимать (через API вместо браузера)
- 11:00:25Z, перед запросом: Эустома stock 500. `01-sql-eustoma-before.txt`.
- `POST /api/orders` (эустома × 2, Крафт S, лента Коралловая, `pickup`, новый Idempotency-Key) → HTTP 202, `status` `awaiting_payment`, X-Request-ID `fe732284d2137b04eecae4634ad9f9da`. `02-POST-orders.txt`.
- 11:00:25Z: orders `awaiting_payment` (created_at 11:00:25.281Z); payments `pending`, `amount` 64000; reservations `active`, `expires_at` 11:15:25Z. `03-sql-after-create.txt`.
- Запрос на оплату не отправлялся.

## Шаг 2. Через 5 мин 30 с — «Мои заказы» (через API вместо браузера)
- 11:06:2xZ `GET /api/orders?limit=200` → HTTP 200, заказ `96243557-…` `status` `cancelled`, X-Request-ID `f28b0b382b74361553e1db057489c4d9`. `04-GET-orders_limit_200.txt`.
- `GET /api/orders/96243557-…` → HTTP 200, X-Request-ID `6a47d529676895633f829bc0e5e64599`: `status` `cancelled`, `cancel_reason` `payment_timeout`, `refund_status` `none`; `history`: `""→reserving` 11:00:25.281, `reserving→awaiting_payment` 11:00:25.285, `awaiting_payment→payment_timeout` (system) 11:05:28.373, `payment_timeout→cancelled` (system) 11:05:28.380. `05-GET-orders_….txt`.

## Шаг 3. SQL с временем
`06-sql-after-timeout.txt` (11:06:30Z):
- orders: `cancelled | payment_timeout`, created_at 11:00:25.281Z, updated_at 11:05:28.380Z.
- payments: `voided | 64000`, updated_at 11:05:28.378Z.
- reservations: `released` (expires_at 11:15:25Z).
- Эустома stock 500.
- От создания до отмены: 5 мин 3,1 с.

## Нажатие «Оплатить» после таймаута (через API вместо браузера)
- `POST /api/orders/96243557-…/pay/confirm` → HTTP 409, `{"error":{"code":"pay_not_allowed","message":"the order is not waiting for payment"}}`, X-Request-ID `c526114a08d7a78b494f4440b7a4c7af`. `07-POST-orders_…_pay_confirm.txt`.
