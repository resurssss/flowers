# LT-12: одна и та же нагрузка на 1…N копиях каждого сервиса

test: lt-12 replicas, steps: 30, load: model × 3 for 30s + 3m, tuned: 1  
commit: 87e863d  
started: 2026-12-17T17:34:32Z  
host: Darwin 25.6.0 arm64  
docker: 10 CPUs, 8319504384 bytes  
postgres max_connections: 600  
postgres max_connections (tuned): 600  

| копий | healthy/running | k6 exit | запросов | ошибок % | checks % | p95 витрина, мс | p95 заказ, мс | p95 оплата, мс | p95 мои заказы, мс | SSE p95 мс / потеряно / обрывы | соединений PG | too many clients | инварианты |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 30 | account=30/30 catalog=30/30 order=30/30 payment=30/30 | 0 | 27645 (131/s) | 0.00 | 100.0 | 2 | 16 | 6 | 3 | 42 / 0 / 0 | 198 | 0 | 7 OK, 0 FAIL |

k6 exit: 0 — все пороги SLO выполнены, 99 — нарушен порог. Подробности — в папках step-NN.
