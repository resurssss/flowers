# AT-ACC-03 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080 в профиле нагрузки (лимиты rate limit ×100). Пользователь `at-acc-03@test.bloomy`, телефон +79001110301. Время UTC.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/account/register` (10:57:26) | 202 | тело пустое; X-Request-ID f3b1add4… | `01-POST-account_register.txt` |
| 2 | тот же запрос сразу | 429 | `code_too_soon`, «Код уже отправлен. Новый можно запросить через минуту»; заголовок `Retry-After: 60` | `02-POST-account_register.txt` |
| 3 | пауза 61 с, тот же запрос (10:58:27) | 202 | в Mailpit 2 письма «Bloomy: Код подтверждения регистрации» (10:57:26.513Z и 10:58:27.788Z) | `03-POST-account_register.txt`, `mailpit-after-step3.txt` |
| 4 | `POST /api/account/register/confirm` с кодом из последнего письма (4fM8Oo…) | 200 | в теле `token` (JWT RS256) | `04-POST-account_register_confirm.txt` |
| 5 | `POST /api/account/password/forgot` ×2 подряд | 202, 202 | тела пустые | `05-…forgot.txt`, `06-…forgot.txt` |
| 6 | поиск Mailpit `to:"at-acc-03@test.bloomy"` через 3 с | — | писем «Bloomy: Код для смены пароля»: 1 (10:58:33.179Z); всего писем 3 | `mailpit-step6.txt` |
