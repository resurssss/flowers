# AT-OPS-04 — шаги (исполнитель: координатор, tester-chaos недоступен для S2 в этом прогоне)

Стенд S2: Minikube профиль `bloomy` (docker driver), compose-стенд на время кейса остановлен. Время UTC 2026-12-17.

1. `make k8s-start` — 17:40, 17 с, «Done! kubectl is now configured to use "bloomy"». Файл `01-k8s-start.txt`.
2. `make k8s-deploy` — 42 с, exit 0; rollout всех Deployment/StatefulSet; smoke скрипта: `/healthz -> 200`, `/api/orders -> 401`, `/api/orders/slots -> 401`, `/ -> 200`. Файл `02-k8s-deploy.txt`.
3. `kubectl -n bloomy get deploy,statefulset` — account 1/1, catalog 2/2, gateway 1/1, order 2/2, payment 1/1, postgres 1/1, rabbitmq 1/1, остальные 1/1. Файл `03-deployments.txt`; поды: 14 Running (`04-pods.txt`).
4. Пробы из спецификации Deployment: у account, catalog, order, payment есть livenessProbe `/health`, readinessProbe `/ready`, startupProbe `/health`. Файл `05-probes.txt`.
5. Витрина через шлюз кластера (`kubectl port-forward svc/gateway 18080:80`): `GET /api/catalog/items -> 200`, 25 товаров. Файл `06-catalog.txt`.
