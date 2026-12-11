# AT-ORD-15. Список доступных слотов

| Поле | Значение |
| --- | --- |
| Приоритет | P3 |
| Требования | O2 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Сайт показывает только слоты, которые можно выбрать.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-ord-15@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-ord-15@test.bloomy` печатает токен).

## Входные данные

Даты: сегодня, завтра, сегодня + 7, сегодня + 8 (МСК).

## Шаги

1. `GET /api/orders/slots?date=<дата>` для каждой даты.

## Ожидаемый результат

- Сегодня: `available` = false у слотов, которые начинаются раньше чем через 2 часа.
- Завтра и +7: все четыре слота `available` = true (если сейчас не позже 22:00 МСК накануне).
- +8: все `available` = false или 400.

## Evidence

- Ответы `api.sh`, текущее время МСК

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ORD-15/`, test-oracle — `verdict.md` туда же.
