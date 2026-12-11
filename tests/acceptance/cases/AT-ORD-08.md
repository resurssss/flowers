# AT-ORD-08. Когда отмена разрешена

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | O8 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Таблица решений: отмена возможна до «Передан в доставку» и «Выдан», после — нет.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-08@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-08@test.bloomy` печатает токен).

## Входные данные

Три оплаченных заказа по 1 тюльпану: A (доставка), B (доставка), C (самовывоз).

## Шаги

1. Флорист двигает A до «Собран» (`assembled`); покупатель отменяет A.
2. Флорист двигает B до «Передан в доставку» (`handed_over`); покупатель отменяет B.
3. Флорист двигает C до «Выдан» (`picked_up`); покупатель отменяет C.

## Ожидаемый результат

- A: 200, `cancelled`, `refund_status` → `refunded`.
- B: 409 `cancel_not_allowed`, статус не изменился.
- C: 409 `cancel_not_allowed`.

## Evidence

- Ответы `api.sh`

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-08/`, test-oracle — `verdict.md` туда же.
