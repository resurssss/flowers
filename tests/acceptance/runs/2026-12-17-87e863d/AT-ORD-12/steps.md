# AT-ORD-12 — шаги исполнителя (только стенд S1)

Прогон 2026-12-17-87e863d, стенд S1 (bloomytest, одна реплика Order). Покупатель at-ord-12@test.bloomy, заказ `d1d6d264-8651-45e4-ab18-fef5314f09c2`.

Отклонение от плана: браузер (Playwright MCP) недоступен. Поток SSE покупателя снят `tools/sse-watch.sh` (тот же запрос, что шлёт сайт в `listenStatuses()`: `fetch('/api/orders/stream')` с `Authorization: Bearer`), клики флориста — `POST /api/orders/{id}/advance` через `tools/api.sh`. Пометка «через API вместо браузера». Скриншотов вкладки 1 нет. Шаг 5 (S2, Minikube) не выполнялся — по заданию координатора Minikube не трогать.

## Предусловие: оплаченный заказ
- `POST /api/orders` (5 × Альстромерия, Крафт, pickup, 2026-12-18, 10-13) → HTTP 202, awaiting_payment. Файл `01-POST-orders.txt`.
- `POST /api/orders/{id}/pay/confirm` → HTTP 200, status paid, version 3. Файл `02-…pay_confirm.txt`.

## Шаг 1. Покупатель: «Мои заказы» (через API вместо браузера)
- `GET /api/orders?limit=200` (запрос `loadOrders()` сайта) → HTTP 200, один заказ d1d6d264, status paid. Файл `03-GET-orders_limit_200.txt`.

## Шаг 2. Поток SSE
- `TOKEN=<покупатель> tools/sse-watch.sh 60 > sse.log` в фоне, запущен за ~3 с до первого advance. В `sse.log`: `2026-12-17T10:58:58.183+00:00 connected HTTP 200`.

## Шаг 3. Флорист: «следующий статус» 3 раза с паузой 10 с
Время отправки и получения ответа — `advance-times.txt`; ответы — файлы `04`–`06` (…_advance.txt).
| # | Отправлен (UTC) | Ответ advance (UTC) | Ответ | X-Request-ID |
| --- | --- | --- | --- | --- |
| 1 | 10:59:00.815 | 10:59:00.871 | HTTP 200, assembling, version 4 | d2f8a7721f6ff0a66e5d4a655f3627a9 |
| 2 | 10:59:10.918 | 10:59:10.975 | HTTP 200, assembled, version 5 | 0da8636735c25feb9c02ab99fceef8e2 |
| 3 | 10:59:21.046 | 10:59:21.116 | HTTP 200, picked_up, version 6 | e0de4363f965b116c0e141a5b9295bce |

## Шаг 4. Сравнение времени ответа advance и события в sse.log
| # | Ответ advance | Событие `status` в sse.log | Разница | status / version в событии |
| --- | --- | --- | --- | --- |
| 1 | 10:59:00.871 | 10:59:01.368 | 0,497 с | assembling / 4 |
| 2 | 10:59:10.975 | 10:59:11.370 | 0,395 с | assembled / 5 |
| 3 | 10:59:21.116 | 10:59:21.367 | 0,251 с | picked_up / 6 |
- В событиях `order_id` = d1d6d264-8651-45e4-ab18-fef5314f09c2, `fulfillment: pickup`, `refund_status: none`; version 4 → 5 → 6.
- Других событий, кроме этих трёх, в sse.log нет (ping скрипт не печатает).
- Вкладка 1 (обновление без перезагрузки) визуально не проверена — браузера нет. По коду сайта (`sseStart()`) на каждое событие вызывается `refreshOrder(order_id)`.
- После теста `GET /api/orders/{id}` → picked_up, version 6. Файл `07-GET-orders_….txt`.

## Шаг 5. Стенд S2 (Minikube, 2 реплики Order)
- Не выполнялся (вне задания этого исполнителя).
