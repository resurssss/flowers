# AT-OPS-04. Развёртывание в Minikube

| Поле | Значение |
| --- | --- |
| Приоритет | P2 |
| Требования | НФТ 6, НФТ 7 |
| Исполнитель | tester-chaos |
| Стенд | S1 |

## Цель

Манифесты поднимают систему в Kubernetes с пробами и репликами.

## Предусловия

- Minikube и kubectl установлены.

## Входные данные

—

## Шаги

1. `make k8s-start && make k8s-deploy`.
2. `kubectl -n bloomy get pods,deploy`.
3. `kubectl -n bloomy describe deploy order | grep -A3 -i probe`.
4. `make k8s-url` (в фоне) и `curl http://localhost:8080/api/catalog/items`.

## Ожидаемый результат

- Все поды `Running` и `Ready`; Catalog и Order по 2 реплики, Account и Payment по 1.
- У сервисов есть liveness, readiness и startup пробы.
- Витрина 200 через шлюз кластера.

## Evidence

- Вывод kubectl
- Ответ витрины

## Результат

Исполнитель пишет `steps.md` и evidence в `tests/acceptance/runs/<прогон>/AT-OPS-04/`, test-oracle — `verdict.md` туда же.
