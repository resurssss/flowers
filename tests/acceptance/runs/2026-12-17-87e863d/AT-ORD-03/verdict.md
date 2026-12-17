Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: файлы ответов `api.sh` в этой папке и SQL только на чтение (catalog). `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| 121 тюльпан + L — 202 | `03-POST-orders.txt`: `HTTP 202`, `"qty":121`, `"status":"awaiting_payment"` | да |
| 122 + L — 400 `too_many_flowers` | `04-POST-orders.txt`: `HTTP 400`, `"code":"too_many_flowers"` | да |
| 15 + S — 202 | `05-POST-orders.txt`: `HTTP 202`, `"qty":15` | да |
| 16 + S — 400 `wrap_size_mismatch` | `06-POST-orders.txt`: `"16 flowers need wrapping of size M, not S"` | да |
| 50 + M — 202 | `07-POST-orders.txt`: `HTTP 202`, `"qty":50` | да |
| 51 + M — 400 `wrap_size_mismatch` | `08-POST-orders.txt`: `"51 flowers need wrapping of size L, not M"` | да |
| открытка 200 символов — 202 | `09-POST-orders.txt`: `HTTP 202` (в запросе 200 символов «а», проверено подсчётом) | да |
| открытка 201 символ — 400 `card_too_long` | `10-POST-orders.txt`: `"code":"card_too_long"` | да |
| +7 (2026-12-24) — 202 | `11-POST-orders.txt`: `HTTP 202`, `"delivery_date":"2026-12-24"` | да |
| +8 (2026-12-25) — 400 `date_too_far` | `12-POST-orders.txt`: `"code":"date_too_far"` | да |
| Шаг 5 — 400 `slot_too_soon` | `13-POST-orders.txt` (сегодня 10-13, запрос в 10:57:39Z = 13:57 МСК) и `14-POST-orders.txt` (сегодня 13-16): оба `"code":"slot_too_soon"` | да |
| `NOPE` — 400 `promo_invalid` | `15-POST-orders.txt`: `"code":"promo_invalid"` | да |
| `love10` — принят, код нормализован | `16-POST-orders.txt`: `HTTP 202`, `"promo_code":"LOVE10"`, `"discount":1800` | да |
| Шаг 7 — 400 `bad_address`, 400 `bad_phone` | `17-POST-orders.txt`: `"code":"bad_address"`; `18-POST-orders.txt`: `"code":"bad_phone"` | да |
| Шаг 8 — 400 `idempotency_key_required` | `19-POST-orders.txt`: `"code":"idempotency_key_required"` | да |
| Шаг 9 — резервы сняты, `reserved` вернулся к прежнему | `20-…`–`25-…pay_decline.txt`: шесть ответов `HTTP 200`, `"status":"cancelled"`; `26-sql-my-reservations-after.txt`: все 6 резервов `released`; `02-GET-…108.txt` до кейса `"reserved":0`, `28-GET-…108.txt` после `"reserved":0`, `stock` 495 в обоих. Повторный SQL проверяющего: у 6 резервов строки на 121/15/50/1/1/1 тюльпанов, все `released` | да |

## Замечания

- В `steps.md` указано «`stock` 500» в предусловии, а в `02-GET-…108.txt` `"stock":495`. Предусловие кейса («остаток не меньше 500») формально не выполнено на 5 шт., но на результат не влияет: самый большой заказ 121.
- Запись в `steps.md` про «5 шт. в активных резервах при `reserved` 0» — неточная трактовка. Поле `reserved` считает только активные и не истёкшие резервы (`services/catalog/internal/store/store.go`, константа `reserved`). Проверяющий нашёл единственный резерв тюльпанов в этом окне: `d55cb55b-…` на 5 шт., создан 10:57:27, сейчас `confirmed`. Его подтверждение и объясняет `stock` 495 (`updated_at` 10:57:32). Расхождения в системе здесь нет.
- Стенд общий, поэтому «вернулся к прежнему» проверено по резервам именно этих 6 заказов и по `reserved` 0 → 0. Сумма по всем резервам для этого не использовалась.
