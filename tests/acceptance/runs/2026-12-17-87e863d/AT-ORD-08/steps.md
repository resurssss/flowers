# AT-ORD-08 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Время: 2026-12-17 ~14:02 МСК.
Покупатель: `at-ord-08@test.bloomy`; флорист — `login.sh florist`. Флорист двигал только заказы A, B, C ниже (по id).
Заказы по 1 тюльпану, 2026-12-18, слот 13-16, уникальные `Idempotency-Key` (`ord08-a|b|c-<ts>`):
A = `4bbc765e-bf41-4225-afdf-7950fba8e081` (доставка), B = `0bc81357-9702-4fd9-8050-b1a6e085d294` (доставка), C = `61fbe3c5-2481-410b-82a1-9abfaf3ea429` (самовывоз).

## Подготовка

| Запрос | Код | Ключевые поля | Файл |
| --- | --- | --- | --- |
| `POST /api/orders` A, B, C | 202 ×3 | `awaiting_payment` | `01-` – `03-POST-orders.txt` |
| `POST /api/orders/{A,B,C}/pay/confirm` | 200 ×3 | `paid` (A, B — delivery, C — pickup) | `04-` – `06-…_pay_confirm.txt` |

## Шаги

| Шаг | Запрос | Код | Ключевые поля | Файл |
| --- | --- | --- | --- | --- |
| 1 | Флорист `advance` A ×2 | 200, 200 | `assembling`, затем `assembled` | `07-`, `08-…_advance.txt` |
| 1 | Покупатель `POST /api/orders/{A}/cancel` | 200 | `cancelled`, `refund_status` `pending` | `09-…_cancel.txt` |
| 2 | Флорист `advance` B ×3 | 200 ×3 | `assembling`, `assembled`, `handed_over` | `10-` – `12-…_advance.txt` |
| 2 | Покупатель `cancel` B | 409 | `cancel_not_allowed` | `13-…_cancel.txt` |
| 2 | Покупатель `GET` B | 200 | `handed_over`, `refund_status` `none` | `14-GET-orders_0bc81357….txt` |
| 3 | Флорист `advance` C ×3 | 200 ×3 | `assembling`, `assembled`, `picked_up` | `15-` – `17-…_advance.txt` |
| 3 | Покупатель `cancel` C | 409 | `cancel_not_allowed` | `18-…_cancel.txt` |
| 3 | Покупатель `GET` C | 200 | `picked_up`, `refund_status` `none` | `19-GET-orders_61fbe3c5….txt` |
| 1 (итог) | Покупатель `GET` A через ~5 с после всего | 200 | `cancelled`, `refund_status` `refunded` | `20-GET-orders_4bbc765e….txt` |
