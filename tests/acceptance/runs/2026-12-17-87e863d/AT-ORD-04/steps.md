# AT-ORD-04 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.

Отклонения от плана:
- Браузера (Playwright MCP) на машине нет: шаги «на сайте» выполнены через API вместо браузера — тем же `POST /api/orders`, что шлёт сайт (`orderBody()`/`pay()`), скриншотов нет.
- По указанию координатора вместо гортензий (`…102`, остаток 5, 6 штук) взята эустома `0b0e0000-0000-4000-8000-000000000107`: флорист выставил ей остаток 50 (`PUT /api/catalog/items/…107/stock {"stock":50}`), заказ на 60 штук; в конце остаток возвращён в 500. Остатки других товаров не менялись. Гортензии не трогались.
- Сайт не даёт положить в букет больше доступного (`room()` в конструкторе ограничивает кнопку «+» остатком), поэтому превышение воспроизведено только через API. Что показал бы сайт на 409: по коду `payFail()` — тост «Не хватило цветов: наличие обновлено, измените состав букета», перезагрузка каталога и возврат к выбору цветов (это чтение кода, не наблюдение).

Покупатель `at-ord-04@test.bloomy` (register-buyer.sh).

## Предусловие
- 10:59:10Z: Эустома stock 500, активных резервов на неё 0. `00-sql-eustoma-initial.txt`.
- Флорист: `PUT /api/catalog/items/0b0e…107/stock {"stock":50}` → HTTP 200, `stock` 50, `version` 4, X-Request-ID `b674d20be7d1a869a9054f6f82095249`. `02-PUT-…_stock.txt`.
- Покупатель: `GET /api/catalog/items` → Эустома `stock` 50, `reserved` 0, доступно 50. `03-GET-catalog_items.txt`.

## Шаг 1. Букет из 60 эустом, самовывоз, «Оформить» (через API вместо браузера)
- 10:59:17Z, перед запросом: stock 50. `04-sql-eustoma-before-post.txt`.
- `POST /api/orders` (эустома × 60, Крафт `L`, лента Коралловая, `fulfillment` `pickup`, новый Idempotency-Key) → HTTP 409, X-Request-ID `43184c37c98e3a6477bd3a9fd0a92bde`. `05-POST-orders.txt`.
  Тело: `{"error":{"code":"out_of_stock","message":"not enough flowers in stock"},"order_id":"75e8f410-6489-4247-b989-46e575640894","items":[{"item_id":"0b0e…107","name":"Эустома","requested":60,"available":50}]}`.

## Шаг 2. Повтор с новым ключом
- `POST /api/orders` с тем же телом и новым Idempotency-Key → HTTP 409, X-Request-ID `1852aec1edf893bb64fb3f96f4364167`, `order_id` `325207ce-bf43-4b9c-860c-75bd9b033324`, `items`: Эустома `requested` 60, `available` 50. `06-POST-orders.txt`.

## Шаг 3. Платежи
`07-sql-after-409.txt` (10:59:23Z):
- `SELECT count(*) FROM payments WHERE order_id='75e8…'` → 0; для `325207ce-…` → 0.
- order: оба заказа `cancelled`, `cancel_reason` `out_of_stock`, `total` 0.
- catalog `reservations` для обоих order_id — 0 строк.

## Шаг 4. Флорист: остаток эустомы
- `GET /api/catalog/items` с токеном флориста → Эустома `stock` 50, `reserved` 0, X-Request-ID `c410b6bc07700af5e281a9fd06eb4caa`. `08-GET-catalog_items.txt`. SQL stock 50 — в `07-…`.

## Дополнительно
- `GET /api/orders?limit=200` покупателя (`09-GET-orders_limit_200.txt`): оба заказа в списке со `status` `cancelled`, `cancel_reason` `out_of_stock`, `items` `[]`, `items_total` 0, `total` 0. По коду `mapOrder()` сайт покажет их в «Моих заказах» как отменённые.

## Вернуть стенд
- Флорист: `PUT /api/catalog/items/0b0e…107/stock {"stock":500}` → HTTP 200, X-Request-ID `f9f42e8b470318b7d70c6b3c9de63fcb`. `10-PUT-…_stock.txt`.
- 10:59:27Z: Эустома stock 500. `11-sql-eustoma-restored.txt`.
