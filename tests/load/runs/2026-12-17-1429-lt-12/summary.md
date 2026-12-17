# LT-12: одна и та же нагрузка на 1…N копиях каждого сервиса

test: lt-12 replicas, steps: 1 5 10 30, load: model × 3 for 30s + 3m, tuned: 0  
commit: 87e863d  
started: 2026-12-17T11:29:50Z  
host: Darwin 25.6.0 arm64  
docker: 10 CPUs, 8319504384 bytes  
postgres max_connections: 100  

| копий | healthy/running | k6 exit | запросов | ошибок % | checks % | p95 витрина, мс | p95 заказ, мс | p95 оплата, мс | p95 мои заказы, мс | SSE p95 мс / потеряно / обрывы | соединений PG | too many clients | инварианты |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | account=1/1 catalog=1/1 order=1/1 payment=1/1 | 0 | 25298 (119/s) | 0.00 | 100.0 | 2 | 13 | 4 | 2 | 627 / 0 / 0 | 24 | 0 | 7 OK, 0 FAIL |
| 5 | account=5/5 catalog=5/5 order=5/5 payment=5/5 | 0 | 25299 (119/s) | 0.00 | 100.0 | 2 | 14 | 6 | 2 | 92 / 0 / 0 | 50 | 0 | 7 OK, 0 FAIL |
| 10 | account=10/10 catalog=10/10 order=10/10 payment=10/10 | 0 | 25684 (121/s) | 0.00 | 100.0 | 2 | 13 | 5 | 2 | 55 / 0 / 0 | 82 | 0 | 7 OK, 0 FAIL |
| 30 | account=30/30 catalog=10/10 order=10/11 payment=10/11 | 0 | 25272 (119/s) | 0.01 | 100.0 | 3 | 21 | 9 | 3 | 223 / 0 / 0 | 103 | 3 | 6 OK, 1 FAIL |

k6 exit: 0 — все пороги SLO выполнены, 99 — нарушен порог. Подробности — в папках step-NN.
