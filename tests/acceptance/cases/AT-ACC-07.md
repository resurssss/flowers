# AT-ACC-07. Профиль и адреса; чужой адрес не виден

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | A6, A7, НФТ 4 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Покупатель ведёт профиль и адреса; к адресам другого покупателя доступа нет.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-acc-07@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-acc-07@test.bloomy` печатает токен). Второй покупатель `at-acc-07b@test.bloomy`.

## Входные данные

Адрес: `{"label":"Дом","address_text":"Санкт-Петербург, Кронверкский пр., 49","recipient_name":"Анна","recipient_phone":"+79001110701","comment":""}`.

## Шаги

1. `GET /api/account/me`, затем `PUT /api/account/me` с новым именем и телефоном, снова `GET`.
2. `POST /api/account/addresses`, `GET /api/account/addresses`, `PUT /api/account/addresses/{id}` (новый label), `DELETE` его же.
3. Создать адрес покупателем A; покупателем B вызвать `PUT` и `DELETE` для этого id.
4. Покупателем B `GET /api/account/addresses`.

## Ожидаемый результат

- Шаг 1: изменения сохранились.
- Шаг 2: 201/200, изменение видно, после `DELETE` 204 и адреса нет.
- Шаг 3: оба ответа 404 (как будто адреса нет), адрес A не изменился.
- Шаг 4: адреса A в списке нет.

## Evidence

- Ответы `api.sh`.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ACC-07/`, test-oracle — `verdict.md` туда же.
