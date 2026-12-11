# AT-GW-01. Маршрутизация шлюза и закрытый внутренний порт

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | G1, G5 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Наружу открыт только шлюз; внутренние ручки через него недоступны.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).

## Входные данные

—

## Шаги

1. `GET /` и `GET /любая/страница`.
2. `GET /api/catalog/items`.
3. `GET /media/bloomy-media/` (или файл из AT-CAT-03).
4. `POST /api/catalog/reservations` с телом `{"order_id":"00000000-0000-4000-8000-000000000001","items":[]}`.
5. `POST /api/payment/payments` и `POST /api/payment/payments/x/void`.
6. `GET /api/unknown`.
7. `docker compose ps` — какие порты опубликованы.

## Ожидаемый результат

- Шаг 1: 200, `index.html` сайта.
- Шаг 2: 200 JSON.
- Шаг 3: ответ MinIO (403/404/200), не страница сайта.
- Шаги 4–6: 404 или 405, никакого резерва или платежа; `GET /api/unknown` — JSON 404 `unknown route`.
- Шаг 7: порты 8081 сервисов наружу не опубликованы.

## Evidence

- Ответы `api.sh`
- `docker compose ps`

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-GW-01/`, test-oracle — `verdict.md` туда же.
