# Внутренние вызовы между сервисами (порт 8081)

Основа: доска Miro, разделы 5, 5а, 7 и 7а. Эти ручки живут на внутреннем порту, JWT на них не проверяется,
Nginx их не проксирует. Если контракт меняется, сначала правьте доску и этот файл.

Все суммы в копейках (int64). Повторные вызовы безопасны: резерв и платёж идемпотентны по `order_id`.
Каждый вызов несёт заголовок `X-Request-ID`. Ошибка: `{"error":{"code":"...","message":"..."}}`.
Таймаут вызова 2 с, 3 попытки с паузами 200 и 400 мс, circuit breaker (`pkg/httpclient`).

## Как внешние пути доходят до сервисов

Nginx отрезает `/api`: `/api/catalog/items` → сервис `catalog:8080`, путь `/catalog/items`. Так же `/api/account/...` → `/account/...`,
`/api/orders...` → `/orders...`. У Payment снаружи только `/api/payment/flags`. На внутреннем порту пути с тем же префиксом.
Фото: `/media/...` → MinIO. SSE: `GET /api/orders/stream` без буферизации.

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
| `POST /catalog/reservations` | `{order_id, items:[{item_id, qty}]}` | 201 `{expires_at, items:[{item_id, name, price, qty}]}`: резерв на 15 минут, цены актуальные. Повтор с тем же `order_id` возвращает тот же резерв. 409 `{items}`: цветов не хватает или товар снят с продажи. |

Списание и снятие резерва только событиями: `order.paid` (списать), `order.cancelled` (снять резерв, а при `restock=true` вернуть остаток на склад).

## Payment (payment:8081)

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /payments` | `{order_id, amount}` | 200 `{status}`: `pending`, `succeeded` или `failed`. Идемпотентно по `order_id`. Флаги `payment_fail` и `payment_slow` влияют только на этот вызов. Итог платежа из `pending` приходит событием `payment.succeeded` или `payment.failed`. |
| `POST /payments/{order_id}/void` | — | 200 `{status: voided}` или `{status: failed}`; 409 `{status: succeeded}`: платёж успел пройти. |

Refund только по событию `order.cancelled`, результат уходит событием `payment.refunded`.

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
