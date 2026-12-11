# AT-OPS-02. health, ready, metrics и формат логов

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | НФТ 5 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

У каждого сервиса пробы и метрики; логи — JSON с обязательными полями.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).

## Входные данные

—

## Шаги

1. Для account, catalog, order, payment: `docker compose exec <s> wget -qO- http://localhost:8081/health`, `/ready`, `/metrics | head`.
2. Последние 50 строк логов каждого сервиса разобрать как JSON (`python3 -c 'json.loads(...)'`).

## Ожидаемый результат

- Пробы 200; в `/metrics` есть `bloomy_http_requests_total`.
- Каждая строка — JSON с `time`, `level`, `service`, а строки запросов — и с `correlation_id`.

## Evidence

- Вывод проб
- Результат разбора логов

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-OPS-02/`, test-oracle — `verdict.md` туда же.
