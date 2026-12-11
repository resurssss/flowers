# AT-ORD-14. Проверка промокода до оформления

| Поле | Значение |
| --- | --- |
| Приоритет | P3 |
| Требования | O3 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Сайт может проверить промокод заранее.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-14@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-14@test.bloomy` печатает токен).

## Входные данные

`LOVE10`, `NOPE`.

## Шаги

1. `POST /api/orders/promo/check` `{"code":"LOVE10"}`.
2. То же с `NOPE`.

## Ожидаемый результат

- Шаг 1: 200, `percent` = 10.
- Шаг 2: 400.

## Evidence

- Ответы `api.sh`

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-14/`, test-oracle — `verdict.md` туда же.
