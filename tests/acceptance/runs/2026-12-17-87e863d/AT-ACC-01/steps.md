# AT-ACC-01 — steps

Исполнитель: tester-buyer. Прогон 2026-12-17-87e863d, стенд COMPOSE_PROJECT_NAME=bloomytest.
Отклонение от плана: браузера (Playwright MCP) на машине нет. Шаги «на сайте» выполнены через API вместо браузера — те же запросы, что шлёт сайт (`frontend/index.html`, объект `api`: `register`, `confirmRegister`, `login`; `loadMe` → `GET /api/account/me`). Скриншотов нет.

## Предусловие
- `sql.sh account "SELECT count(*) FROM users WHERE email='at-acc-01@test.bloomy'"` → `0` (10:57Z). Файл `00-sql-precheck.txt` (вывод перенесён из консоли: при первом запуске папки ещё не было, tee не записал файл).

## Шаг 1–2. Регистрация (через API вместо браузера)
- Сайт нормализует телефон (`normPhone`): «+7 900 111-01-01» → `+79001110101`; так и отправлено.
- `POST /api/account/register` `{"name":"Анна Тест","phone":"+79001110101","email":"at-acc-01@test.bloomy","password":"Bloomy2026"}` → HTTP 202, тело пустое, X-Request-ID `5e2e667d11c821dc7929d2dce3d256e0`. Файл `01-POST-account_register.txt`. (По коду сайта ответ 202 переводит на экран ввода кода.)

## Шаг 3. Код из Mailpit
- `mailpit-code.sh at-acc-01@test.bloomy` → message id `1HclacMBz254enGRsMlpOg`, код из 6 цифр. Файл `02-mailpit-code.txt`.
- Письмо: Subject «Bloomy: Код подтверждения регистрации», To `at-acc-01@test.bloomy`, Date 2026-12-17T10:57:40Z, текст «Ваш код: NNNNNN … действует 10 минут». Файл `03-mailpit-message.txt`.

## Шаг 4. Ввод кода (через API вместо браузера)
- `POST /api/account/register/confirm` `{"email":"at-acc-01@test.bloomy","code":"<код>"}` → HTTP 200, в теле `token` (JWT, role `buyer`). X-Request-ID `30e939c96e1fd1e0c5e096cfaae233ae`. Файл `05-POST-account_register_confirm.txt`.
- `GET /api/account/me` с этим токеном (сайт так заполняет профиль) → HTTP 200: `"name":"Анна Тест"`, `"phone":"+79001110101"`, `"email":"at-acc-01@test.bloomy"`, `"role":"buyer"`. Файл `06-GET-account_me.txt`.

## Шаг 5. Выход и вход
- Выход на сайте — только клиентский (`clearSession()`, запроса на сервер нет), поэтому через API шага выхода нет.
- `POST /api/account/login` `{"email":"at-acc-01@test.bloomy","password":"Bloomy2026"}` → HTTP 200, в теле `token`. X-Request-ID `0331d8c2a3a3134e87c0bdea7d53788d`. Файл `07-POST-account_login.txt`.

## SQL
- `sql.sh account "SELECT role, status, phone FROM users WHERE email='at-acc-01@test.bloomy'"` → одна строка: `buyer | active | +79001110101`. Файл `08-sql-users.txt`.
