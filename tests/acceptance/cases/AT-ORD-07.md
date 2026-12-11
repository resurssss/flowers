# AT-ORD-07. Отмена оплаченного заказа с возвратом

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | O8, P3, C6 |
| Исполнитель | tester-buyer |
| Стенд | S1 |

## Цель

Отмена после оплаты возвращает деньги и цветы.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-07@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-07@test.bloomy` печатает токен).

## Входные данные

10 тюльпанов, самовывоз.

## Шаги

1. Запомнить остаток тюльпанов.
2. Оформить и оплатить заказ.
3. Нажать «Отменить заказ».
4. Подождать 5 с, обновить карточку.
5. SQL: `orders.refund_status`, `payments.status`; остаток тюльпанов.
6. `tests/acceptance/tools/prom.sh 'sum(bloomy_order_refunds_total)'` до и после.

## Ожидаемый результат

- Шаг 3: статус «Отменён», возврат в процессе.
- Шаг 4: «Отменён, деньги возвращены» (`refund_status` = `refunded`).
- Шаг 5: платёж `refunded`; остаток тюльпанов равен запомненному на шаге 1.
- Метрика выросла на 1.

## Evidence

- Скриншоты
- SQL
- метрика

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-07/`, test-oracle — `verdict.md` туда же.
