# AT-OPS-06 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Исполнитель tester-api работает без браузера: страница и спецификация проверены curl, вызов из UI воспроизведён тем же запросом, который формирует Swagger UI (спецификация: `basePath=/api`, `host` не задан → запрос на текущий хост `GET /api/catalog/items`). Скриншота UI нет.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `curl -I /api/account/docs/` | 200 | Server nginx | `curl-I-account-docs.txt` |
| 1 | `curl -I /api/catalog/docs/` | 200 | | `curl-I-catalog-docs.txt` |
| 1 | `curl -I /api/orders/docs/` | 200 | | `curl-I-orders-docs.txt` |
| 1 | `curl -I /api/payment/docs/` | 404 | тело GET: `{"error":{"code":"not_found","message":"unknown route"}}` | `curl-I-payment-docs.txt` |
| 1 | `GET /api/<svc>/docs/swagger.json` (страница грузит `url: "swagger.json"`) | 200/200/200/404 | account: Swagger 2.0, 11 путей; catalog: 2.0, 10 путей; orders: 2.0, 9 путей; payment: 404 | `spec-load.txt` |
| 1 | `GET /api/<svc>/docs/assets/swagger-ui-bundle.js`, `swagger-ui.css` (account, catalog, orders) | 200 | 1 806 268 Б и 205 828 Б | `assets.txt` |
| 2 | `GET /api/catalog/items` (Accept: application/json, Referer страницы docs) | 200 | массив из 25 товаров | `02-GET-catalog_items.txt` |

Факты по payment: в шлюзе для Payment есть только `location /api/payment/flags` (`infrastructure/nginx/locations/payment.conf`, комментарий «Only the feature flags are public»); сам сервис регистрирует docs (`services/payment/main.go:82`, `apidocs.Register(s.Public, "/payment", spec)`). Внутри сети страницу payment исполнитель не открывал.

`_invalid-call/01-GET-catalog_items.txt` — неверный вызов `api.sh` исполнителем (лишние аргументы попали в тело, HTTP 000), к кейсу не относится.
