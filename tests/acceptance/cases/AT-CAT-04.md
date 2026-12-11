# AT-CAT-04. Остаток нельзя поставить ниже зарезервированного

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | C4, C5 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Флорист не может «потерять» цветы, которые держат неоплаченные заказы.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-cat-04@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-cat-04@test.bloomy` печатает токен).

## Входные данные

Пион `0b0e0000-0000-4000-8000-000000000106`.

## Шаги

1. Флорист: `PUT /api/catalog/items/{пион}/stock` `{"stock":10}`.
2. Покупатель: заказ на 8 пионов, самовывоз, завтра, слот 13-16 (ответ 202, заказ ждёт оплаты; не платить).
3. Админ: `GET /api/catalog/admin/items?type=flower`, найти пион.
4. Флорист: `PUT …/stock` `{"stock":5}`.
5. Покупатель: `POST /api/orders/{id}/pay/decline`.
6. Флорист: снова `{"stock":5}`.

## Ожидаемый результат

- Шаг 3: `stock` = 10, `reserved` = 8.
- Шаг 4: 409 `stock_reserved`, остаток остался 10.
- Шаг 5: заказ отменён.
- Шаг 6: 200, `stock` = 5, `reserved` = 0.

## Evidence

- Ответы `api.sh`.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-CAT-04/`, test-oracle — `verdict.md` туда же.
