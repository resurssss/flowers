Вердикт: Fail

Проверяющий: test-oracle, 2026-12-17. Основание: `logs-*.txt` в этой папке, повторный `tests/acceptance/tools/logs.sh` для обоих id (в обоих случаях результат тот же) и `docker compose logs payment`. `steps.md` использован как указатель.
Id создания заказа `5cd79170e39382d2640b169f3bf94e39` (`01-POST-orders.txt`, `HTTP 202`), id оплаты `0bc853b142215d85aa66dfd60a2c6df0` (`02-…pay_confirm.txt`, `HTTP 200`, `"status":"paid"`).

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Первый id: строка `nginx` в JSON с `correlation_id` | `logs-create-5cd79170.txt`: `nginx \| {… "correlation_id":"5cd79170…","uri":"/api/orders","status":202 …}` | да |
| Первый id: строка `order` | `order \| {… "msg":"http request" … "route":"POST /orders","status":202,"correlation_id":"5cd79170…"}` | да |
| Первый id: строка `catalog` (резерв) | `catalog \| {… "msg":"shop window cache dropped" … "item_id":"…0108","version":22,"correlation_id":"5cd79170…"}`. Строки о самом запросе резерва нет, есть его следствие (сброс кэша витрины) с тем же id. Резерв существует (`sql-payment-reservation.txt`: `confirmed`, created 10:58:41.768) | да (косвенно) |
| Первый id: строка `payment` (создание платежа) | В `logs-create-5cd79170.txt` строк `payment` нет; повторный `logs.sh` тоже. Платёж создан (`sql-payment-reservation.txt`: `18000 \| succeeded \| 2026-12-17 10:58:41.771446+00`), но в логе payment его нет: `docker compose logs payment` содержит всего 8 строк, по `8b0150b7` — 0 | **нет** |
| Второй id: `nginx` | `logs-confirm-0bc853b1.txt`: `nginx \| {… "uri":"/api/orders/8b0150b7-…/pay/confirm","status":200 …}` | да |
| Второй id: `order` | `order \| {… "route":"POST /orders/{id}/pay/confirm","status":200,"correlation_id":"0bc853b1…"}` | да |
| Второй id: `payment` | Строк `payment` нет. Платёж переведён в `succeeded` в 10:58:44.997 (`sql-payment-reservation.txt`), но в логе это не отражено | **нет** |
| Второй id: обработка `order.paid` в `catalog` с тем же `correlation_id` | `catalog \| {… "msg":"event applied" … "event_type":"order.paid" … "order_id":"8b0150b7-…","correlation_id":"0bc853b142215d85aa66dfd60a2c6df0"}` | да |
| Все строки — JSON с `correlation_id` | Все 7 найденных строк — JSON с `time`, `level`, `service`, `correlation_id` | да |

## Что расходится

Кейс ожидает строку `payment` для обоих id: «`payment` (создание платежа)» и «Второй id: `nginx`, `order`, `payment`». Под этими id в логах payment нет ни одной строки. Сквозная трассировка запроса через payment по логам невозможна.

## Вероятная причина (для разработчиков, не часть вердикта)

`pkg/server/server.go`: `InternalHandler()` вызывает `s.wrap("internal", s.Internal, false)`, а в `wrap` строка `http request` пишется, только `if withLog || rec.status >= 500`. Успешные вызовы order → payment и order → catalog идут по внутреннему порту и не логируются. У catalog строки есть только потому, что он логирует сброс кэша и обработку событий. У payment таких прикладных логов нет.

## Прочие замечания

- В ответе `02-…pay_confirm.txt` `"updated_at":"2026-12-17T10:58:41.770103Z"` совпадает со временем создания, хотя version выросла 2 → 3. В `03-GET-…` через 5 с уже `"updated_at":"2026-12-17T10:58:44.997755Z"`. Ответ на `pay/confirm` отдаёт устаревший `updated_at`. В ожидаемый результат кейса это не входит, но это дефект.
