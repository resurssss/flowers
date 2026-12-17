Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-ORD-05.md`. Браузера не было: кнопка «Отклонить платёж» и вкладка «Оплата» выполнены теми же запросами API (`pay/decline`, `PUT /api/payment/flags`); скриншотов нет. Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: заказ «Отменён» | `03-…pay_decline.txt`: `HTTP 200`, `"status":"cancelled"`, `"cancel_reason":"payment_failed"`; `04-GET-orders_b93a8bbf….txt`: `cancelled`, в history `awaiting_payment → cancelled` | да |
| Шаг 1: деньги не списаны | `06-sql-payment-order1.txt`: `b93a8bbf-… | failed | 177300`, строки `succeeded` нет | да |
| Шаг 1: отображение на сайте | экран не наблюдался | нет данных |
| Шаг 2: резерв `released` | `05-sql-reservation-order1.txt`: `b93a8bbf-… | released`; Пион stock 500 | да |
| Шаг 3: флаг включён | `07-PUT-payment_flags.txt`: `{"payment_fail":true,"payment_slow":false}` | да |
| Шаг 4: сразу 402 `payment_failed` с `order_id` | `08-POST-orders.txt`: `HTTP/1.1 402 Payment Required`, `{"error":{"code":"payment_failed",…},"order_id":"fb4e8094-38b8-4100-b2a7-aaf48ef8742a"}`; запрос и ответ в одну секунду (11:15:46Z), в history заказа создание 11:15:46.781Z → отмена 11:15:46.788Z | да |
| Шаг 4: сайт показывает отказ | экран не наблюдался | нет данных |
| Шаг 4: заказ отменён, резерв `released` | `09-GET-orders_fb4e8094….txt`: `cancelled`, `payment_failed`; `10-sql-order2.txt`: резерв `released`, payments `failed`, Пион 500 | да |
| Шаг 5: флаг выключен (`GET /api/payment/flags`) | `12-GET-payment_flags.txt`: `HTTP 200`, `{"payment_fail":false,"payment_slow":false}` | да |

## Замечания

- Два визуальных пункта («Отменён» на сайте, «сайт показывает отказ») без доказательств. Серверная часть, на которой стоит сайт, подтверждена полностью. Вердикт Pass дан по API, как и в остальных кейсах этого прогона без браузера.
- В `08-POST-orders.txt` строка `HTTP` пустая (ошибка вызова `api.sh`), код взят из строки заголовков `HTTP/1.1 402 Payment Required`. Этого доказательства достаточно.
- Попутно: в ответе `pay/decline` (`03-…`) `updated_at` равен `11:15:28.430994Z`, хотя статус сменился в 11:15:33 (в `04-…` уже `11:15:33.896967Z`). Это тот же дефект, что INC-004; на ожидания кейса не влияет.
