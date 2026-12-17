Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: `probes-*.txt` и `logs-*-last50.txt` в этой папке. Логи заново разобраны собственным скриптом проверяющего (json.loads каждой строки, проверка полей, подсчёт по `msg`). `steps.md` и `logs-parse-result.txt` исполнителя использованы как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| account: `/health`, `/ready` — 200; в `/metrics` есть `bloomy_http_requests_total` | `probes-account.txt`: `HTTP/1.1 200 OK` + `{"status":"ok"}`, `HTTP/1.1 200 OK` + `{"status":"ready"}`; `bloomy_http_requests_total{code="200",…,service="account"} 38` | да |
| catalog: то же | `probes-catalog.txt`: оба `HTTP/1.1 200 OK`; `bloomy_http_requests_total{…service="catalog"} 37` | да |
| order: то же | `probes-order.txt`: оба `HTTP/1.1 200 OK`; `bloomy_http_requests_total{…service="order"} 38` | да |
| payment: то же | `probes-payment.txt`: оба `HTTP/1.1 200 OK`; `bloomy_http_requests_total{…service="payment"} 38` | да |
| Каждая строка лога — JSON с `time`, `level`, `service` | Разбор проверяющего: account 50/50, catalog 50/50, order 50/50, payment 8/8 строк — JSON, у всех есть `time`, `level`, `service` | да |
| Строки запросов — с `correlation_id` | `msg: http request`: account 50, catalog 6, order 50, payment 5. Без `correlation_id` — 0. В catalog у строк `event applied` (11) и `shop window cache dropped` (33) `correlation_id` тоже есть | да |

## Замечания

- В логе payment за всё время работы всего 8 строк: 3 стартовые (`listening` ×2, `rabbitmq connected`, без `correlation_id`, это не строки запросов) и 5 запросов `/payment/flags` на публичном порту. Внутренние вызовы (создание и подтверждение платежей) не пишутся (см. AT-GW-03). Кейсу это не противоречит, потому что разбирались строки, которые есть, но покрытие логами у payment слабое.
- `exit=…` в файлах проб не отражает код wget, как отмечено и в `steps.md`. Код взят из строк `HTTP/1.1`.
