# AT-ORD-13 — шаги исполнителя

Прогон 2026-12-17-87e863d, стенд S1 (bloomytest). Покупатель at-ord-13@test.bloomy, флорист из `.env`.

Отклонение от плана: браузер (Playwright MCP) недоступен — действия в панели флориста выполнены теми же запросами, что шлёт сайт (`frontend/index.html`, `rFlorist()`: `GET /api/orders?limit=200&status=<чип>`; кнопка «Следующий статус» = `POST /api/orders/{id}/advance`), через `tools/api.sh`. Скриншотов нет — пометка «через API вместо браузера».

## Предусловие: заказы в разных статусах (созданы в этом кейсе)
Все заказы — покупателя at-ord-13, 3 × Роза Pink, Крафт, завтра (2026-12-18), слот 13-16, уникальные Idempotency-Key.
| Заказ | Как получен | Итоговый статус | Файлы |
| --- | --- | --- | --- |
| 5c7f2713-5d58-4951-91a6-a9bf05bae14f | delivery, pay/confirm, advance ×4 | delivered | 01, 04, 07–10 |
| 72a51e2f-7966-4544-a7fa-2ffb4e8182dc | pickup, pay/confirm, advance ×1 | assembling | 02, 05, 11 |
| 87595c95-a062-492a-8a1f-12c8ba22bf30 | pickup, pay/decline | cancelled (не был оплачен) | 03, 06 |
| d77d988f-9180-42a7-9a1a-0c1be7dd2575 | pickup, pay/confirm | paid | 22, 24 |
| 2a6a23c1-a2bc-439e-81c6-69d828fa98f7 | pickup, pay/confirm, `POST /cancel` покупателем | cancelled, refund_status pending | 23, 25, 26 |
| af718caa-0bd5-48f1-a0f7-bc4874d14872 | delivery, pay/confirm, advance ×3 | handed_over | 35–39 |
Кроме того, в списке флориста видны заказы других кейсов (d55cb55b — AT-ORD-02, de07ad1b, 644c948d, d5291fb7).

## Шаг 1. Фильтр по каждому статусу (через API вместо браузера)
Первый проход (файлы 12–21), когда ещё не было заказов в paid, handed_over и оплаченных отменённых:
- «Все» → 6 заказов: assembling 3, delivered 1, picked_up 1, assembled 1 (файл 12).
- paid 0, assembling 3 (все assembling), assembled 1, handed_over 0, delivered 1, picked_up 1, cancelled 0 (файлы 13–19).
- `status=awaiting_payment` → HTTP 200, пустой список (файл 20); `status=bogus` → HTTP 400 `{"code":"bad_status","message":"unknown status \"bogus\""}` (файл 21).
- В базе в этот момент 7 заказов cancelled (`sql-status-counts.txt`); все 7 отменены из awaiting_payment (не были оплачены) — в списке флориста их нет ни в «Все», ни в «Отменён». Описание ручки в `services/order/internal/api/api.go`: флорист видит только заказы, которые были оплачены (включая отменённые после оплаты).

Второй проход (файлы 27–34, 40, 41), после создания заказов в paid, cancelled-после-оплаты и handed_over:
| Чип | Ответ | Статусы в ответе | id (первые 8 символов) |
| --- | --- | --- | --- |
| Все | 8 (файл 27), позже 9 (файл 41) | cancelled 1, paid 1, assembling 3, delivered 1, picked_up 1, assembled 1 (+ handed_over 1 в файле 41) | |
| Принят (paid) | 1 | paid | d77d988f |
| Собирается (assembling) | 3 | assembling ×3 | 72a51e2f, de07ad1b, 644c948d |
| Собран (assembled) | 1 | assembled | d5291fb7 |
| Передан в доставку (handed_over) | 0 (файл 31), 1 (файл 40) | handed_over | af718caa |
| Доставлен (delivered) | 1 | delivered | 5c7f2713 |
| Выдан (picked_up) | 1 | picked_up | d55cb55b |
| Отменён (cancelled) | 1 | cancelled | 2a6a23c1 |
- Сверка с базой: `sql-paid-orders-by-status.txt` — среди заказов, у которых в истории есть переход в paid: assembled 1, assembling 3, cancelled 1, delivered 1, paid 1, picked_up 1 (до создания af718caa).

## Шаг 2. «Следующий статус» на заказе в delivered
- В коде сайта `nextLabel()` для `delivered` возвращает undefined — кнопка не рисуется (по коду, не по скриншоту).
- `POST /api/orders/5c7f2713-…/advance` (флорист) → HTTP 409 `{"error":{"code":"advance_not_allowed","message":"the order cannot be moved from its status"}}`. Файл 42.

## Шаг 3. Покупателем `POST /api/orders/{id}/advance`
- `POST /api/orders/d77d988f-…/advance` (токен покупателя at-ord-13, свой заказ в paid) → HTTP 403 `{"error":{"code":"forbidden","message":"not enough rights"}}`. Файл 43.
- `GET /api/orders/d77d988f-…` после этого → status paid, version 3 (не изменился). Файл 44.
