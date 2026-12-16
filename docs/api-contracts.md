# Внутренние вызовы между сервисами (порт 8081)

Основа: доска Miro, разделы 5, 5а, 7 и 7а. Эти ручки живут на внутреннем порту, JWT на них не проверяется,
Nginx их не проксирует. Если контракт меняется, сначала правьте доску и этот файл.

Все суммы в копейках (int64). Повторные вызовы безопасны: резерв и платёж идемпотентны по `order_id`.
Каждый вызов несёт заголовок `X-Request-ID`. Ошибка: `{"error":{"code":"...","message":"..."}}`.
Таймаут вызова 2 с, 3 попытки с паузами 200 и 400 мс, circuit breaker (`pkg/httpclient`).

## Как внешние пути доходят до сервисов

Nginx отрезает `/api`: `/api/catalog/items` → сервис `catalog:8080`, путь `/catalog/items`. Так же `/api/account/...` → `/account/...`,
`/api/orders...` → `/orders...`. У Payment снаружи только `/api/payment/flags`. На внутреннем порту пути с тем же префиксом.
Фото: `/media/...` → MinIO. SSE: `GET /api/orders/stream` и `GET /api/catalog/stream` без буферизации.

Синхронных вызовов между сервисами всего два: Order → Catalog (резерв) и Order → Payment (платёж, void).
Остальное события, см. `pkg/events` и `pkg/rabbitmq` (`ServiceQueues`).

## Account (account:8081)

| Вызов | Ответ |
|---|---|
| `GET /.well-known/jwks.json` | 200 `{keys}`: публичные ключи RS256. Catalog, Order и Payment кешируют их и сами проверяют подпись токена. |

Токен: `sub` (user_id), `role` (`buyer`, `florist`, `admin`), `iss` (`JWT_ISSUER`), `exp` (1 час).

## Catalog (catalog:8081)

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /catalog/reservations` | `{order_id, items:[{item_id, qty}]}` | 201 `{expires_at, items:[{item_id, name, price, qty, type?, size?}]}`: резерв на 15 минут, цены актуальные. Повтор с тем же `order_id` возвращает тот же резерв. 409 `{items}`: цветов не хватает или товар снят с продажи. |

Необязательные поля ответа `type` (`flower`, `wrapping`, `ribbon`, `addon`) и `size` (`S`, `M`, `L`, у упаковки): Order сверяет их с запросом покупателя и отменяет заказ с ответом 400, если не совпало. Позиции в ответе должны совпадать с запросом по `item_id` и `qty`, иначе Order отменяет заказ (ответ каталога не подходит).

Списание и снятие резерва только событиями: `order.paid` (списать), `order.cancelled` (снять резерв, а при `restock=true` вернуть остаток на склад).

`order.cancelled` может прийти по заказу, у которого резерва нет: Order шлёт его после таймаута вызова резерва, когда неизвестно, дошёл ли запрос. Catalog должен молча подтвердить такое событие. Повторы тоже безопасны (inbox).

## Payment (payment:8081)

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /payments` | `{order_id, amount}` | 200 `{status}`: `pending`, `succeeded` или `failed`. Идемпотентно по `order_id`. Флаги `payment_fail` и `payment_slow` влияют только на этот вызов. Итог платежа из `pending` приходит событием `payment.succeeded` или `payment.failed`. |
| `POST /payments/{order_id}/confirm` | — | Страница банка: «я оплатил». `pending` → `succeeded`, событие `payment.succeeded`. 200 `{status: succeeded}` (повтор тоже); 409 `{status}`, если платёж уже `failed`, `voided` или `refunded`; 404, если платежа нет. Вызывает Order после проверки, что заказ принадлежит покупателю. |
| `POST /payments/{order_id}/decline` | — | Страница банка: «отклонить платёж». `pending` → `failed`, событие `payment.failed`, Order отменяет заказ. Ответы как у `confirm`. |
| `POST /payments/{order_id}/void` | — | 200 `{status: voided}` или `{status: failed}`; 409 `{status: succeeded}`: платёж успел пройти. |

