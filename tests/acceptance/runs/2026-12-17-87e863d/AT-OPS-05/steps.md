# AT-OPS-05 — шаги исполнителя (tester-api)

Рабочая копия: ветка `acceptance-load-tests`, коммит 87e863d. Стенд для шага 3: COMPOSE_PROJECT_NAME=bloomytest.

| Шаг | Команда | Код выхода | Что выведено | Evidence |
| --- | --- | --- | --- | --- |
| 1 | `git grep -nIiE '(password\|secret\|private key)\s*[:=]' -- ':!*.md' ':!.env.example' ':!tests/'` | 0 | 43 строки находок (см. разбор ниже) | `01-git-grep.txt` |
| 2 | `git check-ignore -v .env` | 0 | `.gitignore:2:.env	.env` | `02-check-ignore.txt` |
| 3 | `docker compose exec -T postgres psql -U order -d catalog_db -c 'select 1'` | 2 | `FATAL: permission denied for database "catalog_db"`, `DETAIL: User does not have CONNECT privilege.` | `03-psql-order-catalog.txt` |
| доп. | шапка `infrastructure/k8s/secret.yaml`, поиск `.pem`/`.key` в git | — | шапка файла: «DEVELOPMENT VALUES, the same as in .env.example…», `JWT_PRIVATE_KEY: ""`; файлов `.pem`/`.key` в git нет | `04-k8s-secret-header.txt` |

Разбор находок шага 1 (по группам):
- `frontend/index.html` (5 строк): имена полей JSON в запросах (`password: d.password`, `new_password`, `old_password`) — значения из формы.
- `infrastructure/compose.yaml`, `services/account/compose.yaml` (10 строк): подстановка `${…_PASSWORD}` из окружения.
- `infrastructure/postgres/init-db.sh` (5 строк): `password="$2"` и `${…_DB_PASSWORD:?…}` из окружения.
- `infrastructure/k8s/secret.yaml` (10 строк): литеральные значения (`postgres`, `account`, `catalog`, `order`, `payment`, `bloomy`, `bloomy-minio`, `florist-dev-password`, `admin-dev-password`, `admin`); файл помечен в шапке как значения для разработки, совпадающие с `.env.example`.
- `services/account/internal/app/app_test.go` (12 строк): тестовые значения (`rose2026`, `short1`, …) и тексты `t.Fatalf`.
- `pkg/apidocs/ui/swagger-ui-bundle.js:2`: минифицированный вендорный бандл Swagger UI, одна строка 1,8 МБ; в evidence строка обрезана до 200 символов.
