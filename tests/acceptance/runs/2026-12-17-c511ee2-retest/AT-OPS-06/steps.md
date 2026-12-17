# AT-OPS-06 — шаги и наблюдения (повторный прогон)

Исполнитель: tester-chaos (по поручению координатора), 2026-12-17, коммит c511ee2. Стенд S1, compose-проект `bloomytest`.
Отклонение от предусловий: стенд не пересоздавался. Браузер не использовался (скриншота UI нет): страницы и вызов проверены через curl — загружена та же HTML-страница, те же ресурсы и `swagger.json`, что грузит Swagger UI, и выполнен тот запрос, который UI строит из спецификации.

## До начала
19:15:13Z `docker compose ps` — `00-compose-ps-before.txt`, все Up, с healthcheck — healthy.

## Шаг 1. Страницы документации (19:15:13Z)
`curl -sS -I http://localhost:8080/api/<svc>/docs/` — файлы `curl-I-<svc>-docs.txt`, сами страницы `page-<svc>-docs.html`.

| Страница | Код | Content-Type | time_total, с |
| --- | --- | --- | --- |
| /api/account/docs/ | 200 | text/html | 0.0027 |
| /api/catalog/docs/ | 200 | text/html | 0.0016 |
| /api/orders/docs/ | 200 | text/html | 0.0022 |
| /api/payment/docs/ | 200 | text/html | 0.0011 |

Страница — Swagger UI (`SwaggerUIBundle({url: "swagger.json"…})`). Ресурсы страницы и спецификация (`assets-and-spec.txt`, спецификации — `swagger-<svc>.json`):

| Сервис | swagger.json | swagger-ui-bundle.js | swagger-ui.css | favicon | Спецификация |
| --- | --- | --- | --- | --- | --- |
| account | 200 JSON 28760 Б | 200 | 200 | 200 | Swagger 2.0 «Bloomy Account API», basePath /api, 11 путей |
| catalog | 200 JSON 31310 Б | 200 | 200 | 200 | 2.0 «Bloomy Catalog API», basePath /api, 10 путей |
| orders | 200 JSON 29405 Б | 200 | 200 | 200 | 2.0 «Bloomy Order API», basePath /api, 9 путей |
| payment | 200 JSON 12284 Б | 200 | 200 | 200 | 2.0 «Bloomy Payment API», basePath /api, 5 путей |

## Шаг 2. GET /catalog/items, как его вызывает UI
В спецификации catalog: `host` не задан (UI берёт хост страницы, localhost:8080), `basePath: /api`, путь `/catalog/items` с методом GET (параметр query `type`, необязательный) — `catalog-items-in-spec.txt`. Итоговый URL: `http://localhost:8080/api/catalog/items`.
19:15:23Z curl с `Accept: application/json` — code 200, time_total 0.0028 с (`catalog-items-in-spec.txt`).
19:15:29Z `api.sh GET /api/catalog/items` с теми же заголовками — HTTP 200, X-Request-ID `77cc2fcadba31899a16448fb28bfdb42`, массив товаров. Файл `02-GET-catalog_items.txt`.

## Стенд после кейса
Стенд не менялся. `docker compose ps` (`99-compose-ps-after.txt`):
```
SERVICE             STATUS
account             Up 31 minutes (healthy)
catalog             Up 31 minutes (healthy)
grafana             Up 31 minutes
mailpit             Up 31 minutes (healthy)
minio               Up 31 minutes (healthy)
nginx               Up 30 minutes (healthy)
order               Up 31 minutes (healthy)
payment             Up 9 minutes (healthy)
postgres            Up 31 minutes (healthy)
postgres-exporter   Up 30 minutes
prometheus          Up 31 minutes
rabbitmq            Up 31 minutes (healthy)
redis               Up 31 minutes (healthy)
redis-exporter      Up 30 minutes
```
