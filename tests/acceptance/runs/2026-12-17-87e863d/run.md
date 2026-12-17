# Прогон приёмки
Коммит: 87e863d (ветка acceptance-load-tests = main 7e33aa6 + тесты)
Дата: 2026-12-17T10:54:22Z
ОС: Darwin 25.6.0 arm64; CPU: 10; RAM: 24 ГБ; Docker: 10 CPU, 8319504384 B
Проект compose: bloomytest (чистые тома), JWT_PRIVATE_KEY задан, PAYMENT_CONFIRM=true

## Критерии входа
- gofmt, go vet, make test: зелёные
- make test-integration: зелёный (при остановленных сервисах; см. замечание в summary)

```
SERVICE             STATUS
account             Up About a minute (healthy)
catalog             Up 53 seconds (healthy)
grafana             Up About a minute
mailpit             Up About a minute (healthy)
minio               Up About a minute (healthy)
nginx               Up 25 seconds (healthy)
order               Up 54 seconds (healthy)
payment             Up 54 seconds (healthy)
postgres            Up About a minute (healthy)
postgres-exporter   Up 5 seconds
prometheus          Up 25 seconds
rabbitmq            Up About a minute (healthy)
redis               Up About a minute (healthy)
redis-exporter      Up 6 seconds
```
