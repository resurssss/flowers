Вердикт: Pass

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: 401 | `01-POST-account_login.txt`: `HTTP 401`, `"code":"bad_credentials"` | да |
| Шаг 2: 200, `role` = `buyer` | `02-POST-account_login.txt`: `HTTP 200`, `…,"role":"buyer"}` | да |
| Шаг 3: `alg` = RS256; есть `sub`, `role`, `iss` = `bloomy-account`; `exp` ≈ выдача + 3600 | `jwt-decoded.txt`: `header: {"alg": "RS256", …}`, `payload: {"exp": 1797508723, "iat": 1797505123, "iss": "bloomy-account", "role": "buyer", "sub": "e38a…"}`, `exp - iat = 3600`. Оракул сверил: header токена в `02-…` декодируется в `{"alg":"RS256","kid":"43bebc5622b99734","typ":"JWT"}` | да |
| Шаг 4: 200 | `03-GET-orders.txt`: `HTTP 200`, `[]` | да |
| Шаг 5: 401 при подмене `role` на `admin` | `forged-token.txt` (payload с `"role":"admin"`); `04-GET-catalog_admin_items.txt`: `HTTP 401`, `"code":"unauthorized"` | да |
| Шаг 6: внутри сети JWKS с ключом RS256 | `jwks-internal.txt`: `{"keys":[{"kty":"RSA","use":"sig","alg":"RS256","kid":"43bebc5622b99734",…}]}`, kid совпадает с токеном | да |
| Шаг 6: через шлюз 404 | `05-GET-account_well_known_jwks_json.txt`: `HTTP 404`, `404 page not found` | да |

Замечания:
- Сам подписанный подменённый токен в evidence не сохранён (только payload), и файл запроса не показывает заголовок Authorization; что ушёл именно он — со слов исполнителя.
- Сообщение 401 на шаге 5 — общее «token is missing or expired», без указания на подпись; для пользователя это нормально.
- 404 на шаге 6 отдаёт не шлюз, а сервис (`text/plain`, `X-Content-Type-Options: nosniff` — стандартный 404 Go): запрос проксируется в публичный порт Account, где пути JWKS нет. Внутренний порт наружу не опубликован, ожидание выполнено.
