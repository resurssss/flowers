# AT-ACC-05 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Покупатель `at-acc-05@test.bloomy` / `Bloomy2026` создан `register-buyer.sh`.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/account/password/forgot` `nobody-05@test.bloomy` | 202 | тело пустое | `01-POST-account_password_forgot.txt` |
| 2 | то же для `at-acc-05@test.bloomy` | 202 | тело пустое | `02-POST-account_password_forgot.txt` |
| 1–2 | поиск Mailpit через 3 с | — | `to:nobody-05@…`: 0 писем; `to:at-acc-05@…`: 2 письма, среди них «Bloomy: Код для смены пароля» (10:58:57.618Z) | `mailpit-search.txt` |
| 3 | код из последнего письма (`mailpit-code.sh`) | — | 6 цифр получены | — |
| 4 (попытка 1) | `POST /api/account/password/reset` с полем `password` | 400 | `weak_password`. Причина — поле тела называется `new_password` (`services/account/internal/api/auth_handlers.go`, `ResetPasswordRequest`; так же в `frontend/index.html`), поле `password` не прочитано | `03-POST-account_password_reset.txt` |
| 4 | `POST /api/account/password/reset` `{email, code, new_password:"Tulip2027x"}` с тем же кодом | 200 | — | `04-POST-account_password_reset.txt` |
| 5 | вход со старым паролем `Bloomy2026` | 401 | `bad_credentials` | `05-POST-account_login.txt` |
| 5 | вход с `Tulip2027x` | 200 | `token` | `06-POST-account_login.txt` |
