Вердикт: Pass

Проверяющий: test-oracle. Источник ожиданий: `tests/acceptance/cases/AT-ORD-02.md`. Браузера не было: шаги выполнены теми же запросами API; скриншотов нет.

| Ожидалось | Доказательство (файл и цитата) | Совпало |
| --- | --- | --- |
| Шаг 1: `delivery_price` = 0 | `01-POST-orders.txt`: HTTP 202, `"fulfillment":"pickup"`, `"delivery_price":0`, `"total":90000` | да |
| Шаг 1: статус «Принят» | `02-…_pay_confirm.txt`: HTTP 200, `"status":"paid"` | да |
| Шаг 2: `assembling`, `assembled`, `picked_up` | `03-…advance.txt`: `"status":"assembling"`; `04-…`: `"assembled"`; `05-…`: `"picked_up"` (все HTTP 200) | да |
| «Передан в доставку» не появляется | ни в одном ответе и в `history` (`07-…`) нет `handed_over`; переход `assembled → picked_up` прямой | да |
| Шаг 3: в истории 4 перехода с `actor` florist/system | `07-GET-orders_d55cb55b….txt`: переходы после оформления: `awaiting_payment→paid` (system), `paid→assembling`, `assembling→assembled`, `assembled→picked_up` (florist) — 4 перехода, все system/florist. Всего в `history` 6 записей: перед ними ещё `""→reserving` (buyer) и `reserving→awaiting_payment` (system) | да (см. замечание) |
| Шаг 4: кнопки нет или 409 `advance_not_allowed` | `08-…advance.txt`: HTTP 409, `"code":"advance_not_allowed"` | да |

## Замечания

- Формулировка «4 перехода» в кейсе неоднозначна. В истории 6 записей, из них 5 с actor system/florist, если считать и служебный `reserving→awaiting_payment`. Я засчитываю ожидание, потому что 4 перехода от оплаты до выдачи есть и actor у них правильный, а 2 начальные записи — штатное поведение саги (так же в AT-ORD-01, AT-ORD-07). Формулировку кейса стоит уточнить, например: «после оплаты 4 перехода (paid…picked_up) с actor system/florist».
- Вариант «без упаковки» на сайте отсутствует, взята Крафт за 0 ₽. На `delivery_price` это не влияет.
- Отсутствие кнопки на шаге 4 подтверждено только кодом сайта, без скриншота. Серверная часть (409) проверена.
- Наблюдение: в ответах `advance` поле `updated_at` равно времени предыдущего перехода (например, `03-…`: `assembling`, но `updated_at` 10:57:31.547791 = время оплаты). На вердикт не влияет. Подробнее в AT-ORD-01.
