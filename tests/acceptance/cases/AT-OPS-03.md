# AT-OPS-03. Graceful shutdown Order

| Поле | Значение |
| --- | --- |
| Приоритет | P3 |
| Требования | НФТ 6 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Остановка сервиса закрывает SSE, outbox, брокер и БД по порядку и ничего не теряет.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ops-03@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ops-03@test.bloomy` печатает токен).

## Входные данные

—

## Шаги

1. Открыть SSE (`tests/acceptance/tools/sse-watch.sh 60 &`).
2. `docker compose stop order`, засечь время остановки.
3. `docker compose logs --since 2m order`.
4. `docker compose start order`; SQL `outbox_events` без `published_at`.

## Ожидаемый результат

- Поток закрыт сервером, контейнер остановился быстрее таймаута Docker (10 с), код выхода 0.
- В логах сообщения о закрытии в порядке SSE → outbox → RabbitMQ → БД, без `panic`.
- Неопубликованных событий 0.

## Evidence

- Логи
- `docker inspect` код выхода
- SQL

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-OPS-03/`, test-oracle — `verdict.md` туда же.
