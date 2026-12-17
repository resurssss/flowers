# AT-ACC-02. Лимит попыток и срок жизни кода

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | A1 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Код не подбирается перебором: после 5 неверных попыток он сгорает; код старше 10 минут не принимается.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).

## Входные данные

Почты `at-acc-02a@test.bloomy` и `at-acc-02b@test.bloomy`, пароль `Bloomy2026`. Неверный код: любые 6 цифр, не равные настоящему.

## Шаги

1. `POST /api/account/register` для `at-acc-02a@…` (имя, телефон +7 900 111-02-01, почта, пароль).
2. Узнать настоящий код (`tests/acceptance/tools/mailpit-code.sh`).
3. 5 раз `POST /api/account/register/confirm` с неверным кодом.
4. 6-й раз — с настоящим кодом.
5. `tests/acceptance/tools/sql.sh account "SELECT c.attempts, c.used_at, c.expires_at - c.created_at FROM email_codes c JOIN users u ON u.id = c.user_id WHERE u.email='at-acc-02a@test.bloomy'"` (если столбца `created_at` нет, без него).
6. Для `at-acc-02b@…` зарегистрироваться, подождать 10 мин 30 с, отправить настоящий код.

## Ожидаемый результат

- Шаги 3 и 4: все ответы 400 `bad_code`, вход по настоящему коду после 5 ошибок невозможен.
- Шаг 5: `attempts` = 5, `used_at` пустой, срок кода 10 минут.
- Шаг 6: 400 `bad_code`.

## Evidence

- Файлы ответов `api.sh`.
- Вывод SQL.
- Время отправки кода и время подтверждения (шаг 6).

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-ACC-02/`, test-oracle — `verdict.md` туда же.
