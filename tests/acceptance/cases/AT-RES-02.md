# AT-RES-02. Payment недоступен

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | НФТ 8, P2 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Без Payment витрина и вход работают, оформление отвечает 503, резерв не залипает.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-02@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-02@test.bloomy` печатает токен).

## Входные данные

2 тюльпана, самовывоз.

## Шаги

1. `docker compose stop payment`.
2. Вход, `GET /api/catalog/items`.
3. `POST /api/orders`.
4. SQL: заказ, резерв в catalog.
5. `docker compose start payment`; проверить, что повторной оплаты по этому заказу нет.

## Ожидаемый результат

- Шаг 2: 200.
- Шаг 3: 503 `payment_unavailable`, `order_id` в ответе.
- Шаг 4: заказ `cancelled` (или `payment_timeout` до void), резерв `released` после события `order.cancelled`.
- Шаг 5: в `payments` по заказу нет `succeeded`.

## Evidence

- Ответы
- SQL

## Вернуть стенд

Payment запущен.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-02/`, test-oracle — `verdict.md` туда же.
