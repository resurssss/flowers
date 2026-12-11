# AT-RES-06. Перезапуск Order посреди оплаты

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | НФТ 2, НФТ 7 |
| Исполнитель | tester-chaos |
| Стенд | S1, S2 |

## Цель

Сага переживает падение реплики: заказ доводится до конца, деньги не берутся дважды.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-res-06@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-res-06@test.bloomy` печатает токен).

## Входные данные

1 тюльпан, самовывоз.

## Шаги

1. Оформить заказ (202, ждёт оплаты).
2. `docker compose restart order`, дождаться `healthy`.
3. `pay/confirm`.
4. Админ включает `payment_slow`; оформить второй заказ; сразу `docker compose restart order`; выключить флаг.
5. Через 6 минут посмотреть второй заказ и платежи.
6. Стенд S2: то же, но `kubectl -n bloomy delete pod <одна из реплик order>`.

## Ожидаемый результат

- Шаг 3: заказ оплачен.
- Шаг 5: второй заказ отменён через `payment_timeout`, платёж `voided`, резерв снят.
- Во всех вариантах не больше одного `succeeded` платежа на заказ.

## Evidence

- Ответы
- SQL
- Логи `order`

## Вернуть стенд

Флаг `payment_slow` выключен.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-RES-06/`, test-oracle — `verdict.md` туда же.
