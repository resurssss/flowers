Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh` в этой папке. `steps.md` использован как указатель. Пион `0b0e0000-0000-4000-8000-000000000106`, заказ `985abcf7-382d-4d51-9831-ae9e9ab671df`.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1 (подготовка): `stock` 10 | `01-PUT-…106_stock.txt`: `HTTP 200`, `"stock":10,"reserved":0` | да |
| Шаг 2 (подготовка): заказ на 8 пионов, 202, ждёт оплаты | `02-POST-orders.txt`: `HTTP 202`, `"status":"awaiting_payment"`, `"qty":8` | да |
| Шаг 3: `stock` = 10, `reserved` = 8 | `03-GET-catalog_admin_items_type_flower.txt`: пион `"stock":10,"reserved":8` | да |
| Шаг 4: 409 `stock_reserved` | `04-PUT-…106_stock.txt`: `HTTP 409`, `{"error":{"code":"stock_reserved","message":"В резерве под заказы 8 шт., остаток не может быть меньше"}}` | да |
| Шаг 4: остаток остался 10 | `05-GET-…type_flower.txt`: пион `"stock":10,"reserved":8`, version 6, как в 03 | да |
| Шаг 5: заказ отменён | `06-…pay_decline.txt`: `HTTP 200`, `"status":"cancelled"`; `07-GET-orders_985abcf7….txt`: `"cancelled"` | да |
| Шаг 6: 200, `stock` = 5, `reserved` = 0 | `09-PUT-…106_stock.txt`: `HTTP 200`, `"stock":5,"reserved":0`; `10-GET-…type_flower.txt`: пион `"stock":5,"reserved":0` | да |

## Замечания

- Перед шагом 6 резерв освобождён: `08-GET-…type_flower.txt` показывает пион `"stock":10,"reserved":0`.
- Стенд общий, но значения совпали точно (10/8 → 10/0 → 5/0), так что чужих резервов на пионах в это время не было.
- Остаток пиона вернули: `restore-stock.txt` — `stock=500 HTTP 200`.
