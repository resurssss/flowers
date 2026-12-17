# AT-RES-04. RabbitMQ недоступен: outbox доставляет позже

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | НФТ 2 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Падение брокера не теряет события: заказ принимается, события уходят после восстановления.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-04@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-04@test.bloomy` печатает токен).

## Входные данные

4 тюльпана, самовывоз.

## Шаги

1. Запомнить остаток тюльпанов.
2. `docker compose stop rabbitmq`.
3. Оформить и оплатить заказ (API).
4. `tests/acceptance/tools/sql.sh order "SELECT count(*) FROM outbox_events WHERE published_at IS NULL"`; остаток тюльпанов.
5. `docker compose start rabbitmq`, подождать 30 с.
6. Снова SQL и остаток; статус заказа.

## Ожидаемый результат

- Шаг 3: заказ оплачен (сервисы `ready`: RabbitMQ не входит в `/ready`).
- Шаг 4: неопубликованных событий > 0, остаток не изменился.
- Шаг 6: неопубликованных 0, остаток уменьшился на 4.

## Evidence

- SQL до и после
- Ответы

## Вернуть стенд

RabbitMQ запущен, все сервисы `healthy`.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-04/`, test-oracle — `verdict.md` туда же.
