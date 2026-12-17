# AT-ACC-08 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Данные сотрудников — `FLORIST_*`, `ADMIN_*` из `.env` (через `envval` из `tools/common.sh`, логика `login.sh`); пароли и токены в evidence заменены на `<redacted>`.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/account/login` florist@bloomy.local | 200 | `role`=`florist`; в payload токена `role`=`florist`, `iss`=`bloomy-account` | `01-POST-account_login.txt`, `console.txt` |
| 1 | `POST /api/account/login` admin@bloomy.local | 200 | `role`=`admin`; в payload токена `role`=`admin` | `02-POST-account_login.txt`, `console.txt` |
| 2 | `POST /api/account/register` для `at-acc-08@test.bloomy` с лишним полем `"role":"florist"` | 202 | тело пустое (поле не отклонено) | `03-POST-account_register.txt` |
| 3 | `POST /api/account/register/confirm` кодом из Mailpit | 200 | `token` | `04-POST-account_register_confirm.txt` |
| 3 | `POST /api/account/login` | 200 | `role`=`buyer`; payload токена `role`=`buyer` | `05-POST-account_login.txt`, `console.txt` |
| 3 | `GET /api/account/me` | 200 | `role`=`buyer` | `06-GET-account_me.txt` |

Примечание: первая попытка шага 1 запущена из zsh, `envval` не отработал, ушли запросы с пустой почтой (оба 401). Эти файлы — ошибка запуска исполнителя, отложены в `_invalid-empty-email/` и к кейсу не относятся; шаг повторён из bash.
