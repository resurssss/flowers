Вердикт: Pass

Проверка только по файлам evidence повторного прогона (коммит c511ee2, стенд S1). Стенд не трогался.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Первый id: строка `nginx` в JSON с `correlation_id` | `02-POST-orders.txt`: `HTTP 202`, `X-Request-ID: 11f84d5643a76d229c4ca3715c1a14e7`; `logs-create-11f84d56.txt`: `nginx \| {"time":"2026-12-17T19:14:28+00:00",…,"correlation_id":"11f84d5643a76d229c4ca3715c1a14e7","method":"POST","uri":"/api/orders","status":202,…}` | да |
| Первый id: строка `order` | `logs-create-11f84d56.txt`: `order \| {…"service":"order","port":"public","method":"POST","path":"/orders",…,"status":202,…,"correlation_id":"11f84d5643a76d229c4ca3715c1a14e7"}` | да |
| Первый id: строка `catalog` (резерв) | `logs-create-11f84d56.txt`: `catalog \| {…"path":"/catalog/reservations","route":"POST /catalog/reservations","status":201,…,"correlation_id":"11f84d5643a76d229c4ca3715c1a14e7"}` | да |
| Первый id: строка `payment` (создание платежа) | `logs-create-11f84d56.txt`: `payment \| {…"port":"internal","method":"POST","path":"/payments","route":"POST /payments","status":200,…,"correlation_id":"11f84d5643a76d229c4ca3715c1a14e7"}` | да |
| Второй id: `nginx` | `03-POST-…pay_confirm.txt`: `HTTP 200`, `X-Request-ID: caf09475579c238c428b608af7663e4f`; `logs-confirm-caf09475.txt`: `nginx \| {…"correlation_id":"caf09475579c238c428b608af7663e4f","method":"POST","uri":"/api/orders/a7046995-…/pay/confirm","status":200,…}` | да |
| Второй id: `order` | `logs-confirm-caf09475.txt`: `order \| {…"route":"POST /orders/{id}/pay/confirm","status":200,…,"correlation_id":"caf09475579c238c428b608af7663e4f"}` | да |
| Второй id: `payment` | `logs-confirm-caf09475.txt`: `payment \| {…"route":"POST /payments/{order_id}/confirm","status":200,…,"correlation_id":"caf09475579c238c428b608af7663e4f"}` | да |
| Второй id: обработка `order.paid` в `catalog` с тем же `correlation_id` | `logs-confirm-caf09475.txt`: `catalog \| {…"msg":"event applied","service":"catalog","event_type":"order.paid",…,"order_id":"a7046995-9b49-41d8-9f7c-12eb81762e5f","correlation_id":"caf09475579c238c428b608af7663e4f"}` | да |
| Все строки — JSON с полем `correlation_id` | все 10 строк в `logs-create-11f84d56.txt` и `logs-confirm-caf09475.txt` — JSON-объекты с `"correlation_id"`, равным `X-Request-ID` соответствующего ответа | да |

Замечания:
- Отклонение от предусловий: стенд не пересоздавался (`make reset` не делался), `steps.md` это фиксирует. На проверяемое поведение (проброс id) не влияет.
- Покупатель `retest-gw03-191424@test.bloomy` вместо `at-gw-03@test.bloomy` — на результат не влияет.
- Дополнительно согласовано состояние: `sql-payment-reservation.txt` — платёж `succeeded` 18100, резерв `confirmed`; `04-GET-…`: `"status":"paid"`. Ответ `pay/confirm` содержит `"updated_at":"2026-12-17T19:14:31.905589Z"`, равный значению из последующего GET.
- Сам вывод `logs.sh` сохранён без строки вызова команды; принадлежность строк id подтверждается значением `correlation_id` в каждой строке.
