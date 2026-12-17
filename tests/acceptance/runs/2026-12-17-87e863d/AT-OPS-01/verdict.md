Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Источник ожиданий: `tests/acceptance/cases/AT-OPS-01.md`. Основание: файлы в этой папке; `steps.md` использован как указатель.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| `make reset && make up` выполнены | `01-make-reset-up.txt`: `# start 11:26:59Z … make reset && make up`, `docker compose down -v`, удаление томов, сборка образов, `# exit 0 at 2026-12-17T11:27:16Z` (17 с) | да |
| Все контейнеры `healthy` без ручных действий | `02-wait-healthy.txt`: `11:27:21 not-healthy:` (пусто) с первой проверки; `03-compose-ps-healthy.txt`: account, catalog, mailpit, minio, nginx, order, payment, postgres, rabbitmq, redis — `(healthy)`; grafana, prometheus — `Up` (без healthcheck); minio-init — `Exited (0)` (одноразовый) | да |
| В каждой БД `dirty` = false | `04-sql-schema-migrations.txt`: account `2 | f`, catalog `3 | f`, order `1 | f`, payment `1 | f` | да |
| Сайт 200 | `05-GET-root.txt`: `HTTP/1.1 200 OK`, `Content-Type: text/html`, `<title>Bloomy — собери букет</title>` | да |

## Замечания

- Время подъёма: 17 с до завершения `make up`, 22 с до подтверждённого healthy у всех.
- После кейса (вне ожиданий) `seed-stock.sh` получил `HTTP 429` на `…404` и завершился с `exit 1` (`06-seed-stock.txt`): скрипт шлёт PUT подряд и упирается в лимит шлюза (10 зап/с, burst 20; 24 товара). Это дефект тестового инструмента, а не системы: шлюз отработал по лимиту, как в AT-GW-02. Повтор для трёх оставшихся прошёл (`07-…`), итог `min 500 | max 500 | count 24` (`08-…`). Скрипту стоит добавить паузу или повтор на 429, иначе предусловие «остатки выставлены» после каждого `make reset` будет падать.
- Флаги оплаты выключены (`10-GET-payment_flags.txt`).
