# AT-ORD-03 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080 (профиль нагрузки, лимиты подняты).
Время: 2026-12-17, ~13:57–14:00 МСК. Покупатель: `at-ord-03@test.bloomy` (зарегистрирован через `register-buyer.sh`).
Базовое тело: тюльпан `0b0e…0108`, самовывоз, `delivery_date` = 2026-12-18 (завтра МСК), слот 13-16, телефон +79210000000.
Упаковка: Крафт `0b0e…0201`. Ключи `Idempotency-Key`: `ord03-k1` … `ord03-k16` (по порядку строк).

## Предусловие

| Что | Результат | Файл |
| --- | --- | --- |
| SQL: сумма qty тюльпанов в активных резервах (все покупатели стенда) | 5 | `00-sql-reserved-before.txt` |
| `GET /api/catalog/items/{тюльпан}` | 200, `stock` 500, `reserved` 0 | `02-GET-catalog_items_…108.txt` |

## Шаги

| Шаг | Запрос | Код | Ключевые поля ответа | Файл |
| --- | --- | --- | --- | --- |
| 1 | 121 тюльпан + Крафт L | 202 | id `cba71e61-…`, `awaiting_payment` | `03-POST-orders.txt` |
| 1 | 122 тюльпана + Крафт L | 400 | `too_many_flowers` | `04-POST-orders.txt` |
| 2 | 15 + S | 202 | id `932b07ab-…` | `05-POST-orders.txt` |
| 2 | 16 + S | 400 | `wrap_size_mismatch` («16 flowers need wrapping of size M, not S») | `06-POST-orders.txt` |
| 2 | 50 + M | 202 | id `26349f3d-…` | `07-POST-orders.txt` |
| 2 | 51 + M | 400 | `wrap_size_mismatch` («… size L, not M») | `08-POST-orders.txt` |
| 3 | открытка 200 символов | 202 | id `f92a425f-…` | `09-POST-orders.txt` |
| 3 | открытка 201 символ | 400 | `card_too_long` | `10-POST-orders.txt` |
| 4 | дата 2026-12-24 (+7) | 202 | id `f4739baf-…` | `11-POST-orders.txt` |
| 4 | дата 2026-12-25 (+8) | 400 | `date_too_far` | `12-POST-orders.txt` |
| 5 | сегодня 2026-12-17, слот 10-13 (сейчас 13:57 МСК) | 400 | `slot_too_soon` | `13-POST-orders.txt` |
| 5 | сегодня, слот 13-16 (уже начался) | 400 | `slot_too_soon` | `14-POST-orders.txt` |
| 6 | промокод `NOPE` | 400 | `promo_invalid` | `15-POST-orders.txt` |
| 6 | промокод `love10` | 202 | id `bc7b91d8-…`, `promo_code` "LOVE10", `discount` 1800 | `16-POST-orders.txt` |
| 7 | доставка без `address_text` | 400 | `bad_address` | `17-POST-orders.txt` |
| 7 | телефон получателя `123` | 400 | `bad_phone` | `18-POST-orders.txt` |
| 8 | без заголовка `Idempotency-Key` | 400 | `idempotency_key_required` | `19-POST-orders.txt` |
| 9 | `pay/decline` для 6 принятых заказов | 200 ×6 | `status` `cancelled` у всех | `20-…` – `25-…pay_decline.txt` |
| 9 | SQL: резервы моих 6 заказов | — | все 6 — `released` | `26-sql-my-reservations-after.txt` |
| 9 | SQL: сумма qty тюльпанов в активных резервах | — | 0 строк (до кейса было 5 — резервы других агентов, за это время сняты ими) | `27-sql-reserved-after.txt` |
| 9 | `GET /api/catalog/items/{тюльпан}` | 200 | `reserved` 0 | `28-GET-catalog_items_…108.txt` |

## Замечания (факты)

- Публичный `GET /api/catalog/items/{id}` показывал `reserved` 0 и до кейса, хотя в БД catalog в тот момент были активные резервы тюльпанов на 5 шт. (чужие заказы).
- Стенд общий: параллельно работали другие агенты, поэтому «вернулся к прежнему» проверено по статусу резервов именно этих 6 заказов.
