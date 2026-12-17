Вердикт: Pass

Кейс оценён целиком по двум папкам: шаги 1–5 (S1, compose) — этот прогон, коммит c511ee2; шаг 6 (S2, Minikube) — `tests/acceptance/runs/2026-12-17-87e863d/AT-RES-06/` (коммит 87e863d, прежний вердикт Inconclusive из-за невыполненных шагов 1–5). Стенд не трогался.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: заказ A — 202, ждёт оплаты | `01-POST-orders.txt` (19:18:44Z): `HTTP 202`, `"id":"e0623f48-…","status":"awaiting_payment"` | да |
| Шаг 2: `docker compose restart order`, `healthy` | `02-restart-order.txt`: `Restarting` → `19:18:54Z Up 6 seconds (healthy)`; `13-logs-order.txt`: `19:18:48.416Z "shutdown signal received"` … `"stopped"`, `19:18:48.587Z "listening"` | да |
| Шаг 3 (S1): заказ оплачен | `03-POST-…pay_confirm.txt`: `HTTP 200`, `"status":"paid"`, `"version":3`; `04-GET-orders_e0623f48….txt`: `"status":"paid"`, история `awaiting_payment → paid`; `10-sql-after-restart.txt`: платёж A `succeeded` | да |
| Шаг 4: `payment_slow` включён, заказ B оформлен, order перезапущен, флаг выключен | `06-PUT-payment_flags.txt`: `{"payment_fail":false,"payment_slow":true}`; `07-POST-orders.txt`: `HTTP 202`, `"id":"c02717dd-…","status":"awaiting_payment"`; `13-logs-order.txt`: `19:19:07.004Z "shutdown signal received"`, `19:19:07.183Z "listening"`; `09-PUT-payment_flags.txt`: `{"payment_fail":false,"payment_slow":false}`; `10-sql-after-restart.txt` (19:19:13Z): платёж B `pending`, `saga_state … payment_pending`, резерв B `active` — то есть рестарт пришёлся на незавершённую оплату | да |
| Шаг 5: второй заказ отменён через `payment_timeout` | `11-GET-orders_c02717dd….txt` (19:25:42Z): `"status":"cancelled"`, `"cancel_reason":"payment_timeout"`, история `awaiting_payment → payment_timeout (19:24:07.189Z) → cancelled (19:24:07.200Z)`; `12-sql-after-6min.txt`: `saga_state … done … the payment was pending for more than five minutes`; `13-logs-order.txt`: `19:24:07.188Z "saga recovery","order_id":"c02717dd-…","step":"payment_pending"` (подхвачено новым процессом order после рестарта) | да |
| Шаг 5: платёж `voided` | `12-sql-after-6min.txt`: `c02717dd-… \| 18100 \| voided \| … \| 19:24:07.19811`; `13-logs-payment.txt`: `POST /payments/c02717dd-…/void … "status":200` | да |
| Шаг 5: резерв снят | `12-sql-after-6min.txt`: `c02717dd-… \| released`; outbox B: `order.cancelled … published 19:24:08.185896` | да |
| Шаг 6 (S2): заказ оплачен после удаления одной реплики order | `87e863d/AT-RES-06/02-delete-pod.txt`: `delete pod/order-6c546cc597-sn7xb`, после — `gng5m 0/1`, `xxfrr 1/1`; `03-…pay_confirm.txt`: `HTTP 200`, `"status":"paid"`; `04-GET-….txt`: `"status":"paid"`; `06-sql-order.txt`: `paid\|54000` | да |
| Во всех вариантах не больше одного `succeeded` на заказ | S1: `12-sql-after-6min.txt` `## succeeded per order`: `c02717dd-… \| 0 \| 1`, `e0623f48-… \| 1 \| 1`; S2: `87e863d/AT-RES-06/05-sql-payments.txt`: `841742cb-… \| succeeded \| 54000`, `(1 row)` | да |
| Вернуть стенд: `payment_slow` выключен | `14-GET-payment_flags.txt` (19:25:48Z): `{"payment_fail":false,"payment_slow":false}`; `99-compose-ps-after.txt`: `order Up 6 minutes (healthy)` | да |

Замечания:
- Отклонение от предусловий: стенд S1 не пересоздавался; покупатели `retest-res06-191844@test.bloomy` (S1) и `at-res-06-k8s@test.bloomy` (S2) вместо `at-res-06@test.bloomy`. На результат не влияет.
- Шаг 4: рестарт order начат сразу после ответа 202 на заказ B (19:19:06.771 против ответа 19:19:06.753), а не во время самого HTTP-запроса. Но платёж B в этот момент был `pending`, а сага в шаге `payment_pending`. Довела её до компенсации уже новая копия процесса, это и требовалось проверить.
- Ограничения шага 6 (S2), из-за которых Pass дан с оговорками:
  - выполнен на коммите 87e863d, а не на c511ee2. Между ними в order поменялись `services/order/internal/app/service.go` и `store/store.go` (возврат `updated_at`, коммит `32437bf`). В старом ответе `pay/confirm` видна устаревшая дата `"updated_at":"2026-12-17T17:41:52.722815Z"`, в c511ee2 это исправлено. На ожидаемые результаты не влияет.
  - на S2 выполнен только вариант с первым заказом: удаление пода при заказе в `awaiting_payment`. Вариант с `payment_slow` и удалением пода посреди оплаты на S2 не выполнялся.
  - логов order для S2 нет, в разделе Evidence кейса они требуются.
  
  Ожидаемые результаты кейса привязаны к шагам 3 и 5, а инвариант «не больше одного `succeeded`» подтверждён для всех выполненных вариантов, поэтому опровержений и пробелов по ожидаемым результатам нет. Если шаг 6 («то же») понимать как полное повторение шагов 1–5 на S2, ветка с `payment_slow` на S2 остаётся непроверенной. Для полной уверенности её стоит повторить на c511ee2 и сохранить логи order.
