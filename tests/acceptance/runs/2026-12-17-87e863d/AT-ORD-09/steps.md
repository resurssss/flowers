# AT-ORD-09 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Время: 2026-12-17 ~13:58 МСК (10:58 UTC).
Покупатель A: `at-ord-09@test.bloomy` (user_id `b6ae26a1-…`), покупатель B: `at-ord-09b@test.bloomy` (user_id `8e50e063-…`).
Тело: 1 тюльпан, самовывоз, 2026-12-18, слот 13-16. Ключ `Idempotency-Key: ord09-same`.

| Шаг | Запрос | Код | Ключевые поля | Файл |
| --- | --- | --- | --- | --- |
| 1 | A: `POST /api/orders` №1 (одновременно с №2, два `api.sh` в фоне + `wait`) | 202 | id `08eeb9e3-1cd5-473a-bce6-73ea6c4947f9`, X-Request-ID 25b43cb6… | `01a-POST-orders-concurrent.txt`, `01a-code.txt` |
| 1 | A: `POST /api/orders` №2 (одновременно) | 202 | id `08eeb9e3-1cd5-473a-bce6-73ea6c4947f9`, X-Request-ID b4bed132… | `01b-POST-orders-concurrent.txt`, `01b-code.txt` |
| 2 | A: тот же запрос через 2 с | 202 | id `08eeb9e3-1cd5-473a-bce6-73ea6c4947f9` | `02-POST-orders.txt` |
| 3 | SQL `idempotency_keys WHERE key='ord09-same'` | — | 1 строка: user A → order `08eeb9e3-…` | `03-sql-idempotency-keys.txt` |
| 4 | B: `POST /api/orders` с ключом `ord09-same` | 202 | id `fc74bdf9-34c3-42a0-8ca1-8d3d026b7c44` (не равен id A) | `04-POST-orders-buyerB.txt` |
| 4 | SQL после шага 4 | — | 2 строки: (A, `08eeb9e3-…`), (B, `fc74bdf9-…`) | `05-sql-idempotency-keys-after-B.txt` |
| доп. | A: `GET /api/orders` | 200 | 1 заказ: `08eeb9e3-…` `awaiting_payment` | `06a-GET-orders-buyerA.txt` |
| доп. | B: `GET /api/orders` | 200 | 1 заказ: `fc74bdf9-…` `awaiting_payment` | `06b-GET-orders-buyerB.txt` |
| 5 | двойной клик на сайте | — | не выполнялся (шаг для tester-buyer, по желанию) | — |
| вернуть | A: `pay/decline` `08eeb9e3-…` | 200 | `cancelled` | `07-POST-orders_08eeb9e3_…_pay_decline.txt` |
| вернуть | B: `pay/decline` `fc74bdf9-…` | 200 | `cancelled` | `08-POST-orders_fc74bdf9_…_pay_decline.txt` |

Примечание: файлы одновременных запросов писались в отдельные папки (чтобы `api.sh` не перезаписал один номер) и потом переименованы; содержимое не менялось.
