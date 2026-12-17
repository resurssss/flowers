Вердикт: Pass

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: в коде только чтение переменных окружения и тестовые значения | `01-git-grep.txt` (43 находки, оракул повторил `git grep` — тоже 43): `infrastructure/compose.yaml`, `services/account/compose.yaml`, `init-db.sh` — `${…_PASSWORD}`; `frontend/index.html` — имена полей JSON; `app_test.go` — тестовые `rose2026`, `short1`; `swagger-ui-bundle.js` — вендорный бандл; `infrastructure/k8s/secret.yaml` — литералы `postgres`, `florist-dev-password` и т. п. | да (с замечанием) |
| Шаг 2: `.env` игнорируется | `02-check-ignore.txt`: `.gitignore:2:.env	.env`, `exit=0` | да |
| Шаг 3: отказ доступа `order` к `catalog_db` | `03-psql-order-catalog.txt`: `FATAL:  permission denied for database "catalog_db"`, `DETAIL:  User does not have CONNECT privilege.`, `exit=2` | да |

Замечания:
- `infrastructure/k8s/secret.yaml` содержит литеральные пароли. Оракул сверил: они совпадают с `.env.example` один в один (`POSTGRES_PASSWORD=postgres`, `FLORIST_PASSWORD=florist-dev-password`, `ADMIN_PASSWORD=admin-dev-password`, `GRAFANA_ADMIN_PASSWORD=admin` …), шапка файла: «DEVELOPMENT VALUES, the same as in .env.example», `JWT_PRIVATE_KEY: ""`. Это тестовые значения, поэтому ожидание выполнено; рекомендация — не держать такой Secret в репозитории или генерировать его из `.env`.
- Файлов `.pem`/`.key` в git нет (`04-k8s-secret-header.txt`).
- Проверен один запрещённый доступ (order → catalog_db); остальные пары пользователей и баз кейсом не требуются.
