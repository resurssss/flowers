Вердикт: Pass

Проверяющий: test-oracle, 2026-12-17. Основание: ответы `api.sh`, заголовки и тела `curl` в этой папке, `files.txt`. `steps.md` использован как указатель. Товар Тюльпан `…0108`; до кейса `01-GET-…108.txt`: `"photo_url":""`.

Файлы (`files.txt`): ok.webp 8930 Б WEBP 800×800; big.webp 1600604 Б WEBP; huge.webp 16820 Б WEBP 3000×3000; fake.webp 978 Б PNG 300×300.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| ok: шаг 1 — 200 | `02-POST-…photo_upl.txt`: `HTTP 200`, `upload_url` `/media/bloomy-media/items/…0108/f058e5a0-…/photo.webp?X-Amz-…` | да |
| ok: шаг 2 — 200 | `ok-curl-put.txt`: `HTTP/1.1 200 OK` | да |
| ok: шаг 3 — 200 | `03-POST-…photo_upl.txt`: `HTTP 200`, `{"photo_url":"/media/bloomy-media/items/…/f058e5a0-4af8-401c-9950-bc9f1eb65ee6/photo.webp"}` | да |
| ok: `photo_url` указывает на файл, файл отдаётся | `04-GET-…108.txt`: `photo_url` = тот же путь; `ok-curl-get-media-headers.txt`: `HTTP/1.1 200 OK`, `Content-Type: image/webp`, `Content-Length: 8930` (равно размеру ok.webp) | да |
| big: отказ на шаге 1 или 3 (4xx) | `05-POST-…photo_upl.txt`: `HTTP 400`, `{"error":{"code":"bad_photo","message":"Фото: только WebP до 1 МБ"}}` | да |
| big: фото товара не изменилось | `06-GET-…108.txt`: `photo_url` по-прежнему `…/f058e5a0-…/photo.webp` | да |
| huge: шаг 3 — 4xx | `08-POST-…photo_upl.txt`: `HTTP 400`, `"message":"Фото больше 2000×2000"` | да |
| huge: файл по `key` — 404 | `huge-curl-get-media.bin`: `HTTP/1.1 404 Not Found`, `<Code>NoSuchKey</Code>`, ключ `…/91ea6ef0-…/photo.webp`. Перед этим загрузка прошла (`huge-curl-put.txt`: 200), значит файл удалён | да |
| huge: фото не изменилось | `09-GET-…108.txt`: `photo_url` `…/f058e5a0-…` | да |
| fake: шаг 3 — 4xx | `11-POST-…photo_upl.txt`: `HTTP 400`, `"message":"Файл не WebP"` | да |
| fake: файл по `key` — 404 | `fake-curl-get-media.bin`: `404`, `NoSuchKey`, ключ `…/88265b8e-…/photo.webp`; загрузка была (`fake-curl-put.txt`: 200) | да |
| fake: фото не изменилось | `12-GET-…108.txt`: `photo_url` `…/f058e5a0-…` | да |

## Замечания

- Листинг бакета после кейса (`../AT-GW-01/extra-media-listing-after-cat03.txt`) содержит единственный объект `…/f058e5a0-…/photo.webp` размером 8930. Ключей huge и fake нет, это ещё одно подтверждение удаления.
- `ok.webp` вышел 8930 байт, а не «100–300 КБ», как сказано в комментарии `make-photos.sh`. На проверку это не влияет.
- У Тюльпана после кейса осталось фото ok.webp. Кейсы, которые ждут пустой `photo_url`, должны это учитывать.
