# Kubernetes: 30 реплик в Minikube (2026-12-17)

Ручной прогон координатора на стенде S2 (Minikube, 1 узел, docker driver, профиль `bloomy`). Нагрузки k6 нет (k6-operator не ставился), проверялись запуск реплик, сквозной сценарий и SSE.

| Шаг | Файл | Итог |
| --- | --- | --- |
| account, catalog, order, payment → 30 реплик | `01-scale.txt` | через 120 с: catalog 30/30, order 30/30, account 17/30, payment 14/30; 26 подов Pending |
| почему | `02-why.txt` | 1) лимит узла 110 подов (`Too many pods`); 2) PostgreSQL `max_connections=100`: новые поды падают с «remaining connection slots are reserved» |
| PostgreSQL `max_connections=600`, account/payment по 10 | `03-tuned.txt` | catalog 30/30, order 30/30, account 10/10, payment 10/10 (88 подов Running) |
| 20 заказов через шлюз при 30 репликах Order | `04-smoke.txt` | 20 × 202, оплата `paid` |
| вход при 10 репликах Account | `06-jwt-keys.txt` | 16 из 20 токенов отвергнуты (401): у реплик разные ключи — INC-010 |
| возврат к манифестам | `07-restore.txt` | 1/2/2/1, `max_connections` 100 |

SSE-проверка (`05-sse.txt`) не дала результата: advance флориста получил 401 из-за INC-010.
