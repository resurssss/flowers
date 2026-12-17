# AT-ACC-04 — шаги исполнителя (tester-api)

Стенд: COMPOSE_PROJECT_NAME=bloomytest, шлюз http://localhost:8080. Покупатель `at-acc-04@test.bloomy` / `Bloomy2026` создан `register-buyer.sh`.

| Шаг | Запрос | Код | Ключевые поля | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `POST /api/account/login`, пароль `WrongPass1` | 401 | `bad_credentials` | `01-POST-account_login.txt` |
| 2 | `POST /api/account/login`, верный пароль | 200 | `role`=`buyer`, `token` | `02-POST-account_login.txt` |
| 3 | разбор токена (base64url, python3) | — | header `{"alg":"RS256","kid":"43bebc5622b99734","typ":"JWT"}`; payload: `sub`, `role`=`buyer`, `iss`=`bloomy-account`, `iat`, `exp`; `exp − iat` = 3600, `exp − время запроса входа` = 3600; в `.env` `JWT_ISSUER=bloomy-account` | `jwt-decoded.txt` |
| 4 | `GET /api/orders` с токеном | 200 | `[]` | `03-GET-orders.txt` |
| 5 | payload с `role`=`admin`, исходная подпись; `GET /api/catalog/admin/items` | 401 | `unauthorized`, «token is missing or expired» | `forged-token.txt`, `04-GET-catalog_admin_items.txt` |
| 6a | `docker compose exec account wget -qO- http://localhost:8081/.well-known/jwks.json` | — | `{"keys":[{"kty":"RSA","use":"sig","alg":"RS256","kid":"43bebc5622b99734",…}]}`; kid совпадает с kid токена | `jwks-internal.txt` |
| 6b | `GET /api/account/.well-known/jwks.json` через шлюз | 404 | тело `404 page not found` (текст, не JSON-ошибка шлюза; Server: nginx) | `05-GET-account_well_known_jwks_json.txt` |
