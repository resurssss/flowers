# Тестирование Bloomy: приёмка с агентами и нагрузка

План (цели, трассировка требований, риски, критерии) — документ «Bloomy: план приёмочного и нагрузочного тестирования». Здесь — как это запускать. Все команды выполняются из корня репозитория.

```
tests/
  README.md                  этот файл
  REPORT.template.md         шаблон итогового отчёта (test completion report)
  acceptance/
    cases/AT-*.md            44 приёмочных кейса по ISO/IEC/IEEE 29119-3
    tools/                   скрипты для агентов и людей: вход, коды из Mailpit, API с evidence, SQL только на чтение
    incidents/TEMPLATE.md    шаблон отчёта об инциденте
    runs/<дата>-<коммит>/    результаты прогонов: steps.md, evidence, verdict.md на кейс; summary.md
  load/
    run.sh                   все нагрузочные тесты: up, seed, prepare, lt-01 … lt-10, k8s
    compose.loadtest.yaml    k6, sseprobe, экспортёры, шлюз с поднятыми лимитами
    k6/                      сценарии k6 (lib-*.js — общие части, lt-*.js — тесты)
    sseprobe/                зонд задержки SSE (Go)
    invariants.sh            бизнес-инварианты после теста
    k8s/run-k8s.sh           тесты в Minikube через k6-operator
    runs/<дата>-<тест>/      результаты: k6.log, summary.json, stats.csv, prom.txt, invariants.txt
.claude/agents/              определения ИИ-агентов (сабагенты Claude Code)
.mcp.json                    браузер для агентов (Playwright MCP)
```

## Приёмка с агентами

Нужно: Docker, Python 3, Node.js (для Playwright MCP), Claude Code в корне репозитория. Для AT-CAT-03 — Pillow (`python3 -m pip install --user pillow`).

1. Поднять чистый стенд и остатки:
   ```bash
   make reset && make up
   tests/acceptance/tools/seed-stock.sh
   ```
2. В Claude Code (при первом запуске одобрить MCP-сервер `playwright` из `.mcp.json`):
   ```
   > Используй агента test-coordinator: прогон smoke
   > Используй агента test-coordinator: прогон p1
   ```
   Объём: `smoke`, `p1`, `p2`, `p3`, `resilience`, `k8s`, `all` или список ID (`AT-ORD-03 AT-ORD-09`).
3. Один кейс вручную: `> Используй агента tester-api для AT-ORD-03, папка tests/acceptance/runs/<прогон>/AT-ORD-03`, затем `> Используй агента test-oracle для AT-ORD-03 и той же папки`.
4. Итог: `tests/acceptance/runs/<прогон>/summary.md` и черновик `tests/REPORT.md`. Решение о приёмке и подписи — за людьми.

Кейсы — обычный текст: их можно пройти и руками, теми же инструментами из `tests/acceptance/tools/`.

### Правила для агентов

1. Стенд только локальный: сайт и API — `http://localhost:8080`, Mailpit — `:8025`, Prometheus — `:9090`. Никаких внешних адресов.
2. Исполнитель не ставит вердикт. Он пишет `steps.md` (что сделал, что увидел, какие файлы это подтверждают) и складывает evidence в папку кейса. Вердикт — только `test-oracle` по доказательствам.
3. Шаг без доказательства считается невыполненным. Доказательства: файлы `tools/api.sh` (запрос, код, заголовки с `X-Request-ID`, тело), скриншоты, вывод `tools/sql.sh`, строки логов, значения `tools/prom.sh`.
4. SQL — только через `tools/sql.sh` (сессия только на чтение). Данные в базах руками не меняются.
5. Нельзя: править код, конфиги и `.env`; `git commit`/`push`; `docker compose down -v`, `docker volume rm`; `make reset` — только координатор между этапами и `tester-chaos` в AT-OPS-01.
6. Каждый кейс — со своими пользователями (`<id кейса>@test.bloomy`), чтобы параллельные кейсы не мешали друг другу. `POST /api/orders` — всегда с уникальным `Idempotency-Key`, если кейс не проверяет сам ключ.
7. Кейс меняет общий стенд (флаги оплаты, цены, остатки, остановленные сервисы) — в конце возвращает как было (раздел «Вернуть стенд» кейса).
8. Кейсы `tester-chaos` — только по одному и после остальных.

### Инструменты (`tests/acceptance/tools/`)

