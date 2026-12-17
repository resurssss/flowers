# AT-CAT-03. Фото товара: проверка файла на бэкенде

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | C3 |
| Исполнитель | tester-api |
| Стенд | S1 |

## Цель

Принимается только WebP до 1 МБ и до 2000×2000; плохой файл не привязывается и удаляется.

## Предусловия

- Стенд S1 поднят с нуля (`make reset && make up`), все контейнеры `healthy`, остатки выставлены (`tests/acceptance/tools/seed-stock.sh`).
- Файлы: `tests/acceptance/tools/make-photos.sh /tmp/bloomy-photos` (нужен Pillow).

## Входные данные

`ok.webp`, `big.webp` (> 1 МБ), `huge.webp` (3000×3000), `fake.webp` (PNG). Товар Тюльпан `0b0e0000-0000-4000-8000-000000000108`, токен админа.

## Шаги

1. Для каждого файла: `POST /api/catalog/items/{id}/photo-upload` с `{"content_type":"image/webp","size":<байты>}`.
2. Если выдан `upload_url`: `curl -X PUT --data-binary @файл -H 'Content-Type: image/webp' '<upload_url>'` (адрес начинается с `/media/`, к нему добавить `http://localhost:8080`, если он относительный).
3. `POST /api/catalog/items/{id}/photo-uploaded` с `{"key":"<key>"}`.
4. `GET http://localhost:8080/media/bloomy-media/<key>` и `GET /api/catalog/items/{id}` (поле `photo_url`).

## Ожидаемый результат

- `ok.webp`: 200 на всех шагах, `photo_url` товара указывает на файл, файл отдаётся.
- `big.webp`: отказ на шаге 1 или 3 (4xx); фото товара не изменилось.
- `huge.webp` и `fake.webp`: шаг 3 — 4xx; файл по `key` отдаёт 404 (удалён); фото товара не изменилось.

## Evidence

- Ответы `api.sh` и `curl -i`.
- Размеры файлов.

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-CAT-03/`, test-oracle — `verdict.md` туда же.
