# AT-GW-03 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17. Стенд bloomytest. Покупатель `at-gw-03@test.bloomy`.

## Шаг 1. Создание заказа

`POST /api/orders` — 1 тюльпан (`…0108`), самовывоз, 2026-12-18, слот 13-16, `Idempotency-Key: at-gw-03-<время>`.
Ответ 202, `X-Request-ID: 5cd79170e39382d2640b169f3bf94e39`, заказ `8b0150b7-3752-4bdb-a702-8a30e4a4e873`, `status: awaiting_payment`, total 18000. Файл `01-POST-orders.txt`.

## Шаг 2. Оплата

`POST /api/orders/8b0150b7-…/pay/confirm` — 200, `X-Request-ID: 0bc853b142215d85aa66dfd60a2c6df0`, `status: paid`, version 3. Файл `02-POST-orders_…_pay_confirm.txt`.
Контроль через 5 с: `GET /api/orders/8b0150b7-…` — 200, `status: paid` (`03-GET-orders_….txt`).
Замечено: в ответах шагов 2 и контроля `updated_at` = `2026-12-17T10:58:41.770103Z` (как при создании), хотя version выросла 2 → 3.

## Шаг 3. logs.sh

### Первый id `5cd79170…` (logs-create-5cd79170.txt)

| Сервис | Строки | Содержание |
| --- | --- | --- |
| nginx | 1 | JSON, `correlation_id`, POST /api/orders, status 202 |
| order | 1 | JSON, `msg: http request`, port public, POST /orders, 202 |
| catalog | 1 | JSON, `msg: shop window cache dropped`, item …0108, version 22 |
| payment | 0 | строк нет |

Строки «http request» запроса резерва в catalog (внутренний порт) нет.

### Второй id `0bc853b1…` (logs-confirm-0bc853b1.txt)

| Сервис | Строки | Содержание |
| --- | --- | --- |
| nginx | 1 | JSON, POST …/pay/confirm, 200 |
| order | 1 | JSON, `http request`, POST /orders/{id}/pay/confirm, 200 |
| catalog | 2 | `event applied`, `event_type: order.paid`, order_id 8b0150b7…; `shop window cache dropped`, version 25 |
| payment | 0 | строк нет |

Все найденные строки — JSON с полями `time`, `level`, `service`, `correlation_id`.

## Дополнительно

- `sql-payment-reservation.txt`: в payment есть платёж заказа (amount 18000, `succeeded`, created 10:58:41.771, updated 10:58:44.997); в catalog резерв заказа `confirmed`, created 10:58:41.768. То есть резерв и платёж были созданы, но в логах catalog/payment под этими id строк о создании нет.
- Во всём логе payment 8 строк; единственная строка с `"port":"internal"` — `listening` при старте. В catalog строк с `"port":"internal"` тоже 1.
- Код `pkg/server/server.go` (функция `wrap`): строка `http request` пишется, только если `withLog` или статус ≥ 500 — `InternalHandler` вызывает `wrap("internal", s.Internal, false)`, то есть успешные запросы внутреннего порта не логируются.
