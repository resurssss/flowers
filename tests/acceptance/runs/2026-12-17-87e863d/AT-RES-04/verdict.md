Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-RES-04.md`. Основание: файлы в этой папке; `steps.md` использован как указатель.

Согласованное отклонение: перед кейсом не было `make reset` (решение координатора). Исполнитель снял состояние до и после по своему заказу. Сравнение «до/после» корректно: unpublished до кейса 0 (`01-state-before.txt`).

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 3: заказ оплачен | `02-stop-rabbitmq.txt`: rabbitmq `Stopped` 11:24:38Z, в `ps` его нет; `04-POST-orders.txt`: `HTTP 202`, `awaiting_payment`; `05-…pay_confirm.txt`: `HTTP 200`, `"status":"paid"` | да |
| Шаг 3: сервисы `ready` (RabbitMQ не входит в `/ready`) | `06-ready.txt` (11:24:48Z, брокер остановлен): order, catalog, payment, account — `{"status":"ready"}` | да |
| Шаг 4: неопубликованных событий > 0 | `05-state-rabbitmq-stopped.txt` (11:24:47Z): `unpublished 4` (198–200 `order.status_changed`, 201 `order.paid`, `published_at` пусто); catalog `3` | да |
| Шаг 4: остаток не изменился | `01-state-before.txt`: Тюльпан `473`; `05-state-…`: `473` (резерв `active`) | да |
| Шаг 6: неопубликованных 0 | `08-state-after-start.txt` (11:25:31Z): `unpublished 0`, у 198–201 `published_at 11:25:11.344345`; catalog `0` | да |
| Шаг 6: остаток уменьшился на 4 | `08-…`: Тюльпан `469` (473 → 469), резерв `confirmed` | да |
| Шаг 6: статус заказа | `08-…`: `paid | 3`; `10-GET-orders_7e55d5e5….txt`: `HTTP 200`, history `awaiting_payment → paid` | да |
| Вернуть стенд: RabbitMQ запущен, healthy | `07-start-rabbitmq.txt`: `(healthy)` 11:25:01; `11-queues-after.txt`: по 1 consumer на `catalog.events`, `order.events`, `payment.events` | да |

## Замечания

- События ушли в 11:25:11Z, через ~10 с после того, как брокер стал healthy (переподключение с паузой). В окно 30 с кейса это укладывается.
- В шаге 4 version тюльпана выросла 52 → 53 при неизменном stock 473: при оформлении создан резерв (`reserved` растёт, `stock` нет). Это нормально.
- Неопубликованные события payment (`payment.succeeded`) отдельно не проверялись. Ожидание кейса касается outbox order, и оно выполнено.