| Скрипт | Что делает |
| --- | --- |
| `register-buyer.sh EMAIL [PASSWORD]` | регистрирует покупателя (код из Mailpit) или входит; печатает токен |
| `login.sh EMAIL PASSWORD`, `login.sh florist`, `login.sh admin` | токен; сотрудники — из `.env` |
| `mailpit-code.sh EMAIL` | 6-значный код из последнего письма |
| `api.sh METHOD PATH [BODY] [curl args]` | запрос через шлюз; с `TOKEN` и `EVIDENCE_DIR` сохраняет запрос и ответ |
| `sql.sh account\|catalog\|order\|payment "SELECT …"` | запрос в базу сервиса, только чтение |
| `prom.sh 'PROMQL'` | значение метрики |
| `logs.sh X-REQUEST-ID` | строки логов шлюза и сервисов с этим id |
| `sse-watch.sh SECONDS` | поток SSE покупателя (`TOKEN`) с временем прихода событий |
| `seed-stock.sh [N] [ID…]` | остаток N (по умолчанию 500) всем товарам или указанным |
| `make-photos.sh [DIR]` | тестовые фото для AT-CAT-03 |

## Нагрузка

Нужно: Docker с 4+ CPU и 8 ГБ памяти для стенда (Docker Desktop → Settings → Resources). k6 ставить не нужно: он запускается контейнером `grafana/k6:2.4.0`.

```bash
tests/load/run.sh up        # стенд + профиль нагрузки (шлюз с поднятыми лимитами, k6, экспортёры)
tests/load/run.sh seed      # один раз: 340 покупателей load-0001…load-0340@test.bloomy (пароль Load2026x)
tests/load/run.sh prepare   # перед каждым тестом: остатки 100000, флаги оплаты выключены
tests/load/run.sh lt-01     # smoke, ~1 мин
tests/load/run.sh lt-02     # целевая нагрузка, 17 мин + 5 мин тишины перед инвариантами
tests/load/run.sh down      # вернуть обычный шлюз и Prometheus
```

| Тест | Что | Длительность | Особенности |
| --- | --- | --- | --- |
| `lt-01` | smoke | ~1 мин | |
| `lt-02` | целевая нагрузка ~48 запр/с, 1 заказ/с | 17 мин | рядом sseprobe: 200 потоков SSE |
| `lt-03` | stress, ступени до ×5 | до 30 мин | останавливается сам при 1 % ошибок |
| `lt-04` | всплеск ×3 | 14 мин | |
| `lt-05` | soak 60 % | 2 ч | `DURATION=30m` для короткой версии |
| `lt-06` | 300 покупателей на 100 ранункулюсов | ~2 мин | ровно 100 оплачено, 200 × 409 |
| `lt-07` | кеш витрины, Redis остановлен с 5-й по 8-ю минуту | 15 мин | Redis останавливает `run.sh` |
| `lt-08` | отказы под нагрузкой: Catalog (5-я мин), Payment (11-я мин) по 60 с | 20 мин | сервисы останавливает `run.sh` |
| `lt-09` | боевые лимиты шлюза | 4 мин | шлюз временно без профиля нагрузки |
| `lt-10` | SSE: 500 потоков, 1 смена статуса в секунду | 10 мин | только sseprobe; `LISTENERS`, `DURATION` |
| `lt-12` (`tests/load/scale.sh`) | одна и та же нагрузка ×3 на 1, 5, 10, 30 копиях каждого сервиса (`docker compose --scale`) | ~6 мин на ступень | `STEPS="1 30"`, `SCALE`, `HOLD`; `TUNED=1` — PostgreSQL с `max_connections=600` (`compose.scale.yaml`). Нужен `JWT_PRIVATE_KEY` |
| `k8s lt-03`, `k8s lt-08`, `k8s lt-11` | в Minikube через k6-operator | | `tests/load/run.sh k8s install` один раз |

Сколько копий выдерживает стенд — `tests/load/scale.sh` (LT-12): на каждой ступени снимает число живых копий, соединения PostgreSQL, пороги k6, задержку SSE через все копии Order и инварианты; итог — `summary.md` в папке прогона. Первое, что ломается при 30 копиях, — соединения PostgreSQL (лимит 100): новые копии не проходят миграции.

Результаты — `tests/load/runs/<дата>-<тест>/`. Графики: Grafana `http://localhost:3000`, дашборд Bloomy; метрики k6 лежат в том же Prometheus с меткой `testid`. Код выхода `run.sh`: 0 — пороги k6 и инварианты выполнены; 99 — нарушен порог k6; 1 — нарушен инвариант.

Агент для анализа: `> Используй агента perf-analyst для lt-02`.

Почему в профиле нагрузки подняты лимиты шлюза: весь трафик k6 идёт из одного контейнера, то есть с одного IP, и боевые 10 запр/с на IP превратили бы тест в проверку лимитера. Сам лимитер проверяет `lt-09` с боевым конфигом. Конфиг профиля генерируется из `infrastructure/nginx` при каждом `up` (`tests/load/.generated/`, не в git), поэтому не расходится с боевым.
