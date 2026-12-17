# AT-ORD-15 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080.
Покупатель: `at-ord-15@test.bloomy`. Время запросов: 2026-12-17 14:00:03 МСК (11:00:03 UTC) — `00-time-msk.txt`.

| Шаг | Запрос | Код | `available` по слотам 10-13 / 13-16 / 16-19 / 19-22 | Файл |
| --- | --- | --- | --- | --- |
| 1 | `GET /api/orders/slots?date=2026-12-17` (сегодня) | 200 | false / false / false / true | `02-GET-orders_slots_date_2026_12_17.txt` |
| 1 | `GET /api/orders/slots?date=2026-12-18` (завтра) | 200 | true / true / true / true | `03-GET-orders_slots_date_2026_12_18.txt` |
| 1 | `GET /api/orders/slots?date=2026-12-24` (+7) | 200 | true / true / true / true | `04-GET-orders_slots_date_2026_12_24.txt` |
| 1 | `GET /api/orders/slots?date=2026-12-25` (+8) | 200 | false / false / false / false | `05-GET-orders_slots_date_2026_12_25.txt` |

Слот 16-19 сегодня на момент запроса начинался через 1 ч 59 мин 57 с.
