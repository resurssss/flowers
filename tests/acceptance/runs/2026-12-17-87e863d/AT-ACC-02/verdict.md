Вердикт: Pass

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 3: 5 неверных кодов → 400 `bad_code` | `02…06-POST-account_register_confirm.txt`: код `479589`, каждый `HTTP 400`, `{"error":{"code":"bad_code",…}}`; настоящий код `479588` (`real-code.txt`) | да |
| Шаг 4: настоящий код после 5 ошибок не принимается, 400 `bad_code` | `07-POST-account_register_confirm.txt`: `{"code":"479588"}` → `HTTP 400`, `"code":"bad_code"` | да |
| Шаг 5: `attempts` = 5, `used_at` пустой, срок 10 минут | `sql-step5.txt`: `5 \|  \| 00:10:00`; повторный SELECT оракула: `at-acc-02a@test.bloomy \| 5 \|` (used_at пусто) | да |
| Шаг 6: код старше 10 мин 30 с → 400 `bad_code` | `b/timing.txt`: `register_sent_utc=2026-12-17T10:57:14Z`, `confirm_sent_utc=2026-12-17T11:07:44Z` (ровно 630 с); `b/02-POST-account_register_confirm.txt`: `HTTP 400`, `"code":"bad_code"`; `b/sql-after-confirm.txt`: `expires_at` 11:07:14.354, `attempts` 0, `used_at` пусто | да |

Замечания:
- Настоящий код для части A зафиксирован только строкой `real code: 479588` в `real-code.txt`, без сырого ответа Mailpit; косвенно подтверждается тем, что `attempts` в БД = 5 (6-я попытка уже не считалась) и `used_at` пусто.
- В части B `attempts` = 0 после подтверждения: код отвергнут по сроку, а не как неверный, что согласуется с ожиданием.
- Часть B стартовала раньше части A (10:57:14 против 10:57:22) — на результат не влияет.
