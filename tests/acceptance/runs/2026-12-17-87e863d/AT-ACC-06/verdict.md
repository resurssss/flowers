Вердикт: Pass

Проверяющий: test-oracle. Источник ожиданий: `tests/acceptance/cases/AT-ACC-06.md`. Браузера не было: формы настроек выполнены теми же запросами API; скриншотов нет.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: отказ с понятным сообщением | `02-PUT-account_password.txt`: HTTP 400, `"code":"wrong_password","message":"Неверный текущий пароль"` | да |
| Шаг 1: пароль не изменился | `03-POST-account_login.txt`: вход со старым паролем `Bloomy2026` → HTTP 200 | да |
| Шаг 2: успех | `04-PUT-account_password.txt`: HTTP 204 | да |
| Шаг 3: письмо «Bloomy: Код для смены почты» на новый адрес | `07-mailpit-message.txt`: `Subject: Bloomy: Код для смены почты`, `To: ['at-acc-06-new@test.bloomy']` | да |
| Шаг 3: после кода почта сменилась | `08-POST-account_email_confirm.txt`: HTTP 204; `09-GET-account_me.txt`: `"email":"at-acc-06-new@test.bloomy"`; `13-sql-user.txt`: `at-acc-06-new@test.bloomy \| active` | да |
| Шаг 4: со старой почтой 401 | `10-POST-account_login.txt` (старая почта + новый пароль): HTTP 401 `bad_credentials`; `11-…` (старая почта + старый пароль): HTTP 401 | да |
| Шаг 4: с новой почтой 200 | `12-POST-account_login.txt`: HTTP 200, `token` | да |

## Замечания

- Как сообщение об ошибке выглядит на сайте, не проверено. Текст ответа сервера понятный, на русском.
