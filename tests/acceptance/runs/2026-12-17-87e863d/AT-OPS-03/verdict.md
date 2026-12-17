Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-OPS-03.md`. Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Поток закрыт сервером | `01-sse-watch.txt`: `connected HTTP 200` 11:26:07.454, `sse-watch exit 0 at 11:26:11.575` — на 56 с раньше своего срока 60 с, без строки ошибки; `04-logs-order.txt`: `GET /orders/stream … "status":200,"duration_ms":4112` в 11:26:11.566Z, сразу после хука `sse`; `05-logs-nginx-stream.txt`: `status 200, request_time 4.114` | да |
| Контейнер остановился быстрее 10 с | `02-stop-order.txt`: `elapsed 0.229s` | да |
| Код выхода 0 | `03-docker-inspect-order.txt`: `ExitCode=0 … OOMKilled=false Status=exited` | да |
| В логах закрытие в порядке SSE → outbox → RabbitMQ → БД | `04-logs-order.txt`: `shutdown signal received` .566080 → hook `sse` .566116 → hook `saga` .567384 → hook `outbox` .567408 → hook `rabbitmq` .572008 → hook `db` .572188 → `stopped` .572368 | да |
| Без `panic` | `04-logs-order.txt`: 0 строк `panic` (пересчитано grep) | да |
| Неопубликованных событий 0 | `06-start-order.txt`: healthy 11:26:29; `07-sql-outbox-unpublished.txt`: `unpublished 0` | да |

## Замечания

- Между `sse` и `outbox` есть хук `saga` (остановка воркера саги). Он не нарушает требуемый порядок SSE → outbox → RabbitMQ → БД, а остановить воркер до outbox и БД логично.
- Перед кейсом стенд не пересоздавался. На результат это не влияет: до кейса все сервисы healthy (`00-compose-ps-before.txt`).
