# Внутренние вызовы между сервисами (порт 8081)

Черновик по разделам 2.1–2.4, 2.8, 2.12, 2.16, 2.17 доски (раздел 6). Эти ручки живут на внутреннем порту,
JWT на них не проверяется, Nginx их не проксирует. Прежде чем писать код, договоритесь, что тут всё верно, и правьте этот файл.

Все суммы в копейках (int64). Все повторные вызовы безопасны: резервы и платёж идемпотентны по `order_id`.
Каждый вызов несёт заголовок `X-Request-ID`. Ошибка: `{"error":{"code":"...","message":"..."}}`.

## Как внешние пути доходят до сервисов

Nginx отрезает `/api`: `/api/catalog/items` → сервис `catalog:8080`, путь `/catalog/items`. Так же `/api/orders...` → `/orders...`,
`/api/delivery/...` → `/delivery/...`. У Payment снаружи только `/api/payment/flags`. На внутреннем порту пути с тем же префиксом.

## Catalog (catalog:8081)

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /catalog/reservations` | `{order_id, items:[{item_id, qty}]}` | 201 `{order_id, expires_at, items:[{item_id, name, price, qty}]}`. Повтор с тем же `order_id` возвращает уже созданный резерв. 409 `{code, items:[...]}`: цветов не хватает или товар скрыт (названия в ответе). |
| `POST /catalog/reservations/{order_id}/confirm` | — | 200 (повтор тоже 200). Если резерв просрочен (`expired`), Catalog пробует занять остаток заново. 409 `reservation_lost`: резерв снят (`released`) или заново занять не вышло. |
| `DELETE /catalog/reservations/{order_id}` | — | 204. И когда резерва нет, и когда он уже снят (`released`, `expired`). |

## Delivery (delivery:8081)

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /delivery/deliveries` | `{order_id, slot_id, delivery_type, recipient_name, recipient_phone, address}` | 201 `{slot_date, time_from, time_to, type, price, expires_at}`. 409: слот занят. 400: тип слота не совпал с `delivery_type` или слот начинается раньше чем через 2 часа (STORE_TZ). |
| `POST /delivery/deliveries/{order_id}/confirm` | — | 200 (`reserved` → `waiting`; повтор 200). `expired` → `waiting`, если место ещё есть. 409 `reservation_lost`: иначе или доставка отменена. |
| `POST /delivery/deliveries/{order_id}/cancel` | — | 200 для `reserved`, `waiting`, `ready`, а также для уже `cancelled` и `expired`. 409 `{status}` только для `in_transit` и `delivered`. |

## Payment (payment:8081)

Ответ всегда 200 с `{status}`; решение принимает Order. Это предложение, раздел 2.4 про коды Payment молчит.

| Вызов | Тело | Ответ |
|---|---|---|
| `POST /payments` | `{order_id, amount}` | `{status}`: `pending` (платёж ещё проводится), `succeeded`, `failed`. Повтор с тем же `order_id` возвращает текущий статус. Флаги `payment_fail`, `payment_slow` влияют только на этот вызов. |
| `POST /payments/{order_id}/void` | — | `{status: voided}` (платежа не было или он был `pending`: опоздавший платёж уже ничего не спишет); `{status: failed}` (платёж уже отклонён); 409 `{status: succeeded}` (платёж успел пройти). Отвечает сразу, `payment_slow` его не замедляет. |
| `POST /payments/{order_id}/refund` | — | `{status: refunded}`. Только из `succeeded`, повтор не публикует `PaymentRefunded` второй раз. Страховка из 2.13. |

## События RabbitMQ

Формат и полезная нагрузка: `pkg/events`. Очереди и кто что слушает: `pkg/rabbitmq` (`ServiceQueues`).
