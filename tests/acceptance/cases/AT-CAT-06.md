# AT-CAT-06. Роли: чужие ручки недоступны

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | НФТ 4 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

RBAC: каждая роль может только своё; без токена — 401.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-cat-06@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-cat-06@test.bloomy` печатает токен).

## Входные данные

Токены buyer, florist, admin; испорченный токен `abc.def.ghi`.

## Шаги

1. buyer: `POST /api/catalog/items`, `PUT /api/catalog/items/{id}/stock`, `PUT /api/payment/flags`, `GET /api/catalog/admin/items`.
2. florist: `POST /api/catalog/items`, `DELETE /api/catalog/items/{id}`, `PUT /api/payment/flags`.
3. admin: `PUT /api/catalog/items/{id}/stock`, `POST /api/orders/{любой id}/advance`, `POST /api/orders` (с Idempotency-Key).
4. Без токена: `GET /api/orders`, `GET /api/catalog/admin/items`, `GET /api/account/me`.
5. С испорченным токеном: те же три запроса.

## Ожидаемый результат

- Шаги 1–3: 403 на каждый запрос, ничего не изменилось.
- Шаги 4–5: 401.

## Evidence

- Ответы `api.sh` (таблица: роль, запрос, код).

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-CAT-06/`, test-oracle — `verdict.md` туда же.
