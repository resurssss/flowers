Вердикт: Pass

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: 202 | `01-POST-account_register.txt`: `HTTP 202` (10:57:26Z) | да |
| Шаг 2: 429 `code_too_soon`, `Retry-After: 60` | `02-POST-account_register.txt`: `HTTP 429`, `Retry-After: 60`, `"code":"code_too_soon"` | да |
| Шаг 3: 202, пришло второе письмо | `03-POST-account_register.txt`: `HTTP 202` (10:58:27Z, через 61 с); `mailpit-after-step3.txt`: два письма «Bloomy: Код подтверждения регистрации» 10:57:26.513Z и 10:58:27.788Z | да |
| Шаг 4: 200 и токен | `04-POST-account_register_confirm.txt`: `HTTP 200`, `{"token":"eyJhbGciOiJSUzI1NiIs…"}` | да |
| Шаг 5: оба ответа 202 | `05-…forgot.txt`, `06-…forgot.txt`: оба `HTTP 202`, тело пустое | да |
| Шаг 6: письмо «Код для смены пароля» одно | `mailpit-step6.txt`: единственная строка `2026-12-17T10:58:33.179Z Bloomy: Код для смены пароля` | да |

Замечания:
- Шлюз в профиле нагрузки (лимиты ×100, по `steps.md`); на кейс не влияет — ограничение 60 с реализовано в Account, а не rate limit шлюза (ответ JSON `code_too_soon`).
- Списки Mailpit — выжимка исполнителя (время, тема, id), не сырой JSON API.
