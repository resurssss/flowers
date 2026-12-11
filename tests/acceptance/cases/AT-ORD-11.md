# AT-ORD-11. Только свои заказы; флорист не видит неоплаченные

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | O6, НФТ 4 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

ABAC: покупатель видит только свои заказы; чужой — 404; флорист видит только оплаченные.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-11@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-11@test.bloomy` печатает токен). Второй покупатель `at-ord-11b@test.bloomy`.

## Входные данные

Заказ A1 покупателя A — оплачен; заказ A2 — ждёт оплаты.

## Шаги

1. B: `GET /api/orders/{A1}`, `POST /api/orders/{A1}/cancel`, `POST /api/orders/{A2}/pay/confirm`.
2. B: `GET /api/orders` — есть ли A1, A2.
3. Флорист: `GET /api/orders`, `GET /api/orders/{A2}`, `GET /api/orders/{A1}`.
4. A: `POST /api/orders/{A2}/pay/decline`.

## Ожидаемый результат

- Шаг 1: все 404, заказы A не изменились.
- Шаг 2: заказов A нет.
- Шаг 3: в списке есть A1, нет A2; `GET A2` — 404, `GET A1` — 200.

## Evidence

- Ответы `api.sh`

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-11/`, test-oracle — `verdict.md` туда же.
