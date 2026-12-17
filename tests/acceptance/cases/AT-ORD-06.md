# AT-ORD-06. Нет ответа на странице оплаты 5 минут

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | O5, P2 |
| Исполнитель | tester-buyer |
| Стенд | S1 |

## Цель

Брошенная оплата не держит цветы: через 5 минут платёж отменяется (void), заказ закрывается.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-06@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-06@test.bloomy` печатает токен).

## Входные данные

2 эустомы, самовывоз.

## Шаги

1. Оформить заказ и не нажимать ничего на странице оплаты.
2. Через 5 мин 30 с открыть «Мои заказы».
3. SQL: `orders.status`, `cancel_reason`; `payments.status`; `reservations.status`.

## Ожидаемый результат

- Заказ «Отменён» (через `payment_timeout`), платёж `voided`, резерв `released`.
- Нажатие «Оплатить» после таймаута — 409 `pay_not_allowed`.

## Evidence

- Скриншоты
- SQL с временем

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-06/`, test-oracle — `verdict.md` туда же.
