# AT-ACC-04. Вход и JWT

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | A2, A3 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Вход выдаёт JWT RS256 на 1 час с нужными полями; подпись проверяется сервисами.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-acc-04@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-acc-04@test.bloomy` печатает токен).

## Входные данные

Пароль верный и неверный.

## Шаги

1. `POST /api/account/login` с неверным паролем.
2. `POST /api/account/login` с верным паролем, сохранить токен.
3. Разобрать заголовок и payload токена (base64url, `python3`).
4. `GET /api/orders` с токеном.
5. Подменить в payload `role` на `admin`, оставить подпись, вызвать `GET /api/catalog/admin/items`.
6. Ключи JWKS: `docker compose exec account wget -qO- http://localhost:8081/.well-known/jwks.json`; то же через шлюз: `GET /api/account/.well-known/jwks.json`.

## Ожидаемый результат

- Шаг 1: 401.
- Шаг 2: 200, `role` = `buyer`.
- Шаг 3: `alg` = `RS256`; есть `sub`, `role`, `iss` = значение `JWT_ISSUER` (`bloomy-account`), `exp` ≈ время выдачи + 3600 с.
- Шаг 4: 200.
- Шаг 5: 401 (подпись не сходится).
- Шаг 6: внутри сети JWKS с ключом RS256; через шлюз 404 (внутренний порт не опубликован).

## Evidence

- Ответы `api.sh`.
- Разобранные header и payload.
- Вывод JWKS.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ACC-04/`, test-oracle — `verdict.md` туда же.
