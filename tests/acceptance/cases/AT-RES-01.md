# AT-RES-01. Catalog недоступен

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | НФТ 2, НФТ 8 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Без Catalog оформление честно отвечает 503, остальное работает; breaker открывается и закрывается.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-01@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-01@test.bloomy` печатает токен).
- У покупателя есть оплаченный заказ.

## Входные данные

1 тюльпан, самовывоз.

## Шаги

1. `docker compose stop catalog`.
2. `POST /api/orders` трижды подряд, замерить время каждого ответа.
3. `GET /api/orders`, `GET /api/orders/{id}`, флорист `advance` старого заказа.
4. `tests/acceptance/tools/prom.sh 'bloomy_circuit_breaker_state'`.
5. `docker compose start catalog`, подождать `healthy`, через 30 с снова `POST /api/orders`.

## Ожидаемый результат

- Шаг 2: 503 `catalog_unavailable` с `order_id`; первый ответ после 3 попыток (~2–7 с), следующие быстрее (breaker открыт).
- Шаг 3: 200, статус меняется.
- Шаг 4: состояние breaker к catalog ≠ closed.
- Шаг 5: 202, заказ проходит.

## Evidence

- Ответы с временем
- Метрика breaker
- Логи `order`

## Вернуть стенд

Catalog запущен и `healthy`.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-01/`, test-oracle — `verdict.md` туда же.
