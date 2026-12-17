# AT-RES-06 — шаги, только часть S2 (стенд S2, Minikube; исполнитель: координатор)

Шаги 1–5 (compose, `payment_slow`) в этом прогоне не выполнялись; выполнен шаг 6 на S2 для первого заказа (без `payment_slow`). Время UTC 2026-12-17.

1. 17:41:52 покупатель `at-res-06-k8s@test.bloomy` оформил заказ `841742cb-…` (3 тюльпана, самовывоз): `202`, `awaiting_payment`. Файл `01-POST-orders.txt`.
2. 17:41:58 `kubectl -n bloomy delete pod order-6c546cc597-sn7xb` (одна из двух реплик Order). Через 2 с: новый под `0/1 Running`, вторая реплика `1/1`. Файл `02-delete-pod.txt`.
3. `POST /api/orders/{id}/pay/confirm` — `200`, `"status":"paid"`. Файл `03-POST-…pay_confirm.txt`.
4. Через 8 с `GET /api/orders/{id}` — `paid`, `version 3`. Файл `04-GET-….txt`.
5. SQL (под postgres-0, суперпользователь, только SELECT): payments — одна строка `succeeded`, 54000; orders — `paid|54000`. Файлы `05-sql-payments.txt`, `06-sql-order.txt`.
