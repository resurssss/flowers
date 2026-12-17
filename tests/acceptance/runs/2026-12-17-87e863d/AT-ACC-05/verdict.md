Вердикт: Pass

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаги 1–2: оба 202 | `01-POST-account_password_forgot.txt` (nobody-05): `HTTP 202`; `02-…` (at-acc-05): `HTTP 202`; тела пустые, одинаковые | да |
| Писем для `nobody-05@…` нет | `mailpit-search.txt`: `== to:nobody-05@test.bloomy` / `total: 0` | да |
| Шаг 2: письмо «Bloomy: Код для смены пароля» | `mailpit-search.txt`: `2026-12-17T10:58:57.618Z Bloomy: Код для смены пароля` | да |
| Шаг 4: 200 | `04-POST-account_password_reset.txt`: `{"email":…,"code":"735429","new_password":"Tulip2027x"}` → `HTTP 200` | да |
| Шаг 5: старый пароль 401, новый 200 | `05-POST-account_login.txt`: `Bloomy2026` → `HTTP 401`; `06-POST-account_login.txt`: `Tulip2027x` → `HTTP 200`, `role":"buyer"` | да |

Замечания:
- Первая попытка сброса (`03-POST-account_password_reset.txt`) отправлена с полем `password` вместо `new_password` и получила `400 weak_password`. Это ошибка исполнителя: контракт — `new_password` (`services/account/internal/api/auth_handlers.go:43`, `swagger.json`). Кейс не называет поле тела; стоит дописать в кейс `new_password`.
- Сообщение `weak_password` на отсутствующее поле вводит в заблуждение (лучше `bad_request`/«поле new_password обязательно») — замечание к удобству API, не дефект по кейсу.
- Код `735429` из Mailpit записан только в теле запроса; сырого письма в evidence нет. Успешный 200 и смена пароля подтверждают, что код настоящий.
