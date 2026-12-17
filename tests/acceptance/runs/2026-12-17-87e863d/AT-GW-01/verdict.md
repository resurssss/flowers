Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы и выводы в этой папке, повторный `docker compose ps` (только чтение). `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: `GET /` — 200, `index.html` сайта | `01-GET-_.txt`: `HTTP 200`, `Content-Type: text/html`, `<!DOCTYPE html>`, `<title>Bloomy — собери букет` | да |
| `GET /some/page` — 200, `index.html` | `02-GET-_some_page.txt`: `HTTP 200`, тот же `ETag: "6b226ee1-2480d"` и `Content-Length: 149517` | да |
| Шаг 2: `GET /api/catalog/items` — 200 JSON | `03-GET-catalog_items.txt`: `HTTP 200`, `application/json`, массив товаров | да |
| Шаг 3: ответ MinIO, не страница сайта | `04-GET-_media_bloomy_media_.txt`: `HTTP 200`, `application/xml`, `<ListBucketResult …><Name>bloomy-media</Name>`; `05-…nonexistent_webp.txt`: `HTTP 404`, `<Code>NoSuchKey</Code>` | да |
| Шаг 4: `POST /api/catalog/reservations` — 404/405, резерва нет | `06-POST-catalog_reservations.txt`: `HTTP 404`, `404 page not found`; `sql-reservation.txt`: count 0 | да |
| Шаг 5: `POST /api/payment/payments` и `…/x/void` — 404/405, платежа нет | `07-…`, `08-…`: `HTTP 404`, `"unknown route"` | да |
| Шаг 6: `GET /api/unknown` — JSON 404 `unknown route` | `09-GET-unknown.txt`: `HTTP 404`, `Content-Type: application/json`, `{"error":{"code":"not_found","message":"unknown route"}}` | да |
| Шаг 7: порты 8081 сервисов наружу не опубликованы | `docker-compose-ps.txt` и `published-ports.txt`: у account, catalog, order, payment только `8080-8081/tcp`, без привязки к хосту. Повторный `docker compose ps` проверяющего: `PublishedPort` 0 у 8080 и 8081 всех четырёх сервисов | да |

## Замечания (вне ожидаемого результата, для команды)

- Формат 404 разный. На внутреннюю ручку catalog (`06-…`) пришёл `text/plain` `404 page not found`: это ответ Go-mux сервиса catalog, запрос прошёл через шлюз. На payment (`07-`, `08-`) пришёл JSON `unknown route`. Кейс допускает любой 404, но формат ошибки не единый.
- Листинг бакета MinIO открыт без токена. `extra-media-listing-after-cat03.txt` показывает `ListBucketResult` с ключом фото и полем `Owner`. Шаг 3 допускает 200, но через шлюз можно перечислить все объекты бакета.
- На хост опубликованы инфраструктурные порты: postgres 5433, rabbitmq 5672/15672, prometheus 9090, grafana 3000, minio-консоль 9001, mailpit 8025. Кейс требует закрыть только 8081 сервисов, поэтому на вердикт это не влияет. Для «наружу открыт только шлюз» (цель кейса) это стоит учесть в профиле, близком к продакшену.
