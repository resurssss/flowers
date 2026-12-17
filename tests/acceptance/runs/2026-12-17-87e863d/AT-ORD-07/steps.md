# AT-ORD-07 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от плана: браузера (Playwright MCP) на машине нет. Шаги «на сайте» выполнены через API вместо браузера — теми же запросами, что шлёт сайт: оформление `POST /api/orders`, «Оплатить» `POST /api/orders/<id>/pay/confirm`, «Отменить заказ» `POST /api/orders/<id>/cancel` (причина отмены сайтом на сервер не отправляется), обновление карточки `GET /api/orders/<id>`. Скриншотов нет.
Параллельно на тюльпанах работали другие агенты; сверка остатка — по замерам вокруг своих действий и по резерву своего заказа.

Покупатель `at-ord-07@test.bloomy` (register-buyer.sh). Заказ `42ceecc6-dfed-4620-8c08-a0cfa1925acc`.

## Шаг 1. Остаток тюльпанов
- 10:59:52Z: Тюльпан stock 476. `02-sql-tulip-before.txt`.
- 10:59:52Z: `sum(bloomy_order_refunds_total)` = 2. `01-prom-refunds-before.txt`.

## Шаг 2. Оформить и оплатить (через API вместо браузера)
- `POST /api/orders` (тюльпан × 10, Крафт S, лента Коралловая, `pickup`, новый Idempotency-Key) → HTTP 202, X-Request-ID `d2acd8f063cd5267f94e9769cdbcd21d`. `03-POST-orders.txt`.
- `POST /api/orders/42ceecc6-…/pay/confirm` → HTTP 200, `status` `paid`, X-Request-ID `54493ccaff8f05591abbbf62b7bd02a9`. `04-POST-orders_…_pay_confirm.txt`.
- 10:59:56Z: Тюльпан stock 466, резерв заказа `confirmed`. `05-sql-tulip-after-pay.txt`.

## Шаг 3. «Отменить заказ» (через API вместо браузера)
- `POST /api/orders/42ceecc6-…/cancel` → HTTP 200, X-Request-ID `66318261ebe0ce52ce7842ace3341dd6`. Тело: `status` `cancelled`, `refund_status` `pending`, `cancel_reason` `buyer_cancelled`, `total` 180000. `06-POST-orders_…_cancel.txt`. (По коду сайта при `refund` = `pending` тост «Заказ № … отменён, возврат оформлен».)

## Шаг 4. Через 5 с обновить карточку
- `GET /api/orders/42ceecc6-…` → HTTP 200, X-Request-ID `496744787dd46845cbae275b8c3189da`: `status` `cancelled`, `refund_status` `refunded`, `version` 5, `updated_at` 10:59:56.425Z. `history`: `""→reserving` (buyer) 10:59:52.974, `reserving→awaiting_payment` (system) 10:59:52.977, `awaiting_payment→paid` (system) 10:59:53.036, `paid→cancelled` (buyer) 10:59:56.291. `07-GET-orders_….txt`.

## Шаг 5. SQL
`08-sql-after-cancel.txt` (11:00:03Z):
- orders: `cancelled | refunded | buyer_cancelled`.
- payments: `refunded | 180000`.
- Тюльпан stock 476 (на шаге 1 было 476; после оплаты 466).
- резерв заказа: `released`.

## Шаг 6. Метрика
- `sum(bloomy_order_refunds_total)`: 2 (10:59:52Z) → 3 (11:00:03Z). `09-prom-refunds-after.txt`. Счётчик общий для стенда.
