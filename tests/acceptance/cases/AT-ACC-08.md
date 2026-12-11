# AT-ACC-08. Учётки сотрудников из env, роль не выдаётся при регистрации

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | A8 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Флорист и админ входят по данным из `.env`; публичная регистрация не даёт роль сотрудника.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).

## Входные данные

`FLORIST_EMAIL`/`FLORIST_PASSWORD`, `ADMIN_EMAIL`/`ADMIN_PASSWORD` из `.env`.

## Шаги

1. `tests/acceptance/tools/login.sh florist` и `tests/acceptance/tools/login.sh admin`, разобрать `role` в ответе.
2. `POST /api/account/register` с лишним полем `"role":"florist"` для `at-acc-08@test.bloomy`.
3. Если 202: подтвердить кодом, войти, посмотреть `role`.

## Ожидаемый результат

- Шаг 1: 200, роли `florist` и `admin`.
- Шаги 2–3: либо 400 (лишнее поле отклонено), либо аккаунт создан с ролью `buyer`. Роль `florist` не выдана ни в каком случае.

## Evidence

- Ответы `api.sh`.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ACC-08/`, test-oracle — `verdict.md` туда же.
