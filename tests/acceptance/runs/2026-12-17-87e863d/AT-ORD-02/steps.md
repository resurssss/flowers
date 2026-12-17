# AT-ORD-02 — шаги исполнителя

Прогон 2026-12-17-87e863d, стенд S1 (bloomytest). Покупатель at-ord-02@test.bloomy, заказ `d55cb55b-f694-4968-b214-cfefa55d5b90`.

Отклонение от плана: браузер (Playwright MCP) недоступен — шаги «через сайт» выполнены теми же запросами API, что шлёт сайт (`frontend/index.html`: `POST /orders`, `POST /orders/{id}/pay/confirm`, `POST /orders/{id}/advance`, `GET /orders?status=`), через `tools/api.sh`. Скриншотов нет — пометка «через API вместо браузера».

Входные данные: в интерфейсе конструктора нет варианта «без упаковки» (`WRAPS` в `frontend/index.html`: Крафт 0 ₽, Матовая, Прозрачная, Тканевая), поэтому выбрана упаковка «Крафт» (0 ₽), лента «Коралловая» (0 ₽), size S, как формирует тело `orderBody()`.

## Шаг 1. Покупатель: оформить и оплатить (через API вместо браузера)
- `POST /api/orders` (5 × Тюльпан `…0108`, pickup, delivery_date 2026-12-18, slot 16-19, уникальный Idempotency-Key) → HTTP 202, `status: awaiting_payment`, `delivery_price: 0`, `items_total: 90000`, `total: 90000`, `fulfillment: pickup`. Файл `01-POST-orders.txt`.
- На стенде PAYMENT_CONFIRM=true, поэтому сайт ведёт на страницу банка; там «Оплатить» = `POST /api/orders/{id}/pay/confirm` → HTTP 200, `status: paid` («Принят»), `delivery_price: 0`. Файл `02-POST-orders_…_pay_confirm.txt`.

## Шаг 2. Флорист: «следующий статус» три раза (через API вместо браузера)
- 1-й `POST /api/orders/{id}/advance` (токен флориста) → HTTP 200, `status: assembling`. Файл `03-…advance.txt`.
- 2-й → HTTP 200, `status: assembled`. Файл `04-…advance.txt`.
- 3-й → HTTP 200, `status: picked_up`. Файл `05-…advance.txt`.
- Фильтр панели флориста «Выдан»: `GET /api/orders?limit=200&status=picked_up` → HTTP 200, заказ в списке. Файл `06-GET-orders_limit_200_status_picked_up.txt`.
- Статус `handed_over` («Передан в доставку») ни в одном ответе и в истории не появился.

## Шаг 3. Покупатель: карточка заказа с историей
- `GET /api/orders/{id}` (токен покупателя) → HTTP 200, `status: picked_up`, `version: 6`, `delivery_price: 0`. Файл `07-GET-orders_d55cb55b_….txt`.
- `history` содержит 6 записей:
  1. "" → reserving, actor buyer
  2. reserving → awaiting_payment, actor system
  3. awaiting_payment → paid, actor system
  4. paid → assembling, actor florist
  5. assembling → assembled, actor florist
  6. assembled → picked_up, actor florist
- Записи 3–6 (от «Принят» до «Выдан») — 4 перехода с actor system/florist; дополнительно в истории есть 2 начальных перехода (reserving, awaiting_payment), один из них с actor buyer.

## Шаг 4. Флорист: ещё раз «следующий статус»
- На сайте кнопка строится функцией `nextLabel()`, для `picked_up` она возвращает undefined — кнопки нет (по коду, не по скриншоту).
- `POST /api/orders/{id}/advance` (флорист) → HTTP 409, `{"error":{"code":"advance_not_allowed","message":"the order cannot be moved from its status"}}`. Файл `08-…advance.txt`.
