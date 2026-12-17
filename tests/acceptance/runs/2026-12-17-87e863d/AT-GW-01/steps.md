# AT-GW-01 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17. Стенд bloomytest (шлюз в профиле нагрузки). Запросы без токена.

| Шаг | Запрос | Код | Content-Type | Ключевое в ответе | Файл |
| --- | --- | --- | --- | --- | --- |
| 1 | GET / | 200 | text/html | `<title>Bloomy — собери букет` | 01-GET-_.txt |
| 1 | GET /some/page | 200 | text/html | тот же index.html, `<title>Bloomy — собери букет` | 02-GET-_some_page.txt |
| 2 | GET /api/catalog/items | 200 | application/json; charset=utf-8 | JSON-массив товаров | 03-GET-catalog_items.txt |
| 3 | GET /media/bloomy-media/ | 200 | application/xml | ответ MinIO `<ListBucketResult …><Name>bloomy-media</Name>…` — листинг бакета (пустой на момент запроса) | 04-GET-_media_bloomy_media_.txt |
| 3 | GET /media/bloomy-media/items/nonexistent.webp | 404 | application/xml | MinIO `<Error><Code>NoSuchKey</Code>` | 05-GET-_media_bloomy_media_items_nonexistent_webp.txt |
| 4 | POST /api/catalog/reservations `{"order_id":"00000000-0000-4000-8000-000000000001","items":[]}` | 404 | text/plain; charset=utf-8 | `404 page not found` (не JSON, не формат `unknown route`) | 06-POST-catalog_reservations.txt |
| 5 | POST /api/payment/payments `{}` | 404 | application/json | `{"error":{"code":"not_found","message":"unknown route"}}` | 07-POST-payment_payments.txt |
| 5 | POST /api/payment/payments/x/void `{}` | 404 | application/json | `unknown route` | 08-POST-payment_payments_x_void.txt |
| 6 | GET /api/unknown | 404 | application/json | `{"error":{"code":"not_found","message":"unknown route"}}` | 09-GET-unknown.txt |
| 7 | docker compose ps | — | — | см. ниже | docker-compose-ps.txt, published-ports.txt |

Проверка, что резерва нет: `sql.sh catalog "SELECT count(*) FROM reservations WHERE order_id='00000000-0000-4000-8000-000000000001'"` → 0 (sql-reservation.txt).

## Шаг 7: опубликованные на хост порты

| Сервис | Опубликовано |
| --- | --- |
| account, catalog, order, payment | ничего (порты 8080-8081/tcp только внутри сети) |
| nginx | 8080→80 |
| grafana | 3000 |
| mailpit | 8025 |
| minio | 9001 (консоль) |
| postgres | 5433→5432 |
| prometheus | 9090 |
| rabbitmq | 5672, 15672 |
| redis, redis-exporter, postgres-exporter | ничего |

## Дополнительное наблюдение (после AT-CAT-03, 11:00 UTC)

`curl -i http://localhost:8080/media/bloomy-media/` без токена — 200, MinIO отдаёт листинг бакета `ListBucketResult` с ключом `items/0b0e…0108/f058e5a0-…/photo.webp` (Size 8930) и полем Owner. Файл extra-media-listing-after-cat03.txt.
