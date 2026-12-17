# AT-ORD-04. Нехватка цветов: 409 без списания денег

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | O5, C5 |
| Исполнитель | tester-buyer |
| Стенд | S1 |

## Цель

Если цветов меньше, чем в заказе, покупатель видит, чего не хватило, и деньги не трогаются.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-04@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-04@test.bloomy` печатает токен).
- Флорист ставит гортензиям остаток 5: `tests/acceptance/tools/seed-stock.sh 5 0b0e0000-0000-4000-8000-000000000102`.

## Входные данные

6 гортензий `0b0e0000-0000-4000-8000-000000000102`, самовывоз.

## Шаги

1. Собрать букет из 6 гортензий и оформить.
2. Посмотреть ответ `POST /api/orders` (DevTools или повтор через API с новым ключом).
3. `tests/acceptance/tools/sql.sh payment "SELECT count(*) FROM payments WHERE order_id='<order_id>'"`.
4. Флорист: остаток гортензий.

## Ожидаемый результат

- Шаг 1: сайт показывает, что гортензий не хватает (доступно 5).
- Шаг 2: 409 `out_of_stock`, в `items` гортензия: `requested` 6, `available` 5; есть `order_id`.
- Шаг 3: 0 платежей.
- Шаг 4: остаток 5, `reserved` 0.

## Evidence

- Скриншот
- Ответ 409
- SQL

## Вернуть стенд

`tests/acceptance/tools/seed-stock.sh` (вернуть 500).

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-04/`, test-oracle — `verdict.md` туда же.
