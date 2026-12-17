Вердикт: Pass

Проверка только по файлам evidence (стенд S2 возвращён к манифестам, compose остановлен; дополнительных чтений состояния не делалось).

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Все поды `Running` и `Ready` | `04-pods.txt`: все поды сервисов и инфраструктуры `1/1 Running` (account, 2×catalog, gateway, grafana, mailpit, minio, 2×order, payment, postgres-0, prometheus, rabbitmq-0, redis); единственное исключение `minio-init-rfmfx 0/1 Completed` — под Job инициализации, для него `Completed` штатно | да |
| Catalog и Order по 2 реплики, Account и Payment по 1 | `03-deployments.txt`: `deployment.apps/catalog 2/2 2 2`, `deployment.apps/order 2/2 2 2`, `deployment.apps/account 1/1 1 1`, `deployment.apps/payment 1/1 1 1`; в `04-pods.txt` два пода `catalog-86dbc5d7c5-*` и два `order-6c546cc597-*` | да |
| У сервисов есть liveness, readiness и startup пробы | `05-probes.txt`: `order {'livenessProbe': '/health', 'readinessProbe': '/ready', 'startupProbe': '/health'}`, то же для account, catalog, payment | да |
| Витрина 200 через шлюз кластера | `06-catalog.txt`: `GET /api/catalog/items -> 200 0.032071s`, `25 items`; `02-k8s-deploy.txt`: `gateway: http://127.0.0.1:18080`, `/healthz -> 200`, `/ -> 200` | да |

Замечания:
- `05-probes.txt` — выжимка из спецификации Deployment, а не сырой вывод шага 3 (`kubectl describe deploy order | grep -A3 -i probe`); команда, которой она получена, в файле не записана. Содержимое однозначно (пути проб для каждого из четырёх сервисов), поэтому принято.
- `06-catalog.txt` не содержит URL, заголовков (нет `Server: nginx`) и тела ответа. То, что запрос шёл через шлюз кластера (`port-forward svc/gateway 18080:80`), следует из `steps.md` и адреса шлюза в `02-k8s-deploy.txt`, а не из самого файла. Шаг 4 кейса (`make k8s-url` и порт 8080) заменён на port-forward на 18080 — на суть проверки не влияет. Для следующих прогонов сохранять полный ответ `curl -i` с URL.
- `03-deployments.txt` и `04-pods.txt` без отметки времени; по возрасту подов (17 с) и `02-delete-pod.txt` кейса AT-RES-06 (те же поды order, возраст 45 с в 17:41:57) снимок сделан около 17:41:29, сразу после `make k8s-deploy` (17:40:43 + 42 с) — согласуется.
- Исполнитель — координатор вместо tester-chaos (указано в `steps.md`); на вердикт не влияет.
