Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh` и SQL в этой папке и повторный SQL только на чтение (catalog, order, account). `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1, buyer: `POST /api/catalog/items` — 403 | `03-POST-catalog_items.txt`: `HTTP 403`, `"code":"forbidden"` | да |
| buyer: `PUT …/406/stock` — 403 | `04-PUT-…_stock.txt`: `HTTP 403` | да |
| buyer: `PUT /api/payment/flags` — 403 | `05-PUT-payment_flags.txt`: `HTTP 403` | да |
| buyer: `GET /api/catalog/admin/items` — 403 | `06-GET-catalog_admin_items.txt`: `HTTP 403` | да |
| Шаг 2, florist: `POST /api/catalog/items` — 403 | `07-POST-catalog_items.txt`: `HTTP 403` | да |
| florist: `DELETE …/406` — 403 | `08-DELETE-…406.txt`: `HTTP 403` | да |
| florist: `PUT /api/payment/flags` — 403 | `09-PUT-payment_flags.txt`: `HTTP 403` | да |
| Шаг 3, admin: `PUT …/406/stock` — 403 | `10-PUT-…_stock.txt`: `HTTP 403` | да |
| admin: `POST /api/orders/{id}/advance` — 403 | `11-POST-orders_…aa_advance.txt`: `HTTP 403` | да |
| admin: `POST /api/orders` с Idempotency-Key — 403 | `12-POST-orders.txt`: `HTTP 403` | да |
| Шаги 1–3: ничего не изменилось | `01-` и `19-GET-catalog_admin_items_type_addon.txt`: тела совпадают побайтно (сверено `diff`), у игрушки `…406` `stock` 500, `is_active` true, version 3; `02-`/`20-GET-payment_flags.txt`: `{"payment_fail":false,"payment_slow":false}` до и после; `sql-no-new-item.txt`: 0. Повторный SQL проверяющего: `…406` stock 500, active, version 3; ключей `at-cat-06%` в `idempotency_keys` 0, то есть заказ админа не создан | да |
| Шаг 4, без токена: три запроса — 401 | `13-GET-orders.txt`, `14-GET-catalog_admin_items.txt`, `15-GET-account_me.txt`: все `HTTP 401`, `"code":"unauthorized"` | да |
| Шаг 5, токен `abc.def.ghi`: три запроса — 401 | `16-`, `17-`, `18-…`: все `HTTP 401` | да |

## Замечания

- Тело `PUT /api/payment/flags` было `{"decline_all":true}`, а настоящие поля называются `payment_fail`/`payment_slow`. 403 вместо 400 показывает, что права проверяются до разбора тела, так что кейс проверен. Но запрос с правильным телом от buyer или florist не отправлялся.
- Для `advance` админ указал несуществующий заказ `…0000000000aa`. 403 вместо 404 показывает, что роль проверяется раньше поиска заказа.
