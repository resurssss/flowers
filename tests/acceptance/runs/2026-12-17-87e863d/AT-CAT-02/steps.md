# AT-CAT-02 — шаги исполнителя

Прогон 2026-12-17-87e863d, стенд S1 (bloomytest). Админ и флорист — учётки из `.env` (`tools/login.sh admin`). Товар `26734252-e807-4ba4-b8da-a6dfbb9c8ae0`.

Отклонение от плана: браузер (Playwright MCP) недоступен — действия в панели админа выполнены теми же запросами, что шлёт сайт (`frontend/index.html`: `itemForm()` → `POST /api/catalog/items` и `PUT /api/catalog/items/{id}` с полями type, name, description, price в копейках, attributes; «Снять» → `DELETE /api/catalog/items/{id}`; «Вернуть» → `POST /api/catalog/items/{id}/restore`; витрина гостя → `GET /api/catalog/items` без токена). Пометка «через API вместо браузера». Скриншотов нет.

Кейс выполнен через ~3 мин после старта исполнителя (11:00:08 UTC).

## Шаг 1. Админ создаёт товар
- `POST /api/catalog/items` `{"type":"flower","name":"Тестовый цветок","description":"для приёмки","price":12345,"attributes":{}}` (123,45 ₽ → 12345 коп., как считает `Math.round(parseFloat(...)*100)` на сайте) → HTTP 201, `stock: 0`, `reserved: 0`, `is_active: true`, `version: 1`. Файл `01-POST-catalog_items.txt`.
- Замечание по форме сайта: поле «Цена, ₽» имеет `step="1"`; значение с копейками в API принято.

## Шаг 2. Витрина как гость
- `GET /api/catalog/items` без токена → HTTP 200, 25 товаров, среди них «Тестовый цветок», price 12345, stock 0. Файл `02-GET-catalog_items.txt`.
- `GET /api/catalog/items/{id}` без токена → HTTP 200, тот же товар. Файл `03-…`.
- Админский список `GET /api/catalog/admin/items` → товар есть, is_active true. Файл `04-GET-catalog_admin_items.txt`.
- Как это рисует сайт (по коду `rFlowers()`, строка 804; не скриншот): у цветка со stock 0 подпись «все в букете» (класс out), кнопка «+» не добавляет (`room()` = 0, тост «…: на складе только 0 шт.»).

## Шаг 3. Цена 150 ₽ и витрина
- 11:00:17.201 `PUT /api/catalog/items/{id}` с price 15000 → HTTP 200, price 15000, version 2. Файл `05-PUT-catalog_items_….txt`.
- Опрос витрины `GET /api/catalog/items` каждые ~0,5 с (`price-poll.txt`): уже первый ответ в 11:00:17.279 (через ~22 мс после ответа PUT) показывает price 15000; так же во всех 6 опросах. Итоговый запрос — файл `06-GET-catalog_items.txt` (price 15000).

## Шаг 4. Снять с продажи
- 11:00:25 `DELETE /api/catalog/items/{id}` → HTTP 204. Файл `07-DELETE-catalog_items_….txt`.
- Через 1 с витрина `GET /api/catalog/items` → 24 товара, «Тестового цветка» нет. Файл `08-GET-catalog_items.txt`.
- `GET /api/catalog/items/{id}` (гость) → HTTP 404 `{"error":{"code":"not_found","message":"Товар не найден"}}`. Файл `09-…`.
- В админском списке товар остаётся с `is_active: false` («снят»). Файл `10-GET-catalog_admin_items.txt`.

## Шаг 5. Вернуть в продажу
- `POST /api/catalog/items/{id}/restore` → HTTP 200, is_active true, version 4, price 15000, stock 0. Файл `11-POST-…_restore.txt`.
- Через 1 с витрина → 25 товаров, «Тестовый цветок» price 15000 есть. Файл `12-GET-catalog_items.txt`. `GET /api/catalog/items/{id}` → HTTP 200. Файл `13-…`.

Товар после кейса используется в AT-ORD-10 (тем же исполнителем); в конце AT-ORD-10 снят с продажи.
