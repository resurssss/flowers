# AT-CAT-03 — шаги и наблюдения

Исполнитель: tester-api, 2026-12-17 ~11:00 UTC. Стенд bloomytest. Токен админа (login.sh admin). Товар Тюльпан `0b0e0000-0000-4000-8000-000000000108`.

## Файлы

Pillow 11.3.0 поставлен `python3 -m pip install --user pillow`. Файлы сделаны `tests/acceptance/tools/make-photos.sh /private/tmp/claude-501/s/500036760033/scratchpad/me/photos` (не /tmp/bloomy-photos — папка scratchpad сессии). Файл files.txt:

| Файл | Байт | Формат (Pillow) | Размер px |
| --- | --- | --- | --- |
| ok.webp | 8930 | WEBP | 800×800 |
| big.webp | 1600604 | WEBP | 1200×1200 |
| huge.webp | 16820 | WEBP | 3000×3000 |
| fake.webp | 978 | PNG | 300×300 |

ok.webp вышел 8930 байт, а не «около 100–300 КБ», как написано в комментарии make-photos.sh.

## До

`GET /api/catalog/items/{тюльпан}` — 200, `photo_url: ""` (01-GET-….txt).

## Прогон по файлам

| Файл | Шаг 1 photo-upload (size) | Шаг 2 PUT в MinIO | Шаг 3 photo-uploaded | Шаг 4 GET /media/…/key | photo_url товара после |
| --- | --- | --- | --- | --- | --- |
| ok | 200, upload_url `/media/bloomy-media/items/…0108/f058e5a0-…/photo.webp?X-Amz-…` (02) | HTTP/1.1 200 (ok-curl-put.txt) | 200 `{"photo_url":"/media/bloomy-media/items/…0108/f058e5a0-4af8-401c-9950-bc9f1eb65ee6/photo.webp"}` (03) | 200, 8930 байт (ok-curl-get-media*.txt) | `…/f058e5a0-…/photo.webp` (04) |
| big | 400 `{"error":{"code":"bad_photo","message":"Фото: только WebP до 1 МБ"}}` (05) | не выполнялся (нет upload_url) | не выполнялся | не выполнялся | `…/f058e5a0-…/photo.webp` (06) |
| huge | 200, upload_url ключ `…/91ea6ef0-…/photo.webp` (07) | HTTP/1.1 200 (huge-curl-put.txt) | 400 `{"error":{"code":"bad_photo","message":"Фото больше 2000×2000"}}` (08) | 404, 511 байт (huge-curl-get-media*.txt) | `…/f058e5a0-…/photo.webp` (09) |
| fake | 200, upload_url ключ `…/88265b8e-…/photo.webp` (10) | HTTP/1.1 200 (fake-curl-put.txt) | 400 `{"error":{"code":"bad_photo","message":"Файл не WebP"}}` (11) | 404, 511 байт (fake-curl-get-media*.txt) | `…/f058e5a0-…/photo.webp` (12) |

Номера в скобках — файлы api.sh `NN-…txt`; upload_url каждого файла — `<имя>-upload_url.txt`.

## Дополнительно

Листинг бакета `GET /media/bloomy-media/` после прогона (файл `AT-GW-01/extra-media-listing-after-cat03.txt`): в бакете один объект — `items/…0108/f058e5a0-…/photo.webp`, 8930 байт; ключей huge (`91ea6ef0-…`) и fake (`88265b8e-…`) нет.

Состояние стенда после кейса: у Тюльпана `photo_url` = фото ok.webp (кейс так и предполагает).
