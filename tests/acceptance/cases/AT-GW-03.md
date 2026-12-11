# AT-GW-03. Сквозной X-Request-ID

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | G3, НФТ 5 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Один id запроса виден в логах шлюза, всех затронутых сервисов и обработки событий.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-gw-03@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-gw-03@test.bloomy` печатает токен).

## Входные данные

1 тюльпан, самовывоз.

## Шаги

1. `POST /api/orders`, взять `X-Request-ID` из заголовка ответа.
2. `POST /api/orders/{id}/pay/confirm`, взять его `X-Request-ID`.
3. `tests/acceptance/tools/logs.sh <id>` для обоих id.

## Ожидаемый результат

- Первый id: строки `nginx`, `order`, `catalog` (резерв), `payment` (создание платежа), все в JSON с полем `correlation_id`.
- Второй id: `nginx`, `order`, `payment` и обработка `order.paid` в `catalog` с тем же `correlation_id`.

## Evidence

- Вывод `logs.sh`

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-GW-03/`, test-oracle — `verdict.md` туда же.
