# AT-ACC-02 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080 в профиле нагрузки. Время UTC. Часть A — файлы в корне папки, часть B (шаг 6) — в `b/`.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/account/register` `at-acc-02a@test.bloomy`, +79001110201 | 202 | — | `01-POST-account_register.txt` |
| 2 | `mailpit-code.sh` | — | настоящий код 479588 (письмо 1Wl8TUyg…); неверный код = настоящий+1 = 479589 | `real-code.txt` |
| 3 | `POST /api/account/register/confirm` с 479589 ×5 | 400 ×5 | все `bad_code`, «Неверный или просроченный код» | `02…06-POST-account_register_confirm.txt` |
| 4 | 6-й раз с настоящим кодом 479588 | 400 | `bad_code` | `07-POST-account_register_confirm.txt` |
| 5 | `sql.sh account "SELECT c.attempts, c.used_at, c.expires_at - c.created_at …"` | — | `attempts`=5, `used_at` пусто, `expires_at − created_at` = 00:10:00 | `sql-step5.txt` |
| 6 | `POST /api/account/register` `at-acc-02b@test.bloomy`, +79001110202 в 10:57:14Z | 202 | код 362929 получен в 10:57:14Z | `b/01-POST-account_register.txt`, `b/timing.txt` |
| 6 | пауза 630 с; `POST /api/account/register/confirm` настоящим кодом в 11:07:44Z (10 мин 30 с после отправки) | 400 | `bad_code` | `b/02-POST-account_register_confirm.txt`, `b/timing.txt` |
| 6 доп. | SQL по коду `at-acc-02b` после подтверждения | — | `attempts`=0, `used_at` пусто, `created_at` 10:57:14.354Z, `expires_at` 11:07:14.354Z | `b/sql-after-confirm.txt` |
