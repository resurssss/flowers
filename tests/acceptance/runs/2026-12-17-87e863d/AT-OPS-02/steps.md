# AT-OPS-02 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17 ~10:59 UTC. Стенд bloomytest.

## Шаг 1. Пробы и метрики

Команды: `docker compose exec -T <s> wget -S -qO- http://localhost:8081/health`, `/ready`, `wget -qO- …/metrics | head` и `| grep bloomy_http_requests_total | head -5`.
(Строка `exit=…` в файлах печатается после `echo` и кода wget не отражает; код смотреть по `HTTP/1.1`.)

| Сервис | /health | /ready | `bloomy_http_requests_total` в /metrics | Файл |
| --- | --- | --- | --- | --- |
| account | 200 `{"status":"ok"}` | 200 `{"status":"ready"}` | есть (например `route="GET /health",port="internal"` 38) | probes-account.txt |
| catalog | 200 | 200 | есть | probes-catalog.txt |
| order | 200 | 200 | есть | probes-order.txt |
| payment | 200 | 200 | есть | probes-payment.txt |

Первые строки `/metrics` у всех — `bloomy_http_request_duration_seconds` (histogram).

## Шаг 2. Последние 50 строк логов

Команда: `docker compose logs --no-color --no-log-prefix --tail 50 <s>`, разбор — `parse-logs.py` (json.loads каждой строки, проверка полей `time`, `level`, `service`; для строк `msg: http request` — `correlation_id`).

| Сервис | Строк | Не JSON | Без time/level/service | Строк `http request` | Из них без `correlation_id` | Файл логов |
| --- | --- | --- | --- | --- | --- | --- |
| account | 50 | 0 | 0 | 50 | 0 | logs-account-last50.txt |
| catalog | 50 | 0 | 0 | 6 | 0 | logs-catalog-last50.txt |
| order | 50 | 0 | 0 | 50 | 0 | logs-order-last50.txt |
| payment | 8 (всего в логе 8 строк) | 0 | 0 | 5 | 0 | logs-payment-last50.txt |

Сводка — logs-parse-result.txt. В catalog из 50 строк: 33 `shop window cache dropped`, 11 `event applied`, 6 `http request`.
