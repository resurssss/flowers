Вердикт: Pass

Проверяющий: test-oracle. Источник ожиданий: `tests/acceptance/cases/AT-ORD-13.md`. Браузера не было: чипы фильтра панели флориста проверены тем же запросом `GET /api/orders?limit=200&status=<чип>`; скриншотов нет.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: при фильтре по статусу в списке только заказы этого статуса | Проверено скриптом по всем ответам. Первый проход (10:58:00Z): `13` paid 0, `14` assembling 3/3, `15` assembled 1/1, `16` handed_over 0, `17` delivered 1/1, `18` picked_up 1/1, `19` cancelled 0, `20` awaiting_payment 0. Второй проход (10:58:19–27Z): `28` paid 1/1 (`d77d988f`), `29` assembling 3/3, `30` assembled 1/1, `31` handed_over 0, `40` handed_over 1/1 (`af718caa`), `32` delivered 1/1, `33` picked_up 1/1, `34` cancelled 1/1 (`2a6a23c1`). Ни в одном отфильтрованном ответе нет чужого статуса | да |
| Сверка с `GET /api/orders?status=` / общим списком | `27-GET-orders_limit_200.txt`: 8 заказов (cancelled 1, paid 1, assembling 3, delivered 1, picked_up 1, assembled 1), сумма по чипам 1+3+1+0+1+1+1 = 8; `41-…`: 9 (добавился handed_over). `sql-paid-orders-by-status.txt` совпадает с этим распределением. Неизвестный статус: `21-…status_bogus.txt` → HTTP 400 `bad_status` | да |
| Шаг 2: на `delivered` кнопки нет или 409 `advance_not_allowed` | `42-POST-orders_5c7f2713…_advance.txt`: HTTP 409, `"code":"advance_not_allowed"` (заказ `5c7f2713` в delivered, `17-…`/`32-…`) | да |
| Шаг 3: покупатель `POST /advance` → 403 | `43-POST-orders_d77d988f…_advance.txt`: HTTP 403, `"code":"forbidden"`; `44-GET-orders_d77d988f….txt`: статус `paid`, version 3, не изменился | да |

## Замечания

- Флорист не видит заказы, которые не были оплачены (7 cancelled из `awaiting_payment` в `sql-status-counts.txt` не попадают ни в «Все», ни в «Отменён»). Так задумано: `services/order/internal/api/api.go` пишет, что флорист видит «only the orders that were paid (including paid ones cancelled later)». Это не расхождение.
- Отсутствие кнопки на шаге 2 подтверждено только кодом сайта (`nextLabel()`), визуально не проверено. Серверная часть (409) проверена.
