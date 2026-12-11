# AT-ACC-05. «Забыли пароль»: сброс по коду

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | A4 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Сброс пароля работает через код и не выдаёт, зарегистрирована ли почта.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Покупатель `at-acc-05@test.bloomy` / `Bloomy2026` (`tests/acceptance/tools/register-buyer.sh at-acc-05@test.bloomy` печатает токен).

## Входные данные

Существующая почта `at-acc-05@test.bloomy`, несуществующая `nobody-05@test.bloomy`, новый пароль `Tulip2027x`.

## Шаги

1. `POST /api/account/password/forgot` для несуществующей почты.
2. То же для существующей.
3. Взять код из Mailpit.
4. `POST /api/account/password/reset` с кодом и новым паролем.
5. Войти со старым паролем, затем с новым.

## Ожидаемый результат

- Шаги 1 и 2: оба 202, писем для `nobody-05@…` нет.
- Шаг 2: письмо «Bloomy: Код для смены пароля».
- Шаг 4: 200.
- Шаг 5: старый пароль 401, новый 200.

## Evidence

- Ответы `api.sh`.
- Поиск Mailpit по обеим почтам.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ACC-05/`, test-oracle — `verdict.md` туда же.
