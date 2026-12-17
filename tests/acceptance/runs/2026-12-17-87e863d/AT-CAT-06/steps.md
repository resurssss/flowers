# AT-CAT-06 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17. Стенд bloomytest (шлюз в профиле нагрузки).
Токены: покупатель `at-cat-06@test.bloomy` (register-buyer.sh), florist и admin (login.sh).
Целевой товар для изменений: Мягкая игрушка `0b0e0000-0000-4000-8000-000000000406`.
Тело создания товара: `{"type":"addon","name":"AT-CAT-06 test","description":"rbac","price":1000,"attributes":{}}`.
Тело флагов: `{"decline_all":true}` (имя поля не совпадает с реальными `payment_fail`/`payment_slow`; запрос отклонён до разбора тела).
Заказ админа: 1 тюльпан, самовывоз, завтра, 13-16, `Idempotency-Key: at-cat-06-admin-<время>`.

## Контроль «до»

| Запрос | Код | Наблюдение | Файл |
| --- | --- | --- | --- |
| admin GET /api/catalog/admin/items?type=addon | 200 | 6 дополнений, у каждого stock 500, is_active true | 01-GET-catalog_admin_items_type_addon.txt |
| admin GET /api/payment/flags | 200 | `{"payment_fail":false,"payment_slow":false}` | 02-GET-payment_flags.txt |

## Шаги 1–5

| Шаг | Роль | Запрос | Код | Тело ответа | Файл |
| --- | --- | --- | --- | --- | --- |
| 1 | buyer | POST /api/catalog/items | 403 | forbidden, not enough rights | 03-POST-catalog_items.txt |
| 1 | buyer | PUT /api/catalog/items/…406/stock `{"stock":1}` | 403 | forbidden | 04-PUT-…_stock.txt |
| 1 | buyer | PUT /api/payment/flags | 403 | forbidden | 05-PUT-payment_flags.txt |
| 1 | buyer | GET /api/catalog/admin/items | 403 | forbidden | 06-GET-catalog_admin_items.txt |
| 2 | florist | POST /api/catalog/items | 403 | forbidden | 07-POST-catalog_items.txt |
| 2 | florist | DELETE /api/catalog/items/…406 | 403 | forbidden | 08-DELETE-…406.txt |
| 2 | florist | PUT /api/payment/flags | 403 | forbidden | 09-PUT-payment_flags.txt |
| 3 | admin | PUT /api/catalog/items/…406/stock `{"stock":1}` | 403 | forbidden | 10-PUT-…_stock.txt |
| 3 | admin | POST /api/orders/00000000-0000-4000-8000-0000000000aa/advance | 403 | forbidden | 11-POST-orders_…_advance.txt |
| 3 | admin | POST /api/orders (с Idempotency-Key) | 403 | forbidden | 12-POST-orders.txt |
| 4 | без токена | GET /api/orders | 401 | unauthorized, token is missing or expired | 13-GET-orders.txt |
| 4 | без токена | GET /api/catalog/admin/items | 401 | unauthorized | 14-GET-catalog_admin_items.txt |
| 4 | без токена | GET /api/account/me | 401 | unauthorized | 15-GET-account_me.txt |
| 5 | `abc.def.ghi` | GET /api/orders | 401 | unauthorized | 16-GET-orders.txt |
| 5 | `abc.def.ghi` | GET /api/catalog/admin/items | 401 | unauthorized | 17-GET-catalog_admin_items.txt |
| 5 | `abc.def.ghi` | GET /api/account/me | 401 | unauthorized | 18-GET-account_me.txt |

## Контроль «после»

| Запрос | Код | Наблюдение | Файл |
| --- | --- | --- | --- |
| admin GET /api/catalog/admin/items?type=addon | 200 | тело совпадает с 01 побайтно (diff пуст): 6 дополнений, stock 500, is_active true | 19-GET-catalog_admin_items_type_addon.txt |
| admin GET /api/payment/flags | 200 | `{"payment_fail":false,"payment_slow":false}` | 20-GET-payment_flags.txt |
| sql catalog: товаров с именем `AT-CAT-06%` | — | 0 | sql-no-new-item.txt |
| sql order: заказ `…0000000000aa` | — | 0 строк (такого заказа нет) | sql-advance-order.txt |

Сводная таблица кодов (вывод скрипта): см. выше; X-Request-ID каждого запроса — в заголовках файлов.
