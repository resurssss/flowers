# AT-ORD-01. Заказ с доставкой, промокодом и оплатой по СБП

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | O1, O2, O3, O5, C5, C6, P1 |
| Исполнитель | tester-buyer |
| Стенд | S1 |

## Цель

Покупатель оформляет и оплачивает заказ, склад и сумма меняются верно.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-01@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-01@test.bloomy` печатает токен).
- Остаток тюльпанов 500 (`tests/acceptance/tools/seed-stock.sh`), `PAYMENT_CONFIRM=true`.

## Входные данные

15 тюльпанов, упаковка Крафт размера S, лента Коралловая, открытка 50 символов, доставка завтра, слот 13-16, адрес «Санкт-Петербург, Невский пр., 28», промокод LOVE10.

## Шаги

1. Войти, собрать букет в конструкторе.
2. Применить LOVE10, выбрать доставку и слот, нажать «Оформить».
3. На странице «Оплата по СБП» нажать «Оплатить».
4. Открыть «Мои заказы», затем карточку заказа.
5. Флорист: склад, тюльпаны.
6. `tests/acceptance/tools/sql.sh order "SELECT status, items_total, discount, delivery_price, total FROM orders WHERE id='<id>'"`; `tests/acceptance/tools/sql.sh payment "SELECT status, amount FROM payments WHERE order_id='<id>'"`.
7. `tests/acceptance/tools/prom.sh 'sum(bloomy_orders_paid_total)'` до шага 2 и после шага 3.

## Ожидаемый результат

- Шаг 2: `POST /api/orders` отвечает 202, статус «ждёт оплаты».
- Шаг 3: статус «Принят» (`paid`).
- Суммы: `items_total` = 15 × цена тюльпана + цена упаковки и ленты; `discount` = floor(items_total × 0,1); `delivery_price` = 30 000; `total` = items_total − discount + 30 000.
- Шаг 5: остаток тюльпанов 485 (списание приходит событием `order.paid`, до нескольких секунд).
- Шаг 6: платёж `succeeded`, `amount` = `total`.
- Шаг 7: метрика выросла на 1.

## Evidence

- Скриншоты шагов 2–5.
- Ответ `POST /api/orders` (DevTools или повтор через API) с `X-Request-ID`.
- Вывод SQL и метрик.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-01/`, test-oracle — `verdict.md` туда же.
