Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-RES-05.md`. Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: конверт `order.paid` заказа X | `05-sql-outbox-order-paid-X.txt`: `66776231-e3c6-4137-a33b-28ea03a747f7 | order.paid`, payload `order_id 36d756bd-…`, тюльпан qty 2 | да |
| Шаг 3: тот же конверт опубликован повторно | `08-publish-order-paid-again.txt`: `message_id` `66776231-…`, `routing_key` `order.paid`, ответ `{"routed":true}` `HTTP 200` | да |
| Шаг 4: остаток не изменился (повтор отброшен inbox) | до (`07-stock-before.txt`, 11:22:56Z): Тюльпан `473 | 52`, Крафт 490, Коралловая 496; после (`09-stock-after.txt`, 11:23:08Z): те же значения и version; inbox `66776231-… processed_at 11:22:38.36319` не изменился; `17-logs-catalog.txt`: 11:23:03.463Z `"msg":"duplicate event skipped"`, event_id `66776231-…` | да |
| Шаг 5: `order.cancelled` с `restock=true` для Y, новый `event_id` | `13-publish-order-cancelled-Y.txt`: `message_id` `2c1faa7a-…`, `"restock": true`, `order_id 03343dae-…`, `{"routed":true}`; новый id отличается от исходного `bf8758a9-…` (`10-sql-outbox-order-cancelled-Y.txt`) | да |
| Шаг 6: сообщение по Y лежит в `bloomy.dlq` | `14-queues-after.txt` (11:23:53Z, через 30 с): `bloomy.dlq messages 1 ready 1`, до кейса — 0 (`06-queues-before.txt`); `15-dlq-peek.txt`: `"message_id": "2c1faa7a-…"`, `"x-first-death-queue": "payment.events"`, `"reason": "rejected"`, payload с `order_id 03343dae-…` | да |
| Шаг 6: в логах payment 3 попытки (первая и 2 повтора) | `16-logs-payment.txt`: `"event handler failed" … "attempt":1,"max_attempts":3` (11:23:23.659Z), `attempt 2` (11:23:24.667Z), `attempt 3` (11:23:25.673Z), затем `"event goes to the dead letter queue"` (11:23:26.674Z); в DLQ `x-retry-count: 2` | да |

## Замечания

- Catalog обработал поддельный `order.cancelled` с `restock=true` (`event applied`, 11:23:23.658Z), но остаток не изменился (`18-stock-after-step5.txt`: Тюльпан 473), потому что резерв Y уже был `released` (`07-…`). Двойного возврата на склад нет. Кейс этого не требует, но это хороший признак.
- Причина отказа в payment ожидаемая: `refund: payment of order 03343dae-… is failed, not succeeded` — возвращать нечего.
- Мелочь: в повторах лог payment пишет `"routing_key":"payment.events"` вместо исходного `order.cancelled`, потому что повтор идёт через очередь. Это затрудняет поиск по routing key в логах.
- Сообщение осталось в `bloomy.dlq`; позже стенд пересоздан (AT-OPS-01), и оно удалено вместе с томами.
