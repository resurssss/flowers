Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh` в этой папке. `steps.md` использован как указатель.
A = `4bbc765e-…` (доставка), B = `0bc81357-…` (доставка), C = `61fbe3c5-…` (самовывоз). Все три оплачены: `04-`–`06-…pay_confirm.txt` вернули `"status":"paid"`.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| A доведён до `assembled` | `07-…advance.txt` `"assembling"`, `08-…advance.txt` `"assembled"` | да |
| A: отмена — 200, `cancelled` | `09-…4bbc765e…_cancel.txt`: `HTTP 200`, `"status":"cancelled"`, `"cancel_reason":"buyer_cancelled"`, `"refund_status":"pending"` | да |
| A: `refund_status` → `refunded` | `20-GET-orders_4bbc765e….txt` (через ~6 с): `"refund_status":"refunded"`; в history `assembled → cancelled`, actor `buyer` | да |
| B доведён до `handed_over` | `10-`–`12-…advance.txt`: `assembling`, `assembled`, `handed_over` | да |
| B: отмена — 409 `cancel_not_allowed` | `13-…0bc81357…_cancel.txt`: `HTTP 409`, `"code":"cancel_not_allowed"` | да |
| B: статус не изменился | `14-GET-orders_0bc81357….txt`: `"status":"handed_over"`, `"refund_status":"none"`, version 6 (как после `12-…`); последний переход в history `assembled → handed_over` | да |
| C доведён до `picked_up` | `15-`–`17-…advance.txt`: `assembling`, `assembled`, `picked_up` | да |
| C: отмена — 409 `cancel_not_allowed` | `18-…61fbe3c5…_cancel.txt`: `HTTP 409`, `"code":"cancel_not_allowed"` | да |

## Замечания

- Для C кейс не требует проверять, что статус не изменился, но `19-GET-…61fbe3c5….txt` это подтверждает: `"picked_up"`, version 6, `"refund_status":"none"`.
- Сразу после отмены A `refund_status` был `pending`, а `refunded` пришёл асинхронно, в пределах 6 с. Это соответствует ожиданию «→ `refunded`».
