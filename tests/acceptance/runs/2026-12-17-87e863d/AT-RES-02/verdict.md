Вердикт: Fail

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-RES-02.md`; контракт — `docs/api-contracts.md`, стр. 82: «503 `catalog_unavailable`, `payment_unavailable` | зависимость не отвечает; заказ отменён». Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 2: вход 200 | `03-POST-account_login.txt` (11:19:41Z, payment остановлен в 11:19:41Z по `01-stop-payment.txt`): `HTTP 200`, токен | да |
| Шаг 2: `GET /api/catalog/items` 200 | `04-GET-catalog_items.txt`: `HTTP 200` | да |
| Шаг 3: 503 `payment_unavailable`, `order_id` в ответе | `05-POST-orders.txt`: **`HTTP 202`**, тело `{"id":"6c5d25ff-…","status":"payment_timeout",…,"cancel_reason":""}` | **нет** |
| Шаг 4: заказ `cancelled` (или `payment_timeout` до void) | `05-sql-order-reservation-1.txt` (11:19:57Z): `payment_timeout`; `09-sql-after-start.txt` (11:20:25Z): `cancelled | payment_timeout` | да |
| Шаг 4: резерв `released` после события `order.cancelled` | `05-sql-…` (11:19:57Z): резерв `active`; `09-…`: outbox `order.cancelled` 11:20:13.357Z, published `t`; резерв `released`; `08-poll-order-status.txt`: 11:20:14 order `cancelled`, резерв `active` → 11:20:19 `released` | да |
| Шаг 5: в `payments` нет `succeeded` | `09-…`: единственная строка `6c5d25ff-… | voided | 0` | да |

## Что расходится

- Ожидание шага 3: «503 `payment_unavailable`, `order_id` в ответе».
- Факт: `HTTP 202 Accepted`, `"status":"payment_timeout"` (`05-POST-orders.txt`, X-Request-ID `36f208f25851ffcb9a05f7042c108ebc`). Ответа 503 нет, кода `payment_unavailable` нет.
- Как это произошло (`06-logs-order.txt`): три попытки `POST http://payment:8081/payments` упали с `dial tcp: lookup payment … no such host`. После этого Order попытался void, тот тоже не прошёл (`call rejected by circuit breaker`, `cannot void the payment, will retry`), и заказ остался в `payment_timeout` с ответом 202. Покупатель получает «принято, итог придёт позже» вместо честного отказа. Заказ отменился только через ~31 с после возвращения Payment (11:20:13Z, `saga recovery`), а резерв всё это время был `active`.
- Возможная причина: Order считает «не удалось соединиться» таким же сбоем, как таймаут (`docs/decisions.md`, стр. 71: «После таймаута или 5xx Order вызывает void … если void недоступен, заказ ждёт в `payment_timeout`»). Но при ошибке DNS или соединения запрос до Payment не дошёл, деньги взяты быть не могли, и по контракту (стр. 82) нужен 503 `payment_unavailable`. Кейс и контракт расходятся с реализацией; решать, что правится — код или документ, должна команда. Нужен инцидент.

## Замечания

- Инвариант денег соблюдён: `succeeded` нет, платёж `voided`, резерв освобождён, outbox опубликован. Fail только по ответу шага 3.
- Пункт шага 4 «или `payment_timeout` до void» прямо допускает это промежуточное состояние в БД, но не меняет ожидаемого HTTP-ответа шага 3.
