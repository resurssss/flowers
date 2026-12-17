> Итог после исправлений: пять кейсов с Fail/Inconclusive повторены на коммите `c511ee2` — все Pass, см. `../2026-12-17-c511ee2-retest/summary.md`. Таблица ниже — результат первого прогона.

# Сводка прогона приёмки 2026-12-17 (коммит 87e863d)

Исполняли ИИ-агенты (сабагенты Claude Code) по ролям из `.claude/agents/`, вердикты — отдельные агенты test-oracle только по evidence. Координатор — основной сеанс Claude Code. Решение о приёмке — за людьми.

**Отклонения от плана.** Playwright MCP недоступен (на машине нет Node.js): шаги «через сайт» выполнены теми же запросами API, что шлёт `frontend/`; визуальные пункты отмечены оракулом как «нет данных». Стенд — отдельный compose-проект `bloomytest` с чистыми томами; функциональные кейсы шли при шлюзе в профиле нагрузки (поднятые лимиты), кейсы отказов и GW-02 — при боевом шлюзе. Кейсы S2 выполнены координатором вручную в Minikube: OPS-04 полностью, RES-06 — только шаг 6; часть S2 кейса ORD-12 не выполнялась. Повтор Fail другим исполнителем не делался: у всех четырёх Fail причина найдена в коде/конфиге и воспроизводится детерминированно.

| ID | P | Исполнитель | Вердикт | Инцидент |
| --- | --- | --- | --- | --- |
| AT-ACC-01 | P1 | tester-buyer | Pass |  |
| AT-ACC-02 | P2 | tester-api | Pass |  |
| AT-ACC-03 | P2 | tester-api | Pass |  |
| AT-ACC-04 | P1 | tester-api | Pass |  |
| AT-ACC-05 | P2 | tester-api | Pass |  |
| AT-ACC-06 | P2 | tester-buyer | Pass |  |
| AT-ACC-07 | P1 | tester-api | Pass |  |
| AT-ACC-08 | P2 | tester-api | Pass |  |
| AT-CAT-01 | P1 | tester-buyer | Pass |  |
| AT-CAT-02 | P1 | tester-staff | Pass |  |
| AT-CAT-03 | P2 | tester-api | Pass |  |
| AT-CAT-04 | P1 | tester-api | Pass |  |
| AT-CAT-05 | P2 | tester-chaos | Pass |  |
| AT-CAT-06 | P1 | tester-api | Pass |  |
| AT-GW-01 | P1 | tester-api | Pass | INC-003 (замечание) |
| AT-GW-02 | P2 | tester-api | Pass |  |
| AT-GW-03 | P2 | tester-api | Fail | INC-001 |
| AT-OPS-01 | P1 | tester-chaos | Pass | INC-008 (инструмент, исправлен) |
| AT-OPS-02 | P2 | tester-api | Pass |  |
| AT-OPS-03 | P3 | tester-chaos | Pass |  |
| AT-OPS-04 | P2 | tester-chaos | Pass (S2, Minikube) |  |
| AT-OPS-05 | P3 | tester-api | Pass |  |
| AT-OPS-06 | P3 | tester-api | Fail | INC-002 |
| AT-ORD-01 | P1 | tester-buyer | Pass | INC-004 (замечание) |
| AT-ORD-02 | P1 | tester-buyer + tester-staff | Pass |  |
| AT-ORD-03 | P1 | tester-api | Pass |  |
| AT-ORD-04 | P1 | tester-buyer | Pass |  |
| AT-ORD-05 | P1 | tester-buyer + tester-staff | Pass |  |
| AT-ORD-06 | P2 | tester-buyer | Pass |  |
| AT-ORD-07 | P1 | tester-buyer | Pass |  |
| AT-ORD-08 | P2 | tester-api | Pass |  |
| AT-ORD-09 | P1 | tester-api | Pass (шаги 1–4); шаг 5 не выполнялся |  |
| AT-ORD-10 | P2 | tester-staff | Pass |  |
| AT-ORD-11 | P1 | tester-api | Pass |  |
| AT-ORD-12 | P1 | tester-buyer + tester-staff | Pass (только часть S1; часть S2 не выполнялась и не оценивалась) |  |
| AT-ORD-13 | P2 | tester-staff | Pass |  |
| AT-ORD-14 | P3 | tester-api | Pass |  |
| AT-ORD-15 | P3 | tester-api | Pass |  |
| AT-RES-01 | P1 | tester-chaos | Pass |  |
| AT-RES-02 | P1 | tester-chaos | Fail | INC-006 |
| AT-RES-03 | P2 | tester-chaos | Fail | INC-007 |
| AT-RES-04 | P2 | tester-chaos | Pass |  |
| AT-RES-05 | P3 | tester-chaos | Pass |  |
| AT-RES-06 | P2 | tester-chaos | Inconclusive (выполнен только шаг 6 на S2) |  |

## Итог по приоритетам

| Приоритет | Всего | Pass | Fail | Inconclusive |
| --- | --- | --- | --- | --- |
| P1 | 20 | 19 | 1 | 0 |
| P2 | 18 | 15 | 2 | 1 |
| P3 | 6 | 5 | 1 | 0 |
