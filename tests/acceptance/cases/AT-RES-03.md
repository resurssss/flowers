# AT-RES-03. Account недоступен

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | НФТ 8 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Без Account нельзя войти, но выданные токены работают (ключи JWKS в кеше).

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-03@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-03@test.bloomy` печатает токен).
- `JWT_PRIVATE_KEY` задан в `.env`.

## Входные данные

—

## Шаги

1. Войти, сохранить токен; один `GET /api/orders` (сервисы кешируют JWKS).
2. `docker compose stop account`.
3. `POST /api/account/login`.
4. С токеном: `GET /api/catalog/items`, `GET /api/orders`.
5. `docker compose start account`.

## Ожидаемый результат

- Шаг 3: 502/503 от шлюза.
- Шаг 4: 200.
- Шаг 5: вход снова работает.

## Evidence

- Ответы

## Вернуть стенд

Account запущен.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-03/`, test-oracle — `verdict.md` туда же.
