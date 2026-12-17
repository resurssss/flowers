# AT-ACC-06 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от плана: браузера (Playwright MCP) на машине нет. Формы смены пароля и почты на сайте есть («Настройки и безопасность»: `api.changePassword` → `PUT /api/account/password`, `api.changeEmail` → `POST /api/account/email/change`, `api.confirmEmail` → `POST /api/account/email/confirm`), но шаги выполнены через API вместо браузера теми же запросами. Скриншотов нет.

Покупатель `at-acc-06@test.bloomy` / `Bloomy2026` (register-buyer.sh), id `1fbabbe0-eecb-46a6-b8f4-3dc42b162617` — `01-GET-account_me.txt`.

## Шаг 1. Смена пароля с неверным текущим (через API вместо браузера)
- `PUT /api/account/password {"old_password":"Wrong2026x","new_password":"Rose2027x"}` → HTTP 400, `{"error":{"code":"wrong_password","message":"Неверный текущий пароль"}}`, X-Request-ID `2b3fa2c00a0c938c9e0c46b81f320697`. `02-PUT-account_password.txt`.
- Проверка, что пароль не изменился: `POST /api/account/login` со старым паролем `Bloomy2026` → HTTP 200, токен выдан, X-Request-ID `b10e8731564a3b7d819f722b681436b0`. `03-POST-account_login.txt`.

## Шаг 2. Смена пароля с верным текущим (через API вместо браузера)
- `PUT /api/account/password {"old_password":"Bloomy2026","new_password":"Rose2027x"}` → HTTP 204, тело пустое, X-Request-ID `56505aad647aa57663f1d927b40af2e4`. `04-PUT-account_password.txt`.

## Шаг 3. Смена почты (через API вместо браузера)
- `POST /api/account/email/change {"new_email":"at-acc-06-new@test.bloomy","password":"Rose2027x"}` → HTTP 202, X-Request-ID `b90f8662e3cd14b737d06401d0f32395`. `05-POST-account_email_change.txt`.
- `mailpit-code.sh at-acc-06-new@test.bloomy` → message id `6qlHrbbQoTy7vNU0d7u5um`. `06-mailpit-code.txt`.
- Письмо: Subject «Bloomy: Код для смены почты», To `at-acc-06-new@test.bloomy`, Date 2026-12-17T11:00:32Z, «Ваш код: NNNNNN … действует 10 минут». `07-mailpit-message.txt`.
- `POST /api/account/email/confirm {"code":"<код>"}` → HTTP 204, X-Request-ID `8932ddad9cb39d2421743f76338cfb0a`. `08-POST-account_email_confirm.txt`.
- `GET /api/account/me` (тот же токен) → HTTP 200, `"email":"at-acc-06-new@test.bloomy"`. `09-GET-account_me.txt`.

## Шаг 4. Выход и вход
Выход на сайте только клиентский (`clearSession()`), запросов нет; дальше запросы без токена.
- `POST /api/account/login` старая почта `at-acc-06@test.bloomy` + новый пароль `Rose2027x` → HTTP 401 `bad_credentials` «Неверная почта или пароль», X-Request-ID `c3db86570021af91dd13a175e1fa9851`. `10-POST-account_login.txt`.
- Старая почта + старый пароль `Bloomy2026` → HTTP 401 `bad_credentials`, X-Request-ID `55c69a5a40514ad97d4b9379ce5cc7f1`. `11-POST-account_login.txt`.
- Новая почта `at-acc-06-new@test.bloomy` + `Rose2027x` → HTTP 200, токен выдан, X-Request-ID `abcd361a200646d1f0657f9946e6c97c`. `12-POST-account_login.txt`.

## SQL
- `SELECT email, status FROM users WHERE id='1fbabbe0-…'` → `at-acc-06-new@test.bloomy | active`. `13-sql-user.txt`.
