# AT-RES-05. Повтор события и DLQ

| Поле | Значение |
| --- | --- |
| Приоритет | P3 |
| Требования | НФТ 2 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Повтор события ничего не меняет (inbox); событие, которое не обрабатывается, после 3 попыток уходит в DLQ.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-05@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-05@test.bloomy` печатает токен).
- Оплаченный заказ X и отменённый до оплаты заказ Y.

## Входные данные

Учётка RabbitMQ из `.env` (`RABBITMQ_USER`/`RABBITMQ_PASSWORD`).

## Шаги

1. Найти конверт события `order.paid` заказа X: `tests/acceptance/tools/sql.sh order "SELECT payload FROM outbox_events WHERE …"` (формат — `pkg/events`).
2. Остаток тюльпанов до.
3. Опубликовать тот же конверт ещё раз: `POST http://localhost:15672/api/exchanges/%2F/bloomy.events/publish` с `routing_key` = `order.paid`.
4. Остаток тюльпанов после.
5. Опубликовать `order.cancelled` с `restock=true` для Y (новый `event_id`).
6. Через 30 с посмотреть очереди и DLQ (`GET /api/queues`).

## Ожидаемый результат

- Шаг 4: остаток не изменился (повтор отброшен inbox).
- Шаг 6: сообщение по Y лежит в очереди `bloomy.dlq`, в логах payment 3 попытки (первая и 2 повтора).

## Evidence

- Тела опубликованных сообщений
- Остатки
- Список очередей

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-05/`, test-oracle — `verdict.md` туда же.
