# AT-ORD-11 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Время: 2026-12-17 ~14:00 МСК.
Покупатель A: `at-ord-11@test.bloomy`, покупатель B: `at-ord-11b@test.bloomy`, флорист — `login.sh florist`.
Тело заказов: 1 тюльпан, самовывоз, 2026-12-18, слот 13-16, уникальные `Idempotency-Key` (`ord11-a1-<ts>`, `ord11-a2-<ts>`).

A1 = `dd1815f2-ed65-4bba-a8ac-72fd52029e1b`, A2 = `1f01a613-577e-46c5-b24c-46889d3239c0`.

## Подготовка

| Запрос | Код | Ключевые поля | Файл |
| --- | --- | --- | --- |
| A: `POST /api/orders` (A1) | 202 | `awaiting_payment` | `01-POST-orders.txt` |
| A: `POST /api/orders` (A2) | 202 | `awaiting_payment` | `02-POST-orders.txt` |
| A: `POST /api/orders/{A1}/pay/confirm` | 200 | `status` `paid` | `03-…_pay_confirm.txt` |
| A: `GET /api/orders/{A1}` (через 4 с) | 200 | `paid`, `version` 3 | `04-GET-orders_dd1815f2….txt` |
| A: `GET /api/orders/{A2}` | 200 | `awaiting_payment`, `version` 2 | `05-GET-orders_1f01a613….txt` |

## Шаги

| Шаг | Запрос | Код | Ключевые поля | Файл |
| --- | --- | --- | --- | --- |
| 1 | B: `GET /api/orders/{A1}` | 404 | `not_found` | `06-GET-orders_dd1815f2….txt` |
| 1 | B: `POST /api/orders/{A1}/cancel` | 404 | `not_found` | `07-…_cancel.txt` |
| 1 | B: `POST /api/orders/{A2}/pay/confirm` | 404 | `not_found` | `08-…1f01a613…_pay_confirm.txt` |
| 2 | B: `GET /api/orders` | 200 | `[]` (пустой список) | `09-GET-orders.txt` |
| 1 (проверка) | A: `GET /api/orders/{A1}` | 200 | `paid`, `version` 3 (как до шага 1) | `10-GET-orders_dd1815f2….txt` |
| 1 (проверка) | A: `GET /api/orders/{A2}` | 200 | `awaiting_payment`, `version` 2 (как до шага 1) | `11-GET-orders_1f01a613….txt` |
| 3 | Флорист: `GET /api/orders?limit=100` | 200 | 13 заказов; A1 есть, A2 нет; статусы в списке: paid, assembling, assembled, handed_over, delivered, picked_up, cancelled | `12-GET-orders_limit_100.txt` |
| 3 | Флорист: `GET /api/orders/{A2}` | 404 | `not_found` | `13-GET-orders_1f01a613….txt` |
| 3 | Флорист: `GET /api/orders/{A1}` | 200 | `paid` | `14-GET-orders_dd1815f2….txt` |
| 4 | A: `POST /api/orders/{A2}/pay/decline` | 200 | `cancelled` | `15-…_pay_decline.txt` |
| 3 (доп.) | Флорист: `GET /api/orders` (без параметров) | 200 | 13 заказов; A1 есть, A2 нет | `16-GET-orders.txt` |

Заказ A1 оставлен в статусе `paid` (кейс не требует его отменять).
