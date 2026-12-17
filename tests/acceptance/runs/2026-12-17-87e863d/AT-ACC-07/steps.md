# AT-ACC-07 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Покупатель A `at-acc-07@test.bloomy`, покупатель B `at-acc-07b@test.bloomy` (оба через `register-buyer.sh`).

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | A: `GET /api/account/me` | 200 | name «Тест Покупатель», phone +79009204441, role buyer | `01-GET-account_me.txt` |
| 1 | A: `PUT /api/account/me` `{name:"Анна Изменённая", phone:"+79001110799"}` | 200 | ответ с новыми name/phone | `02-PUT-account_me.txt` |
| 1 | A: `GET /api/account/me` | 200 | name «Анна Изменённая», phone +79001110799 | `03-GET-account_me.txt` |
| 2 | A: `POST /api/account/addresses` (адрес из кейса) | 201 | id 6c05a0f1-…, label «Дом» | `04-POST-account_addresses.txt` |
| 2 | A: `GET /api/account/addresses` | 200 | 1 адрес, label «Дом» | `05-GET-account_addresses.txt` |
| 2 | A: `PUT /api/account/addresses/6c05a0f1-…` label «Работа» | 200 | label «Работа» | `06-PUT-…txt` |
| 2 | A: `GET /api/account/addresses` | 200 | label «Работа» | `07-GET-account_addresses.txt` |
| 2 | A: `DELETE /api/account/addresses/6c05a0f1-…` | 204 | — | `08-DELETE-…txt` |
| 2 | A: `GET /api/account/addresses` | 200 | `[]` | `09-GET-account_addresses.txt` |
| 3 | A: `POST /api/account/addresses` | 201 | id 3474e05f-…, label «Дом» | `10-POST-account_addresses.txt` |
| 3 | B: `PUT /api/account/addresses/3474e05f-…` label «Взлом» | 404 | `not_found`, «Адрес не найден» | `11-PUT-…txt` |
| 3 | B: `DELETE /api/account/addresses/3474e05f-…` | 404 | `not_found`, «Адрес не найден» | `12-DELETE-…txt` |
| 3 | A: `GET /api/account/addresses` | 200 | адрес 3474e05f-… на месте, label «Дом», поля без изменений | `13-GET-account_addresses.txt` |
| 4 | B: `GET /api/account/addresses` | 200 | `[]` | `14-GET-account_addresses.txt` |
