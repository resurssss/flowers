Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-RES-01.md`; параметры повторов — `docs/api-contracts.md`, стр. 8: «Таймаут вызова 2 с, 3 попытки с паузами 200 и 400 мс, circuit breaker». Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 2: 503 `catalog_unavailable` с `order_id` | `05-step2-timings.txt`, `07-`, `08-`, `09-POST-orders.txt`: все три `HTTP 503`, `"code":"catalog_unavailable"`, `order_id` `ecab7b76-…`, `1e4d109f-…`, `2538fe0c-…`; `21-sql-orders.txt`: все три `cancelled | catalog_unavailable` | да |
| Шаг 2: первый ответ после 3 попыток | `15-logs-order.txt`: `call failed` attempt 1, 2, 3 в 11:18:00.409Z, .612Z, 11:18:01.018Z | да |
| Шаг 2: первый ответ за ~2–7 с | `05-…`: `POST #1 … elapsed 0.706s` | да по смыслу (см. замечание) |
| Шаг 2: следующие быстрее (breaker открыт) | `05-…`: #2 `0.703s`, #3 `0.075s`; лог: на запросе #2 `circuit breaker state changed` closed → open (11:18:01.354Z), затем `call rejected by circuit breaker` `attempts_sent:2`; на #3 — `attempts_sent:0` | да по смыслу (см. замечание) |
| Шаг 3: 200, статус меняется | `10-GET-orders.txt`, `11-GET-orders_bad9c919….txt`: `HTTP 200`, `paid`; `12-…advance.txt`: `HTTP 200`, `"status":"assembling"`; `21-…`: `bad9c919-… | assembling` | да |
| Шаг 4: breaker к catalog ≠ closed | `13-order-metrics-direct.txt`: `bloomy_circuit_breaker_state{target="catalog"} 2` (2 = open); `14-prom-breaker-again.txt`: `target=catalog 2` | да |
| Шаг 5: 202, заказ проходит | `16-start-catalog.txt`: healthy 11:18:30; `18-POST-orders.txt`: `HTTP 202`, id `dc1884d8-…`, `awaiting_payment`; лог: open → half-open 11:18:40Z, half-open → closed 11:19:00.526Z; `20-breaker-after.txt`: в /metrics `catalog 0` | да |

## Замечания

- **Время первого ответа.** Кейс ждёт «~2–7 с», факт — 0,706 с. Диапазон 2–7 с получается, когда catalog висит и каждая попытка ждёт таймаут 2 с. Здесь контейнер остановлен, DNS сразу отвечает `no such host`, и попытки падают мгновенно: остаются только паузы 200 + 400 мс по контракту, то есть ~0,6 с. Это и наблюдается. Суть пункта — «ответ после 3 попыток с паузами, а не сразу» — подтверждена логом. Если нужно проверить ветку с таймаутами (2–7 с), понадобится другой способ отказа (например, `docker compose pause catalog`); в этом прогоне его не было.
- **Запрос #2 не быстрее #1** (0,703 с против 0,706 с). На начало запроса #2 breaker был ещё закрыт и открылся на второй попытке #2 (в 11:18:01.354Z). По логу и `20-breaker-after.txt` (`result="failed",target="catalog"} 5`) это пятая неудача подряд: 3 от #1 и 2 от #2. В скобках у ожидания указано условие «breaker открыт». Первый запрос при открытом breaker (#3) отвечает за 0,075 с без единой попытки. По смыслу пункт выполнен. Мелочь: после открытия breaker в #2 клиент всё равно выждал паузу 400 мс перед третьей попыткой и только потом отказался (`attempts_sent:2` в 11:18:01.754Z) — лишние 0,4 с.
- Prometheus в момент шага 4 (11:18:07Z) ещё показывал 0: он не успел снять метрику (`09-prom-breaker-catalog-down.txt`). Через 7 с там было 2. Это задержка опроса, а не ошибка сервиса.
- Заказ `bad9c919-…` после кейса остался в `assembling`.
