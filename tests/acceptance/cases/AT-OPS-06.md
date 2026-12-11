# AT-OPS-06. Swagger каждого сервиса

| Поле | Значение |
| --- | --- |
| Приоритет | P3 |
| Требования | Лаба 7, блок 4 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Документация API открывается и ручки вызываются из UI.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).

## Входные данные

—

## Шаги

1. Открыть `/api/account/docs/`, `/api/catalog/docs/`, `/api/orders/docs/`, `/api/payment/docs/`.
2. Вызвать из UI `GET /catalog/items`.

## Ожидаемый результат

- Все 4 страницы 200, спецификация загружается.
- Вызов возвращает 200.

## Evidence

- Ответы `curl -I`
- Скриншот UI (если исполняет tester-buyer)

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-OPS-06/`, test-oracle — `verdict.md` туда же.
