# LT-12: одна и та же нагрузка на 1…N копиях каждого сервиса

test: lt-12 replicas, steps: 30, load: model × 3 for 30s + 3m, pg100: 0  
commit: c4cf081  
started: 2026-12-17T18:44:47Z  
host: Darwin 25.6.0 arm64  
docker: 10 CPUs, 8319504384 bytes  
postgres max_connections: 600  
postgres max_connections (in use): 600  

| копий | healthy/running | k6 exit | запросов | ошибок % | checks % | p95 витрина, мс | p95 заказ, мс | p95 оплата, мс | p95 мои заказы, мс | SSE p95 мс / потеряно / обрывы | соединений PG | too many clients | инварианты |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 30 | account=30/30 catalog=30/30 order=30/30 payment=30/30 | 99 | 27379 (129/s) | 0.73 | 99.3 | 501 | 5386 | 1300 | 4 | — | 191 | 0 | 6 OK, 1 FAIL |

k6 exit: 0 — все пороги SLO выполнены, 99 — нарушен порог. Подробности — в папках step-NN.
