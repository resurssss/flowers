Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh` в этой папке и SQL только на чтение (order). `steps.md` использован как указатель.
A1 = `dd1815f2-ed65-4bba-a8ac-72fd52029e1b` (оплачен: `03-…pay_confirm.txt` `"status":"paid"`), A2 = `1f01a613-577e-46c5-b24c-46889d3239c0` (`05-GET-…` `"awaiting_payment"`).

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: B `GET A1` — 404 | `06-GET-orders_dd1815f2….txt`: `HTTP 404`, `"code":"not_found"` | да |
| Шаг 1: B `cancel A1` — 404 | `07-POST-…dd1815f2…_cancel.txt`: `HTTP 404`, `"not_found"` | да |
| Шаг 1: B `pay/confirm A2` — 404 | `08-POST-…1f01a613…_pay_confirm.txt`: `HTTP 404`, `"not_found"` | да |
| Шаг 1: заказы A не изменились | `10-GET-…dd1815f2….txt`: `"paid"`, version 3, как в `04-…`; `11-GET-…1f01a613….txt`: `"awaiting_payment"`, version 2, как в `05-…` (файлы 04/10 и 05/11 одной длины, 1154 и 1074 байт) | да |
| Шаг 2: у B заказов A нет | `09-GET-orders.txt`: `HTTP 200`, тело `[]` | да |
| Шаг 3: в списке флориста есть A1, нет A2 | `12-GET-orders_limit_100.txt` и `16-GET-orders.txt`: 13 заказов, первый `dd1815f2-…` `paid`, `1f01a613` нет. Статусы в списке: paid, assembling, assembled, handed_over, delivered, picked_up, cancelled. `awaiting_payment` нет | да |
| Шаг 3: флорист `GET A2` — 404 | `13-GET-orders_1f01a613….txt`: `HTTP 404`, `"not_found"` | да |
| Шаг 3: флорист `GET A1` — 200 | `14-GET-orders_dd1815f2….txt`: `HTTP 200`, `"status":"paid"` | да |

## Замечания

- Единственный `cancelled` в списке флориста — `2a6a23c1-…`. По SQL проверяющего он был оплачен, затем отменён покупателем: `refund_status` `refunded`, `cancel_reason` `buyer_cancelled`. Флорист видит его законно, это не неоплаченный заказ.
- Шаг 4 (`pay/decline` для A2): `15-…pay_decline.txt` вернул `HTTP 200`, `"status":"cancelled"`. A1 остался `paid` и есть в очереди флориста. Это может повлиять на другие кейсы, которые считают заказы флориста.
