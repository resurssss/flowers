Вердикт: Pass

Проверяющий: test-oracle. Источник ожиданий: `tests/acceptance/cases/AT-ORD-06.md`. Браузера не было: шаги «на сайте» выполнены через API; скриншотов нет.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Заказ «Отменён» через `payment_timeout` | `05-GET-orders_96243557….txt` (11:06:30Z): `"status":"cancelled"`, `"cancel_reason":"payment_timeout"`, history `awaiting_payment → payment_timeout → cancelled` (actor system, 11:05:28Z); `06-sql-after-timeout.txt`: `cancelled \| payment_timeout`; `04-GET-orders_limit_200.txt`: в «Моих заказах» `cancelled` | да |
| Платёж `voided` | `06-sql-after-timeout.txt`: `voided \| 64000`, updated_at 11:05:28.378Z | да |
| Резерв `released` | `06-sql-after-timeout.txt`: `released`; остаток эустомы 500, как до заказа (`01-…`) | да |
| «Оплатить» после таймаута — 409 `pay_not_allowed` | `07-POST-orders_…_pay_confirm.txt`: HTTP 409, `"code":"pay_not_allowed"` | да |

## Замечания

- Заказ создан в 11:00:25.281Z, отменён в 11:05:28.380Z, то есть через ~5 мин 3 с. Проверка через 5 мин 30 с прошла в 11:06:30Z.
- Отображение «Отменён» на сайте не проверено, браузера нет.