Refund только по событию `order.cancelled` с `restock=true`, результат уходит событием `payment.refunded`.

Order считает ответ `pending` нормальным ответом (платёж принят и в работе): не повторяет вызов и не считает его сбоем для circuit breaker. Таймаут или 5xx считаются сбоем; после них Order вызывает void, а не «платёж не прошёл».

## Order: внешний API (порт 8080, JWT)

Полное описание с примерами: Swagger UI `/api/orders/docs/`. Кратко то, что нужно сайту.

`POST /api/orders`, роль buyer, заголовок `Idempotency-Key` обязателен. Тело:

```json
{
  "flowers":  [{"item_id": "…", "qty": 5}],
  "wrapping": {"item_id": "…", "size": "S"},
  "ribbon":   {"item_id": "…"},
  "addons":   [{"item_id": "…", "qty": 1}],
  "card_text": "до 200 символов",
  "fulfillment": "delivery | pickup",
  "address_text": "обязателен для delivery",
  "recipient_name": "…", "recipient_phone": "…",
  "delivery_date": "2026-12-12", "slot": "10-13",
  "promo_code": "LOVE10"
}
```

Роль позиции определяется полем запроса (цветы, упаковка, лента, дополнения), поэтому сайт не передаёт `type`. `wrapping` и `ribbon` необязательны. Размер упаковки обязан подходить к числу цветов (S 1–15, M 16–50, L 51+). Дата от сегодня до +7 дней по `STORE_TZ`, слот начинается не раньше чем через 2 часа. Доставка стоит 300 ₽ (`30000` копеек), самовывоз бесплатный; промокод даёт скидку на состав заказа (цветы, упаковка, лента, дополнения), не на доставку.

| Ответ | Когда |
|---|---|
| 201 заказ | оплачен, статус `paid` («Принят») |
| 202 заказ | платёж `pending` или проверяется (`awaiting_payment`, `payment_timeout`): итог придёт по SSE |
| 400 | нарушено правило: `too_many_flowers`, `wrap_size_mismatch`, `card_too_long`, `bad_slot`, `slot_too_soon`, `date_too_far`, `promo_invalid`, `idempotency_key_required` и т.д. |
| 402 `payment_failed` | платёж отклонён; заказ создан и отменён |
| 409 `out_of_stock` | цветов не хватает; в ответе `items` от Catalog (только в первом ответе, при повторе с тем же ключом их нет) |
| 503 `catalog_unavailable`, `payment_unavailable` | зависимость не отвечает; заказ отменён |

В ответах 402, 409 и 503 есть `order_id`. Повтор с тем же `Idempotency-Key` возвращает тот же результат и не создаёт второй заказ.

Остальное: `GET /api/orders` (покупатель свои, флорист все; `?status=&limit=&offset=`), `GET /api/orders/{id}` (с историей статусов), `POST /api/orders/{id}/cancel`, `POST /api/orders/{id}/pay/confirm` и `/pay/decline` (покупатель отвечает на странице банка: оплатил или отклонил; 409 `pay_not_allowed`, если заказ уже не ждёт оплаты), `POST /api/orders/{id}/advance` (флорист), `GET /api/orders/slots?date=`, `POST /api/orders/promo/check`, `GET /api/orders/stream` (SSE, событие `status`). Суммы в копейках. Заказ в статусе `reserving` в списках не показывается.

## События RabbitMQ

Формат и полезная нагрузка: `pkg/events`. Exchange `bloomy.events` (topic), routing key равен `event_type`.

| Событие | От кого | Кому |
|---|---|---|
| `order.paid` | Order | Catalog |
| `order.cancelled` | Order | Catalog, Payment |
| `order.status_changed` | Order | все копии Order (временные очереди, SSE) |
| `payment.succeeded`, `payment.failed` | Payment | Order |
| `payment.refunded` | Payment | Order |
| `catalog.item_changed` | Catalog | Catalog (одна копия, Redis общий) |
