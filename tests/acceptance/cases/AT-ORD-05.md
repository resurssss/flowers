# AT-ORD-05. Отказ оплаты: кнопка банка и флаг payment_fail

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | O5, P1, P4 |
| Исполнитель | tester-buyer + tester-staff |
| Стенд | S1 |

## Цель

Отклонённая оплата отменяет заказ и снимает резерв.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-05@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-05@test.bloomy` печатает токен).

## Входные данные

3 пиона, самовывоз.

## Шаги

1. Оформить заказ, на странице «Оплата по СБП» нажать «Отклонить платёж».
2. `tests/acceptance/tools/sql.sh catalog "SELECT status FROM reservations WHERE order_id='<id>'"`.
3. Админ: вкладка «Оплата», включить «Банк отклоняет платежи» (`payment_fail`).
4. Оформить такой же заказ ещё раз.
5. Админ: выключить флаг.

## Ожидаемый результат

- Шаг 1: заказ «Отменён», деньги не списаны.
- Шаг 2: `released`.
- Шаг 4: сразу ответ 402 `payment_failed` с `order_id`; сайт показывает отказ; заказ отменён, резерв `released`.
- Шаг 5: флаг выключен (`GET /api/payment/flags`).

## Evidence

- Скриншоты
- SQL
- Ответ 402

## Вернуть стенд

Флаг `payment_fail` выключен.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-05/`, test-oracle — `verdict.md` туда же.
