# AT-ORD-01 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от плана: браузера (Playwright MCP) на машине нет. Шаги «на сайте» выполнены через API вместо браузера — теми же запросами, что шлёт сайт (`frontend/index.html`: `orderBody()`/`pay()` → `POST /api/orders` с `Idempotency-Key`; промокод → `POST /api/orders/promo/check`; слоты → `GET /api/orders/slots`; кнопка «Оплатить» → `POST /api/orders/<id>/pay/confirm`; «Мои заказы» → `GET /api/orders?limit=200`, карточка → `GET /api/orders/<id>`). Скриншотов нет.
Параллельно на тех же товарах работали другие агенты: остаток тюльпанов в начале кейса был 495, а не 500; метрика `bloomy_orders_paid_total` общая для всех заказов стенда.

Покупатель `at-ord-01@test.bloomy` (register-buyer.sh), id `9cdf45ec-d833-4e9b-b45e-4d90161ada0c` — `01-GET-account_me.txt`.

## Шаг 1. Сборка букета (через API вместо браузера)
Состав: Тюльпан `…108` × 15, упаковка Крафт `…201` размер `S` (сайт ставит S при ≤ 15 цветов), лента Коралловая `…301`, открытка `…401` с текстом 50 символов «С днём рождения! Пусть этот год будет ярким, тёплы».

## Шаг 2. LOVE10, доставка, слот, «Оформить» (через API вместо браузера)
- `POST /api/orders/promo/check {"code":"LOVE10"}` → HTTP 200 `{"percent":10}`, X-Request-ID `8e7144d424b812f23133833ed2d55386`. `02-POST-orders_promo_check.txt`.
- `GET /api/orders/slots?date=2026-12-18` → HTTP 200, все 4 слота `available:true`. `03-GET-orders_slots_date_2026_12_18.txt`.
- До оформления: `sum(bloomy_orders_paid_total)` = 6 (10:58:14Z) — `04-prom-before.txt`; тюльпаны stock 495 (10:58:15Z, 10:58:23Z) — `05-…`, `06-sql-tulip-before-post.txt`.
- `POST /api/orders` (delivery, адрес «Санкт-Петербург, Невский пр., 28», дата 2026-12-18, слот `13-16`, `promo_code` LOVE10, новый Idempotency-Key) → HTTP 202, X-Request-ID `214b3059cc5192aee09025f988618209`. Тело: `status` `awaiting_payment`, `id` `272d31c5-69a4-4382-bd19-fb34890aeb61`, `items_total` 270000, `discount` 27000, `delivery_price` 30000, `total` 273000. `07-POST-orders.txt`.
- Резерв в catalog (10:58:32Z): `active`, `expires_at` 11:13:23Z, позиции 108×15, 201×1, 301×1, 401×1 — `08-sql-reservation-before-pay.txt`. Остаток тюльпанов в 10:58:33Z: 495 — `09-sql-tulip-before-pay.txt`.

## Шаг 3. «Оплатить» на странице СБП (через API вместо браузера)
- `POST /api/orders/272d31c5-…/pay/confirm` → HTTP 200, `status` `paid`, `version` 3, X-Request-ID `201584b726ccc628c23756ab8ce4c1f5`. `10-POST-orders_…_pay_confirm.txt`.
- Через 3 с (10:58:36Z): тюльпаны stock 480; резерв заказа `confirmed`. `11-sql-tulip-after-pay.txt`.
- `sum(bloomy_orders_paid_total)` = 9 (10:58:36Z). `12-prom-after.txt`. Между замерами платили и заказы других агентов, разница 6 → 9 = 3 не относится только к этому заказу.
- В ответе pay/confirm поле `updated_at` осталось `2026-12-17T10:58:23.415591Z` (как при создании), хотя `version` выросла с 2 до 3 и статус сменился.

## Шаг 4. «Мои заказы» и карточка (через API вместо браузера)
- `GET /api/orders?limit=200` → HTTP 200, первый заказ — `272d31c5-…`, `status` `paid`. `13-GET-orders_limit_200.txt`.
- `GET /api/orders/272d31c5-…` → HTTP 200, `status` `paid`, суммы те же. `14-GET-orders_….txt`.

## Шаг 5. Флорист: склад, тюльпаны (через API вместо браузера)
- `GET /api/catalog/items` с токеном флориста (`login.sh florist`) → HTTP 200, Тюльпан: `stock` 480, `reserved` 1 (резерв не этого заказа — его резерв уже `confirmed`). `15-GET-catalog_items.txt`.
- Изменение остатка вокруг оплаты своего заказа: 495 → 480 (−15).

## Шаг 6. SQL
`16-sql-order-payment.txt` (10:58:42Z):
- order: `paid | 270000 | 27000 | 30000 | 273000`.
- payment: `succeeded | 273000`.
- Расчёт по ценам каталога: 15 × 18000 + Крафт 0 + Коралловая 0 (+ открытка 0) = 270000; floor(270000 × 0,1) = 27000; 270000 − 27000 + 30000 = 273000.

## Шаг 7. Метрика
- До шага 2: 6; после шага 3: 9 (см. выше; счётчик общий для стенда, параллельные кейсы тоже платили).
