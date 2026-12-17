# AT-CAT-04 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17 ~11:00 UTC. Стенд bloomytest. Покупатель `at-cat-04@test.bloomy`; florist и admin — login.sh. Пион `0b0e0000-0000-4000-8000-000000000106`.

| Шаг | Роль | Запрос | Код | Ключевые поля ответа | Файл |
| --- | --- | --- | --- | --- | --- |
| 1 | florist | PUT /api/catalog/items/{пион}/stock `{"stock":10}` | 200 | stock 10, reserved 0 | 01-PUT-…_stock.txt |
| 2 | buyer | POST /api/orders: 8 пионов, pickup, 2026-12-18, 13-16, `Idempotency-Key: at-cat-04-<время>` | 202 | id `985abcf7-382d-4d51-9831-ae9e9ab671df`, status `awaiting_payment` | 02-POST-orders.txt |
| 3 | admin | GET /api/catalog/admin/items?type=flower | 200 | пион: stock 10, reserved 8 | 03-GET-catalog_admin_items_type_flower.txt |
| 4 | florist | PUT …/stock `{"stock":5}` | 409 | `{"error":{"code":"stock_reserved","message":"В резерве под заказы 8 шт., остаток не может быть меньше"}}` | 04-PUT-…_stock.txt |
| 4 (контроль) | admin | GET /api/catalog/admin/items?type=flower | 200 | пион: stock 10, reserved 8 | 05-GET-catalog_admin_items_type_flower.txt |
| 5 | buyer | POST /api/orders/985abcf7…/pay/decline | 200 | status `cancelled`, cancel_reason `payment_failed` | 06-POST-orders_…_pay_decline.txt |
| 5 (контроль, через 4 с) | buyer | GET /api/orders/985abcf7… | 200 | status `cancelled` | 07-GET-orders_….txt |
| 5 (контроль) | admin | GET /api/catalog/admin/items?type=flower | 200 | пион: stock 10, reserved 0 | 08-GET-catalog_admin_items_type_flower.txt |
| 6 | florist | PUT …/stock `{"stock":5}` | 200 | stock 5, reserved 0, version 8 | 09-PUT-…_stock.txt |
| 6 (контроль) | admin | GET /api/catalog/admin/items?type=flower | 200 | пион: stock 5, reserved 0 | 10-GET-catalog_admin_items_type_flower.txt |

## Вернуть стенд

`tests/acceptance/tools/seed-stock.sh 500 0b0e0000-0000-4000-8000-000000000106` → HTTP 200, остаток пиона 500 (restore-stock.txt).
