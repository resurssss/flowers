Вердикт: Pass

Проверяющий: test-oracle. Источник ожиданий: `tests/acceptance/cases/AT-ORD-07.md`. Браузера не было: шаги «на сайте» выполнены через API; скриншотов нет. Стенд общий.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 3: статус «Отменён», возврат в процессе | `06-POST-orders_42ceecc6…_cancel.txt`: HTTP 200, `"status":"cancelled","refund_status":"pending"`, `"cancel_reason":"buyer_cancelled"` | да |
| Шаг 4: `refund_status` = `refunded` | `07-GET-orders_42ceecc6….txt` (11:00:01Z): `"status":"cancelled","refund_status":"refunded"`; `08-sql-after-cancel.txt`: `cancelled \| refunded \| buyer_cancelled` | да |
| Шаг 5: платёж `refunded` | `08-sql-after-cancel.txt`: `refunded \| 180000` | да |
| Остаток тюльпанов равен запомненному на шаге 1 | `02-sql-tulip-before.txt`: 476; `05-…` после оплаты: 466; `08-…` после отмены: 476, резерв `released` | да |
| Метрика `bloomy_order_refunds_total` выросла на 1 | `01-prom-refunds-before.txt`: 2 → `09-prom-refunds-after.txt`: 3. Проверено только чтением: в `orders` 3 заказа с `refund_status<>'none'`, в окне 10:59:52–11:00:03 только этот (`42ceecc6…`, 10:59:56); текущее значение метрики 3 | да |

## Замечания

- Подписи на сайте («Отменён, деньги возвращены») на экране не проверены. Значения статусов в API правильные.
- Остаток сошёлся точно, хотя параллельно работали другие агенты: в окне 10:59:52–11:00:03 тюльпаны больше никто не трогал.
