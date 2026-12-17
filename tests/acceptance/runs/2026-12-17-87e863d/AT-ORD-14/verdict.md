Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh` в этой папке.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1 (`LOVE10`): 200, `percent` = 10 | `01-POST-orders_promo_check.txt`: `HTTP 200`, тело `{"percent":10}` | да |
| Шаг 2 (`NOPE`): 400 | `02-POST-orders_promo_check.txt`: `HTTP 400`, `{"error":{"code":"promo_invalid",…}}` | да |

## Замечания

Нет.
