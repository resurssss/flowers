# AT-OPS-01. Стенд с нуля одной командой

| Поле | Значение |
| --- | --- |
| Приоритет | P1 |
| Требования | НФТ 6 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

`make up` поднимает всё, миграции применяются при старте.

## Предусловия

- Docker запущен, `.env` есть.

## Входные данные

—

## Шаги

1. `make reset && make up`, засечь время.
2. `docker compose ps` до `healthy` у всех.
3. Для каждой БД: `SELECT version, dirty FROM schema_migrations`.
4. `GET http://localhost:8080/`.

## Ожидаемый результат

- Все контейнеры `healthy` (без ручных действий).
- В каждой БД `dirty` = false.
- Сайт 200.

## Evidence

- Время подъёма
- `docker compose ps`
- SQL

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-OPS-01/`, test-oracle — `verdict.md` туда же.
