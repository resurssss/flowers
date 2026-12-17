# AT-ORD-14 — шаги исполнителя (tester-api)

Исполнитель: tester-api. Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Время: 2026-12-17 ~14:00 МСК.
Покупатель: `at-ord-14@test.bloomy`.

| Шаг | Запрос | Код | Ответ | Файл |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/orders/promo/check` `{"code":"LOVE10"}` | 200 | `{"percent":10}` | `01-POST-orders_promo_check.txt` |
| 2 | `POST /api/orders/promo/check` `{"code":"NOPE"}` | 400 | `promo_invalid` | `02-POST-orders_promo_check.txt` |
